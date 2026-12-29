package covcheck

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func TestParseCovdataPercentAndTotal(t *testing.T) {
	t.Parallel()
	pkgs, err := ParseCovdataPercent("example.com/mod/a\tcoverage: 91.2% of statements\nexample.com/mod/b\tcoverage: 72.5% of statements\n")
	if err != nil || len(pkgs) != 2 {
		t.Fatalf("ParseCovdataPercent = (%v, %v)", pkgs, err)
	}
	if pkgs[0].Package != "example.com/mod/a" || math.Abs(pkgs[0].Percent-91.2) > 0.01 {
		t.Fatalf("unexpected first entry: %+v", pkgs[0])
	}
	total, err := ParseCovdataTotal("example.com/mod/a/x.go:1:\tf\t100.0%\ntotal\t(statements)\t84.3%\n")
	if err != nil || math.Abs(total-84.3) > 0.01 {
		t.Fatalf("ParseCovdataTotal = (%v, %v)", total, err)
	}
	if _, err := ParseCovdataPercent("not valid"); err == nil {
		t.Fatal("expected error on invalid percent line")
	}
	if _, err := ParseCovdataTotal("no total line"); err == nil {
		t.Fatal("expected error on missing total line")
	}
}

func TestEvaluateFloorsAndExcludes(t *testing.T) {
	t.Parallel()
	if !isExcluded("example.com/mod/internal/testutil", []string{"/internal/testutil"}) {
		t.Fatal("expected suffix exclude match")
	}
	if !isExcluded("example.com/mod/internal", []string{"example.com/mod/internal"}) {
		t.Fatal("expected exact exclude match")
	}
	if isExcluded("example.com/mod/internal/core", []string{"example.com/mod/internal"}) {
		t.Fatal("unexpected prefix exclude match")
	}

	res := EvaluateFloors(
		"example.com/mod",
		[]string{"example.com/mod/a", "example.com/mod/b", "example.com/mod/c"},
		[]PackageCoverage{
			{Package: "example.com/mod/a", Percent: 90.0},
			{Package: "example.com/mod/b", Percent: 65.0},
		},
		78.0, 80.0, 70.0,
	)
	if res.Passed {
		t.Fatal("expected failure when missing package and below floors")
	}
	if len(res.MissingPackages) != 1 || res.MissingPackages[0] != "c" {
		t.Fatalf("unexpected missing packages: %v", res.MissingPackages)
	}
	if len(res.BelowFloor) != 1 || res.BelowFloor[0].Package != "b" {
		t.Fatalf("unexpected below floor: %v", res.BelowFloor)
	}
	rawFuncs := "example.com/mod/b/b.go:10:\tlowFn\t0.0%\ntotal\t(statements)\t78.0%\n"
	var out, errBuf bytes.Buffer
	if err := WriteResultText(res, rawFuncs, &out, &errBuf); err != nil {
		t.Fatalf("WriteResultText: %v", err)
	}
	if !strings.Contains(out.String(), "78.0%") || !strings.Contains(errBuf.String(), "missing for package: c") || !strings.Contains(errBuf.String(), "uncovered: b/b.go:10 lowFn (0.0%)") {
		t.Fatalf("unexpected output: out=%q err=%q", out.String(), errBuf.String())
	}
}

func TestValidateOptionsRejectsBadInputs(t *testing.T) {
	t.Parallel()
	for _, opts := range []Options{
		{MinTotal: 101},
		{MinPackage: -1},
		{MinTotal: math.NaN()},
		{MinPackage: math.NaN()},
		{MinTotal: math.Inf(1)},
		{MinPackage: math.Inf(-1)},
		{PkgPatterns: []string{"-mod=vendor"}},
		{PkgPatterns: []string{""}},
		{PkgPatterns: []string{"./pkg\n"}},
		{BlackboxEnv: "1BAD"},
		{BlackboxEnv: "PATH"},
		{BlackboxEnv: "GOFLAGS"},
		{BlackboxEnv: "GOTOOLCHAIN"},
		{BlackboxEnv: "LD_PRELOAD"},
		{RequireBlackbox: true},
	} {
		if _, ok := errors.AsType[*errs.UsageError](validateOptions(&opts)); !ok {
			t.Fatalf("expected UsageError for %+v", opts)
		}
	}
	opts := Options{}
	if err := validateOptions(&opts); err != nil || opts.Dir != "." || len(opts.PkgPatterns) != 2 {
		t.Fatalf("unexpected defaults: err=%v opts=%+v", err, opts)
	}
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "covmeta.1"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	dirs, err := CollectCovDirs(root)
	if err != nil || len(dirs) != 1 || dirs[0] != sub {
		t.Fatalf("CollectCovDirs = (%v, %v)", dirs, err)
	}
}

