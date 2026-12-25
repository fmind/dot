package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

type errWriter struct{ err error }

func (w errWriter) Write([]byte) (int, error) { return 0, w.err }

func TestTasksInProcess(t *testing.T) {
	t.Parallel()

	execTasks := func(args ...string) (string, string, int) {
		t.Helper()
		var out, errBuf bytes.Buffer
		code := run(append([]string{"tasks"}, args...), strings.NewReader(""), &out, &errBuf)
		return out.String(), errBuf.String(), code
	}

	if out, _, code := execTasks("--help"); code != 0 || strings.Contains(out, "source-digest") || !strings.Contains(out, "build") || !strings.Contains(out, "check") || !strings.Contains(out, "coverage") || !strings.Contains(out, "deploy") || !strings.Contains(out, "release-secrets") || !strings.Contains(out, "template-pins") {
		t.Fatalf("--help = (%q, %d)", out, code)
	}

	for _, args := range [][]string{
		{"nonexistent"},
		{"source-digest"},
		{"repo-checks"},
		{"build", "extra"},
		{"check"},
		{"check", "bogus"},
		{"check", "fish", "extra"},
		{"completions", "extra"},
		{"coverage", "extra"},
		{"coverage", "--min", "-1"},
		{"coverage", "--min-pkg", "101"},
		{"deploy", "extra"},
		{"release-secrets", "extra"},
		{"release-secrets", "--repo", "fmind/unknown"},
		{"skill-contracts", "extra"},
		{"template-pins", "extra"},
		{"template-pins", "--check", "--sync"},
		{"theme-pin", "extra"},
		{"theme-pin", "--revision", "not-a-sha"},
		{"mise-refresh", "--check", "--bump"},
		{"mise-refresh", "--check", "--tool", "alpha"},
		{"mise-refresh", "unexpected"},
		{"--unknown-flag"},
	} {
		_, errOut, rc := execTasks(args...)
		if rc != 2 || errOut == "" {
			t.Fatalf("tasks %v = (stderr=%q, rc=%d), want non-empty/2", args, errOut, rc)
		}
	}

	// EPIPE on stdout exits 0 silently.
	var errBuf bytes.Buffer
	if rc := run([]string{"tasks", "--help"}, strings.NewReader(""), errWriter{syscall.EPIPE}, &errBuf); rc != 0 {
		t.Fatalf("EPIPE exit = %d, want 0", rc)
	}
}

func TestTasksSyntheticRepoDispatchAndRootMissing(t *testing.T) {
	// Outside any repo root, subcommands requiring findRoot fail with exit 1.
	empty := t.TempDir()
	t.Chdir(empty)
	for _, args := range [][]string{
		{"build"},
		{"check", "chezmoi-render"},
		{"deploy"},
		{"skill-contracts"},
		{"template-pins"},
		{"theme-pin"},
	} {
		var out, errBuf bytes.Buffer
		if rc := run(append([]string{"tasks"}, args...), strings.NewReader(""), &out, &errBuf); rc != 1 || !strings.Contains(errBuf.String(), "repository root") {
			t.Fatalf("outside-repo %v = (rc=%d, stderr=%q), want 1/repository root", args, rc, errBuf.String())
		}
	}

	// Minimal synthetic repo: skill-contracts and check shell-yaml (when no shell.yaml) succeed cleanly.
	repoDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(repoDir, "mise.toml"), []byte("[tools]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repoDir, "dot"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "dot", "go.mod"), []byte("module example.com/dot\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repoDir, "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repoDir, "dot_agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "dot_agents", "AGENTS.md"), []byte("# Agents\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(repoDir)

	var out, errBuf bytes.Buffer
	if rc := run([]string{"tasks", "skill-contracts"}, strings.NewReader(""), &out, &errBuf); rc != 0 || !strings.Contains(out.String(), "Validated 0 first-party skills.") {
		t.Fatalf("skill-contracts = (rc=%d, out=%q, err=%q)", rc, out.String(), errBuf.String())
	}
	out.Reset()
	errBuf.Reset()
	if rc := run([]string{"tasks", "skill-contracts", "--sync"}, strings.NewReader(""), &out, &errBuf); rc != 0 {
		t.Fatalf("skill-contracts --sync = (rc=%d, err=%q)", rc, errBuf.String())
	}
	out.Reset()
	errBuf.Reset()
	if rc := run([]string{"tasks", "template-pins", "--check"}, strings.NewReader(""), &out, &errBuf); rc != 1 || errBuf.String() == "" {
		t.Fatalf("template-pins --check on minimal repo = (rc=%d, err=%q), want 1", rc, errBuf.String())
	}
	out.Reset()
	errBuf.Reset()
	if rc := run([]string{"tasks", "check", "shell-yaml"}, strings.NewReader(""), &out, &errBuf); rc != 0 {
		t.Fatalf("check shell-yaml (absent) = (rc=%d, err=%q)", rc, errBuf.String())
	}
	out.Reset()
	errBuf.Reset()
	if rc := run([]string{"tasks", "deploy"}, strings.NewReader(""), &out, &errBuf); rc != 1 || !strings.Contains(errBuf.String(), "dist") {
		t.Fatalf("deploy without dist = (rc=%d, err=%q), want 1", rc, errBuf.String())
	}
	// completions with PATH stripped (no fish) fails cleanly with exit 1.
	t.Setenv("PATH", empty)
	out.Reset()
	errBuf.Reset()
	if rc := run([]string{"tasks", "completions", "--check"}, strings.NewReader(""), &out, &errBuf); rc != 1 || !strings.Contains(errBuf.String(), "fish") {
		t.Fatalf("completions without fish = (rc=%d, err=%q), want 1/fish", rc, errBuf.String())
	}
}
