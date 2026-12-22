package trust_test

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
	"github.com/fmind/dot/dot/internal/trust"
)

func TestGitHubOwnerValidation(t *testing.T) {
	t.Parallel()

	cases := []struct {
		origin string
		want   string
		ok     bool
	}{
		{"https://github.com/fmind/dot.git", "fmind", true},
		{"ssh://git@github.com:22/fmind/dot.git", "fmind", true},
		{"git@github.com:fmind/dot.git", "fmind", true},
		{"https://github.com:8443/fmind/dot.git", "", false},
		{"https://evil.com/fmind/dot.git", "", false},
		{"https://" + "user:pass" + "@github.com/fmind/dot.git", "", false},
		{"https://a@b@github.com/fmind/dot.git", "", false},
		{"https://github.com/%66mind/dot.git", "", false},
		{"https://github.com/fmind/dot.git%00", "", false},
		{"https://github.com.evil.com/fmind/dot.git", "", false},
		{"https://sub.github.com/fmind/dot.git", "", false},
		{"ssh://git@github.com:2222/fmind/dot.git", "", false},
		{"git@github.com:fmind/dot.git?x=1", "", false},
		{"git@github.com:fmind/dot.git#frag", "", false},
		{"git@" + "evil.com:fmind/dot.git", "", false},
	}
	for _, tc := range cases {
		got, ok := trust.GitHubOwner(tc.origin)
		if ok != tc.ok || got != tc.want {
			t.Fatalf("GitHubOwner(%q) = (%q, %v), want (%q, %v)", tc.origin, got, ok, tc.want, tc.ok)
		}
	}
}

