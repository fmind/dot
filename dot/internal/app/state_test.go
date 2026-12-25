package app_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func TestStateResolveHomeValidationAndRequireTools(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	s := app.New("", true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	s.Runner = &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{Stdout: args[0]}, nil
		},
	}

	if got, err := s.ResolveHome(); err != nil || got != home {
		t.Fatalf("ResolveHome = (%q, %v), want (%q, nil)", got, err, home)
	}
	t.Setenv("HOME", "")
	sNoHome := app.New("", true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	if _, err := sNoHome.ResolveHome(); err == nil {
		t.Fatal("expected ResolveHome to fail closed when HOME is empty")
	}
	t.Setenv("HOME", home)

	if err := s.RequireTools([][]string{{"z"}, {"a"}, {"git"}}); err == nil || !strings.Contains(err.Error(), "a, z") {
		t.Fatalf("RequireTools = %v, want missing a, z", err)
	}

	bad := filepath.Join(home, "dot.yaml")
	if err := os.WriteFile(bad, []byte("schema_version: 99\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	sBad := app.New(bad, true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	if _, err := sBad.Config(); err == nil || !strings.Contains(err.Error(), "validation error") {
		t.Fatalf("Config bad = %v, want validation error", err)
	}
}
