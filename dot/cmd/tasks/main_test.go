package main_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

func TestTasksBinary(t *testing.T) {
	t.Parallel()

	coverDir, flushCover := testkit.PrepareCoverDir()
	t.Cleanup(flushCover)
	bin := filepath.Join(t.TempDir(), "tasks")
	buildArgs := []string{"build"}
	if coverDir != "" {
		buildArgs = append(buildArgs, "-cover", "-covermode=atomic", "-coverpkg=./cmd/...,./internal/...")
	}
	buildArgs = append(buildArgs, "-o", bin, ".")
	build := exec.CommandContext(t.Context(), "go", buildArgs...)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build tasks failed: %v\n%s", err, out)
	}
	childEnv := os.Environ()
	if coverDir != "" {
		childEnv = append(childEnv, "GOCOVERDIR="+coverDir)
	}
	helpCmd := exec.CommandContext(t.Context(), bin, "--help")
	helpCmd.Env = childEnv
	out, err := helpCmd.Output()
	if err != nil {
		t.Fatalf("--help failed: %v", err)
	}
	if strings.Contains(string(out), "source-digest") || !strings.Contains(string(out), "build") {
		t.Fatalf("--help = %q, want build and no source-digest", out)
	}

	// Verify removed subcommand, --check --tool rejection, and unexpected positional arg rejection (exit 2).
	for _, args := range [][]string{
		{"source-digest"},
		{"repo-checks"},
		{"check"},
		{"mise-refresh", "--check", "--tool", "alpha"},
		{"mise-refresh", "unexpected"},
	} {
		cmd := exec.CommandContext(t.Context(), bin, args...)
		cmd.Env = childEnv
		var errBuf bytes.Buffer
		cmd.Stderr = &errBuf
		err := cmd.Run()
		if err == nil || cmd.ProcessState.ExitCode() != 2 {
			t.Fatalf("tasks %v exit = %d (%s), want 2", args, cmd.ProcessState.ExitCode(), errBuf.String())
		}
	}

	// Broken stdout pipe (EPIPE) exits 0 without stderr noise.
	cmd := exec.CommandContext(t.Context(), bin, "--help")
	cmd.Env = childEnv
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	_ = r.Close()
	cmd.Stdout = w
	var pipeErr bytes.Buffer
	cmd.Stderr = &pipeErr
	runErr := cmd.Run()
	_ = w.Close()
	if runErr != nil || pipeErr.Len() != 0 {
		t.Fatalf("EPIPE exit = %v, want 0 (stderr=%q)", runErr, pipeErr.String())
	}
}
