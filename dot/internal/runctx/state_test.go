package runctx_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runctx"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func TestStateHelpers(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("NO_COLOR", "1")

	var pipe bytes.Buffer
	s := runctx.New(false, strings.NewReader(""), &pipe, &bytes.Buffer{})
	s.Runner = &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{Stdout: args[0]}, nil
		},
	}

	if got, err := s.ResolveHome(); err != nil || got != home {
		t.Fatalf("ResolveHome = (%q, %v), want (%q, nil)", got, err, home)
	}
	if got := s.TimeoutOr(5 * time.Second); got != 5*time.Second {
		t.Fatalf("TimeoutOr default = %v, want 5s", got)
	}
	s.Timeout = 12 * time.Second
	if got := s.TimeoutOr(5 * time.Second); got != 12*time.Second {
		t.Fatalf("TimeoutOr explicit = %v, want 12s", got)
	}
	if err := s.RequireTools([][]string{{"z"}, {"a"}, {"git"}}); err == nil || !strings.Contains(err.Error(), "a, z") {
		t.Fatalf("RequireTools = %v, want missing a, z", err)
	}
	if got := s.EffectiveColorMode(); got != report.ColorAuto {
		t.Fatalf("EffectiveColorMode = %q, want auto", got)
	}
	if s.UseColor(&pipe) {
		t.Fatal("auto color on pipe with NO_COLOR=1 must be false")
	}
	s.ColorMode = report.ColorAlways
	if !s.UseColor(&pipe) {
		t.Fatal("ColorAlways UseColor on pipe must be true")
	}
	s.NoColor = true
	if s.EffectiveColorMode() != report.ColorNever || s.UseColor(&pipe) {
		t.Fatal("NoColor must force ColorNever")
	}
	var nilState *runctx.State
	if nilState.EffectiveColorMode() != report.ColorAuto || nilState.TimeoutOr(3*time.Second) != 3*time.Second {
		t.Fatal("nil State defaults mismatch")
	}

	// Injected Env uses last-entry-wins lookup and isolates Environ().
	s.Env = []string{"FOO=first", "FOO=second", "EMPTY="}
	if v, ok := s.LookupEnv("FOO"); !ok || v != "second" {
		t.Fatalf("LookupEnv(FOO) = (%q, %v), want (second, true)", v, ok)
	}
	if v, ok := s.LookupEnv("EMPTY"); !ok || v != "" {
		t.Fatalf("LookupEnv(EMPTY) = (%q, %v), want (empty, true)", v, ok)
	}
	if v, ok := s.LookupEnv("MISSING"); ok || v != "" || s.Getenv("FOO") != "second" {
		t.Fatalf("unexpected missing/getenv lookup: (%q, %v)", v, ok)
	}
	envCopy := s.Environ()
	envCopy[0] = "MUTATED=1"
	if s.Env[0] != "FOO=first" {
		t.Fatalf("Environ() did not clone s.Env: %v", s.Env)
	}
	var called string
	s.ExecFn = func(argv0 string, _, _ []string) error {
		called = argv0
		return nil
	}
	if err := s.Exec("/bin/true", []string{"true"}, s.Environ()); err != nil || called != "/bin/true" {
		t.Fatalf("Exec = (%q, %v)", called, err)
	}
}
