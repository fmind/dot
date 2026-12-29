package configsync

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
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

func writeCompletionFixture(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func newCompletionState(home string, r runner.Runner, stdout *bytes.Buffer) *app.State {
	s := app.New("", true, strings.NewReader(""), stdout, &bytes.Buffer{})
	s.Home = home
	s.Runner = r
	return s
}

func TestRunCompletionsGeneratorsPruneAndCheckOnly(t *testing.T) {
	home := t.TempDir()
	binDir := filepath.Join(t.TempDir(), "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	yaziPkg := filepath.Join(t.TempDir(), "yazi-pkg")
	writeCompletionFixture(t, filepath.Join(yaziPkg, "completions", "yazi.fish"), "complete -c yazi\n")
	writeCompletionFixture(t, filepath.Join(yaziPkg, "completions", "ya.fish"), "complete -c ya\n")
	for _, name := range []string{"bat", "yazi", "ya"} {
		writeCompletionFixture(t, filepath.Join(binDir, name), "#!/bin/sh\n")
		if err := os.Chmod(filepath.Join(binDir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", binDir)

	outDir := filepath.Join(home, ".config", "fish", "completions")
	stale := filepath.Join(outDir, "retired.fish")
	staleUninstalled := filepath.Join(outDir, "colima.fish")
	staleHF := filepath.Join(outDir, "hf.fish")
	link := filepath.Join(outDir, "custom.fish")
	writeCompletionFixture(t, stale, "# old\n")
	writeCompletionFixture(t, staleUninstalled, "# uninstalled known tool\n")
	writeCompletionFixture(t, staleHF, "# removed hf tool\n")
	if err := os.Symlink("/nonexistent/custom.fish", link); err != nil {
		t.Fatal(err)
	}

	r := &testkit.FakeRunner{
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			base := filepath.Base(args[0])
			switch base {
			case "mise":
				if len(args) >= 2 && args[1] == "where" {
					return runner.CommandResult{Stdout: yaziPkg + "\n"}, nil
				}
				return runner.CommandResult{Stdout: ""}, nil
			case "bat":
				return runner.CommandResult{Stdout: "complete -c bat\n"}, nil
			default:
				return runner.CommandResult{}, nil
			}
		},
	}

	var out bytes.Buffer
	if err := RunCompletions(t.Context(), newCompletionState(home, r, &out), CompletionsOptions{Check: true}); err != nil {
		t.Fatalf("checkOnly failed: %v\n%s", err, out.String())
	}
	if _, err := os.Stat(stale); err != nil {
		t.Fatalf("checkOnly should not prune live dir: %v", err)
	}
	if !strings.Contains(out.String(), "Generated completions for bat") ||
		!strings.Contains(out.String(), "Generated completions for yazi") ||
		!strings.Contains(out.String(), "is not installed or active, skipping") {
		t.Fatalf("unexpected checkOnly output:\n%s", out.String())
	}

	// JSON + quiet mode filters skipped tools and reports check mode.
	out.Reset()
	if err := RunCompletions(t.Context(), newCompletionState(home, r, &out), CompletionsOptions{Check: true, AsJSON: true, Quiet: true}); err != nil {
		t.Fatalf("checkOnly json quiet failed: %v\n%s", err, out.String())
	}
	var payload struct {
		Mode    string             `json:"mode"`
		Passed  bool               `json:"passed"`
		Results []CompletionResult `json:"results"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil || payload.Mode != "check" || !payload.Passed || len(payload.Results) != 3 {
		t.Fatalf("unexpected json payload: err=%v payload=%+v raw=%q", err, payload, out.String())
	}

	out.Reset()
	if err := RunCompletions(t.Context(), newCompletionState(home, r, &out), CompletionsOptions{}); err != nil {
		t.Fatalf("apply failed: %v\n%s", err, out.String())
	}
	for _, pruned := range []string{stale, staleUninstalled, staleHF} {
		if _, err := os.Stat(pruned); err == nil {
			t.Fatalf("stale regular .fish file should be pruned: %s", pruned)
		}
	}
	if _, err := os.Lstat(link); err != nil {
		t.Fatalf("symlink completion should be preserved: %v", err)
	}
	for _, tool := range []string{"bat", "ya", "yazi"} {
		if _, err := os.Stat(filepath.Join(outDir, tool+".fish")); err != nil {
			t.Fatalf("missing generated completion for %s: %v", tool, err)
		}
	}

	// Syntax check failure fails closed and preserves redacted stderr detail.
	rBad := &testkit.FakeRunner{
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if filepath.Base(args[0]) == "fish" {
				return runner.CommandResult{ReturnCode: 1, Stderr: "fish: Unexpected end of string"}, nil
			}
			if slices.Contains(args, "where") {
				return runner.CommandResult{Stdout: yaziPkg + "\n"}, nil
			}
			return runner.CommandResult{Stdout: "bad syntax\n"}, nil
		},
	}
	out.Reset()
	if err := RunCompletions(t.Context(), newCompletionState(home, rBad, &out), CompletionsOptions{Check: true}); err == nil {
		t.Fatal("expected syntax error failure")
	}
	if !strings.Contains(out.String(), "Failed: bat: fish syntax check exited 1: fish: Unexpected end of string") {
		t.Fatalf("expected failure detail in output, got:\n%s", out.String())
	}

	// JSON failure returns SilentExitError with passed=false payload on stdout.
	out.Reset()
	err := RunCompletions(t.Context(), newCompletionState(home, rBad, &out), CompletionsOptions{Check: true, AsJSON: true})
	var silent *errs.SilentExitError
	if !errors.As(err, &silent) || silent.Code != 1 || !strings.Contains(out.String(), `"passed":false`) {
		t.Fatalf("json failure = (%v, %q), want SilentExitError(1) and passed:false", err, out.String())
	}

	// Missing fish binary fails closed.
	rNoFish := &testkit.FakeRunner{WhichFn: func(cmd string) (string, bool) {
		if cmd == "fish" {
			return "", false
		}
		return "/usr/bin/" + cmd, true
	}}
	if err := RunCompletions(t.Context(), newCompletionState(home, rNoFish, &out), CompletionsOptions{Check: true}); err == nil {
		t.Fatal("expected missing fish error")
	}
}

func TestRunCompletionsPropagatesCancelAndRejectsRelativeMiseBinPaths(t *testing.T) {
	home := t.TempDir()
	binDir := filepath.Join(t.TempDir(), "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"bat", "fd"} {
		writeCompletionFixture(t, filepath.Join(binDir, name), "#!/bin/sh\n")
		if err := os.Chmod(filepath.Join(binDir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", binDir)

	outDir := filepath.Join(home, ".config", "fish", "completions")
	keep := filepath.Join(outDir, "stale.fish")
	writeCompletionFixture(t, keep, "# keep on cancel\n")

	ctx, cancel := context.WithCancel(t.Context())
	rCancel := &testkit.FakeRunner{
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if filepath.Base(args[0]) == "mise" {
				return runner.CommandResult{Stdout: "relative/unsafe/dir\n"}, nil
			}
			cancel()
			return runner.CommandResult{}, context.Canceled
		},
	}
	var out bytes.Buffer
	err := RunCompletions(ctx, newCompletionState(home, rCancel, &out), CompletionsOptions{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("RunCompletions on cancel = %v, want context.Canceled (out=%q)", err, out.String())
	}
	if strings.Contains(out.String(), "Failed:") {
		t.Fatalf("cancelled run printed generator failures:\n%s", out.String())
	}
	if _, statErr := os.Stat(keep); statErr != nil {
		t.Fatalf("cancelled run must not prune existing completions: %v", statErr)
	}

	// Relative path from `mise bin-paths` must not be used for tool lookup.
	relDir := filepath.Join(t.TempDir(), "relbin")
	writeCompletionFixture(t, filepath.Join(relDir, "rg"), "#!/bin/sh\n")
	if err := os.Chmod(filepath.Join(relDir, "rg"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", "")
	rRel := &testkit.FakeRunner{
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if filepath.Base(args[0]) == "mise" {
				return runner.CommandResult{Stdout: "relative/bin\n"}, nil
			}
			return runner.CommandResult{Stdout: "complete -c rg\n"}, nil
		},
	}
	out.Reset()
	if err := RunCompletions(t.Context(), newCompletionState(home, rRel, &out), CompletionsOptions{Check: true}); err != nil {
		t.Fatalf("relative bin-paths run failed: %v", err)
	}
	if strings.Contains(out.String(), "Generated completions for rg") {
		t.Fatalf("relative bin-paths should not resolve tools:\n%s", out.String())
	}
}

func TestRunCompletionsSkipsInactiveMiseShims(t *testing.T) {
	home := t.TempDir()
	miseDir := filepath.Join(t.TempDir(), "mise-bin")
	activeDir := filepath.Join(t.TempDir(), "active-bin")
	shimsDir := filepath.Join(home, ".local", "share", "mise", "shims")
	for _, d := range []string{miseDir, activeDir, shimsDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	miseBin := filepath.Join(miseDir, "mise")
	writeCompletionFixture(t, miseBin, "#!/bin/sh\n")
	if err := os.Chmod(miseBin, 0o755); err != nil {
		t.Fatal(err)
	}
	writeCompletionFixture(t, filepath.Join(activeDir, "bat"), "#!/bin/sh\n")
	if err := os.Chmod(filepath.Join(activeDir, "bat"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(miseBin, filepath.Join(shimsDir, "databricks")); err != nil {
		t.Fatal(err)
	}
	writeCompletionFixture(t, filepath.Join(shimsDir, "genie"), "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(filepath.Join(shimsDir, "genie"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MISE_DATA_DIR", filepath.Join(home, ".local", "share", "mise"))
	t.Setenv("PATH", shimsDir+string(os.PathListSeparator)+miseDir)

	r := &testkit.FakeRunner{
		WhichFn: func(cmd string) (string, bool) {
			if cmd == "mise" {
				return miseBin, true
			}
			return "/usr/bin/" + cmd, true
		},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			base := filepath.Base(args[0])
			switch base {
			case "mise":
				return runner.CommandResult{Stdout: activeDir + "\n"}, nil
			case "bat":
				return runner.CommandResult{Stdout: "complete -c bat\n"}, nil
			case "fish":
				return runner.CommandResult{}, nil
			default:
				return runner.CommandResult{ReturnCode: 1, Stderr: "mise ERROR No version is set for shim: " + base + "\n"}, nil
			}
		},
	}

	var out bytes.Buffer
	if err := RunCompletions(t.Context(), newCompletionState(home, r, &out), CompletionsOptions{Check: true}); err != nil {
		t.Fatalf("RunCompletions failed on inactive shims: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "Generated completions for bat") {
		t.Fatalf("expected active bat completion:\n%s", out.String())
	}
	for _, inactive := range []string{"databricks", "genie"} {
		if !strings.Contains(out.String(), inactive+" is not installed or active, skipping") {
			t.Fatalf("expected inactive shim %s to be skipped:\n%s", inactive, out.String())
		}
	}
}

func TestRunCompletionsSkipsNonLocalDotBinary(t *testing.T) {
	home := t.TempDir()
	binDir := filepath.Join(t.TempDir(), "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	graphvizDot := filepath.Join(binDir, "dot")
	writeCompletionFixture(t, graphvizDot, "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(graphvizDot, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir)
	t.Setenv("MISE_DATA_DIR", filepath.Join(home, ".local", "share", "mise"))

	r := &testkit.FakeRunner{
		WhichFn: func(cmd string) (string, bool) { return "/usr/bin/" + cmd, cmd == "fish" },
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if filepath.Base(args[0]) == "dot" {
				t.Fatalf("PATH dot (e.g. Graphviz) must not be invoked: %v", args)
			}
			return runner.CommandResult{}, nil
		},
	}
	var out bytes.Buffer
	if err := RunCompletions(t.Context(), newCompletionState(home, r, &out), CompletionsOptions{Check: true}); err != nil {
		t.Fatalf("RunCompletions failed: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "dot is not installed or active, skipping") {
		t.Fatalf("expected dot skipped when ~/.local/bin/dot missing:\n%s", out.String())
	}
}
