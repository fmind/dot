package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"time"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/tool/covcheck"
)

// Default coverage thresholds enforced by `tasks coverage` and `mise run test`.
const (
	defaultMinTotalCoverage   = 80.0
	defaultMinPackageCoverage = 70.0
)

const dotModule = "github.com/fmind/dot/dot"

// coverageOptions configures `tasks coverage`.
type coverageOptions struct {
	MinTotal   float64
	MinPackage float64
}

func validateCoverageOptions(opts coverageOptions) error {
	if err := covcheck.ValidatePercentFloor("--min", opts.MinTotal); err != nil {
		return err
	}
	return covcheck.ValidatePercentFloor("--min-pkg", opts.MinPackage)
}

func coverageParallelism() string {
	if raw := os.Getenv("DOT_TEST_PARALLEL"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			return strconv.Itoa(n)
		}
	}
	return strconv.Itoa(min(max(runtime.NumCPU(), 4), 12))
}

// runCoverage runs the full Go test suite with unit and GOCOVERDIR black-box coverage, merges them via covdata, and enforces thresholds.
func runCoverage(ctx context.Context, root string, r runner.Runner, opts coverageOptions, stdout, stderr io.Writer) error {
	if err := validateCoverageOptions(opts); err != nil {
		return err
	}
	dotDir := filepath.Join(root, "dot")
	prodPkgs, err := covcheck.ListProductionPackages(ctx, r, dotDir, 30*time.Second, []string{"./cmd/...", "./internal/..."}, []string{"/internal/testkit"})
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
	prebuiltDot := filepath.Join(tmp, "dot")
	if _, err := r.Run(ctx, []string{
		"go", "build", "-cover", "-covermode=atomic", "-coverpkg=./cmd/...,./internal/...",
		"-o", prebuiltDot, "./cmd/dot",
	}, runner.RunOptions{
		Dir:     dotDir,
		Env:     map[string]string{"CGO_ENABLED": "0", "GOTOOLCHAIN": "local"},
		Timeout: 2 * time.Minute,
		Check:   true,
	}); err != nil {
		return err
	}
	code, err := r.Interactive(ctx, []string{
		"gotestsum", "--format", "pkgname", "--format-hide-empty-pkg", "--",
		"-p", coverageParallelism(),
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
			"DOT_TEST_BINARY":     prebuiltDot,
		},
	})
	if err != nil {
		return err
	}
	if code != 0 {
		return &errs.SilentExitError{Code: code}
	}
	unitDirs, err := covcheck.CollectCovDirs(unitDir)
	if err != nil {
		return err
	}
	if len(unitDirs) == 0 {
		return errors.New("unit coverage directory is empty; expected test covdata files")
	}
	bbDirs, err := covcheck.CollectCovDirs(blackboxDir)
	if err != nil {
		return err
	}
	if len(bbDirs) == 0 {
		return errors.New("black-box GOCOVERDIR is empty; expected instrumented binary covdata files")
	}
	res, funcRaw, err := covcheck.MergeAndEvaluate(ctx, r, dotDir, dotModule, prodPkgs, slices.Concat(unitDirs, bbDirs), opts.MinTotal, opts.MinPackage)
	if err != nil {
		return err
	}
	if err := covcheck.WriteResultText(res, funcRaw, stdout, stderr); err != nil {
		return err
	}
	if !res.Passed {
		return errors.New("coverage gate failed")
	}
	return nil
}
