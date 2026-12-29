// Package covcheck runs Go test suites with merged unit and black-box GOCOVERDIR coverage and enforces floors.
package covcheck

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
)

const (
	goListTimeout  = 30 * time.Second
	covdataTimeout = 60 * time.Second
	covTestTimeout = 10 * time.Minute
)

var (
	covPctLineRe = regexp.MustCompile(`^(\S+)\s+coverage:\s+([0-9]+(?:\.[0-9]+)?)% of statements$`)
	covTotalRe   = regexp.MustCompile(`^total\s+\(statements\)\s+([0-9]+(?:\.[0-9]+)?)%$`)
	envNameRe    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

	blockedBlackboxEnvs = map[string]bool{
		"PATH":                  true,
		"HOME":                  true,
		"GOPATH":                true,
		"GOROOT":                true,
		"GOBIN":                 true,
		"GOENV":                 true,
		"GOFLAGS":               true,
		"GOPROXY":               true,
		"GOTOOLCHAIN":           true,
		"GOWORK":                true,
		"GOCOVERDIR":            true,
		"GOCACHE":               true,
		"GOMODCACHE":            true,
		"CGO_ENABLED":           true,
		"CGO_CFLAGS":            true,
		"CGO_LDFLAGS":           true,
		"CC":                    true,
		"CXX":                   true,
		"LD_PRELOAD":            true,
		"LD_LIBRARY_PATH":       true,
		"DYLD_INSERT_LIBRARIES": true,
		"DYLD_LIBRARY_PATH":     true,
		"ENV":                   true,
		"BASH_ENV":              true,
		"IFS":                   true,
		"TZ":                    true,
	}
)

// Options configures `dot tool go covcheck`.
type Options struct {
	Dir             string
	MinTotal        float64
	MinPackage      float64
	PkgPatterns     []string
	Excludes        []string
	BlackboxEnv     string
	RequireBlackbox bool
	CoverPkgAll     bool
	AsJSON          bool
}

// PackageCoverage holds merged statement coverage for one package.
type PackageCoverage struct {
	Package string  `json:"package"`
	Percent float64 `json:"percent"`
}

// FuncCoverage stores merged statement coverage for one function from `go tool covdata func`.
type FuncCoverage struct {
	Location string
	Func     string
	Package  string
	Percent  float64
}

// Result is the structured output of `dot tool go covcheck`.
type Result struct {
	Module          string            `json:"module"`
	Total           float64           `json:"total"`
	MinTotal        float64           `json:"min_total"`
	MinPackage      float64           `json:"min_package"`
	LowestPackage   string            `json:"lowest_package"`
	LowestPercent   float64           `json:"lowest_percent"`
	MissingPackages []string          `json:"missing_packages,omitempty"`
	BelowFloor      []PackageCoverage `json:"below_floor,omitempty"`
	Passed          bool              `json:"passed"`
}

// ValidatePercentFloor rejects NaN, Inf, and out-of-range coverage percentages with UsageError.
func ValidatePercentFloor(flagName string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 100 {
		return errs.NewUsage(fmt.Sprintf("%s must be between 0 and 100, got %v", flagName, v))
	}
	return nil
}

// ValidatePkgPatterns rejects empty, flag-like, or control-character package patterns.
func ValidatePkgPatterns(patterns []string) error {
	for _, p := range patterns {
		if p == "" || strings.HasPrefix(p, "-") {
			return errs.NewUsage(fmt.Sprintf("invalid --pkg-pattern %q: must be non-empty and not start with '-'", p))
		}
		for _, r := range p {
			if r < 0x20 || r == 0x7f {
				return errs.NewUsage(fmt.Sprintf("invalid --pkg-pattern %q: must not contain control characters", p))
			}
		}
	}
	return nil
}

// ValidateBlackboxEnv validates an optional env var name and blocks process/toolchain variables.
func ValidateBlackboxEnv(name string) error {
	if name == "" {
		return nil
	}
	if !envNameRe.MatchString(name) {
		return errs.NewUsage(fmt.Sprintf("invalid --blackbox-env %q: expected [A-Za-z_][A-Za-z0-9_]*", name))
	}
	if blockedBlackboxEnvs[name] {
		return errs.NewUsage(fmt.Sprintf("invalid --blackbox-env %q: variable name is reserved", name))
	}
	return nil
}

