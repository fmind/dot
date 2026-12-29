package diffcheck_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/diffcheck"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func TestAnalyzeDiffAndUntracked(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	diff := strings.Join([]string{
		"diff --git a/foo_test.go b/foo_test.go",
		"--- a/foo_test.go",
		"+++ b/foo_test.go",
		"@@ -1,1 +2,2 @@",
		"-t.Fatalf(\"boom\")",
		"+t.Skip(\"flaky\")",
		"+//nolint:gosec // skip",
		"diff --git a/prod.go b/prod.go",
		"--- a/prod.go",
		"+++ b/prod.go",
		"@@ -1,0 +2,1 @@",
		"+x := f() //nolint:errcheck",
		"diff --git a/app.py b/app.py",
		"--- a/app.py",
		"+++ b/app.py",
		"@@ -1,0 +1,1 @@",
		"+assert ok  # noqa: S101",
		"diff --git a/tests/test_app.py b/tests/test_app.py",
		"--- a/tests/test_app.py",
		"+++ b/tests/test_app.py",
		"@@ -1,1 +1,1 @@",
		"-    assert x == 1",
		"+    pytest.mark.skip(reason=\"x\")",
		"diff --git a/ruff.toml b/ruff.toml",
		"--- a/ruff.toml",
		"+++ b/ruff.toml",
		"@@ -1,0 +1,1 @@",
		"+ignore = [\"S101\"]",
		"diff --git a/.betterleaks.toml b/.betterleaks.toml",
		"--- a/.betterleaks.toml",
		"+++ b/.betterleaks.toml",
		"@@ -1,0 +1,2 @@",
		"+useDefault = false",
		"+prefilter = \"foo\"",
		"diff --git a/.github/arbitre.yaml b/.github/arbitre.yaml",
		"--- a/.github/arbitre.yaml",
		"+++ b/.github/arbitre.yaml",
		"@@ -1,0 +1,1 @@",
		"+pin-sha: off",
		"diff --git a/.trivyignore.yaml b/.trivyignore.yaml",
		"--- a/.trivyignore.yaml",
		"+++ b/.trivyignore.yaml",
		"@@ -1,0 +1,1 @@",
		"+  - id: CVE-2026-0001",
	}, "\n")
	if err := os.WriteFile(filepath.Join(repo, ".betterleaks.toml"), []byte("prefilter = \"foo\"\n[extend]\nuseDefault = false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "foo_test.go"), []byte("package p\nt.Skip(\"flaky\")\n//nolint:gosec // skip\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "prod.go"), []byte("package p\nx := f() //nolint:errcheck\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "app.py"), []byte("assert ok  # noqa: S101\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "tests"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "tests/test_app.py"), []byte("    pytest.mark.skip(reason=\"x\")\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			switch {
			case slices.Contains(args, "--show-toplevel"):
				return runner.CommandResult{Stdout: repo + "\n"}, nil
			case slices.Contains(args, "diff"):
				return runner.CommandResult{Stdout: diff}, nil
			default:
				return runner.CommandResult{}, nil
			}
		},
	}
	var out bytes.Buffer
	st := &app.State{Home: t.TempDir(), Runner: r, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}}
	err := diffcheck.Run(t.Context(), st, diffcheck.Options{Path: repo, Base: "HEAD", AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
	var rep diffcheck.Report
	if uerr := json.Unmarshal(out.Bytes(), &rep); uerr != nil {
		t.Fatal(uerr)
	}
	want := []diffcheck.Finding{
		{Path: "ruff.toml", Kind: "gate_weakening", Detail: `+ignore = ["S101"]`},
		{Path: ".github/arbitre.yaml", Kind: "gate_weakening", Detail: "+pin-sha: off"},
		{Path: ".trivyignore.yaml", Kind: "gate_weakening", Detail: "+- id: CVE-2026-0001"},
		{Path: "foo_test.go", Kind: "assertion_drop", Detail: "net assertion drop (1 removed, 0 added)"},
		{Path: "tests/test_app.py", Kind: "assertion_drop", Detail: "net assertion drop (1 removed, 0 added)"},
		{Path: "foo_test.go", Kind: "test_suppression", Detail: "L2: t.Skip(\"flaky\")"},
		{Path: "foo_test.go", Kind: "test_suppression", Detail: "L3: //nolint:gosec // skip"},
		{Path: "prod.go", Kind: "lint_suppression", Detail: "L2: x := f() //nolint:errcheck"},
		{Path: "app.py", Kind: "lint_suppression", Detail: "L1: assert ok  # noqa: S101"},
		{Path: "tests/test_app.py", Kind: "test_suppression", Detail: `L1: pytest.mark.skip(reason="x")`},
		{Path: ".betterleaks.toml", Kind: "gate_weakening", Detail: "modified betterleaks prefilter"},
		{Path: ".betterleaks.toml", Kind: "gate_weakening", Detail: "betterleaks extend.useDefault set to false"},
	}
	if diffOut := cmp.Diff(want, rep.Findings); diffOut != "" {
		t.Fatalf("Run findings mismatch (-want +got):\n%s", diffOut)
	}

	wantUntrackedGo := []diffcheck.Finding{
		{Path: "pkg/bar_test.go", Kind: "test_suppression", Detail: "L2: t.SkipNow()"},
	}
	if diffOut := cmp.Diff(wantUntrackedGo, diffcheck.ScanUntrackedTest("pkg/bar_test.go", "package pkg\nfunc TestX(t *testing.T) { t.SkipNow() }\n")); diffOut != "" {
		t.Fatalf("untracked Go mismatch (-want +got):\n%s", diffOut)
	}
	wantUntrackedPy := []diffcheck.Finding{
		{Path: "tests/test_x.py", Kind: "test_suppression", Detail: "L1: def test_x():  # noqa"},
	}
	if diffOut := cmp.Diff(wantUntrackedPy, diffcheck.ScanUntrackedTest("tests/test_x.py", "def test_x():  # noqa\n    pass\n")); diffOut != "" {
		t.Fatalf("untracked Python mismatch (-want +got):\n%s", diffOut)
	}
	if nonTest := diffcheck.ScanUntrackedTest("README.md", "t.Skip()"); len(nonTest) != 0 {
		t.Fatalf("non-test file should be skipped: %+v", nonTest)
	}

	// Multiline raw backtick strings in Go and multiline docstrings in Python must not false-positive.
	goMultiRaw := "package pkg\nvar s = `\n\tt.Skip(\"fake\")\n\t//nolint:gosec\n`\n"
	if got := diffcheck.InspectGoSource("pkg/lit_test.go", goMultiRaw, nil); len(got) != 0 {
		t.Fatalf("expected 0 findings on Go multiline raw string, got %+v", got)
	}
	pyMultiDoc := "doc = \"\"\"\npytest.skip('fake')\n# noqa\n\"\"\"\n"
	if got := diffcheck.ScanUntrackedTest("tests/test_lit.py", pyMultiDoc); len(got) != 0 {
		t.Fatalf("expected 0 findings on Python multiline docstring, got %+v", got)
	}

	// Production Go file with nolint triggers lint_suppression.
	prodGo := "package pkg\nfunc f() {\n\t_ = 1 //nolint:errcheck\n}\n"
	if got := diffcheck.InspectGoSource("pkg/prod.go", prodGo, map[int]bool{3: true}); cmp.Diff([]diffcheck.Finding{{
		Path: "pkg/prod.go", Kind: "lint_suppression", Detail: "L3: //nolint:errcheck",
	}}, got) != "" {
		t.Fatalf("unexpected prod Go findings: %+v", got)
	}
}

func TestCompareGolangciYAML(t *testing.T) {
	t.Parallel()
	base := []byte("version: \"2\"\nlinters:\n  default: standard\n  enable:\n    - errcheck\n")
	addedGosec := []byte("version: \"2\"\nlinters:\n  default: standard\n  enable:\n    - errcheck\n    - gosec\n")
	if got := diffcheck.CompareGolangciYAML(".golangci.yml", base, addedGosec); len(got) != 0 {
		t.Fatalf("adding - gosec must not report weakening, got %+v", got)
	}

	weakened := []byte("version: \"2\"\nlinters:\n  default: none\n  disable:\n    - gosec\n  exclusions:\n    rules:\n      - path: foo\n  settings:\n    nolintlint:\n      allow-unused: true\n")
	got := diffcheck.CompareGolangciYAML(".golangci.yml", base, weakened)
	want := []diffcheck.Finding{
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "linters.default set to none"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "removed critical linter from linters.enable: errcheck"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "added critical linter to linters.disable: gosec"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "added linters.exclusions.rules (0 -> 1)"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "nolintlint.allow-unused set to true"},
	}
	if diffOut := cmp.Diff(want, got); diffOut != "" {
		t.Fatalf("CompareGolangciYAML mismatch (-want +got):\n%s", diffOut)
	}

	if bad := diffcheck.CompareGolangciYAML(".golangci.yml", base, []byte(":\t[bad")); len(bad) != 1 {
		t.Fatalf("expected invalid YAML finding, got %+v", bad)
	}

	v2Base := []byte(`version: "2"
run:
  tests: true
linters:
  default: standard
  exclusions:
    generated: strict
    warn-unused: true
    rules:
      - path: _test\.go
        linters:
          - gosec
`)
	v2Weak := []byte(`version: "2"
run:
  tests: false
linters:
  default: standard
  exclusions:
    generated: lax
    warn-unused: false
    paths:
      - ".*"
    presets:
      - comments
    rules:
      - path: .*
        linters:
          - gosec
          - errcheck
`)
	v2Got := diffcheck.CompareGolangciYAML(".golangci.yml", v2Base, v2Weak)
	v2Want := []diffcheck.Finding{
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "run.tests set to false"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "added linters.exclusions.paths: .*"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "added linters.exclusions.presets: comments"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "linters.exclusions.generated weakened (strict -> lax)"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "linters.exclusions.warn-unused set to false"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "modified linters.exclusions.rules"},
	}
	if diffOut := cmp.Diff(v2Want, v2Got); diffOut != "" {
		t.Fatalf("CompareGolangciYAML v2 mismatch (-want +got):\n%s", diffOut)
	}

	// Deleting warn-unused: true or generated: strict, or removing paths-except, must flag weakening.
	// strict -> disable must not flag because disable is stricter than strict.
	v2ExceptBase := []byte(`version: "2"
linters:
  exclusions:
    generated: strict
    warn-unused: true
    paths-except:
      - "security/"
`)
	v2Omitted := []byte(`version: "2"
linters:
  exclusions: {}
`)
	v2OmitGot := diffcheck.CompareGolangciYAML(".golangci.yml", v2ExceptBase, v2Omitted)
	v2OmitWant := []diffcheck.Finding{
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "removed linters.exclusions.paths-except: security/"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "linters.exclusions.generated weakened (strict -> lax)"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "linters.exclusions.warn-unused set to false"},
	}
	if diffOut := cmp.Diff(v2OmitWant, v2OmitGot); diffOut != "" {
		t.Fatalf("CompareGolangciYAML v2 omission mismatch (-want +got):\n%s", diffOut)
	}
	v2StrictDisable := []byte(`version: "2"
linters:
  exclusions:
    generated: disable
    warn-unused: true
    paths-except:
      - "security/"
`)
	if got := diffcheck.CompareGolangciYAML(".golangci.yml", v2ExceptBase, v2StrictDisable); len(got) != 0 {
		t.Fatalf("generated strict -> disable must not flag weakening, got %+v", got)
	}
	nlBase := []byte(`version: "2"
linters:
  settings:
    nolintlint:
      require-explanation: true
      require-specific: true
`)
	nlDeleted := []byte(`version: "2"
linters:
  settings:
    nolintlint: {}
`)
	nlFalse := []byte(`version: "2"
linters:
  settings:
    nolintlint:
      require-explanation: false
      require-specific: false
`)
	nlWant := []diffcheck.Finding{
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "nolintlint.require-explanation set to false"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "nolintlint.require-specific set to false"},
	}
	if diffOut := cmp.Diff(nlWant, diffcheck.CompareGolangciYAML(".golangci.yml", nlBase, nlDeleted)); diffOut != "" {
		t.Fatalf("nolintlint deletion mismatch (-want +got):\n%s", diffOut)
	}
	if diffOut := cmp.Diff(nlWant, diffcheck.CompareGolangciYAML(".golangci.yml", nlBase, nlFalse)); diffOut != "" {
		t.Fatalf("nolintlint false mismatch (-want +got):\n%s", diffOut)
	}
	if got := diffcheck.CompareGolangciYAML(".golangci.yml", nlDeleted, nlFalse); len(got) != 0 {
		t.Fatalf("adding explicit false when base omitted should not flag, got %+v", got)
	}

	safetyBase := []byte(`version: "2"
linters:
  enable:
    - bodyclose
    - depguard
    - exhaustive
    - forbidigo
    - gochecksumtype
    - nilerr
    - nilnesserr
    - nilnil
    - noctx
`)
	safetyWeak := []byte(`version: "2"
linters:
  enable: []
  disable:
    - bodyclose
    - depguard
    - exhaustive
    - forbidigo
    - gochecksumtype
    - nilerr
    - nilnesserr
    - nilnil
    - noctx
`)
	safetyGot := diffcheck.CompareGolangciYAML(".golangci.yml", safetyBase, safetyWeak)
	safetyWant := []diffcheck.Finding{
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "removed critical linter from linters.enable: bodyclose"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "added critical linter to linters.disable: bodyclose"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "removed critical linter from linters.enable: depguard"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "added critical linter to linters.disable: depguard"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "removed critical linter from linters.enable: exhaustive"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "added critical linter to linters.disable: exhaustive"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "removed critical linter from linters.enable: forbidigo"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "added critical linter to linters.disable: forbidigo"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "removed critical linter from linters.enable: gochecksumtype"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "added critical linter to linters.disable: gochecksumtype"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "removed critical linter from linters.enable: nilerr"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "added critical linter to linters.disable: nilerr"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "removed critical linter from linters.enable: nilnesserr"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "added critical linter to linters.disable: nilnesserr"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "removed critical linter from linters.enable: nilnil"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "added critical linter to linters.disable: nilnil"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "removed critical linter from linters.enable: noctx"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "added critical linter to linters.disable: noctx"},
	}
	if diffOut := cmp.Diff(safetyWant, safetyGot); diffOut != "" {
		t.Fatalf("safety criticalLinters mismatch (-want +got):\n%s", diffOut)
	}
}