func makeFakeCovRunner(testExit int, testStderr string, writeBB bool) *testkit.FakeRunner {
	const (
		okPct  = "example.com/covdemo/internal/demo\tcoverage: 50.0% of statements\n"
		okFunc = "example.com/covdemo/internal/demo/demo.go:3:\tUnused\t0.0%\ntotal\t(statements)\t50.0%\n"
	)
	seed := func(args []string, env map[string]string) error {
		for _, a := range args {
			if dir, ok := strings.CutPrefix(a, "-test.gocoverdir="); ok {
				if err := os.WriteFile(filepath.Join(dir, "covmeta.unit"), []byte("u"), 0o600); err != nil {
					return err
				}
			}
		}
		if writeBB {
			if bb := env["DEMO_BB_COV"]; bb != "" {
				if err := os.WriteFile(filepath.Join(bb, "covmeta.bb"), []byte("b"), 0o600); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return &testkit.FakeRunner{
		Bins: map[string]string{"go": "/usr/bin/go"},
		RunFn: func(args []string, opts runner.RunOptions) (runner.CommandResult, error) {
			switch {
			case slices.Equal(args, []string{"go", "list", "-m"}):
				return runner.CommandResult{Stdout: "example.com/covdemo\n"}, nil
			case len(args) >= 4 && args[0] == "go" && args[1] == "list" && args[2] == "-f":
				return runner.CommandResult{Stdout: "example.com/covdemo\texample.com/covdemo/internal/demo\n"}, nil
			case len(args) >= 3 && args[0] == "go" && args[1] == "list" && args[2] == "--":
				return runner.CommandResult{Stdout: "example.com/covdemo/internal/demo\n"}, nil
			case len(args) >= 2 && args[0] == "go" && args[1] == "test":
				if testExit != 0 {
					return runner.CommandResult{ReturnCode: testExit, Stderr: testStderr}, nil
				}
				if err := seed(args, opts.Env); err != nil {
					return runner.CommandResult{}, err
				}
				return runner.CommandResult{Stdout: "ok example.com/covdemo/internal/demo 0.1s\n"}, nil
			case len(args) >= 4 && args[2] == "covdata" && args[3] == "percent":
				return runner.CommandResult{Stdout: okPct}, nil
			case len(args) >= 4 && args[2] == "covdata" && args[3] == "func":
				return runner.CommandResult{Stdout: okFunc}, nil
			default:
				return runner.CommandResult{}, errors.New("unexpected run: " + strings.Join(args, " "))
			}
		},
		InteractiveFn: func(args []string, opts runner.InteractiveOptions) (int, error) {
			if testExit != 0 {
				return testExit, nil
			}
			if err := seed(args, opts.Env); err != nil {
				return 1, err
			}
			_, _ = opts.Stdout.Write([]byte("ok example.com/covdemo/internal/demo\n"))
			return 0, nil
		},
	}
}

func TestRunMatrixWithFakeRunner(t *testing.T) {
	t.Parallel()

	t.Run("text_pass", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		st := &app.State{Stdout: &out, Stderr: &errBuf, Runner: makeFakeCovRunner(0, "", false)}
		if err := Run(t.Context(), st, Options{MinTotal: 40, MinPackage: 40, PkgPatterns: []string{"./internal/..."}}); err != nil {
			t.Fatalf("text pass failed: %v", err)
		}
		if !strings.Contains(out.String(), "Coverage: 50.0% total") {
			t.Fatalf("unexpected stdout: %q", out.String())
		}
	})

	t.Run("json_pass_keeps_stderr_clean", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		st := &app.State{Stdout: &out, Stderr: &errBuf, Runner: makeFakeCovRunner(0, "", true)}
		if err := Run(t.Context(), st, Options{
			MinTotal:        40,
			MinPackage:      40,
			PkgPatterns:     []string{"./internal/..."},
			BlackboxEnv:     "DEMO_BB_COV",
			RequireBlackbox: true,
			CoverPkgAll:     true,
			AsJSON:          true,
		}); err != nil {
			t.Fatalf("json pass failed: %v", err)
		}
		if errBuf.Len() != 0 {
			t.Fatalf("expected clean stderr under --json, got %q", errBuf.String())
		}
		var res Result
		if err := json.Unmarshal(out.Bytes(), &res); err != nil || !res.Passed || res.Total != 50.0 {
			t.Fatalf("unexpected json result: err=%v res=%+v out=%q", err, res, out.String())
		}
	})

	t.Run("json_test_failure_redacts_and_leaves_streams_empty", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		secret := "ghp_" + "A1b2C3d4E5f6G7h8I9j0K1l2M3n4O5p6Q7r8"
		st := &app.State{Stdout: &out, Stderr: &errBuf, Runner: makeFakeCovRunner(2, "fail token "+secret, false)}
		err := Run(t.Context(), st, Options{MinTotal: 40, MinPackage: 40, AsJSON: true})
		if err == nil || strings.Contains(err.Error(), secret) || !strings.Contains(err.Error(), "<redacted>") {
			t.Fatalf("expected redacted failure error, got %v", err)
		}
		if out.Len() != 0 || errBuf.Len() != 0 {
			t.Fatalf("expected clean streams on --json test failure, out=%q err=%q", out.String(), errBuf.String())
		}
	})

	t.Run("floor_failure_prints_uncovered", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		st := &app.State{Stdout: &out, Stderr: &errBuf, Runner: makeFakeCovRunner(0, "", false)}
		err := Run(t.Context(), st, Options{MinTotal: 90, MinPackage: 90})
		if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
			t.Fatalf("expected SilentExitError(1), got %v", err)
		}
		if !strings.Contains(errBuf.String(), "uncovered: internal/demo/demo.go:3 Unused (0.0%)") {
			t.Fatalf("expected uncovered func in stderr: %q", errBuf.String())
		}
	})

	t.Run("empty_blackbox_fails_closed", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		st := &app.State{Stdout: &out, Stderr: &errBuf, Runner: makeFakeCovRunner(0, "", false)}
		err := Run(t.Context(), st, Options{
			MinTotal:        40,
			MinPackage:      40,
			BlackboxEnv:     "DEMO_BB_COV",
			RequireBlackbox: true,
		})
		if err == nil || !strings.Contains(err.Error(), "black-box coverage directory is empty") {
			t.Fatalf("expected empty blackbox error, got %v", err)
		}
	})

	t.Run("text_test_exit2_maps_to_exit1", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		st := &app.State{Stdout: &out, Stderr: &errBuf, Runner: makeFakeCovRunner(2, "compile error", false)}
		err := Run(t.Context(), st, Options{MinTotal: 40, MinPackage: 40})
		if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
			t.Fatalf("expected SilentExitError(1) for go test exit 2, got %v", err)
		}
	})
}