func validateOptions(opts *Options) error {
	if opts.Dir == "" {
		opts.Dir = "."
	}
	if err := ValidatePercentFloor("--min-total", opts.MinTotal); err != nil {
		return err
	}
	if err := ValidatePercentFloor("--min-pkg", opts.MinPackage); err != nil {
		return err
	}
	if len(opts.PkgPatterns) == 0 {
		opts.PkgPatterns = []string{"./cmd/...", "./internal/..."}
	}
	if err := ValidatePkgPatterns(opts.PkgPatterns); err != nil {
		return err
	}
	if opts.RequireBlackbox && opts.BlackboxEnv == "" {
		return errs.NewUsage("--require-blackbox requires --blackbox-env")
	}
	return ValidateBlackboxEnv(opts.BlackboxEnv)
}

func runGoOutput(ctx context.Context, st *app.State, dir string, timeout time.Duration, args ...string) (string, error) {
	cmd := append([]string{"go"}, args...)
	res, err := st.Runner.Run(ctx, cmd, runner.RunOptions{
		Dir:     dir,
		Timeout: st.TimeoutOr(timeout),
		Check:   false,
	})
	if err != nil {
		return "", fmt.Errorf("go %s: %w", strings.Join(args, " "), err)
	}
	if res.ReturnCode != 0 {
		detail := runner.DiagnosticTail(res.Stderr, 400)
		if detail != "" {
			return "", fmt.Errorf("go %s failed (exit %d): %s", strings.Join(args, " "), res.ReturnCode, detail)
		}
		return "", fmt.Errorf("go %s failed (exit %d)", strings.Join(args, " "), res.ReturnCode)
	}
	return res.Stdout, nil
}

func isExcluded(pkg string, excludes []string) bool {
	for _, ex := range excludes {
		ex = strings.TrimSpace(ex)
		if ex == "" {
			continue
		}
		if pkg == ex || strings.HasSuffix(pkg, ex) {
			return true
		}
	}
	return false
}

// ListModuleAndPackages resolves the Go module path and matching production packages in one `go list` call.
func ListModuleAndPackages(ctx context.Context, r runner.Runner, dir string, timeout time.Duration, patterns, excludes []string) (string, []string, error) {
	if err := ValidatePkgPatterns(patterns); err != nil {
		return "", nil, err
	}
	args := make([]string, 0, len(patterns)+5)
	args = append(args, "go", "list", "-f", "{{if .Module}}{{.Module.Path}}{{end}}\t{{.ImportPath}}", "--")
	args = append(args, patterns...)
	res, err := r.Run(ctx, args, runner.RunOptions{
		Dir:     dir,
		Timeout: timeout,
		Check:   false,
	})
	if err != nil {
		return "", nil, fmt.Errorf("go list: %w", err)
	}
	if res.ReturnCode != 0 {
		detail := runner.DiagnosticTail(res.Stderr, 400)
		if detail != "" {
			return "", nil, fmt.Errorf("go list failed (exit %d): %s", res.ReturnCode, detail)
		}
		return "", nil, fmt.Errorf("go list failed (exit %d)", res.ReturnCode)
	}
	var module string
	var pkgs []string
	for line := range strings.SplitSeq(res.Stdout, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		modPart, pkgPart, hasTab := strings.Cut(trimmed, "\t")
		if !hasTab {
			pkgPart = trimmed
		} else if module == "" && strings.TrimSpace(modPart) != "" {
			module = strings.TrimSpace(modPart)
		}
		pkg := strings.TrimSpace(pkgPart)
		if pkg == "" || isExcluded(pkg, excludes) {
			continue
		}
		pkgs = append(pkgs, pkg)
	}
	if len(pkgs) == 0 {
		return "", nil, errors.New("no production packages discovered")
	}
	return module, pkgs, nil
}

// ListProductionPackages lists production Go packages under dir matching patterns minus excludes.
func ListProductionPackages(ctx context.Context, r runner.Runner, dir string, timeout time.Duration, patterns, excludes []string) ([]string, error) {
	_, pkgs, err := ListModuleAndPackages(ctx, r, dir, timeout, patterns, excludes)
	return pkgs, err
}

// CollectCovDirs returns sorted unique directories containing files under root.
func CollectCovDirs(root string) ([]string, error) {
	seen := make(map[string]bool)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		seen[filepath.Dir(p)] = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	dirs := make([]string, 0, len(seen))
	for dir := range seen {
		dirs = append(dirs, dir)
	}
	slices.Sort(dirs)
	return dirs, nil
}

