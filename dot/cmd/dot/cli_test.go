package main

import (
	"bytes"
	"encoding/json/v2"
	"strings"
	"syscall"
	"testing"
)

type errWriter struct{ err error }

func (w errWriter) Write([]byte) (int, error) { return 0, w.err }

func TestRunCLIInProcess(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("NO_COLOR", "1")
	t.Setenv("DOT_CONFIG_PATH", "")

	execCLI := func(args ...string) (string, string, int) {
		t.Helper()
		var out, errBuf bytes.Buffer
		code := runCLI(append([]string{"dot"}, args...), strings.NewReader(""), &out, &errBuf)
		return out.String(), errBuf.String(), code
	}

	if out, errOut, code := execCLI("--version"); code != 0 || !strings.HasPrefix(out, "dot version ") || errOut != "" {
		t.Fatalf("--version = (%q, %q, %d)", out, errOut, code)
	}
	if out, _, code := execCLI("--help"); code != 0 || !strings.Contains(out, "config") {
		t.Fatalf("--help = (%q, %d)", out, code)
	}
	if out, _, code := execCLI("context", "loads", "--help"); code != 0 {
		t.Fatalf("context loads --help = (%q, %d)", out, code)
	} else {
		for _, ignored := range []string{"--project", "--source", "--check", "--details", "--quiet"} {
			if strings.Contains(out, ignored) {
				t.Fatalf("context loads --help leaked ignored parent flag %s:\n%s", ignored, out)
			}
		}
	}

	cfgOut, _, code := execCLI("config", "--no-color", "--json")
	if code != 0 {
		t.Fatalf("config --json exit %d", code)
	}
	var cfgDoc map[string]any
	if err := json.Unmarshal([]byte(cfgOut), &cfgDoc); err != nil || cfgDoc["source"] != "defaults" {
		t.Fatalf("unexpected config json: %v %s", err, cfgOut)
	}

	usageCases := [][]string{
		{"--unknown-flag"},
		{"--version", "extra"},
		{"-V", "extra"},
		{"context", "--version"},
		{"context", "-V"},
		{"context", "loads", "--version"},
		{"doctor", "--version"},
		{"sync", "--version"},
		{"nonexistent"},
		{"check"},
		{"check", "bogus"},
		{"check", "skill"},
		{"login", "bogus"},
		{"context", "--quiet", "--details"},
		{"doctor", "--headroom", "--fix"},
		{"config", "unexpected"},
		{"review"},
		{"review", "--mode", "bogus", "--model", "gemini-helium"},
		{"review", "--model", "gemini-helium", "--effort", "bogus"},
		{"review", "--model", "gemini-helium-medium", "--effort", "medium"},
		{"sync", "--diff", "--quiet"},
	}
	for _, args := range usageCases {
		out, _, rc := execCLI(args...)
		if rc != 2 || out != "" {
			t.Fatalf("dot %v = (%q, %d), want empty/2", args, out, rc)
		}
	}

	// Explicit subcommand --no-color=false overrides root --no-color.
	var out, errBuf bytes.Buffer
	if rc := runCLI([]string{"dot", "--no-color", "config", "--no-color=false", "--json"}, strings.NewReader(""), &out, &errBuf); rc != 0 {
		t.Fatalf("subcommand --no-color=false exit = %d, stderr = %s", rc, errBuf.String())
	}

	// Clean skill directory passes `dot check skill --json` with compact pipe JSON.
	skillDir := t.TempDir()
	skillOut, _, skillRC := execCLI("check", "skill", "--json", skillDir)
	if skillRC != 0 || !strings.Contains(skillOut, `"finding_count":0`) || strings.Contains(strings.TrimSpace(skillOut), "\n") {
		t.Fatalf("check skill clean = (%q, %d), want compact JSON with finding_count:0 / exit 0", skillOut, skillRC)
	}

	// hasNoColorFlag handles --no-color=true/false and stops at --.
	if !hasNoColorFlag([]string{"--no-color=true", "config"}) {
		t.Fatal("expected --no-color=true to disable color")
	}
	if hasNoColorFlag([]string{"--no-color", "--no-color=false", "config"}) {
		t.Fatal("expected later --no-color=false to override earlier --no-color")
	}
	if hasNoColorFlag([]string{"privacy", "--", "--no-color"}) {
		t.Fatal("expected --no-color after -- to be ignored")
	}

	// Broken stdout pipe (EPIPE) maps to exit 0.
	if rc := runCLI([]string{"dot", "config", "--no-color"}, strings.NewReader(""), errWriter{syscall.EPIPE}, &bytes.Buffer{}); rc != 0 {
		t.Fatalf("EPIPE exit = %d, want 0", rc)
	}
}
