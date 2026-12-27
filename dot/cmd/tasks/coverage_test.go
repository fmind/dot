package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func seedFakeCovData(args []string, opts runner.InteractiveOptions, writeUnit, writeBlackbox bool) error {
	if writeUnit {
		for _, a := range args {
			if dir, ok := strings.CutPrefix(a, "-test.gocoverdir="); ok {
				if err := os.WriteFile(filepath.Join(dir, "covmeta.unit"), []byte("u"), 0o600); err != nil {
					return err
				}
			}
		}
	}
	if writeBlackbox {
		if dir := opts.Env["DOT_TEST_GOCOVERDIR"]; dir != "" {
			if err := os.WriteFile(filepath.Join(dir, "covmeta.bb"), []byte("b"), 0o600); err != nil {
				return err
			}
		}
	}
	return nil
}

func TestRunCoverageMergesAndEnforcesFloors(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	baseList := "github.com/fmind/dot/dot/cmd/dot\ngithub.com/fmind/dot/dot/internal/errs\ngithub.com/fmind/dot/dot/internal/testkit\n"
	okPct := "\tgithub.com/fmind/dot/dot/cmd/dot\t\tcoverage: 88.0% of statements\n\tgithub.com/fmind/dot/dot/internal/errs\t\tcoverage: 100.0% of statements\n"
	okFunc := "github.com/fmind/dot/dot/cmd/dot/main.go:1:\tmain\t88.0%\ntotal\t\t\t\t\t(statements)\t\t\t91.2%\n"

	makeRunner := func(pctOut, funcOut string, exitCode int, writeUnit, writeBB bool) *testkit.FakeRunner {
		return &testkit.FakeRunner{
			RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
				if len(args) >= 2 && args[0] == "go" && args[1] == "list" {
					return runner.CommandResult{Stdout: baseList}, nil
				}
				if len(args) >= 2 && args[0] == "go" && args[1] == "build" {
					return runner.CommandResult{}, nil
				}
				if len(args) >= 4 && args[2] == "covdata" && args[3] == "percent" {
					return runner.CommandResult{Stdout: pctOut}, nil
				}
				if len(args) >= 4 && args[2] == "covdata" && args[3] == "func" {
					return runner.CommandResult{Stdout: funcOut}, nil
				}
				return runner.CommandResult{}, errors.New("unexpected run call: " + strings.Join(args, " "))
			},
			InteractiveFn: func(args []string, opts runner.InteractiveOptions) (int, error) {
				if exitCode != 0 {
					return exitCode, nil
				}
				if err := seedFakeCovData(args, opts, writeUnit, writeBB); err != nil {
					return 1, err
				}
				return 0, nil
			},
		}
	}

	t.Run("passing-run-excludes-testkit-and-merges-both-dirs", func(t *testing.T) {
		t.Parallel()
		r := makeRunner(okPct, okFunc, 0, true, true)
		var out, errBuf bytes.Buffer
		err := runCoverage(t.Context(), root, r, coverageOptions{MinTotal: 80, MinPackage: 70}, &out, &errBuf)
		if err != nil {
			t.Fatalf("runCoverage failed: %v (stderr=%s)", err, errBuf.String())
		}
		if !strings.Contains(out.String(), "Coverage: 91.2% total (floor: 80.0%, min package: 70.0%, lowest: cmd/dot 88.0%)") {
			t.Fatalf("unexpected summary: %q", out.String())
		}
		calls := r.Calls()
		if len(calls) != 4 {
			t.Fatalf("expected go list + go build + 2 covdata calls, got %d", len(calls))
		}
		for _, c := range calls[2:] {
			joined := strings.Join(c.Args, " ")
			if strings.Contains(joined, "internal/testkit") {
				t.Fatalf("internal/testkit leaked into covdata -pkg: %s", joined)
			}
			if !strings.Contains(joined, "/unit,") || !strings.Contains(joined, "/blackbox") {
				t.Fatalf("expected merged -i=unit,blackbox flag, got: %s", joined)
			}
		}
		ic := r.InteractiveCalls()
		if len(ic) != 1 || !slices.Contains(ic[0], "-covermode=atomic") {
			t.Fatalf("expected gotestsum with -covermode=atomic, got %v", ic)
		}
	})

	t.Run("fails-below-total-and-package-floors", func(t *testing.T) {
		t.Parallel()
		lowPct := "\tgithub.com/fmind/dot/dot/cmd/dot\t\tcoverage: 64.5% of statements\n\tgithub.com/fmind/dot/dot/internal/errs\t\tcoverage: 100.0% of statements\n"
		lowFunc := "github.com/fmind/dot/dot/cmd/dot/main.go:42:\trunLow\t0.0%\ngithub.com/fmind/dot/dot/cmd/dot/main.go:80:\trunPartial\t50.0%\ngithub.com/fmind/dot/dot/internal/errs/errs.go:1:\tNew\t100.0%\ntotal\t(statements)\t75.0%\n"
		var out, errBuf bytes.Buffer
		err := runCoverage(t.Context(), root, makeRunner(lowPct, lowFunc, 0, true, true), coverageOptions{MinTotal: 80, MinPackage: 70}, &out, &errBuf)
		if err == nil {
			t.Fatal("expected coverage gate failure")
		}
		stderr := errBuf.String()
		if !strings.Contains(stderr, "cmd/dot is 64.5% (< 70.0%)") || !strings.Contains(stderr, "total is 75.0% (< 80.0%)") {
			t.Fatalf("unexpected stderr: %q", stderr)
		}
		if !strings.Contains(stderr, "uncovered: cmd/dot/main.go:42 runLow (0.0%)") || !strings.Contains(stderr, "uncovered: cmd/dot/main.go:80 runPartial (50.0%)") {
			t.Fatalf("expected uncovered functions in failing package, got:\n%s", stderr)
		}
		if strings.Contains(stderr, "internal/errs/errs.go") {
			t.Fatalf("fully covered package leaked into uncovered list:\n%s", stderr)
		}
	})

	t.Run("fails-closed-when-discovered-package-missing-from-covdata", func(t *testing.T) {
		t.Parallel()
		partialPct := "\tgithub.com/fmind/dot/dot/cmd/dot\t\tcoverage: 95.0% of statements\n"
		var out, errBuf bytes.Buffer
		err := runCoverage(t.Context(), root, makeRunner(partialPct, okFunc, 0, true, true), coverageOptions{MinTotal: 80, MinPackage: 70}, &out, &errBuf)
		if err == nil {
			t.Fatal("expected coverage gate failure when internal/errs is missing from covdata")
		}
		if !strings.Contains(errBuf.String(), "coverage missing for package: internal/errs") {
			t.Fatalf("unexpected stderr: %q", errBuf.String())
		}
	})

	t.Run("fails-closed-when-blackbox-or-unit-empty", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		if err := runCoverage(t.Context(), root, makeRunner(okPct, okFunc, 0, true, false), coverageOptions{MinTotal: 80, MinPackage: 70}, &out, &errBuf); err == nil || !strings.Contains(err.Error(), "black-box GOCOVERDIR is empty") {
			t.Fatalf("expected empty black-box error, got %v", err)
		}
		if err := runCoverage(t.Context(), root, makeRunner(okPct, okFunc, 0, false, true), coverageOptions{MinTotal: 80, MinPackage: 70}, &out, &errBuf); err == nil || !strings.Contains(err.Error(), "unit coverage directory is empty") {
			t.Fatalf("expected empty unit error, got %v", err)
		}
	})

	t.Run("propagates-test-exit-code-silently", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		err := runCoverage(t.Context(), root, makeRunner(okPct, okFunc, 1, true, true), coverageOptions{MinTotal: 80, MinPackage: 70}, &out, &errBuf)
		if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
			t.Fatalf("expected SilentExitError(1), got %v", err)
		}
	})

	t.Run("rejects-invalid-bounds-and-malformed-covdata", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		for _, bad := range []coverageOptions{{MinTotal: -1, MinPackage: 70}, {MinTotal: 101, MinPackage: 70}, {MinTotal: 80, MinPackage: -1}, {MinTotal: 80, MinPackage: 101}} {
			if _, ok := errors.AsType[*errs.UsageError](runCoverage(t.Context(), root, makeRunner(okPct, okFunc, 0, true, true), bad, &out, &errBuf)); !ok {
				t.Fatalf("expected UsageError for %+v", bad)
			}
		}
		if err := runCoverage(t.Context(), root, makeRunner("garbage", okFunc, 0, true, true), coverageOptions{MinTotal: 80, MinPackage: 70}, &out, &errBuf); err == nil {
			t.Fatal("expected error for malformed covdata percent output")
		}
		if err := runCoverage(t.Context(), root, makeRunner(okPct, "garbage", 0, true, true), coverageOptions{MinTotal: 80, MinPackage: 70}, &out, &errBuf); err == nil {
			t.Fatal("expected error for malformed covdata func output")
		}
	})
}
