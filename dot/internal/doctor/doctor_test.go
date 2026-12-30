package doctor_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/doctor"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func writeFileMode(t *testing.T, p, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
}

func setupConfiguredAgents(t *testing.T, home string) {
	t.Helper()
	persona := filepath.Join(home, ".agents/AGENTS.md")
	writeFileMode(t, persona, "# Persona\n", 0o600)
	skill := filepath.Join(home, ".agents/skills/demo/SKILL.md")
	writeFileMode(t, skill, "---\nname: demo\ndescription: Demo.\n---\n", 0o600)
	for _, pair := range [][2]string{
		{".gemini/GEMINI.md", persona},
		{".gemini/config/skills", filepath.Join(home, ".agents/skills")},
		{".copilot/copilot-instructions.md", persona},
		{".pi/agent/AGENTS.md", persona},
	} {
		dst := filepath.Join(home, pair[0])
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(pair[1], dst); err != nil {
			t.Fatal(err)
		}
	}
	writeFileMode(t, filepath.Join(home, ".gemini/config/agents/fmind-review-code.md"), "ok\n", 0o600)
	writeFileMode(t, filepath.Join(home, ".copilot/agents/fmind-review-code.agent.md"), "ok\n", 0o600)
	writeFileMode(t, filepath.Join(home, ".pi/agent/agents/fmind-review-code.md"), "ok\n", 0o600)
}

func findCheck(checks []doctor.CheckResult, group, name string) (doctor.CheckResult, bool) {
	for _, c := range checks {
		if c.Group == group && c.Name == name {
			return c, true
		}
	}
	return doctor.CheckResult{}, false
}

