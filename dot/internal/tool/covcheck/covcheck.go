// Package covcheck runs Go test suites with merged unit and black-box GOCOVERDIR coverage and enforces floors.
package covcheck

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
)

var (
	covPctLineRe = regexp.MustCompile(`^(\S+)\s+coverage:\s+([0-9]+(?:\.[0-9]+)?)% of statements$`)
	covTotalRe   = regexp.MustCompile(`^total\s+\(statements\)\s+([0-9]+(?:\.[0-9]+)?)%$`)
)

// Options configures `dot tool covcheck`.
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

// Result is the structured output of `dot tool covcheck`.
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

func validateOptions(opts *Options) error {
	if opts.Dir == "" {
		opts.Dir = "."
	}
	if opts.MinTotal < 0 || opts.MinTotal > 100 {
		return errs.NewUsage(fmt.Sprintf("--min-total must be between 0 and 100, got %.1f", opts.MinTotal))
	}
	if opts.MinPackage < 0 || opts.MinPackage > 100 {
		return errs.NewUsage(fmt.Sprintf("--min-pkg must be between 0 and 100, got %.1f", opts.MinPackage))
	}
	if len(opts.PkgPatterns) == 0 {
		opts.PkgPatterns = []string{"./cmd/...", "./internal/..."}
	}
	return nil
}

func runGoOutput(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "go", args...) //nolint:gosec // invokes fixed "go" binary with validated subcommands and discovered package paths
	cmd.Dir = dir
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		if errBuf.Len() > 0 {
			return "", fmt.Errorf("go %s: %w\n%s", strings.Join(args, " "), err, strings.TrimSpace(errBuf.String()))
		}
		return "", fmt.Errorf("go %s: %w", strings.Join(args, " "), err)
	}
	return out.String(), nil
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

func listProductionPackages(ctx context.Context, dir string, patterns, excludes []string) ([]string, error) {
	args := append([]string{"list"}, patterns...)
	raw, err := runGoOutput(ctx, dir, args...)
	if err != nil {
		return nil, err
	}
	var pkgs []string
	for line := range strings.SplitSeq(raw, "\n") {
		pkg := strings.TrimSpace(line)
		if pkg == "" || isExcluded(pkg, excludes) {
			continue
		}
		pkgs = append(pkgs, pkg)
	}
	if len(pkgs) == 0 {
		return nil, errors.New("no production packages discovered")
	}
	return pkgs, nil
}

func collectCovDirs(root string) ([]string, error) {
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

func parseCovdataPercent(raw string) ([]PackageCoverage, error) {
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

func parseCovdataTotal(raw string) (float64, error) {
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

func shortPkg(module, pkg string) string {
	prefix := strings.TrimSuffix(module, "/") + "/"
	return strings.TrimPrefix(pkg, prefix)
}

func evaluateFloors(module string, prodPkgs []string, pkgs []PackageCoverage, total, minTotal, minPkg float64) Result {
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
	lowest := pkgs[0]
	var below []PackageCoverage
	for _, pc := range pkgs {
		if pc.Percent < lowest.percentVal() {
			lowest = pc
		}
		if pc.Percent < minPkg {
			below = append(below, PackageCoverage{
				Package: shortPkg(module, pc.Package),
				Percent: pc.Percent,
			})
		}
	}
	return Result{
		Module:          module,
		Total:           total,
		MinTotal:        minTotal,
		MinPackage:      minPkg,
		LowestPackage:   shortPkg(module, lowest.Package),
		LowestPercent:   lowest.Percent,
		MissingPackages: missing,
		BelowFloor:      below,
		Passed:          len(missing) == 0 && total >= minTotal && len(below) == 0,
	}
}

func (p PackageCoverage) percentVal() float64 {
	return p.Percent
}

func writeResultText(res Result, stdout, stderr io.Writer) error {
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
	return nil
}

func runCoverageTests(ctx context.Context, st *app.State, absDir, pkgCSV, unitDir, blackboxDir string, opts Options) ([]string, error) {
	testArgs := []string{"test", "-race", "-count=1", "-shuffle=on", "-cover", "-covermode=atomic"}
	if opts.CoverPkgAll {
		testArgs = append(testArgs, "-coverpkg="+pkgCSV)
	}
	testArgs = append(testArgs, "./...", "-args", "-test.gocoverdir="+unitDir)

	testCmd := exec.CommandContext(ctx, "go", testArgs...)
	testCmd.Dir = absDir
	testCmd.Stdout = st.Stdout
	testCmd.Stderr = st.Stderr
	if opts.AsJSON {
		testCmd.Stdout = st.Stderr
	}
	env := append(os.Environ(), "TZ=UTC")
	if opts.BlackboxEnv != "" {
		env = append(env, opts.BlackboxEnv+"="+blackboxDir)
	}
	testCmd.Env = env
	if err := testCmd.Run(); err != nil {
		return nil, fmt.Errorf("coverage test run failed: %w", err)
	}
	unitDirs, err := collectCovDirs(unitDir)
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
	bbDirs, err := collectCovDirs(blackboxDir)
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
	absDir, err := filepath.Abs(opts.Dir)
	if err != nil {
		return err
	}
	modRaw, err := runGoOutput(ctx, absDir, "list", "-m")
	if err != nil {
		return err
	}
	module := strings.TrimSpace(modRaw)
	prodPkgs, err := listProductionPackages(ctx, absDir, opts.PkgPatterns, opts.Excludes)
	if err != nil {
		return err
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

	pkgArg := "-pkg=" + pkgCSV
	inArg := "-i=" + strings.Join(allDirs, ",")
	pctRaw, err := runGoOutput(ctx, absDir, "tool", "covdata", "percent", pkgArg, inArg)
	if err != nil {
		return err
	}
	funcRaw, err := runGoOutput(ctx, absDir, "tool", "covdata", "func", pkgArg, inArg)
	if err != nil {
		return err
	}
	pkgs, err := parseCovdataPercent(pctRaw)
	if err != nil {
		return err
	}
	total, err := parseCovdataTotal(funcRaw)
	if err != nil {
		return err
	}
	res := evaluateFloors(module, prodPkgs, pkgs, total, opts.MinTotal, opts.MinPackage)
	if opts.AsJSON {
		if err := report.WriteJSON(st.Stdout, res); err != nil {
			return err
		}
	} else if err := writeResultText(res, st.Stdout, st.Stderr); err != nil {
		return err
	}
	if !res.Passed {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}