func TestTrustDryRunCheckAndApply(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	folder := filepath.Join(home, "proj")
	for _, d := range []string{
		folder,
		filepath.Join(home, ".gemini/antigravity-cli"),
		filepath.Join(home, ".copilot"),
		filepath.Join(home, ".pi/agent"),
	} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, ".copilot/config.json"), []byte("// header\n{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	s := state.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home

	if err := trust.Run(t.Context(), s, trust.Options{Targets: []string{"all"}, Check: true}); errs.CodeOf(err) != errs.CodeUsage {
		t.Fatalf("expected usage error for --check all, got %v", err)
	}

	err := trust.Run(t.Context(), s, trust.Options{Targets: []string{folder}, Check: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}

	out.Reset()
	if err := trust.Run(t.Context(), s, trust.Options{Targets: []string{folder}, DryRun: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "would trust in ") {
		t.Fatalf("unexpected dry-run output: %s", out.String())
	}

	out.Reset()
	if err := trust.Run(t.Context(), s, trust.Options{Targets: []string{folder}}); err != nil {
		t.Fatal(err)
	}
	copilotData, _ := os.ReadFile(filepath.Join(home, ".copilot/config.json"))
	if !strings.HasPrefix(string(copilotData), "// header\n") {
		t.Fatalf("copilot header comment lost:\n%s", copilotData)
	}
	if err := trust.Run(t.Context(), s, trust.Options{Targets: []string{folder}, Check: true}); err != nil {
		t.Fatalf("expected check pass after trust apply, got %v", err)
	}

	// Empty `all` mode succeeds cleanly, and trusting $HOME itself is refused.
	out.Reset()
	if err := trust.Run(t.Context(), s, trust.Options{Targets: []string{"all"}, DryRun: true}); err != nil {
		t.Fatalf("dry-run all failed: %v", err)
	}
	if err := trust.Run(t.Context(), s, trust.Options{Targets: []string{home}}); errs.CodeOf(err) != errs.CodeRuntime || !strings.Contains(err.Error(), "home directory") {
		t.Fatalf("expected runtime refusal trusting $HOME, got %v", err)
	}
}

type staticRunner struct {
	stdout string
	rc     int
}

func (r staticRunner) Run(context.Context, []string, runner.RunOptions) (runner.CommandResult, error) {
	return runner.CommandResult{Stdout: r.stdout, ReturnCode: r.rc}, nil
}

func (staticRunner) Interactive(context.Context, []string, runner.InteractiveOptions) (int, error) {
	return 0, nil
}

func (staticRunner) Which(string) (string, bool) { return "", false }
func (staticRunner) RequiresTTY() bool           { return false }

func TestTrustNoHarnessesAndAgyProjects(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	folder := filepath.Join(home, "empty")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	s := state.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home

	if err := trust.Run(t.Context(), s, trust.Options{Targets: []string{folder}}); err != nil {
		t.Fatalf("apply with no harnesses failed: %v", err)
	}
	if !strings.Contains(out.String(), "No agent harness state found") {
		t.Fatalf("expected no-harness message, got %q", out.String())
	}
	err := trust.Run(t.Context(), s, trust.Options{Targets: []string{folder}, Check: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected check exit 1 with no harnesses, got %v", err)
	}

	// Register an allowlisted Git repo in agy project registry.
	projRoot := filepath.Join(home, "fmind")
	repoDir := filepath.Join(projRoot, "demo")
	registry := filepath.Join(home, ".gemini", "config", "projects")
	for _, d := range []string{
		filepath.Join(repoDir, ".git"),
		filepath.Join(home, ".gemini", "antigravity-cli"),
		registry,
	} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	cfgPath := filepath.Join(home, "dot.yaml")
	cfgBody := "pull:\n  directories:\n    - ~/fmind\ntrust:\n  github_owners:\n    - fmind\n  agy_projects:\n    - ~/fmind/*\n"
	if err := os.WriteFile(cfgPath, []byte(cfgBody), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	s2 := state.New(cfgPath, true, strings.NewReader(""), &out, &bytes.Buffer{})
	s2.Home = home
	s2.Runner = staticRunner{stdout: "https://github.com/fmind/demo.git\n", rc: 0}
	if err := trust.Run(t.Context(), s2, trust.Options{Targets: []string{"all"}}); err != nil {
		t.Fatalf("trust all failed: %v", err)
	}
	entries, err := os.ReadDir(registry)
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected 1 registered agy project, got %v (err=%v)", entries, err)
	}
}

func TestPiTrustSymlinkSymmetry(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	realRepo := filepath.Join(home, "real-repo")
	linkRepo := filepath.Join(home, "link-repo")
	if err := os.MkdirAll(realRepo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realRepo, linkRepo); err != nil {
		t.Fatal(err)
	}
	piDir := filepath.Join(home, ".pi", "agent")
	if err := os.MkdirAll(piDir, 0o700); err != nil {
		t.Fatal(err)
	}
	trustFile := filepath.Join(piDir, "trust.json")
	if err := os.WriteFile(trustFile, []byte("{\n  \""+linkRepo+"\": true\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	s := state.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	if err := trust.Run(t.Context(), s, trust.Options{Targets: []string{linkRepo}, Check: true}); err != nil {
		t.Fatalf("check failed for trusted symlink path: %v", err)
	}
	out.Reset()
	if err := trust.Run(t.Context(), s, trust.Options{Targets: []string{linkRepo}, DryRun: true}); err != nil {
		t.Fatalf("dry-run apply failed: %v", err)
	}
	if strings.Contains(out.String(), "would trust in ") {
		t.Fatalf("apply should see symlinked Pi trust entry as already trusted, got:\n%s", out.String())
	}
}

func TestTrustHandlesNullTrustedLists(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	folder := filepath.Join(home, "proj")
	for _, d := range []string{
		folder,
		filepath.Join(home, ".gemini/antigravity-cli"),
		filepath.Join(home, ".copilot"),
	} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, ".gemini/antigravity-cli/settings.json"), []byte(`{"trustedWorkspaces": null}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".copilot/config.json"), []byte(`{"trustedFolders": null}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	s := state.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home

	err := trust.Run(t.Context(), s, trust.Options{Targets: []string{folder}, Check: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected untrusted exit 1 on null lists, got %v", err)
	}
	if err := trust.Run(t.Context(), s, trust.Options{Targets: []string{folder}}); err != nil {
		t.Fatalf("expected trust apply to repair null lists, got %v", err)
	}
	if err := trust.Run(t.Context(), s, trust.Options{Targets: []string{folder}, Check: true}); err != nil {
		t.Fatalf("expected check pass after repairing null lists, got %v", err)
	}
}
