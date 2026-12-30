package app_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/report"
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

	// Mutating slices returned by State.Config() must not corrupt cached config state.
	c1, err := s.Config()
	if err != nil {
		t.Fatalf("Config default: %v", err)
	}
	origDir := c1.Pull.Directories[0]
	c1.Pull.Directories[0] = "mutated"
	c2, err := s.Config()
	if err != nil {
		t.Fatalf("Config cached: %v", err)
	}
	if c2.Pull.Directories[0] != origDir {
		t.Fatalf("State.Config mutated cached slice: got %q, want %q", c2.Pull.Directories[0], origDir)
	}
}

func TestProbeChezmoiSourcePrecedence(t *testing.T) {
	home := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(home); err == nil {
		home = resolved
	}
	t.Setenv("HOME", home)
	t.Setenv("CHEZMOI_SOURCE_DIR", "")

	envSrc := filepath.Join(home, "env-src")
	czSrc := filepath.Join(home, "custom-cz")

	s := app.New("", true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	s.Home = home
	s.Runner = &testkit.FakeRunner{
		Bins: map[string]string{"chezmoi": "/usr/bin/chezmoi"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if len(args) == 2 && args[0] == "chezmoi" && args[1] == "source-path" {
				return runner.CommandResult{Stdout: czSrc + "\n"}, nil
			}
			return runner.CommandResult{ReturnCode: 1}, nil
		},
	}

	t.Setenv("CHEZMOI_SOURCE_DIR", envSrc)
	got, has, err := s.ProbeChezmoiSource(t.Context(), nil)
	if err != nil || !has || got != envSrc {
		t.Fatalf("env ProbeChezmoiSource = (%q, %v, %v), want (%q, true, nil)", got, has, err, envSrc)
	}

	t.Setenv("CHEZMOI_SOURCE_DIR", "")
	got, has, err = s.ProbeChezmoiSource(t.Context(), func(p string) bool { return p == czSrc })
	if err != nil || !has || got != czSrc {
		t.Fatalf("chezmoi ProbeChezmoiSource = (%q, %v, %v), want (%q, true, nil)", got, has, err, czSrc)
	}

	got, has, err = s.ProbeChezmoiSource(t.Context(), func(string) bool { return false })
	if err != nil || !has || got != "" {
		t.Fatalf("rejected ProbeChezmoiSource = (%q, %v, %v), want (\"\", true, nil)", got, has, err)
	}
}

func TestStateEffectiveColorModeAndUseColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	var pipe bytes.Buffer

	s := app.New("", false, strings.NewReader(""), &pipe, &bytes.Buffer{})
	if got := s.EffectiveColorMode(); got != report.ColorAuto {
		t.Fatalf("default EffectiveColorMode = %q, want auto", got)
	}
	if s.UseColor(&pipe) {
		t.Fatal("auto color on pipe with NO_COLOR=1 must be false")
	}

	s.ColorMode = report.ColorAlways
	if got := s.EffectiveColorMode(); got != report.ColorAlways {
		t.Fatalf("ColorAlways EffectiveColorMode = %q, want always", got)
	}
	if !s.UseColor(&pipe) {
		t.Fatal("ColorAlways UseColor on pipe must be true")
	}

	s.NoColor = true
	if got := s.EffectiveColorMode(); got != report.ColorNever {
		t.Fatalf("NoColor override EffectiveColorMode = %q, want never", got)
	}
	if s.UseColor(&pipe) {
		t.Fatal("NoColor UseColor must be false")
	}
}