func TestDoctorSecretsFixAndAgents(t *testing.T) {
	t.Parallel()
	home := t.TempDir()

	sshKey := filepath.Join(home, ".ssh/id_ed25519_signing")
	writeFileMode(t, sshKey, "key\n", 0o644)
	dualKey := filepath.Join(home, ".ssh/id_ed25519_signing_personal")
	writeFileMode(t, dualKey, "dual-key\n", 0o644)
	dotSecDir := filepath.Join(home, ".config/dot/secrets")
	writeFileMode(t, filepath.Join(dotSecDir, "API_KEY"), "val\n", 0o644)
	if err := os.Chmod(dotSecDir, 0o755); err != nil {
		t.Fatal(err)
	}
	gwsDir := filepath.Join(home, ".config/gws")
	writeFileMode(t, filepath.Join(gwsDir, "token.json"), "{}\n", 0o644)
	writeFileMode(t, filepath.Join(gwsDir, "notes.txt"), "ok\n", 0o644)
	legacyGcloudDir := filepath.Join(home, ".config/gcloud/legacy_credentials")
	writeFileMode(t, filepath.Join(legacyGcloudDir, "user@example.com/adc.json"), "{}\n", 0o644)
	if err := os.Chmod(legacyGcloudDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mcpTokens := filepath.Join(home, ".gemini/antigravity/mcp_oauth_tokens.json")
	writeFileMode(t, mcpTokens, "{}\n", 0o644)
	pupDir := filepath.Join(home, ".config/pup")
	writeFileMode(t, filepath.Join(pupDir, "token.json"), "{}\n", 0o644)
	if err := os.Chmod(pupDir, 0o755); err != nil {
		t.Fatal(err)
	}

	setupConfiguredAgents(t, home)

	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	s.Env = []string{"HOME=" + home}
	s.Runner = &testkit.FakeRunner{
		WhichFn: func(cmd string) (string, bool) { return "/usr/bin/" + cmd, cmd == "git" },
		RunFn:   func([]string, runner.RunOptions) (runner.CommandResult, error) { return runner.CommandResult{}, nil },
	}

	err := doctor.Run(t.Context(), s, doctor.Options{AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected exit 1 on insecure secrets, got %v", err)
	}
	var doc struct {
		Scope  string               `json:"scope"`
		Passed bool                 `json:"passed"`
		Checks []doctor.CheckResult `json:"checks"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Scope != "workstation" || doc.Passed {
		t.Fatalf("expected workstation passed=false: %+v", doc)
	}
	for _, c := range doc.Checks {
		if c.Condition == "" {
			t.Fatalf("doctor check %s/%s missing condition: %+v", c.Group, c.Name, c)
		}
	}
	for _, name := range []string{
		"~/.ssh/id_ed25519_signing",
		"~/.ssh/id_ed25519_signing_personal",
		"~/.config/gws",
		"~/.config/gcloud/legacy_credentials",
		"~/.gemini/antigravity/mcp_oauth_tokens.json",
		"~/.config/pup",
	} {
		if c, ok := findCheck(doc.Checks, "secrets", name); !ok || c.Status != "fail" || c.Condition != "insecure" {
			t.Fatalf("expected %s fail/insecure, got %+v (%v)", name, c, ok)
		}
	}
	if c, ok := findCheck(doc.Checks, "secrets", "~/.ssh/id_ed25519_signing.pub"); !ok || c.Status != "warn" || c.Condition != "missing" {
		t.Fatalf("expected missing .pub warn/missing, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "agents", "agy"); !ok || c.Status != "pass" {
		t.Fatalf("expected agy pass, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "sync", "config-sync"); !ok || c.Status != "skip" {
		t.Fatalf("expected sync skip without chezmoi, got %+v (%v)", c, ok)
	}

	// --fix repairs file and directory modes cleanly.
	out.Reset()
	if err := doctor.Run(t.Context(), s, doctor.Options{Fix: true, AsJSON: true}); err != nil {
		t.Fatalf("unexpected --fix error: %v\n%s", err, out.String())
	}
	doc.Checks = nil
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"~/.ssh/id_ed25519_signing", "~/.ssh/id_ed25519_signing_personal", "~/.config/dot/secrets", "~/.config/gcloud/legacy_credentials", "~/.config/gws"} {
		if c, ok := findCheck(doc.Checks, "secrets", name); !ok || c.Status != "pass" || c.Condition != "healthy" {
			t.Fatalf("expected %s repaired pass/healthy, got %+v (%v)", name, c, ok)
		}
	}
	if info, err := os.Stat(sshKey); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("signing key mode = (%v, %v), want 0600", info, err)
	}
	if info, err := os.Stat(filepath.Join(gwsDir, "notes.txt")); err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("non-secret gws file should be untouched, got (%v, %v)", info, err)
	}

	// Text and quiet text render cleanly.
	out.Reset()
	if err := doctor.Run(t.Context(), s, doctor.Options{}); err != nil {
		t.Fatalf("text doctor failed: %v", err)
	}
	if !strings.Contains(out.String(), "GROUP") || !strings.Contains(out.String(), "agents") {
		t.Fatalf("expected workstation table, got:\n%s", out.String())
	}

	cleanHome := t.TempDir()
	setupConfiguredAgents(t, cleanHome)
	sClean := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	sClean.Home = cleanHome
	sClean.Env = []string{"HOME=" + cleanHome}
	sClean.Runner = &testkit.FakeRunner{}
	out.Reset()
	if err := doctor.Run(t.Context(), sClean, doctor.Options{Only: []string{"agents"}, Quiet: true}); err != nil || out.Len() != 0 {
		t.Fatalf("clean quiet doctor = (err=%v, out=%q), want nil/empty", err, out.String())
	}
}

func TestDoctorRejectsSymlinkedSecretAncestor(t *testing.T) {
	t.Parallel()
	home := t.TempDir()

	outside := t.TempDir()
	outsideSecrets := filepath.Join(outside, "secrets")
	writeFileMode(t, filepath.Join(outsideSecrets, "API_KEY"), "val\n", 0o644)
	if err := os.Chmod(outsideSecrets, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".config"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(home, ".config/dot")); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	s.Env = []string{"HOME=" + home}
	s.Runner = &testkit.FakeRunner{WhichFn: func(string) (string, bool) { return "", false }}

	if err := doctor.Run(t.Context(), s, doctor.Options{Fix: true, AsJSON: true}); err == nil {
		t.Fatal("expected failure on symlinked ~/.config/dot ancestor")
	}
	var doc struct {
		Checks []doctor.CheckResult `json:"checks"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if c, ok := findCheck(doc.Checks, "secrets", "~/.config/dot/secrets"); !ok || c.Status != "fail" || c.Condition != "insecure" || !strings.Contains(strings.ToLower(c.Details), "symlink") {
		t.Fatalf("expected symlink fail/insecure for ~/.config/dot/secrets, got %+v (%v)", c, ok)
	}
	if info, err := os.Stat(outsideSecrets); err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("doctor --fix mutated external dir through symlink ancestor: mode=%v err=%v", info.Mode().Perm(), err)
	}
}

func TestDoctorGWSEnvOverrideHonoredOnlyForRealHome(t *testing.T) {
	t.Parallel()
	realHome := t.TempDir()
	otherHome := t.TempDir()

	writeFileMode(t, filepath.Join(realHome, "custom-gws", "token.json"), "{}\n", 0o644)
	writeFileMode(t, filepath.Join(otherHome, "custom-gws", "token.json"), "{}\n", 0o644)

	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = realHome
	s.Env = []string{"HOME=" + realHome, "GOOGLE_WORKSPACE_CLI_CONFIG_DIR=~/custom-gws"}
	s.Runner = &testkit.FakeRunner{WhichFn: func(string) (string, bool) { return "", false }}

	_ = doctor.Run(t.Context(), s, doctor.Options{Only: []string{"secrets"}, AsJSON: true})
	var doc struct {
		Checks []doctor.CheckResult `json:"checks"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if c, ok := findCheck(doc.Checks, "secrets", "~/custom-gws"); !ok || c.Status != "fail" {
		t.Fatalf("expected custom-gws under realHome to fail insecure perms, got %+v (%v)", c, ok)
	}

	out.Reset()
	s.Home = otherHome
	_ = doctor.Run(t.Context(), s, doctor.Options{Only: []string{"secrets"}, AsJSON: true})
	doc.Checks = nil
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if c, ok := findCheck(doc.Checks, "secrets", "~/custom-gws"); ok {
		t.Fatalf("expected host GOOGLE_WORKSPACE_CLI_CONFIG_DIR not to leak into otherHome, got %+v", c)
	}
}