// ParseCovdataPercent parses `go tool covdata percent` output into per-package records.
func ParseCovdataPercent(raw string) ([]PackageCoverage, error) {
	var out []PackageCoverage
	for line := range strings.SplitSeq(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		m := covPctLineRe.FindStringSubmatch(trimmed)
		if m == nil {
			return nil, fmt.Errorf("unexpected covdata percent line: %q", trimmed)
		}
		pct, err := strconv.ParseFloat(m[2], 64)
		if err != nil {
			return nil, fmt.Errorf("invalid coverage percentage %q: %w", m[2], err)
		}
		out = append(out, PackageCoverage{Package: m[1], Percent: pct})
	}
	if len(out) == 0 {
		return nil, errors.New("covdata percent returned no package coverage data")
	}
	return out, nil
}

// ParseCovdataTotal parses the total statement percentage from `go tool covdata func` output.
func ParseCovdataTotal(raw string) (float64, error) {
	lines := strings.Split(strings.TrimSpace(raw), "\n")
	for _, line := range slices.Backward(lines) {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		m := covTotalRe.FindStringSubmatch(trimmed)
		if m == nil {
			return 0, fmt.Errorf("unexpected covdata func total line: %q", trimmed)
		}
		return strconv.ParseFloat(m[1], 64)
	}
	return 0, errors.New("covdata func returned no total coverage line")
}

// ParseCovdataFuncs parses per-function coverage lines from `go tool covdata func` output.
func ParseCovdataFuncs(module, raw string) []FuncCoverage {
	prefix := strings.TrimSuffix(module, "/") + "/"
	var out []FuncCoverage
	for line := range strings.SplitSeq(raw, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || fields[0] == "total" {
			continue
		}
		pctStr, ok := strings.CutSuffix(fields[len(fields)-1], "%")
		if !ok {
			continue
		}
		pct, err := strconv.ParseFloat(pctStr, 64)
		if err != nil {
			continue
		}
		loc := strings.TrimSuffix(fields[0], ":")
		shortLoc := strings.TrimPrefix(loc, prefix)
		pkg := shortLoc
		if filePart, _, hasLine := strings.Cut(shortLoc, ":"); hasLine {
			dir := filepath.ToSlash(filepath.Dir(filePart))
			if dir == "." {
				pkg = module
			} else {
				pkg = dir
			}
		}
		out = append(out, FuncCoverage{
			Location: shortLoc,
			Func:     fields[1],
			Package:  pkg,
			Percent:  pct,
		})
	}
	return out
}

func shortPkg(module, pkg string) string {
	prefix := strings.TrimSuffix(module, "/") + "/"
	return strings.TrimPrefix(pkg, prefix)
}

// EvaluateFloors checks package presence, per-package floors, and total coverage floor.
func EvaluateFloors(module string, prodPkgs []string, pkgs []PackageCoverage, total, minTotal, minPkg float64) Result {
	seen := make(map[string]bool, len(pkgs))
	for _, pc := range pkgs {
		seen[pc.Package] = true
	}
	var missing []string
	for _, pkg := range prodPkgs {
		if !seen[pkg] {
			missing = append(missing, shortPkg(module, pkg))
		}
	}
	slices.Sort(missing)
	var lowest PackageCoverage
	var below []PackageCoverage
	if len(pkgs) > 0 {
		lowest = pkgs[0]
		for _, pc := range pkgs {
			if pc.Percent < lowest.Percent {
				lowest = pc
			}
			if pc.Percent < minPkg {
				below = append(below, PackageCoverage{
					Package: shortPkg(module, pc.Package),
					Percent: pc.Percent,
				})
			}
		}
	}
	slices.SortFunc(below, func(a, b PackageCoverage) int {
		return strings.Compare(a.Package, b.Package)
	})
	return Result{
		Module:          module,
		Total:           total,
		MinTotal:        minTotal,
		MinPackage:      minPkg,
		LowestPackage:   shortPkg(module, lowest.Package),
		LowestPercent:   lowest.Percent,
		MissingPackages: missing,
		BelowFloor:      below,
		Passed:          len(pkgs) > 0 && len(missing) == 0 && total >= minTotal && len(below) == 0,
	}
}

