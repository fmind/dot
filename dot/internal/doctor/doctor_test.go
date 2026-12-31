package doctor_test

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/doctor"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func writeFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func setupConfiguredAgents(t *testing.T, home string) {
	t.Helper()
	persona := filepath.Join(home, ".agents/AGENTS.md")
	writeFile(t, persona, "# Persona\n")
	skill := filepath.Join(home, ".agents/skills/demo/SKILL.md")
	writeFile(t, skill, "---\nname: demo\ndescription: Demo.\n---\n")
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
	writeFile(t, filepath.Join(home, ".gemini/config/agents/fmind-review-code.md"), "ok\n")
	writeFile(t, filepath.Join(home, ".copilot/agents/fmind-review-code.agent.md"), "ok\n")
	writeFile(t, filepath.Join(home, ".pi/agent/agents/fmind-review-code.md"), "ok\n")
}

func findCheck(checks []doctor.CheckResult, group, name string) (doctor.CheckResult, bool) {
	for _, c := range checks {
		if c.Group == group && c.Name == name {
			return c, true
		}
	}
	return doctor.CheckResult{}, false
}

func TestDoctorSyncAgentsTextAndQuiet(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	setupConfiguredAgents(t, home)

	var out bytes.Buffer
	s := app.New("", true, &out, &bytes.Buffer{})
	s.Home = home
	s.Env = []string{"HOME=" + home}
	s.Runner = &testkit.FakeRunner{
		WhichFn: func(cmd string) (string, bool) { return "/usr/bin/" + cmd, cmd == "git" },
		RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{Stdout: "gpg.format ssh\ncommit.gpgsign true\nuser.signingkey ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAITestKey user@example.com\n"}, nil
		},
	}

	if err := doctor.Run(t.Context(), s, doctor.Options{AsJSON: true}); err != nil {
		t.Fatalf("unexpected doctor JSON error: %v\n%s", err, out.String())
	}
	var doc struct {
		Scope  string               `json:"scope"`
		Passed bool                 `json:"passed"`
		Checks []doctor.CheckResult `json:"checks"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Scope != "workstation" || !doc.Passed {
		t.Fatalf("expected workstation passed=true: %+v", doc)
	}
	for _, c := range doc.Checks {
		if c.Condition == "" {
			t.Fatalf("doctor check %s/%s missing condition: %+v", c.Group, c.Name, c)
		}
	}
	if c, ok := findCheck(doc.Checks, "agents", "agy"); !ok || c.Status != "pass" {
		t.Fatalf("expected agy pass, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "sync", "config-sync"); !ok || c.Status != "skip" {
		t.Fatalf("expected sync skip without chezmoi, got %+v (%v)", c, ok)
	}

	// Text and quiet text render cleanly.
	out.Reset()
	if err := doctor.Run(t.Context(), s, doctor.Options{}); err != nil {
		t.Fatalf("text doctor failed: %v", err)
	}
	if !strings.Contains(out.String(), "GROUP") || !strings.Contains(out.String(), "agents") {
		t.Fatalf("expected workstation table, got:\n%s", out.String())
	}

	out.Reset()
	if err := doctor.Run(t.Context(), s, doctor.Options{Quiet: true}); err != nil || out.Len() != 0 {
		t.Fatalf("clean quiet doctor = (err=%v, out=%q), want nil/empty", err, out.String())
	}
}
