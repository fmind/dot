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

	dotcli "github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/diffcheck"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func TestAnalyzeDiffAndUntracked(t *testing.T) {
	t.Parallel()
	diff := strings.Join([]string{
		"diff --git a/foo_test.go b/foo_test.go",
		"--- a/foo_test.go",
		"+++ b/foo_test.go",
		"@@ -1,2 +1,2 @@",
		"-t.Fatalf(\"boom\")",
		"+t.Skip(\"flaky\")",
		"+//nolint:gosec // skip",
		"diff --git a/prod.go b/prod.go",
		"--- a/prod.go",
		"+++ b/prod.go",
		"@@ -1,0 +1,1 @@",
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
		"diff --git a/.golangci.yml b/.golangci.yml",
		"--- a/.golangci.yml",
		"+++ b/.golangci.yml",
		"@@ -1,0 +1,1 @@",
		"+  allow-unused: true",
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
	want := []diffcheck.Finding{
		{Path: "foo_test.go", Kind: "test_suppression", Detail: `+t.Skip("flaky")`},
		{Path: "foo_test.go", Kind: "test_suppression", Detail: "+//nolint:gosec // skip"},
		{Path: "prod.go", Kind: "lint_suppression", Detail: "+x := f() //nolint:errcheck"},
		{Path: "app.py", Kind: "lint_suppression", Detail: "+assert ok  # noqa: S101"},
		{Path: "tests/test_app.py", Kind: "test_suppression", Detail: `+pytest.mark.skip(reason="x")`},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "+allow-unused: true"},
		{Path: "ruff.toml", Kind: "gate_weakening", Detail: `+ignore = ["S101"]`},
		{Path: ".betterleaks.toml", Kind: "gate_weakening", Detail: "+useDefault = false"},
		{Path: ".betterleaks.toml", Kind: "gate_weakening", Detail: `+prefilter = "foo"`},
		{Path: ".github/arbitre.yaml", Kind: "gate_weakening", Detail: "+pin-sha: off"},
		{Path: ".trivyignore.yaml", Kind: "gate_weakening", Detail: "+- id: CVE-2026-0001"},
		{Path: "foo_test.go", Kind: "assertion_drop", Detail: "net assertion drop (1 removed, 0 added)"},
		{Path: "tests/test_app.py", Kind: "assertion_drop", Detail: "net assertion drop (1 removed, 0 added)"},
	}
	if diffOut := cmp.Diff(want, diffcheck.AnalyzeDiff(diff)); diffOut != "" {
		t.Fatalf("AnalyzeDiff findings mismatch (-want +got):\n%s", diffOut)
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
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "added critical linter to linters.disable: gosec"},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "removed critical linter from linters.enable: errcheck"},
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

	// Deleting warn-unused: true or generated: strict, or removing paths-except, must flag weakening;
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
	st := &dotcli.State{Home: t.TempDir(), Runner: r, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}}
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

	// Clean diff text output.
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
}

func TestDiffCheckQuotedPathsDeletedConfigMaskedAssertsAndBrokenSymlink(t *testing.T) {
	t.Parallel()
	diff := strings.Join([]string{
		`diff --git "a/pkg/my app_test.go" "b/pkg/my app_test.go"`,
		`--- "a/pkg/my app_test.go"`,
		`+++ "b/pkg/my app_test.go"`,
		"@@ -1,1 +1,1 @@",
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
	findings := diffcheck.AnalyzeDiff(diff)
	want := []diffcheck.Finding{
		{Path: "pkg/my app_test.go", Kind: "test_suppression", Detail: `+t.Skip("quoted path")`},
		{Path: ".golangci.yml", Kind: "gate_weakening", Detail: "deleted gate config: .golangci.yml"},
		{Path: "pkg/my app_test.go", Kind: "assertion_drop", Detail: "net assertion drop (1 removed, 0 added)"},
		{Path: "tests/test_py.py", Kind: "assertion_drop", Detail: "net assertion drop (1 removed, 0 added)"},
	}
	if diffOut := cmp.Diff(want, findings); diffOut != "" {
		t.Fatalf("AnalyzeDiff regression mismatch (-want +got):\n%s", diffOut)
	}

	// Untracked broken symlink must not abort diffcheck.Run.
	repo := t.TempDir()
	if err := os.Symlink(filepath.Join(repo, "nonexistent.go"), filepath.Join(repo, "broken_test.go")); err != nil {
		t.Fatal(err)
	}
	r := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			switch {
			case slices.Contains(args, "--show-toplevel"):
				return runner.CommandResult{Stdout: repo + "\n"}, nil
			case slices.Contains(args, "ls-files"):
				return runner.CommandResult{Stdout: "broken_test.go\x00"}, nil
			default:
				return runner.CommandResult{}, nil
			}
		},
	}
	var out bytes.Buffer
	st := &dotcli.State{Home: t.TempDir(), Runner: r, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}}
	if err := diffcheck.Run(t.Context(), st, diffcheck.Options{Path: repo, Base: "HEAD"}); err != nil {
		t.Fatalf("broken untracked symlink aborted Run: %v", err)
	}
}