func printLowestFuncs(stderr io.Writer, funcs []FuncCoverage, pkgName string, limit int) {
	var items []FuncCoverage
	for _, fc := range funcs {
		if fc.Percent >= 100.0 {
			continue
		}
		if pkgName != "" && fc.Package != pkgName {
			continue
		}
		items = append(items, fc)
	}
	slices.SortFunc(items, func(a, b FuncCoverage) int {
		if a.Percent < b.Percent {
			return -1
		}
		if a.Percent > b.Percent {
			return 1
		}
		return strings.Compare(a.Location, b.Location)
	})
	for _, fc := range items[:min(len(items), limit)] {
		_, _ = fmt.Fprintf(stderr, "  uncovered: %s %s (%.1f%%)\n", fc.Location, fc.Func, fc.Percent)
	}
}

func writeUncoveredFuncs(stderr io.Writer, module string, below []PackageCoverage, rawFuncs string, totalFailed bool) {
	if len(below) == 0 && !totalFailed {
		return
	}
	funcs := ParseCovdataFuncs(module, rawFuncs)
	if len(funcs) == 0 {
		return
	}
	if len(below) > 0 {
		for _, pc := range below {
			printLowestFuncs(stderr, funcs, pc.Package, 10)
		}
		return
	}
	printLowestFuncs(stderr, funcs, "", 15)
}

// WriteResultText prints the summary line to stdout and any missing, below-floor, or uncovered details to stderr.
func WriteResultText(res Result, rawFuncs string, stdout, stderr io.Writer) error {
	if _, err := fmt.Fprintf(stdout, "Coverage: %.1f%% total (floor: %.1f%%, min package: %.1f%%, lowest: %s %.1f%%)\n",
		res.Total, res.MinTotal, res.MinPackage, res.LowestPackage, res.LowestPercent); err != nil {
		return err
	}
	for _, name := range res.MissingPackages {
		_, _ = fmt.Fprintf(stderr, "coverage missing for package: %s\n", name)
	}
	for _, pc := range res.BelowFloor {
		_, _ = fmt.Fprintf(stderr, "coverage below floor: %s is %.1f%% (< %.1f%%)\n", pc.Package, pc.Percent, res.MinPackage)
	}
	if res.Total < res.MinTotal {
		_, _ = fmt.Fprintf(stderr, "coverage below floor: total is %.1f%% (< %.1f%%)\n", res.Total, res.MinTotal)
	}
	writeUncoveredFuncs(stderr, res.Module, res.BelowFloor, rawFuncs, res.Total < res.MinTotal)
	return nil
}

func execGoTest(ctx context.Context, st *app.State, absDir string, testArgs []string, env map[string]string, asJSON bool) error {
	timeout := st.TimeoutOr(covTestTimeout)
	if !asJSON {
		runCtx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		code, err := st.Runner.Interactive(runCtx, testArgs, runner.InteractiveOptions{
			Dir:    absDir,
			Stdout: st.Stdout,
			Stderr: st.Stderr,
			Env:    env,
		})
		if err != nil {
			if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
				return &errs.TimeoutError{Command: testArgs[0]}
			}
			return fmt.Errorf("coverage test run failed: %w", err)
		}
		if code != 0 {
			return &errs.SilentExitError{Code: 1}
		}
		return nil
	}
	res, err := st.Runner.Run(ctx, testArgs, runner.RunOptions{
		Dir:     absDir,
		Env:     env,
		Timeout: timeout,
		Check:   false,
	})
	if err != nil {
		return fmt.Errorf("coverage test run failed: %w", err)
	}
	if res.ReturnCode == 0 {
		return nil
	}
	detail := runner.DiagnosticTail(strings.TrimSpace(res.Stderr+"\n"+res.Stdout), 600)
	if detail != "" {
		return fmt.Errorf("coverage test run failed (exit %d): %s", res.ReturnCode, detail)
	}
	return fmt.Errorf("coverage test run failed (exit %d)", res.ReturnCode)
}

