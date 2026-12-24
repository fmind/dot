package tasks

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
)

// Default coverage thresholds enforced by `dot-tasks coverage` and `mise run test:go`.
const (
	DefaultMinTotalCoverage   = 80.0
	DefaultMinPackageCoverage = 70.0
)

const dotModulePrefix = "github.com/fmind/dot/dot/"

var (
	covPctLineRe = regexp.MustCompile(`^(\S+)\s+coverage:\s+([0-9]+(?:\.[0-9]+)?)% of statements$`)
	covTotalRe   = regexp.MustCompile(`^total\s+\(statements\)\s+([0-9]+(?:\.[0-9]+)?)%$`)
)

// CoverageOptions configures `dot-tasks coverage`.
type CoverageOptions struct {
	MinTotal   float64
	MinPackage float64
}

// PackageCoverage stores merged statement coverage for one production package.
type PackageCoverage struct {
	Package string
	Percent float64
}

func validateCoverageOptions(opts CoverageOptions) error {
	if opts.MinTotal < 0 || opts.MinTotal > 100 {
		return errs.NewUsage(fmt.Sprintf("--min must be between 0 and 100, got %.1f", opts.MinTotal))
	}
	if opts.MinPackage < 0 || opts.MinPackage > 100 {
		return errs.NewUsage(fmt.Sprintf("--min-pkg must be between 0 and 100, got %.1f", opts.MinPackage))
	}
	return nil
}

func listProductionPackages(ctx context.Context, dotDir string, r runner.Runner) ([]string, error) {
	res, err := r.Run(ctx, []string{"go", "list", "./cmd/...", "./internal/..."}, runner.RunOptions{
		Dir:     dotDir,
		Timeout: 30 * time.Second,
		Check:   true,
	})
	if err != nil {
		return nil, err
	}
	var pkgs []string
	for line := range strings.SplitSeq(res.Stdout, "\n") {
		pkg := strings.TrimSpace(line)
		if pkg == "" || strings.HasSuffix(pkg, "/internal/testkit") {
			continue
		}
		pkgs = append(pkgs, pkg)
	}
	if len(pkgs) == 0 {
		return nil, errors.New("no production packages discovered under cmd and internal")
	}
	return pkgs, nil
}

func hasCovData(dir string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	for _, e := range entries {
		if !e.IsDir() {
			return true, nil
		}
	}
	return false, nil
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

func shortPackageName(pkg string) string {
	return strings.TrimPrefix(pkg, dotModulePrefix)
}

func checkMissingPackages(prodPkgs []string, pkgs []PackageCoverage, stderr io.Writer) bool {
	seen := make(map[string]bool, len(pkgs))
	for _, pc := range pkgs {
		seen[pc.Package] = true
	}
	var missing []string
	for _, pkg := range prodPkgs {
		if !seen[pkg] {
			missing = append(missing, shortPackageName(pkg))
		}
	}
	if len(missing) == 0 {
		return false
	}
	slices.Sort(missing)
	for _, name := range missing {
		_, _ = fmt.Fprintf(stderr, "coverage missing for package: %s\n", name)
	}
	return true
}

func checkCoverageFloors(prodPkgs []string, pkgs []PackageCoverage, total float64, opts CoverageOptions, stdout, stderr io.Writer) error {
	missingAny := checkMissingPackages(prodPkgs, pkgs, stderr)
	lowest := pkgs[0]
	var belowPkg []PackageCoverage
	for _, pc := range pkgs {
		if pc.Percent < lowest.Percent {
			lowest = pc
		}
		if pc.Percent < opts.MinPackage {
			belowPkg = append(belowPkg, pc)
		}
	}
	if _, err := fmt.Fprintf(stdout, "Coverage: %.1f%% total (floor: %.1f%%, min package: %.1f%%, lowest: %s %.1f%%)\n",
		total, opts.MinTotal, opts.MinPackage, shortPackageName(lowest.Package), lowest.Percent); err != nil {
		return err
	}
	if !missingAny && total >= opts.MinTotal && len(belowPkg) == 0 {
		return nil
	}
	for _, pc := range belowPkg {
		_, _ = fmt.Fprintf(stderr, "coverage below floor: %s is %.1f%% (< %.1f%%)\n", shortPackageName(pc.Package), pc.Percent, opts.MinPackage)
	}
	if total < opts.MinTotal {
		_, _ = fmt.Fprintf(stderr, "coverage below floor: total is %.1f%% (< %.1f%%)\n", total, opts.MinTotal)
	}
	return errors.New("coverage gate failed")
}

// RunCoverage runs the full Go test suite with unit and GOCOVERDIR black-box coverage, merges them via covdata, and enforces thresholds.
func RunCoverage(ctx context.Context, root string, r runner.Runner, opts CoverageOptions, stdout, stderr io.Writer) error {
	if err := validateCoverageOptions(opts); err != nil {
		return err
	}
	dotDir := filepath.Join(root, "dot")
	prodPkgs, err := listProductionPackages(ctx, dotDir, r)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "dot-cover-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	unitDir := filepath.Join(tmp, "unit")
	blackboxDir := filepath.Join(tmp, "blackbox")
	if err := os.MkdirAll(unitDir, 0o700); err != nil {
		return err
	}
	if err := os.MkdirAll(blackboxDir, 0o700); err != nil {
		return err
	}
	pkgParallel := strconv.Itoa(min(max(runtime.NumCPU()/2, 2), 4))
	code, err := r.Interactive(ctx, []string{
		"gotestsum", "--format", "pkgname", "--format-hide-empty-pkg", "--",
		"-p", pkgParallel,
		"-race", "-count=1", "-shuffle=on",
		"-cover", "-covermode=atomic", "-coverpkg=./cmd/...,./internal/...",
		"./...", "-args", "-test.gocoverdir=" + unitDir,
	}, runner.InteractiveOptions{
		Dir:    dotDir,
		Stdout: stdout,
		Stderr: stderr,
		Env: map[string]string{
			"TZ":                  "UTC",
			"DOT_TEST_GOCOVERDIR": blackboxDir,
		},
	})
	if err != nil {
		return err
	}
	if code != 0 {
		return &errs.SilentExitError{Code: code}
	}
	if ok, err := hasCovData(unitDir); err != nil || !ok {
		if err != nil {
			return err
		}
		return errors.New("unit coverage directory is empty; expected test covdata files")
	}
	if ok, err := hasCovData(blackboxDir); err != nil || !ok {
		if err != nil {
			return err
		}
		return errors.New("black-box GOCOVERDIR is empty; expected instrumented binary covdata files")
	}
	pkgArg := "-pkg=" + strings.Join(prodPkgs, ",")
	inArg := "-i=" + unitDir + "," + blackboxDir
	pctRes, err := r.Run(ctx, []string{"go", "tool", "covdata", "percent", pkgArg, inArg}, runner.RunOptions{
		Dir:     dotDir,
		Timeout: 60 * time.Second,
		Check:   true,
	})
	if err != nil {
		return err
	}
	funcRes, err := r.Run(ctx, []string{"go", "tool", "covdata", "func", pkgArg, inArg}, runner.RunOptions{
		Dir:     dotDir,
		Timeout: 60 * time.Second,
		Check:   true,
	})
	if err != nil {
		return err
	}
	pkgs, err := parseCovdataPercent(pctRes.Stdout)
	if err != nil {
		return err
	}
	total, err := parseCovdataTotal(funcRes.Stdout)
	if err != nil {
		return err
	}
	return checkCoverageFloors(prodPkgs, pkgs, total, opts, stdout, stderr)
}
