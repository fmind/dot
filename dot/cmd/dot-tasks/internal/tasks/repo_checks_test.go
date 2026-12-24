package tasks

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/runner"
)

type recordingRunner struct {
	calls [][]string
	fn    func(args []string, opts runner.RunOptions) (runner.CommandResult, error)
}

func (r *recordingRunner) Which(string) (string, bool) { return "", false }
func (r *recordingRunner) RequiresTTY() bool           { return false }
func (r *recordingRunner) Interactive(context.Context, []string, runner.InteractiveOptions) (int, error) {
	return 0, nil
}

func (r *recordingRunner) Run(_ context.Context, args []string, opts runner.RunOptions) (runner.CommandResult, error) {
	r.calls = append(r.calls, slices.Clone(args))
	if r.fn != nil {
		return r.fn(args, opts)
	}
	return runner.CommandResult{}, nil
}

func TestCheckChezmoiRenderRunsInitAndDryRunApply(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	rec := &recordingRunner{}
	if err := CheckChezmoiRender(t.Context(), root, rec); err != nil {
		t.Fatalf("CheckChezmoiRender: %v", err)
	}
	if len(rec.calls) != 2 {
		t.Fatalf("calls = %d, want 2: %v", len(rec.calls), rec.calls)
	}
	if rec.calls[0][0] != "chezmoi" || rec.calls[0][1] != "init" {
		t.Fatalf("first call = %v, want chezmoi init", rec.calls[0])
	}
	if rec.calls[1][0] != "chezmoi" || rec.calls[1][1] != "apply" || !slices.Contains(rec.calls[1], "--dry-run") {
		t.Fatalf("second call = %v, want chezmoi apply --dry-run", rec.calls[1])
	}
}

func TestCheckFishCatchesSecondBrokenFile(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("fish"); err != nil {
		t.Skip("fish not installed")
	}
	root := t.TempDir()
	fishDir := filepath.Join(root, "dot_config", "fish")
	if err := os.MkdirAll(fishDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fishDir, "a_good.fish"), []byte("echo ok\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fishDir, "b_bad.fish"), []byte("if true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CheckFish(t.Context(), root, runner.NewOSRunner()); err == nil {
		t.Fatal("expected CheckFish to fail on second broken file")
	}
}

func TestCheckShellDiscoversScriptsAndLintsNonEmptyTemplates(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for name, content := range map[string]string{
		"run_empty.sh.tmpl":    "{{/* empty */}}",
		"run_nonempty.sh.tmpl": "#!/bin/sh\necho ok\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	rec := &recordingRunner{
		fn: func(args []string, opts runner.RunOptions) (runner.CommandResult, error) {
			if args[0] == "shfmt" && args[1] == "-f" {
				return runner.CommandResult{Stdout: "install.sh\nrun_after.sh\n"}, nil
			}
			if args[0] == "chezmoi" && slices.Contains(args, "execute-template") {
				if strings.Contains(opts.Input, "empty") {
					return runner.CommandResult{Stdout: "   \n"}, nil
				}
				return runner.CommandResult{Stdout: "#!/bin/sh\necho ok\n"}, nil
			}
			return runner.CommandResult{}, nil
		},
	}
	if err := CheckShell(t.Context(), root, rec); err != nil {
		t.Fatalf("CheckShell: %v", err)
	}
	if len(rec.calls) != 7 {
		t.Fatalf("calls = %v, want 7 (shfmt -f, shellcheck, shfmt -d, chezmoi init, 2 execute-template, 1 template shellcheck)", rec.calls)
	}
	if rec.calls[3][0] != "chezmoi" || rec.calls[3][1] != "init" || !slices.Contains(rec.calls[3], "--promptDefaults") {
		t.Fatalf("expected isolated chezmoi init before template rendering, got %v", rec.calls[3])
	}
	for _, tmplCall := range rec.calls[4:6] {
		if !slices.Contains(tmplCall, "--config") || !slices.Contains(tmplCall, "--persistent-state") {
			t.Fatalf("execute-template must use isolated temp config and state: %v", tmplCall)
		}
	}
	last := rec.calls[len(rec.calls)-1]
	if last[0] != "shellcheck" || !slices.Contains(last, "--shell=sh") {
		t.Fatalf("last call = %v, want shellcheck --shell=sh", last)
	}

	// Failure on template shellcheck propagates with template filename.
	rec.fn = func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
		if args[0] == "shfmt" && args[1] == "-f" {
			return runner.CommandResult{}, nil
		}
		if args[0] == "chezmoi" {
			return runner.CommandResult{Stdout: "#!/bin/sh\necho bad\n"}, nil
		}
		return runner.CommandResult{}, errors.New("SC2086")
	}
	if err := CheckShell(t.Context(), root, rec); err == nil || !strings.Contains(err.Error(), "run_empty.sh.tmpl") {
		t.Fatalf("err = %v, want template failure containing run_empty.sh.tmpl", err)
	}
}