func TestRunSmoke(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/covdemo\n\ngo 1.27\n")
	write("internal/demo/demo.go", "package demo\nfunc Add(a, b int) int { return a + b }\nfunc Unused() int { return 1 }\n")
	write("internal/demo/demo_test.go", "package demo\nimport \"testing\"\nfunc TestAdd(t *testing.T) { if Add(1, 2) != 3 { t.Fatal(\"bad\") } }\n")

	var out, errBuf bytes.Buffer
	st := &app.State{Stdout: &out, Stderr: &errBuf, Runner: runner.NewOSRunner()}
	if err := Run(t.Context(), st, Options{
		Dir:         dir,
		MinTotal:    40.0,
		MinPackage:  40.0,
		PkgPatterns: []string{"./internal/..."},
		AsJSON:      true,
	}); err != nil {
		t.Fatalf("smoke json run failed: %v stderr=%s", err, errBuf.String())
	}
	if errBuf.Len() != 0 {
		t.Fatalf("expected empty stderr on smoke --json run, got %q", errBuf.String())
	}
	var res Result
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal json: %v (%q)", err, out.String())
	}
	if !res.Passed || res.Module != "example.com/covdemo" || res.Total != 50.0 {
		t.Fatalf("unexpected result: %+v", res)
	}
}