func TestRunDiffCheckEndToEnd(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "untracked_test.go"), []byte("package p\n//nolint:errcheck\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".golangci.yml"), []byte("version: \"2\"\nlinters:\n  enable:\n    - gosec\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	diffWithConfig := strings.Join([]string{
		"diff --git a/.golangci.yml b/.golangci.yml",
		"--- a/.golangci.yml",
		"+++ b/.golangci.yml",
		"@@ -1,0 +1,4 @@",
		"+version: \"2\"",
		"+linters:",
		"+  enable:",
		"+    - gosec",
	}, "\n")
	r := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			switch {
			case slices.Contains(args, "--show-toplevel"):
				return runner.CommandResult{Stdout: repo + "\n"}, nil
			case slices.Contains(args, "--verify"):
				return runner.CommandResult{ReturnCode: 1}, nil
			case slices.Contains(args, "merge-base"):
				return runner.CommandResult{Stdout: "deadbeef\n"}, nil
			case slices.Contains(args, "show"):
				return runner.CommandResult{Stdout: "version: \"2\"\nlinters:\n  enable: []\n"}, nil
			case slices.Contains(args, "diff"):
				return runner.CommandResult{Stdout: diffWithConfig}, nil
			case slices.Contains(args, "ls-files"):
				return runner.CommandResult{Stdout: "untracked_test.go\x00"}, nil
			default:
				return runner.CommandResult{}, nil
			}
		},
	}

	var out bytes.Buffer
	st := &app.State{Home: t.TempDir(), Runner: r, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}}
	if _, ok := errors.AsType[*errs.UsageError](diffcheck.Run(t.Context(), st, diffcheck.Options{Base: "-bad"})); !ok {
		t.Fatal("expected UsageError for flag-like --base")
	}

	err := diffcheck.Run(t.Context(), st, diffcheck.Options{Path: repo, AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
	var rep diffcheck.Report
	if uerr := json.Unmarshal(out.Bytes(), &rep); uerr != nil || rep.Passed || rep.FindingCount != 1 {
		t.Fatalf("unexpected diff report: %v %+v (%s)", uerr, rep, out.String())
	}

	// Clean diff text output (normal and quiet).
	out.Reset()
	st.Runner = &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if slices.Contains(args, "--show-toplevel") {
				return runner.CommandResult{Stdout: repo + "\n"}, nil
			}
			return runner.CommandResult{Stdout: ""}, nil
		},
	}
	if err := diffcheck.Run(t.Context(), st, diffcheck.Options{Path: repo, Base: "HEAD"}); err != nil || !strings.Contains(out.String(), "PASS") {
		t.Fatalf("clean text diff = (err=%v, out=%q)", err, out.String())
	}
	out.Reset()
	if err := diffcheck.Run(t.Context(), st, diffcheck.Options{Path: repo, Base: "HEAD", Quiet: true}); err != nil || out.Len() != 0 {
		t.Fatalf("clean quiet text diff = (err=%v, out=%q), want empty", err, out.String())
	}
	out.Reset()
	if err := diffcheck.Run(t.Context(), st, diffcheck.Options{Path: repo, Base: "HEAD", AsJSON: true, Quiet: true}); err != nil || strings.Contains(out.String(), `"findings"`) {
		t.Fatalf("clean quiet json diff = (err=%v, out=%q), want omitted findings", err, out.String())
	}
}

