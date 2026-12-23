package main_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/fmind/dot/dot/internal/buildinfo"
)

func buildWithSecret(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "with-secret")
	build := exec.CommandContext(t.Context(), "go", "build", "-ldflags", "-X "+buildinfo.VersionTarget+"=19.0.0", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build with-secret failed: %v\n%s", err, out)
	}
	return bin
}

func TestWithSecretBinary(t *testing.T) {
	t.Parallel()

	bin := buildWithSecret(t)

	home := t.TempDir()
	secDir := filepath.Join(home, ".config/dot/secrets")
	if err := os.MkdirAll(secDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(secDir, "DEMO_SECRET"), []byte("topsecret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "NO_COLOR=1"}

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
				t.Fatal(err)
			}
		}
		return out.String(), errBuf.String(), code
	}

	out, _, code := run("--version")
	if code != 0 || out != "with-secret version 19.0.0\n" {
		t.Fatalf("--version = (%q, %d)", out, code)
	}

	out, _, code = run("--list", "--json")
	if code != 0 {
		t.Fatalf("--list --json exit %d", code)
	}
	var listDoc struct {
		Mode   string `json:"mode"`
		Passed bool   `json:"passed"`
	}
	if err := json.Unmarshal([]byte(out), &listDoc); err != nil || listDoc.Mode != "list" || !listDoc.Passed {
		t.Fatalf("unexpected --list --json: %v %s", err, out)
	}

	out, _, code = run("--check", "--json", "DEMO_SECRET")
	if code != 0 || !strings.Contains(out, `"source":"file"`) {
		t.Fatalf("--check --json = (%q, %d)", out, code)
	}
	out, _, code = run("--check", "--", "DEMO_SECRET")
	if code != 0 || !strings.Contains(out, "DEMO_SECRET") {
		t.Fatalf("--check -- DEMO_SECRET = (%q, %d)", out, code)
	}

	_, errOut, code := run("--check", "UV_PUBLISH_TOKEN")
	if code != 2 || !strings.Contains(errOut, "Trusted Publishing") {
		t.Fatalf("UV_PUBLISH_TOKEN = (%q, %d)", errOut, code)
	}

	out, _, code = run("DEMO_SECRET", "--", "sh", "-c", `printf '%s' "$DEMO_SECRET"`)
	if code != 0 || out != "topsecret" {
		t.Fatalf("exec = (%q, %d)", out, code)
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
	if runErr != nil || pipeErr.Len() != 0 {
		t.Fatalf("EPIPE exit = %v (stderr=%q), want nil/empty", runErr, pipeErr.String())
	}

	// SIGTERM and SIGINT terminate exec'd child cleanly with matching signal.
	for _, sig := range []os.Signal{os.Interrupt, syscall.SIGTERM} {
		marker := filepath.Join(t.TempDir(), "ready")
		sigCmd := exec.CommandContext(t.Context(), bin, "DEMO_SECRET", "--", "sh", "-c", "echo ok > "+marker+"; exec sleep 10")
		sigCmd.Env = env
		if err := sigCmd.Start(); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if _, err := os.Stat(marker); err == nil {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if _, err := os.Stat(marker); err != nil {
			_ = sigCmd.Process.Kill()
			t.Fatalf("exec child never started for %v", sig)
		}
		if err := sigCmd.Process.Signal(sig); err != nil {
			t.Fatal(err)
		}
		_ = sigCmd.Wait()
		ws, ok := sigCmd.ProcessState.Sys().(syscall.WaitStatus)
		if !ok || !ws.Signaled() || ws.Signal() != sig {
			t.Fatalf("signal %v: wait status = %v, want signaled(%v)", sig, sigCmd.ProcessState, sig)
		}
	}
}