// MergeAndEvaluate runs `go tool covdata percent` and `func` concurrently across covDirs and evaluates floors.
func MergeAndEvaluate(ctx context.Context, r runner.Runner, dir, module string, prodPkgs, covDirs []string, minTotal, minPkg float64) (Result, string, error) {
	pkgArg := "-pkg=" + strings.Join(prodPkgs, ",")
	inArg := "-i=" + strings.Join(covDirs, ",")
	var pctRes, funcRes runner.CommandResult
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		var err error
		pctRes, err = r.Run(gctx, []string{"go", "tool", "covdata", "percent", pkgArg, inArg}, runner.RunOptions{
			Dir:     dir,
			Timeout: covdataTimeout,
			Check:   true,
		})
		return err
	})
	g.Go(func() error {
		var err error
		funcRes, err = r.Run(gctx, []string{"go", "tool", "covdata", "func", pkgArg, inArg}, runner.RunOptions{
			Dir:     dir,
			Timeout: covdataTimeout,
			Check:   true,
		})
		return err
	})
	if err := g.Wait(); err != nil {
		return Result{}, "", err
	}
	pkgs, err := ParseCovdataPercent(pctRes.Stdout)
	if err != nil {
		return Result{}, "", err
	}
	total, err := ParseCovdataTotal(funcRes.Stdout)
	if err != nil {
		return Result{}, "", err
	}
	return EvaluateFloors(module, prodPkgs, pkgs, total, minTotal, minPkg), funcRes.Stdout, nil
}

func runCoverageTests(ctx context.Context, st *app.State, absDir, pkgCSV, unitDir, blackboxDir string, opts Options) ([]string, error) {
	testArgs := []string{"go", "test", "-race", "-count=1", "-shuffle=on", "-cover", "-covermode=atomic"}
	if opts.CoverPkgAll {
		testArgs = append(testArgs, "-coverpkg="+pkgCSV)
	}
	testArgs = append(testArgs, "./...", "-args", "-test.gocoverdir="+unitDir)

	env := map[string]string{"TZ": "UTC"}
	if opts.BlackboxEnv != "" {
		env[opts.BlackboxEnv] = blackboxDir
	}
	if err := execGoTest(ctx, st, absDir, testArgs, env, opts.AsJSON); err != nil {
		return nil, err
	}
	unitDirs, err := CollectCovDirs(unitDir)
	if err != nil {
		return nil, err
	}
	if len(unitDirs) == 0 {
		return nil, errors.New("unit coverage directory is empty; expected covdata files")
	}
	allDirs := slices.Clone(unitDirs)
	if opts.BlackboxEnv == "" {
		return allDirs, nil
	}
	bbDirs, err := CollectCovDirs(blackboxDir)
	if err != nil {
		return nil, err
	}
	if opts.RequireBlackbox && len(bbDirs) == 0 {
		return nil, errors.New("black-box coverage directory is empty; expected covdata files")
	}
	return append(allDirs, bbDirs...), nil
}

// Run executes `go test` with GOCOVERDIR merged coverage and verifies package and total coverage floors.
func Run(ctx context.Context, st *app.State, opts Options) error {
	if err := validateOptions(&opts); err != nil {
		return err
	}
	if err := st.RequireTools([][]string{{"go"}}); err != nil {
		return err
	}
	absDir, err := filepath.Abs(opts.Dir)
	if err != nil {
		return err
	}
	module, prodPkgs, err := ListModuleAndPackages(ctx, st.Runner, absDir, st.TimeoutOr(goListTimeout), opts.PkgPatterns, opts.Excludes)
	if err != nil {
		return err
	}
	if module == "" {
		modRaw, merr := runGoOutput(ctx, st, absDir, goListTimeout, "list", "-m")
		if merr != nil {
			return merr
		}
		module = strings.TrimSpace(modRaw)
	}
	tmp, err := os.MkdirTemp("", "dot-covcheck-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	unitDir := filepath.Join(tmp, "unit")
	blackboxDir := filepath.Join(tmp, "blackbox")
	if err := os.MkdirAll(unitDir, 0o700); err != nil {
		return err
	}
	if opts.BlackboxEnv != "" {
		if err := os.MkdirAll(blackboxDir, 0o700); err != nil {
			return err
		}
	}
	pkgCSV := strings.Join(prodPkgs, ",")
	allDirs, err := runCoverageTests(ctx, st, absDir, pkgCSV, unitDir, blackboxDir, opts)
	if err != nil {
		return err
	}

	res, funcRaw, err := MergeAndEvaluate(ctx, st.Runner, absDir, module, prodPkgs, allDirs, opts.MinTotal, opts.MinPackage)
	if err != nil {
		return err
	}
	if opts.AsJSON {
		if err := report.WriteJSON(st.Stdout, res); err != nil {
			return err
		}
	} else if err := WriteResultText(res, funcRaw, st.Stdout, st.Stderr); err != nil {
		return err
	}
	if !res.Passed {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}
