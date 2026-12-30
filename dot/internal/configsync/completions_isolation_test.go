package configsync

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func TestCompletionsIsolationFailClosedAndPkgCache(t *testing.T) {
	home := t.TempDir()
	binDir := filepath.Join(t.TempDir(), "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	yaziPkg := filepath.Join(t.TempDir(), "yazi-pkg")
	writeCompletionFixture(t, filepath.Join(yaziPkg, "completions", "yazi.fish"), "complete -c yazi\n")
	writeCompletionFixture(t, filepath.Join(yaziPkg, "completions", "ya.fish"), "complete -c ya\n")
	for _, name := range []string{"ya", "yazi"} {
		writeCompletionFixture(t, filepath.Join(binDir, name), "#!/bin/sh\n")
		if err := os.Chmod(filepath.Join(binDir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", binDir)

	var mu sync.Mutex
	var whereCalls int
	var sawHomeDir bool
	r := &testkit.FakeRunner{
		RunFn: func(args []string, opts runner.RunOptions) (runner.CommandResult, error) {
			if filepath.Base(args[0]) == "mise" {
				if !slices.Contains(args, "-C") || opts.Dir != home || !slices.Contains(opts.UnsetEnv, "MISE_CONFIG_FILE") {
					t.Errorf("mise invoked without home isolation: args=%v dir=%q unset=%v", args, opts.Dir, opts.UnsetEnv)
				}
				mu.Lock()
				sawHomeDir = true
				if slices.Contains(args, "where") {
					whereCalls++
				}
				mu.Unlock()
				if slices.Contains(args, "where") {
					return runner.CommandResult{Stdout: yaziPkg + "\n"}, nil
				}
				return runner.CommandResult{Stdout: binDir + "\n"}, nil
			}
			return runner.CommandResult{}, nil
		},
	}
	var out bytes.Buffer
	if err := RunCompletions(t.Context(), newCompletionState(home, r, &out), CompletionsOptions{Check: true}); err != nil {
		t.Fatalf("RunCompletions check failed: %v\n%s", err, out.String())
	}
	if !sawHomeDir || whereCalls != 1 {
		t.Fatalf("expected isolated single mise where call, got sawHomeDir=%v whereCalls=%d", sawHomeDir, whereCalls)
	}

	// Fail closed if mise bin-paths returns non-zero instead of pruning live completions.
	failMise := &testkit.FakeRunner{
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if filepath.Base(args[0]) == "mise" {
				return runner.CommandResult{ReturnCode: 1, Stderr: "bad config"}, nil
			}
			return runner.CommandResult{}, nil
		},
	}
	if err := RunCompletions(t.Context(), newCompletionState(home, failMise, &bytes.Buffer{}), CompletionsOptions{Check: true}); err == nil || !strings.Contains(err.Error(), "mise bin-paths") {
		t.Fatalf("expected fail-closed mise bin-paths error, got %v", err)
	}
}

func TestShellBlockPositionTop(t *testing.T) {
	t.Parallel()
	got, err := applyManagedBlock("existing line\n", "test", "block body", "top")
	if err != nil {
		t.Fatalf("applyManagedBlock(top) failed: %v", err)
	}
	if !strings.HasPrefix(got, "# chezmoi: test\nblock body\n# chezmoi: end test\n\n") || !strings.Contains(got, "existing line") {
		t.Fatalf("unexpected top block placement:\n%q", got)
	}
}
