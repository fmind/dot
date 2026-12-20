package main_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

func buildDot(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "dot")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-ldflags", "-X github.com/fmind/dot/dot/internal/buildinfo.Version=19.0.0", "-o", bin, ".")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build dot failed: %v\n%s", err, out)
	}
	return bin
}

func TestDotBinaryContracts(t *testing.T) {
	t.Parallel()

	bin := buildDot(t)
	home := t.TempDir()
	env := make([]string, 0, 5)
	env = append(env, "HOME="+home, "PATH="+os.Getenv("PATH"), "NO_COLOR=1", "COLUMNS=80")

	run := func(args ...string) (string, string, int) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), bin, args...)
		cmd.Env = env
		var out, errBuf bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &errBuf
		err := cmd.Run()
		code := 0
		if err != nil {
			if ee, ok := errors.AsType[*exec.ExitError](err); ok {
				code = ee.ExitCode()
			} else {
				t.Fatalf("exec %v: %v", args, err)
			}
		}
		return out.String(), errBuf.String(), code
	}

	out, errOut, code := run("--version")
	if code != 0 || out != "dot version 19.0.0\n" || errOut != "" {
		t.Fatalf("--version = (%q, %q, %d)", out, errOut, code)
	}

	help, _, code := run("--help")
	if code != 0 {
		t.Fatalf("--help exit %d", code)
	}
	for _, sub := range []string{"config", "context", "doctor", "login", "privacy", "pull", "status", "sync", "trust"} {
		if !strings.Contains(help, sub) {
			t.Fatalf("--help missing command %q:\n%s", sub, help)
		}
	}
	for _, sub := range []string{"config", "context", "doctor", "login", "privacy", "pull", "status", "sync", "trust"} {
		subHelp, _, sc := run(sub, "--help")
		if sc != 0 || !strings.Contains(subHelp, "USAGE:") || strings.Contains(subHelp, "\x1b[") {
			t.Fatalf("%s --help = (%d, %q)", sub, sc, subHelp)
		}
	}

	// Config --json works with global flag before or after subcommand.
	cfgJSON, _, code := run("config", "--no-color", "--json")
	if code != 0 {
		t.Fatalf("config --json exit %d", code)
	}
	var cfgDoc map[string]any
	if err := json.Unmarshal([]byte(cfgJSON), &cfgDoc); err != nil || cfgDoc["schema"] != "dot.config/v1" {
		t.Fatalf("unexpected config json: %v %s", err, cfgJSON)
	}

	// Fish completion generation works natively via urfave/cli/v3.
	comp, _, code := run("completion", "fish")
	if code != 0 || !strings.Contains(comp, "complete") {
		t.Fatalf("completion fish = (%d, %q)", code, comp)
	}

	// Unknown flags and conflicting flags exit 2 with empty stdout.
	out, _, code = run("--unknown-flag")
	if code != 2 || out != "" {
		t.Fatalf("--unknown-flag = (%q, %d), want empty/2", out, code)
	}
	out, _, code = run("doctor", "--headroom", "--fix")
	if code != 2 || out != "" {
		t.Fatalf("doctor --headroom --fix = (%q, %d), want empty/2", out, code)
	}

	// Broken stdout pipe (EPIPE) exits 0 without stderr noise.
	cmd := exec.CommandContext(t.Context(), bin, "--help")
	cmd.Env = env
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
	if runErr != nil {
		t.Fatalf("EPIPE exit = %v, want 0 (stderr=%q)", runErr, pipeErr.String())
	}

	// SIGTERM exits 143.
	sigCmd := exec.CommandContext(t.Context(), bin, "doctor", "--deep")
	sigCmd.Env = slices.Concat(env, []string{"PATH=" + t.TempDir()})
	if err := sigCmd.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(15 * time.Millisecond)
	_ = sigCmd.Process.Signal(syscall.SIGTERM)
	waitErr := sigCmd.Wait()
	if waitErr != nil {
		if ee, ok := errors.AsType[*exec.ExitError](waitErr); ok && ee.ExitCode() != 143 && ee.ExitCode() != 1 {
			t.Fatalf("SIGTERM exit = %d, want 143 (or 1 if finished before signal)", ee.ExitCode())
		}
	}
}