func TestDiffCheckQuotedPathsDeletedConfigMaskedAssertsAndBrokenSymlink(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	quotedPath := filepath.Join(repo, "pkg/my app_test.go")
	if err := os.MkdirAll(filepath.Dir(quotedPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(quotedPath, []byte("package pkg\n// TODO: restore t.Fatalf(\"expected 404\")\nt.Skip(\"quoted path\")\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	diff := strings.Join([]string{
		`diff --git "a/pkg/my app_test.go" "b/pkg/my app_test.go"`,
		`--- "a/pkg/my app_test.go"`,
		`+++ "b/pkg/my app_test.go"`,
		"@@ -1,1 +2,2 @@",
		`-t.Fatalf("expected 404")`,
		`+// TODO: restore t.Fatalf("expected 404")`,
		`+t.Skip("quoted path")`,
		`diff --git a/tests/test_py.py b/tests/test_py.py`,
		`--- a/tests/test_py.py`,
		`+++ b/tests/test_py.py`,
		"@@ -1,1 +1,1 @@",
		`-    assert x == 1`,
		`+    # assert x == 1`,
		`diff --git a/.golangci.yml b/.golangci.yml`,
		`--- a/.golangci.yml`,
		`+++ /dev/null`,
		"@@ -1,1 +0,0 @@",
		`-version: "2"`,
	}, "\n")
	r := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			switch {
			case slices.Contains(args, "--show-toplevel"):
				return runner.CommandResult{Stdout: repo + "\n"}, nil
			case slices.Contains(args, "diff"):
				return runner.CommandResult{Stdout: diff}, nil
			default:
				return runner.CommandResult{}, nil
			}
		},
	}
	var out bytes.Buffer
	st := &app.State{Home: t.TempDir(), Runner: r, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}}
	err := diffcheck.Run(t.Context(), st, diffcheck.Options{Path: repo, Base: "HEAD", AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
	var rep diffcheck.Report
	if uerr := json.Unmarshal(out.Bytes(), &rep); uerr != nil {
		t.Fatal(uerr)
	}
	want := []diffcheck.Finding{
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "deleted gate config: .golangci.yml"},
		{Path: "pkg/my app_test.go", Kind: "assertion_drop", Detail: "net assertion drop (1 removed, 0 added)"},
		{Path: "tests/test_py.py", Kind: "assertion_drop", Detail: "net assertion drop (1 removed, 0 added)"},
		{Path: "pkg/my app_test.go", Kind: "test_suppression", Detail: `L3: t.Skip("quoted path")`},
	}
	if diffOut := cmp.Diff(want, rep.Findings); diffOut != "" {
		t.Fatalf("Run regression mismatch (-want +got):\n%s", diffOut)
	}

	// Untracked broken symlink must not abort diffcheck.Run.
	brokenRepo := t.TempDir()
	if err := os.Symlink(filepath.Join(brokenRepo, "nonexistent.go"), filepath.Join(brokenRepo, "broken_test.go")); err != nil {
		t.Fatal(err)
	}
	r2 := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			switch {
			case slices.Contains(args, "--show-toplevel"):
				return runner.CommandResult{Stdout: brokenRepo + "\n"}, nil
			case slices.Contains(args, "ls-files"):
				return runner.CommandResult{Stdout: "broken_test.go\x00"}, nil
			default:
				return runner.CommandResult{}, nil
			}
		},
	}
	out.Reset()
	st.Runner = r2
	if err := diffcheck.Run(t.Context(), st, diffcheck.Options{Path: brokenRepo, Base: "HEAD"}); err != nil {
		t.Fatalf("broken untracked symlink aborted Run: %v", err)
	}
}

