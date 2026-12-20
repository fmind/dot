package main_test

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDotTasksBinary(t *testing.T) {
	t.Parallel()

	bin := filepath.Join(t.TempDir(), "dot-tasks")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build dot-tasks failed: %v\n%s", err, out)
	}
	out, err := exec.CommandContext(t.Context(), bin, "source-digest").Output()
	if err != nil {
		t.Fatalf("source-digest failed: %v", err)
	}
	if len(strings.TrimSpace(string(out))) != 64 {
		t.Fatalf("source-digest = %q, want 64 hex chars", out)
	}

	// Verify --check --tool rejection (exit 2) and unexpected positional arg rejection (exit 2).
	for _, args := range [][]string{
		{"mise-refresh", "--check", "--tool", "alpha"},
		{"mise-refresh", "unexpected"},
	} {
		cmd := exec.CommandContext(t.Context(), bin, args...)
		var errBuf bytes.Buffer
		cmd.Stderr = &errBuf
		err := cmd.Run()
		if err == nil || cmd.ProcessState.ExitCode() != 2 {
			t.Fatalf("dot-tasks %v exit = %d (%s), want 2", args, cmd.ProcessState.ExitCode(), errBuf.String())
		}
	}
}
