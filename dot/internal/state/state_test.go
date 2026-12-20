package state_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/state"
)

type fakeRunner struct {
	bins map[string]string
}

func (f fakeRunner) Which(cmd string) (string, bool) {
	p, ok := f.bins[cmd]
	return p, ok
}

func (f fakeRunner) Run(_ context.Context, args []string, _ runner.RunOptions) (runner.CommandResult, error) {
	return runner.CommandResult{Stdout: args[0]}, nil
}

func (f fakeRunner) Interactive(_ context.Context, _ []string, _ runner.InteractiveOptions) (int, error) {
	return 0, nil
}

func (f fakeRunner) RequiresTTY() bool { return false }

func TestStateProbeCachingValidationAndRequireTools(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	s := state.New("", true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	s.Runner = fakeRunner{bins: map[string]string{"git": "/usr/bin/git"}}

	calls := 0
	fn := func(_ context.Context) (runner.CommandResult, error) {
		calls++
		return runner.CommandResult{Stdout: "ok"}, nil
	}
	if _, err := s.RunProbe(t.Context(), "a", fn); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RunProbe(t.Context(), "a", fn); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
	s.ClearProbes()
	if _, err := s.RunProbe(t.Context(), "a", fn); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("calls after clear = %d, want 2", calls)
	}

	boom := errs.New(errs.CodeAuth, "probe boom")
	if _, err := s.RunProbe(t.Context(), "b", func(_ context.Context) (runner.CommandResult, error) { return runner.CommandResult{}, boom }); !errors.Is(err, boom) {
		t.Fatalf("got %v, want boom", err)
	}
	if _, err := s.RunProbe(t.Context(), "b", fn); !errors.Is(err, boom) {
		t.Fatalf("cached error lost: %v", err)
	}

	if err := s.RequireTools([][]string{{"z"}, {"a"}, {"git"}}); err == nil || !strings.Contains(err.Error(), "a, z") {
		t.Fatalf("RequireTools = %v, want missing a, z", err)
	}

	bad := filepath.Join(home, "dot.yaml")
	if err := os.WriteFile(bad, []byte("schema_version: 99\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	sBad := state.New(bad, true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	if _, err := sBad.Config(); err == nil || !strings.Contains(err.Error(), "validation error") {
		t.Fatalf("Config bad = %v, want validation error", err)
	}
}