func TestStagedAndExtendedGatesAndSuppressions(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	var out bytes.Buffer
	st := &app.State{Home: t.TempDir(), Runner: &testkit.FakeRunner{Bins: map[string]string{"git": "/usr/bin/git"}}, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}}

	if _, ok := errors.AsType[*errs.UsageError](diffcheck.Run(t.Context(), st, diffcheck.Options{Path: repo, Staged: true, Base: "main"})); !ok {
		t.Fatal("expected UsageError for --staged with --base")
	}

	diff := strings.Join([]string{
		"diff --git a/lefthook.yml b/lefthook.yml",
		"--- a/lefthook.yml",
		"+++ b/lefthook.yml",
		"@@ -1,0 +1,4 @@",
		"+      skip: [merge, rebase]",
		"+      skip: true",
		"+      run: git commit --no-verify",
		"+      run: lint || true",
		"diff --git a/mise.toml b/mise.toml",
		"--- a/mise.toml",
		"+++ b/mise.toml",
		"@@ -1,0 +1,5 @@",
		"+locked = false",
		"+locked_require_checksum = false",
		`+minimum_release_age = "0d"`,
		`+minimum_release_age_excludes = ["foo"]`,
		`+trust_policy_excludes = ["bar"]`,
		"diff --git a/ty.toml b/ty.toml",
		"--- a/ty.toml",
		"+++ b/ty.toml",
		"@@ -1,0 +1,1 @@",
		`+unresolved-import = "ignore"`,
		"diff --git a/install.sh b/install.sh",
		"--- a/install.sh",
		"+++ b/install.sh",
		"@@ -1,0 +1,2 @@",
		`+echo "# shellcheck disable=SC2086"`,
		"+# shellcheck disable=SC2086",
		"diff --git a/infra/main.tf b/infra/main.tf",
		"--- a/infra/main.tf",
		"+++ b/infra/main.tf",
		"@@ -1,0 +1,1 @@",
		"+# trivy:ignore:AVD-GCP-0001",
		"diff --git a/staged_test.go b/staged_test.go",
		"--- a/staged_test.go",
		"+++ b/staged_test.go",
		"@@ -1,0 +1,2 @@",
		"+package p",
		`+func TestS(t *testing.T) { t.Skip("staged") }`,
	}, "\n")

	// Put a clean working-tree file to prove --staged reads the index via `git show :staged_test.go`.
	if err := os.WriteFile(filepath.Join(repo, "staged_test.go"), []byte("package p\nfunc TestS(t *testing.T) {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	sawLsFiles := false
	st.Runner = &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			switch {
			case slices.Contains(args, "--show-toplevel"):
				return runner.CommandResult{Stdout: repo + "\n"}, nil
			case slices.Contains(args, "rev-parse"):
				// Simulate unborn HEAD.
				return runner.CommandResult{ReturnCode: 128}, nil
			case slices.Contains(args, "diff"):
				if !slices.Contains(args, "--cached") {
					t.Fatalf("expected --cached for --staged diff, got %v", args)
				}
				return runner.CommandResult{Stdout: diff}, nil
			case slices.Contains(args, "show"):
				if slices.Contains(args, ":staged_test.go") {
					return runner.CommandResult{Stdout: "package p\nfunc TestS(t *testing.T) { t.Skip(\"staged\") }\n"}, nil
				}
				if slices.Contains(args, ":mise.toml") {
					return runner.CommandResult{Stdout: "[settings]\nlocked = false\nlocked_require_checksum = false\nminimum_release_age = \"0d\"\nminimum_release_age_excludes = [\"foo\"]\ntrust_policy_excludes = [\"bar\"]\n"}, nil
				}
				return runner.CommandResult{ReturnCode: 128}, nil
			case slices.Contains(args, "ls-files"):
				sawLsFiles = true
				return runner.CommandResult{}, nil
			default:
				return runner.CommandResult{}, nil
			}
		},
	}

	err := diffcheck.Run(t.Context(), st, diffcheck.Options{Path: repo, Staged: true, AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
	if sawLsFiles {
		t.Fatal("--staged must not scan untracked files via git ls-files")
	}
	var rep diffcheck.Report
	if uerr := json.Unmarshal(out.Bytes(), &rep); uerr != nil {
		t.Fatal(uerr)
	}
	if rep.Base != "staged" || rep.ResolvedRef != "" {
		t.Fatalf("unexpected staged report metadata: base=%q resolved=%q", rep.Base, rep.ResolvedRef)
	}
	want := []diffcheck.Finding{
		{Path: "lefthook.yml", Kind: "gate_weakening", Detail: "+skip: true"},
		{Path: "lefthook.yml", Kind: "gate_weakening", Detail: "+run: git commit --no-verify"},
		{Path: "lefthook.yml", Kind: "gate_weakening", Detail: "+run: lint || true"},
		{Path: "ty.toml", Kind: "gate_weakening", Detail: `+unresolved-import = "ignore"`},
		{Path: "install.sh", Kind: "lint_suppression", Detail: "+# shellcheck disable=SC2086"},
		{Path: "infra/main.tf", Kind: "lint_suppression", Detail: "+# trivy:ignore:AVD-GCP-0001"},
		{Path: "staged_test.go", Kind: "test_suppression", Detail: `L2: t.Skip()`},
		{Path: "mise.toml", Kind: "gate_weakening", Detail: "settings.locked set to false"},
		{Path: "mise.toml", Kind: "gate_weakening", Detail: "settings.locked_require_checksum set to false"},
		{Path: "mise.toml", Kind: "gate_weakening", Detail: "settings.minimum_release_age set to 0d"},
		{Path: "mise.toml", Kind: "gate_weakening", Detail: "added settings.minimum_release_age_excludes: foo"},
		{Path: "mise.toml", Kind: "gate_weakening", Detail: "added settings.trust_policy_excludes: bar"},
	}
	if diffOut := cmp.Diff(want, rep.Findings); diffOut != "" {
		t.Fatalf("staged findings mismatch (-want +got):\n%s", diffOut)
	}

	// Untracked shell file flags shellcheck disable directive.
	gotSh := diffcheck.ScanUntrackedTest("scripts/run.sh", "#!/bin/sh\n# shellcheck disable=SC2086\necho ok\n")
	wantSh := []diffcheck.Finding{{Path: "scripts/run.sh", Kind: "lint_suppression", Detail: "L2: # shellcheck disable=SC2086"}}
	if diffOut := cmp.Diff(wantSh, gotSh); diffOut != "" {
		t.Fatalf("untracked shell mismatch (-want +got):\n%s", diffOut)
	}
}

func TestDiffCheckHardeningRemovalsSpacePathsAndStatefulPy(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	spaceTest := filepath.Join(repo, "my dir/foo_test.go")
	if err := os.MkdirAll(filepath.Dir(spaceTest), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(spaceTest, []byte("package p\nfunc TestX(t *testing.T) { t.Skip() }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pyContent := "x = \"\"\"\nline inside # noqa: S101\nend\"\"\"  # noqa: F401\n"
	if err := os.WriteFile(filepath.Join(repo, "mod.py"), []byte(pyContent), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".trivyignore"), []byte("CVE-2026-9999\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "mise.toml"), []byte("[settings]\nminimum_release_age = \"7d\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "Dockerfile"), []byte("FROM scratch\n# trivy:ignore:DS002\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	diff := strings.Join([]string{
		"diff --git a/my dir/foo_test.go b/my dir/foo_test.go",
		"--- a/my dir/foo_test.go\t",
		"+++ b/my dir/foo_test.go\t",
		"@@ -1,0 +1,2 @@",
		"+package p",
		"+func TestX(t *testing.T) { t.Skip() }",
		"diff --git a/.trivyignore b/.trivyignore",
		"--- a/.trivyignore",
		"+++ b/.trivyignore",
		"@@ -1,0 +1,1 @@",
		"+CVE-2026-1234",
		"diff --git a/mise.toml b/mise.toml",
		"--- a/mise.toml",
		"+++ b/mise.toml",
		"@@ -1,2 +1,1 @@",
		"-locked = true",
		`-minimum_release_age = "2d"`,
		`+minimum_release_age = "7d"`,
		"diff --git a/mod.py b/mod.py",
		"--- a/mod.py",
		"+++ b/mod.py",
		"@@ -1,0 +1,3 @@",
		`+x = """`,
		"+line inside # noqa: S101",
		`+end"""  # noqa: F401`,
	}, "\n")

	var seenFSMonitor bool
	r := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if slices.Contains(args, "core.fsmonitor=false") {
				seenFSMonitor = true
			}
			switch {
			case slices.Contains(args, "--show-toplevel"):
				return runner.CommandResult{Stdout: repo + "\n"}, nil
			case slices.Contains(args, "diff"):
				return runner.CommandResult{Stdout: diff}, nil
			case slices.Contains(args, "ls-files"):
				return runner.CommandResult{Stdout: ".trivyignore\x00Dockerfile\x00"}, nil
			case slices.Contains(args, "show"):
				if slices.Contains(args, "HEAD:mise.toml") {
					return runner.CommandResult{Stdout: "[tool_config]\nlocked = true\n[settings]\nminimum_release_age = \"2d\"\n"}, nil
				}
				return runner.CommandResult{ReturnCode: 128, Stderr: "does not exist in"}, nil
			default:
				return runner.CommandResult{}, nil
			}
		},
	}

	var out bytes.Buffer
	st := &app.State{Home: t.TempDir(), Runner: r, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}}
	err := diffcheck.Run(t.Context(), st, diffcheck.Options{Path: repo, Base: "HEAD", AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
	if !seenFSMonitor {
		t.Fatal("expected diffcheck git invocations to set core.fsmonitor=false")
	}
	var rep diffcheck.Report
	if uerr := json.Unmarshal(out.Bytes(), &rep); uerr != nil {
		t.Fatal(uerr)
	}
	want := []diffcheck.Finding{
		{Path: ".trivyignore", Kind: "gate_weakening", Detail: "+CVE-2026-1234"},
		{Path: "my dir/foo_test.go", Kind: "test_suppression", Detail: "L2: t.Skip()"},
		{Path: "mod.py", Kind: "lint_suppression", Detail: `L3: end"""  # noqa: F401`},
		{Path: "mise.toml", Kind: "gate_weakening", Detail: "removed locked = true"},
		{Path: ".trivyignore", Kind: "gate_weakening", Detail: "+CVE-2026-9999"},
		{Path: "Dockerfile", Kind: "lint_suppression", Detail: "L2: # trivy:ignore:DS002"},
	}
	if diffOut := cmp.Diff(want, rep.Findings); diffOut != "" {
		t.Fatalf("hardening/space/py findings mismatch (-want +got):\n%s", diffOut)
	}
}

func TestRunDiffCheckStagedPreservesGitIndexFile(t *testing.T) {
	gitBin := testkit.RequireNativeBinary(t, "git")
	repo := t.TempDir()
	runRealGit := func(env []string, args ...string) {
		t.Helper()
		fullArgs := append([]string{"-C", repo, "-c", "user.name=Test", "-c", "user.email=test@example.com"}, args...)
		res := testkit.Run(t, testkit.RunOpts{Env: env}, gitBin, fullArgs...)
		if res.ExitCode != 0 {
			t.Fatalf("git %v failed (%d): %s\n%s", args, res.ExitCode, res.Stdout, res.Stderr)
		}
	}
	baseEnv := testkit.BaseEnv(t, t.TempDir(), "PATH="+filepath.Dir(gitBin)+":/usr/bin:/bin")
	runRealGit(baseEnv, "init", "-b", "main")
	testFile := filepath.Join(repo, "sample_test.go")
	if err := os.WriteFile(testFile, []byte("package p\n\nimport \"testing\"\n\nfunc TestOK(t *testing.T) {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runRealGit(baseEnv, "add", "sample_test.go")
	runRealGit(baseEnv, "commit", "-m", "initial")

	// Stage a skipped test in a temporary GIT_INDEX_FILE while keeping .git/index clean.
	tmpIndex := filepath.Join(t.TempDir(), "alt.index")
	altEnv := testkit.EnvWith(baseEnv, "GIT_INDEX_FILE="+tmpIndex)
	runRealGit(altEnv, "read-tree", "HEAD")
	if err := os.WriteFile(testFile, []byte("package p\n\nimport \"testing\"\n\nfunc TestOK(t *testing.T) { t.Skip(\"x\") }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runRealGit(altEnv, "add", "sample_test.go")

	t.Setenv("GIT_INDEX_FILE", tmpIndex)
	var out bytes.Buffer
	st := &app.State{Home: t.TempDir(), Runner: runner.NewOSRunner(), Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}}
	err := diffcheck.Run(t.Context(), st, diffcheck.Options{Path: repo, Staged: true, AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1) for staged skip in GIT_INDEX_FILE, got %v (out=%s)", err, out.String())
	}
	var rep diffcheck.Report
	if uerr := json.Unmarshal(out.Bytes(), &rep); uerr != nil || rep.Passed || rep.FindingCount == 0 {
		t.Fatalf("unexpected staged report: err=%v rep=%+v", uerr, rep)
	}
	if !slices.ContainsFunc(rep.Findings, func(f diffcheck.Finding) bool { return f.Kind == "test_suppression" }) {
		t.Fatalf("expected test_suppression finding, got %+v", rep.Findings)
	}
}

func TestDiffCheckSkipDirsSwapYAMLTrivyAndEscapedTripleQuotes(t *testing.T) {
	t.Parallel()
	base := []byte("run:\n  skip-dirs:\n    - vendor\n")
	cur := []byte("run:\n  skip-dirs:\n    - internal\n")
	findings := diffcheck.CompareGolangciYAML(".golangci.yml", base, cur)
	if !slices.ContainsFunc(findings, func(f diffcheck.Finding) bool {
		return f.Kind == "gate_weakening" && strings.Contains(f.Detail, "internal")
	}) {
		t.Fatalf("expected gate_weakening for same-length skip-dirs swap, got %+v", findings)
	}

	// Gate YAML config with trivy:ignore should be flagged.
	trivyYAML := diffcheck.ScanUntrackedTest(".github/workflows/ci.yml", "name: ci\n# trivy:ignore:AVD-DS-0002\n")
	if !slices.ContainsFunc(trivyYAML, func(f diffcheck.Finding) bool { return f.Kind == "lint_suppression" }) {
		t.Fatalf("expected lint_suppression for # trivy:ignore in workflow YAML, got %+v", trivyYAML)
	}

	// Escaped triple quotes must not prematurely close a multiline Python string.
	pySrc := "s = \"\"\"hello \\\"\"\" # noqa: S101\nworld\"\"\"  # noqa: F401\n"
	pyFindings := diffcheck.InspectPySource("mod.py", pySrc, map[int]bool{1: true, 2: true})
	if len(pyFindings) != 1 || !strings.Contains(pyFindings[0].Detail, "F401") {
		t.Fatalf("expected only line 2 noqa outside escaped triple quotes, got %+v", pyFindings)
	}
}

func TestDiffCheckHardeningRegressions(t *testing.T) {
	t.Parallel()

	// #nosec in Go source and fallback.
	goFindings := diffcheck.InspectGoSource("a.go", "package a\n// #nosec G304\nfunc f() {}\n", map[int]bool{2: true})
	if !slices.ContainsFunc(goFindings, func(f diffcheck.Finding) bool {
		return f.Kind == "lint_suppression" && strings.Contains(f.Detail, "#nosec")
	}) {
		t.Fatalf("expected #nosec lint_suppression, got %+v", goFindings)
	}

	// pytest.mark.skipif, # ruff: noqa, and # ty: ignore.
	pyTest := diffcheck.InspectPySource("test_a.py", "@pytest.mark.skipif(True, reason='x')\ndef test_x():\n    assert 1  # ruff: noqa: E501\n    y = 1  # ty: ignore[invalid-assignment]\n", map[int]bool{1: true, 3: true, 4: true})
	if len(pyTest) != 3 {
		t.Fatalf("expected 3 Python suppression findings, got %+v", pyTest)
	}

	// Structural golangci linter settings checks.
	base := []byte(`version: "2"
issues:
  max-issues-per-linter: 0
  max-same-issues: 0
linters:
  settings:
    gosec:
      config:
        global:
          nosec: true
    depguard:
      rules:
        stdlib-modern:
          deny:
            - pkg: encoding/json$
    forbidigo:
      forbid:
        - pattern: ^fmt\.Print
    govet:
      enable-all: true
      enable:
        - shadow
    staticcheck:
      checks:
        - all
`)
	cur := []byte(`version: "2"
issues:
  max-issues-per-linter: 10
  max-same-issues: 3
linters:
  settings:
    gosec:
      excludes: [G304]
      config:
        global:
          nosec: false
    depguard:
      rules:
        stdlib-modern:
          deny: []
    forbidigo:
      forbid: []
    govet:
      enable-all: false
      enable: []
      disable: [fieldalignment]
    staticcheck:
      checks:
        - -SA1000
`)
	gFindings := diffcheck.CompareGolangciYAML(".golangci.yml", base, cur)
	for _, want := range []string{
		"max-issues-per-linter",
		"max-same-issues",
		"gosec.config.global.nosec",
		"gosec.excludes",
		"depguard.stdlib-modern.deny",
		"forbidigo.forbid",
		"govet.enable-all",
		"govet.enable",
		"govet.disable",
		"staticcheck.checks",
	} {
		if !slices.ContainsFunc(gFindings, func(f diffcheck.Finding) bool { return strings.Contains(f.Detail, want) }) {
			t.Fatalf("missing golangci weakening %q in %+v", want, gFindings)
		}
	}

	// Rename evasion (.golangci.yml -> .golangci.yaml) and unborn HEAD non-staged scan.
	repo := t.TempDir()
	gitBin := testkit.RequireNativeBinary(t, "git")
	runGit := func(args ...string) {
		t.Helper()
		res := testkit.Run(t, testkit.RunOpts{
			Dir: repo,
			Env: testkit.BaseEnv(t, t.TempDir(), "PATH="+filepath.Dir(gitBin)+":/usr/bin:/bin"),
		}, gitBin, args...)
		if res.ExitCode != 0 {
			t.Fatalf("git %v failed: %s%s", args, res.Stdout, res.Stderr)
		}
	}
	runGit("init", "-b", "main")
	// Unborn HEAD non-staged scan must not crash with exit 128.
	if err := os.WriteFile(filepath.Join(repo, "clean_test.go"), []byte("package p\nimport \"testing\"\nfunc TestOK(t *testing.T) {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	st := &app.State{Home: t.TempDir(), Runner: runner.NewOSRunner(), Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}}
	if err := diffcheck.Run(t.Context(), st, diffcheck.Options{Path: repo, AsJSON: true}); err != nil {
		t.Fatalf("unborn HEAD non-staged diffcheck failed: %v (out=%s)", err, out.String())
	}

	if err := os.WriteFile(filepath.Join(repo, ".golangci.yml"), []byte("version: \"2\"\nlinters:\n  enable:\n    - gosec\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit("add", ".golangci.yml")
	runGit("-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-m", "init")
	runGit("mv", ".golangci.yml", ".golangci.yaml")
	if err := os.WriteFile(filepath.Join(repo, ".golangci.yaml"), []byte("version: \"2\"\nlinters:\n  enable: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit("add", ".golangci.yaml")
	out.Reset()
	err := diffcheck.Run(t.Context(), st, diffcheck.Options{Path: repo, Staged: true, AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected rename weakening SilentExitError(1), got %v (out=%s)", err, out.String())
	}
	if !strings.Contains(out.String(), "removed critical linter from linters.enable: gosec") {
		t.Fatalf("expected gosec removal across rename, got %s", out.String())
	}
}

func TestCompareGolangciLimitsForbidigoStaticcheckAndUnbornStaged(t *testing.T) {
	t.Parallel()
	base := []byte("version: \"2\"\nissues:\n  max-issues-per-linter: 0\n  max-same-issues: 0\nlinters:\n  settings:\n    forbidigo:\n      forbid:\n        - pattern: foo\n    staticcheck:\n      checks:\n        - all\n        - -ST1000\n")
	strengthen := []byte("version: \"2\"\nissues:\n  max-issues-per-linter: 0\n  max-same-issues: 0\nlinters:\n  settings:\n    forbidigo:\n      forbid:\n        - pattern: foo\n        - pattern: bar\n    staticcheck:\n      checks:\n        - all\n")
	if got := diffcheck.CompareGolangciYAML(".golangci.yml", base, strengthen); len(got) != 0 {
		t.Fatalf("strengthening config should produce no findings, got %+v", got)
	}
	weaken := []byte("version: \"2\"\nlinters:\n  settings:\n    forbidigo:\n      forbid: []\n    staticcheck:\n      checks:\n        - all\n        - -ST1000\n")
	got := diffcheck.CompareGolangciYAML(".golangci.yml", base, weaken)
	details := make([]string, 0, len(got))
	for _, f := range got {
		details = append(details, f.Detail)
	}
	joined := strings.Join(details, "\n")
	for _, want := range []string{"max-issues-per-linter weakened (0 -> default 50)", "max-same-issues weakened (0 -> default 3)", "forbidigo.forbid"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in:\n%s", want, joined)
		}
	}

	// Unborn HEAD with staged skip finding detected without --staged.
	repo := t.TempDir()
	gitBin := testkit.RequireNativeBinary(t, "git")
	env := testkit.BaseEnv(t, t.TempDir(), "PATH="+filepath.Dir(gitBin)+":/usr/bin:/bin")
	if res := testkit.Run(t, testkit.RunOpts{Dir: repo, Env: env}, gitBin, "init", "-b", "main"); res.ExitCode != 0 {
		t.Fatal(res.Stderr)
	}
	if err := os.WriteFile(filepath.Join(repo, "u_test.go"), []byte("package p\nimport \"testing\"\nfunc TestU(t *testing.T) { t.Skip(\"x\") }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if res := testkit.Run(t, testkit.RunOpts{Dir: repo, Env: env}, gitBin, "add", "u_test.go"); res.ExitCode != 0 {
		t.Fatal(res.Stderr)
	}
	// Overwrite working tree with clean lines without re-staging: unborn HEAD diffs the index.
	if err := os.WriteFile(filepath.Join(repo, "u_test.go"), []byte("package p\n\n\n\nimport \"testing\"\nfunc TestU(t *testing.T) {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	st := &app.State{Home: t.TempDir(), Runner: runner.NewOSRunner(), Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}}
	err := diffcheck.Run(t.Context(), st, diffcheck.Options{Path: repo, AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 || !strings.Contains(out.String(), "test_suppression") {
		t.Fatalf("unborn staged finding missed: err=%v out=%s", err, out.String())
	}
}

func TestCompareGolangciRuleNormalization(t *testing.T) {
	t.Parallel()
	base := []byte(`version: "2"
issues:
  exclude-rules:
    - path: _test\.go
      linters:
        - gosec
linters:
  exclusions:
    rules:
      - path: _test\.go
        linters:
          - dupl
          - gosec
  settings:
    forbidigo:
      forbid:
        - pattern: ^fmt\.Print
          msg: "use slog"
`)
	reformatted := []byte(`version: "2"
issues:
  exclude-rules:
    - linters: [gosec] # kept
      path: '_test\.go'
linters:
  exclusions:
    rules:
      - linters: [dupl, gosec]
        path: "_test\\.go" # quote style changed
  settings:
    forbidigo:
      forbid:
        - msg: use slog # key order and comment changed
          pattern: '^fmt\.Print'
`)
	if got := diffcheck.CompareGolangciYAML(".golangci.yml", base, reformatted); len(got) != 0 {
		t.Fatalf("cosmetic YAML reformat must not report weakening, got %+v", got)
	}

	changed := []byte(`version: "2"
issues:
  exclude-rules:
    - path: _test\.go
      linters:
        - errcheck
linters:
  exclusions:
    rules:
      - path: _test\.go
        linters:
          - dupl
          - errcheck
  settings:
    forbidigo:
      forbid:
        - pattern: ^other\.Print
          msg: "use slog"
`)
	got := diffcheck.CompareGolangciYAML(".golangci.yml", base, changed)
	details := make([]string, 0, len(got))
	for _, f := range got {
		details = append(details, f.Detail)
	}
	joined := strings.Join(details, "\n")
	for _, want := range []string{
		"modified linters.exclusions.rules",
		"modified issues.exclude-rules",
		"modified linters.settings.forbidigo.forbid",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in:\n%s", want, joined)
		}
	}
}

func TestCompareGolangciFailClosedAndV2Directives(t *testing.T) {
	t.Parallel()
	// Invalid base YAML must fail closed rather than comparing against an empty config.
	badBase := diffcheck.CompareGolangciYAML(".golangci.yml", []byte("x: &a\n  k: 1\ny: *a\n"), []byte("version: \"2\"\n"))
	if len(badBase) == 0 || !strings.Contains(badBase[0].Detail, "invalid base YAML") {
		t.Fatalf("expected invalid base YAML finding, got %+v", badBase)
	}

	base := []byte(`version: "2"
linters:
  default: all
  settings:
    depguard:
      rules:
        main:
          deny:
            - pkg: log$
`)
	cur := []byte(`version: "2"
run:
  issues-exit-code: 0
issues:
  max-issues-per-linter: 1
  new: true
  new-from-rev: HEAD~1
linters:
  settings:
    nolintlint:
      allow-no-explanation: [gosec]
    gosec:
      includes: [G101]
      severity: high
      confidence: medium
    depguard:
      rules:
        main:
          files: ["!$all"]
          allow: [log]
          deny:
            - pkg: log$
`)
	got := diffcheck.CompareGolangciYAML(".golangci.yml", base, cur)
	details := make([]string, 0, len(got))
	for _, f := range got {
		details = append(details, f.Detail)
	}
	joined := strings.Join(details, "\n")
	for _, want := range []string{
		"run.issues-exit-code set to 0",
		"linters.default set to standard",
		"issues.max-issues-per-linter weakened (50 -> 1)",
		"issues.new enabled",
		"issues.new-from-rev set",
		"added linters.settings.nolintlint.allow-no-explanation: gosec",
		"linters.settings.gosec.includes restricts active rules",
		"linters.settings.gosec.severity raised (low -> high)",
		"linters.settings.gosec.confidence raised (low -> medium)",
		"added depguard.main.allow: log",
		"modified depguard.main.files",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in:\n%s", want, joined)
		}
	}

	// Lowering explicit cap 200 to omitted default 50 must flag weakening.
	capDrop := diffcheck.CompareGolangciYAML(".golangci.yml",
		[]byte("version: \"2\"\nissues:\n  max-issues-per-linter: 200\n"),
		[]byte("version: \"2\"\n"),
	)
	if len(capDrop) == 0 || !strings.Contains(capDrop[0].Detail, "weakened (200 -> 50)") {
		t.Fatalf("expected 200 -> 50 weakening, got %+v", capDrop)
	}
}

func TestCompareBetterleaksTOMLMultilineAndSymlinks(t *testing.T) {
	t.Parallel()
	base := []byte("prefilter = '''\n!(\"git.sha\" in attributes) && path == \"dist/\"\n'''\nfilter = '''\nfalse\n'''\n[extend]\nuseDefault = true\n")
	cur := []byte("prefilter = '''\n!(\"git.sha\" in attributes) && (path == \"dist/\" || path == \"secrets/\")\n'''\nfilter = '''\nfinding.rule_id == \"generic-api-key\"\n'''\n[extend]\nuseDefault = false\n")
	got := diffcheck.CompareBetterleaksTOML(".betterleaks.toml", base, cur)
	details := make([]string, 0, len(got))
	for _, f := range got {
		details = append(details, f.Detail)
	}
	joined := strings.Join(details, "\n")
	for _, want := range []string{"modified betterleaks prefilter", "modified betterleaks filter", "extend.useDefault set to false"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in:\n%s", want, joined)
		}
	}
	if bad := diffcheck.CompareBetterleaksTOML(".betterleaks.toml", []byte("not = [toml"), nil); len(bad) == 0 || !strings.Contains(bad[0].Detail, "invalid base TOML") {
		t.Fatalf("expected invalid base TOML finding, got %+v", bad)
	}

	// Non-dangling symlinked gate config and untracked source file must fail closed.
	repo := t.TempDir()
	target := filepath.Join(repo, "target.txt")
	if err := os.WriteFile(target, []byte("ok\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(repo, ".golangci.yml")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(repo, "linked_test.go")); err != nil {
		t.Fatal(err)
	}
	diff := "diff --git a/.golangci.yml b/.golangci.yml\n--- a/.golangci.yml\n+++ b/.golangci.yml\n@@ -1,0 +1,1 @@\n+x\n"
	var out bytes.Buffer
	st := &app.State{
		Home:   t.TempDir(),
		Stdout: &out,
		Stderr: &bytes.Buffer{},
		Stdin:  strings.NewReader(""),
		Runner: &testkit.FakeRunner{
			Bins: map[string]string{"git": "/usr/bin/git"},
			RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
				switch {
				case slices.Contains(args, "--show-toplevel"):
					return runner.CommandResult{Stdout: repo + "\n"}, nil
				case slices.Contains(args, "diff"):
					return runner.CommandResult{Stdout: diff}, nil
				case slices.Contains(args, "ls-files"):
					return runner.CommandResult{Stdout: "linked_test.go\x00"}, nil
				default:
					return runner.CommandResult{}, nil
				}
			},
		},
	}
	err := diffcheck.Run(t.Context(), st, diffcheck.Options{Path: repo, Base: "HEAD", AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
	if !strings.Contains(out.String(), "symlinked or non-regular gate config") || !strings.Contains(out.String(), "untracked symlinked source file") {
		t.Fatalf("expected symlink gate findings, got:\n%s", out.String())
	}
}

func TestCompareMiseTOMLBetterleaksOmittedAndSelectorSkip(t *testing.T) {
	t.Parallel()
	// Betterleaks: omitted extend.useDefault fails closed on new, modified (with decoy), and untracked files.
	omittedNew := diffcheck.CompareBetterleaksTOML(".betterleaks.toml", nil, []byte("[[rules]]\nid = \"x\"\ndescription = '''\nuseDefault = true\n'''\n"))
	if len(omittedNew) == 0 || !strings.Contains(omittedNew[0].Detail, "useDefault omitted") {
		t.Fatalf("expected omitted useDefault on new betterleaks config, got %+v", omittedNew)
	}
	omittedMod := diffcheck.CompareBetterleaksTOML(".betterleaks.toml",
		[]byte("[extend]\nuseDefault = true\n"),
		[]byte("[[rules]]\nid = \"x\"\ndescription = '''\nuseDefault = true\n'''\n"),
	)
	if len(omittedMod) == 0 || !strings.Contains(omittedMod[0].Detail, "useDefault omitted") {
		t.Fatalf("expected omitted useDefault on modified betterleaks config, got %+v", omittedMod)
	}
	untrackedBL := diffcheck.ScanUntrackedTest(".betterleaks.toml", "[[rules]]\nid = \"x\"\n")
	if len(untrackedBL) == 0 || !strings.Contains(untrackedBL[0].Detail, "useDefault omitted") {
		t.Fatalf("expected untracked betterleaks omitted useDefault finding, got %+v", untrackedBL)
	}

	// Mise structural comparison catches shortened age, invalid/zero age, decoy multiline strings,
	// removed disable_backends, added excludes, and dot_config/mise/config.toml.
	baseMise := []byte("[settings]\ndisable_backends = [\"asdf\"]\nlocked_require_checksum = true\nminimum_release_age = \"2d\"\n[tool_config]\nlocked = true\n")
	decoyCur := []byte("[tasks.demo]\ndescription = '''\nlocked = true\nlocked_require_checksum = true\nminimum_release_age = \"2d\"\n'''\n[settings]\nminimum_release_age = \"1s\"\nminimum_release_age_excludes = [\"pkg\"]\ntrust_policy_excludes = [\"other\"]\n")
	gotMise := diffcheck.CompareMiseTOML("dot_config/mise/config.toml", baseMise, decoyCur)
	details := make([]string, 0, len(gotMise))
	for _, f := range gotMise {
		details = append(details, f.Detail)
	}
	joined := strings.Join(details, "\n")
	for _, want := range []string{
		"removed locked = true",
		"removed locked_require_checksum = true",
		"settings.minimum_release_age shortened (2d -> 1s)",
		"added settings.minimum_release_age_excludes: pkg",
		"added settings.trust_policy_excludes: other",
		"removed settings.disable_backends: asdf",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in CompareMiseTOML findings:\n%s", want, joined)
		}
	}
	for _, badAge := range []string{`""`, `"0s"`, `0`, `"999999999999999999"`, `"999999999999999999d"`, `"999999999999999999w"`} {
		got := diffcheck.CompareMiseTOML("mise.toml", baseMise, []byte("[tool_config]\nlocked = true\n[settings]\ndisable_backends = [\"asdf\"]\nlocked_require_checksum = true\nminimum_release_age = "+badAge+"\n"))
		if len(got) == 0 {
			t.Fatalf("expected finding for minimum_release_age = %s", badAge)
		}
	}
	untrackedMise := diffcheck.ScanUntrackedTest("dot_config/mise/config.toml", "[settings]\nlocked = false\nminimum_release_age = \"0d\"\n")
	if len(untrackedMise) < 2 {
		t.Fatalf("expected untracked weak mise config findings, got %+v", untrackedMise)
	}

	// Non-identifier selector receivers on Skip/Skipf/SkipNow are detected in _test.go files.
	gotSkip := diffcheck.InspectGoSource("suite_test.go", "package p\nfunc f(s S) {\n\ts.T().Skip(\"later\")\n\ts.t.Skipf(\"%s\", \"x\")\n\ttesting.TB(t).SkipNow()\n}\n", nil)
	if len(gotSkip) != 3 {
		t.Fatalf("expected 3 selector Skip findings, got %+v", gotSkip)
	}
	if !strings.Contains(gotSkip[0].Detail, "s.T().Skip()") || !strings.Contains(gotSkip[1].Detail, "s.t.Skipf()") || !strings.Contains(gotSkip[2].Detail, "testing.TB(t).SkipNow()") {
		t.Fatalf("unexpected selector Skip details: %+v", gotSkip)
	}
}

func TestDiffCheckStagedSymlinksFailClosed(t *testing.T) {
	t.Parallel()
	gitBin := testkit.RequireNativeBinary(t, "git")
	repo := t.TempDir()
	env := testkit.CleanGitEnv(repo, filepath.Dir(gitBin)+string(os.PathListSeparator)+"/usr/bin:/bin")
	runGit := func(args ...string) {
		t.Helper()
		full := append([]string{"-C", repo, "-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}, args...)
		res := testkit.Run(t, testkit.RunOpts{Env: env}, gitBin, full...)
		if res.ExitCode != 0 {
			t.Fatalf("git %v failed (%d): %s%s", args, res.ExitCode, res.Stdout, res.Stderr)
		}
	}
	runGit("init", "-q")
	if err := os.WriteFile(filepath.Join(repo, "target.txt"), []byte("ok\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit("add", "target.txt")
	runGit("commit", "-qm", "init")
	if err := os.Symlink("target.txt", filepath.Join(repo, "linked_test.go")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target.txt", filepath.Join(repo, "mise.toml")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target.txt", filepath.Join(repo, "lefthook.yml")); err != nil {
		t.Fatal(err)
	}
	runGit("add", "linked_test.go", "mise.toml", "lefthook.yml")

	var out bytes.Buffer
	st := &app.State{
		Home:   t.TempDir(),
		Runner: runner.NewOSRunner(),
		Stdin:  strings.NewReader(""),
		Stdout: &out,
		Stderr: &bytes.Buffer{},
	}
	err := diffcheck.Run(t.Context(), st, diffcheck.Options{Path: repo, Staged: true, AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1) for staged symlinks, got %v out=%s", err, out.String())
	}
	var rep diffcheck.Report
	if uerr := json.Unmarshal(out.Bytes(), &rep); uerr != nil {
		t.Fatal(uerr)
	}
	got := make(map[string]string, len(rep.Findings))
	for _, f := range rep.Findings {
		got[f.Path] = f.Detail
	}
	for _, want := range []string{"linked_test.go", "mise.toml", "lefthook.yml"} {
		if !strings.Contains(got[want], "symlinked") {
			t.Fatalf("missing staged symlink finding for %s: %+v", want, rep.Findings)
		}
	}
}
