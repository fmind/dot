package covcheck

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
)

func TestParseCovdataPercentAndTotal(t *testing.T) {
	t.Parallel()
	pkgs, err := parseCovdataPercent("example.com/mod/a\tcoverage: 91.2% of statements\nexample.com/mod/b\tcoverage: 72.5% of statements\n")
	if err != nil || len(pkgs) != 2 {
		t.Fatalf("parseCovdataPercent = (%v, %v)", pkgs, err)
	}
	if pkgs[0].Package != "example.com/mod/a" || math.Abs(pkgs[0].Percent-91.2) > 0.01 {
		t.Fatalf("unexpected first entry: %+v", pkgs[0])
	}
	total, err := parseCovdataTotal("example.com/mod/a/x.go:1:\tf\t100.0%\ntotal\t(statements)\t84.3%\n")
	if err != nil || math.Abs(total-84.3) > 0.01 {
		t.Fatalf("parseCovdataTotal = (%v, %v)", total, err)
	}
	if _, err := parseCovdataPercent("not valid"); err == nil {
		t.Fatal("expected error on invalid percent line")
	}
	if _, err := parseCovdataTotal("no total line"); err == nil {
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

	res := evaluateFloors(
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
	var out, errBuf bytes.Buffer
	if err := writeResultText(res, &out, &errBuf); err != nil {
		t.Fatalf("writeResultText: %v", err)
	}
	if !strings.Contains(out.String(), "78.0%") || !strings.Contains(errBuf.String(), "missing for package: c") {
		t.Fatalf("unexpected output: out=%q err=%q", out.String(), errBuf.String())
	}
}

func TestCollectCovDirsAndValidateOptions(t *testing.T) {
	t.Parallel()
	opts := Options{MinTotal: 101}
	if err := validateOptions(&opts); err == nil {
		t.Fatal("expected error for --min-total > 100")
	}
	opts = Options{MinPackage: -1}
	if err := validateOptions(&opts); err == nil {
		t.Fatal("expected error for --min-pkg < 0")
	}
	opts = Options{}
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
	dirs, err := collectCovDirs(root)
	if err != nil || len(dirs) != 1 || dirs[0] != sub {
		t.Fatalf("collectCovDirs = (%v, %v)", dirs, err)
	}
}

func TestRunEndToEnd(t *testing.T) {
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
	st := &app.State{Stdout: &out, Stderr: &errBuf}
	if err := Run(t.Context(), st, Options{
		Dir:         dir,
		MinTotal:    40.0,
		MinPackage:  40.0,
		PkgPatterns: []string{"./internal/..."},
	}); err != nil {
		t.Fatalf("Run text pass failed: %v stderr=%s", err, errBuf.String())
	}
	if !strings.Contains(out.String(), "Coverage: 50.0% total") {
		t.Fatalf("unexpected text output: %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if err := Run(t.Context(), st, Options{
		Dir:         dir,
		MinTotal:    40.0,
		MinPackage:  40.0,
		PkgPatterns: []string{"./internal/..."},
		AsJSON:      true,
	}); err != nil {
		t.Fatalf("Run json pass failed: %v stderr=%s", err, errBuf.String())
	}
	var res Result
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal json: %v (%q)", err, out.String())
	}
	if !res.Passed || res.Module != "example.com/covdemo" || res.Total != 50.0 {
		t.Fatalf("unexpected result: %+v", res)
	}

	out.Reset()
	errBuf.Reset()
	err := Run(t.Context(), st, Options{
		Dir:         dir,
		MinTotal:    90.0,
		MinPackage:  90.0,
		PkgPatterns: []string{"./internal/..."},
	})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}

	out.Reset()
	errBuf.Reset()
	err = Run(t.Context(), st, Options{
		Dir:             dir,
		MinTotal:        40.0,
		MinPackage:      40.0,
		PkgPatterns:     []string{"./internal/..."},
		BlackboxEnv:     "DEMO_BB_COV",
		RequireBlackbox: true,
	})
	if err == nil || !strings.Contains(err.Error(), "black-box coverage directory is empty") {
		t.Fatalf("expected empty blackbox error, got %v", err)
	}
}
