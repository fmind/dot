package main_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/fmind/dot/dot/internal/buildinfo"
)

var (
	sharedDotOnce sync.Once
	sharedDotDir  string
	sharedDotBin  string
	errSharedDot  error
)

func TestMain(m *testing.M) {
	code := m.Run()
	if sharedDotDir != "" {
		_ = os.RemoveAll(sharedDotDir)
	}
	os.Exit(code)
}

func buildDot(t *testing.T) string {
	t.Helper()
	sharedDotOnce.Do(func() {
		//nolint:usetesting // Shared across parallel tests via sync.Once; cleaned up in TestMain.
		dir, err := os.MkdirTemp("", "dot-cmd-test-*")
		if err != nil {
			errSharedDot = err
			return
		}
		sharedDotDir = dir
		bin := filepath.Join(dir, "dot")
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, "go", "build", "-ldflags", "-X "+buildinfo.VersionTarget+"=19.0.0", "-o", bin, ".")
		if out, err := cmd.CombinedOutput(); err != nil {
			errSharedDot = fmt.Errorf("go build dot failed: %w\n%s", err, out)
			return
		}
		sharedDotBin = bin
	})
	if errSharedDot != nil {
		t.Fatal(errSharedDot)
	}
	return sharedDotBin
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
	for _, sub := range []string{"check", "config", "context", "doctor", "login", "privacy", "pull", "status", "sync", "trust"} {
		if !strings.Contains(help, sub) {
			t.Fatalf("--help missing command %q:\n%s", sub, help)
		}
	}
	for _, sub := range []string{"check", "config", "context", "doctor", "login", "privacy", "pull", "status", "sync", "trust"} {
		subHelp, _, sc := run(sub, "--help")
		if sc != 0 || !strings.Contains(subHelp, "USAGE:") || strings.Contains(subHelp, "\x1b[") {
			t.Fatalf("%s --help = (%d, %q)", sub, sc, subHelp)
		}
	}

	// Config --json works with global flag before or after subcommand, and root --config beats DOT_CONFIG_PATH.
	cfgJSON, _, code := run("config", "--no-color", "--json")
	if code != 0 {
		t.Fatalf("config --json exit %d", code)
	}
	var cfgDoc map[string]any
	if err := json.Unmarshal([]byte(cfgJSON), &cfgDoc); err != nil || cfgDoc["source"] != "defaults" {
		t.Fatalf("unexpected config json: %v %s", err, cfgJSON)
	}
	overrideCfg := filepath.Join(t.TempDir(), "dot.yaml")
	if err := os.WriteFile(overrideCfg, []byte("privacy:\n  allowed_tokens: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	overrideCmd := exec.CommandContext(t.Context(), bin, "--config", overrideCfg, "config", "--no-color", "--json")
	overrideCmd.Env = slices.Concat(env, []string{"DOT_CONFIG_PATH=" + filepath.Join(t.TempDir(), "missing.yaml")})
	overrideOut, err := overrideCmd.Output()
	if err != nil {
		t.Fatalf("root --config override failed: %v", err)
	}
	var overrideDoc map[string]any
	if err := json.Unmarshal(overrideOut, &overrideDoc); err != nil || overrideDoc["path"] != overrideCfg {
		t.Fatalf("root --config did not beat DOT_CONFIG_PATH: %v %s", err, overrideOut)
	}

	// Fish completion generation works natively via urfave/cli/v3.
	comp, _, code := run("completion", "fish")
	if code != 0 || !strings.Contains(comp, "complete") {
		t.Fatalf("completion fish = (%d, %q)", code, comp)
	}

	// Unknown flags, conflicting flags, unknown provider, and unknown subcommand exit 2 with empty stdout.
	out, _, code = run("--unknown-flag")
	if code != 2 || out != "" {
		t.Fatalf("--unknown-flag = (%q, %d), want empty/2", out, code)
	}
	out, _, code = run("doctor", "--headroom", "--fix")
	if code != 2 || out != "" {
		t.Fatalf("doctor --headroom --fix = (%q, %d), want empty/2", out, code)
	}
	out, _, code = run("login", "bogus")
	if code != 2 || out != "" {
		t.Fatalf("login bogus = (%q, %d), want empty/2", out, code)
	}
	out, _, code = run("nonexistent")
	if code != 2 || out != "" {
		t.Fatalf("nonexistent = (%q, %d), want empty/2", out, code)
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

	// Deterministic SIGTERM exits 143 using a blocking PATH stub.
	stubDir := t.TempDir()
	marker := filepath.Join(stubDir, "started")
	stub := filepath.Join(stubDir, "mise")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\necho ok > "+marker+"\nexec sleep 10\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	sigCmd := exec.CommandContext(t.Context(), bin, "doctor", "--deep")
	sigCmd.Env = slices.Concat(env, []string{"PATH=" + stubDir + ":/usr/bin:/bin"})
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
		t.Fatalf("blocking stub never started: %v", err)
	}
	if err := sigCmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	waitErr := sigCmd.Wait()
	ee, ok := errors.AsType[*exec.ExitError](waitErr)
	if !ok || ee.ExitCode() != 143 {
		t.Fatalf("SIGTERM exit = %v, want 143", waitErr)
	}
}

func TestDotDoesNotLeakSIGPIPEIgnoreToSubprocesses(t *testing.T) {
	t.Parallel()

	bin := buildDot(t)
	tmp := t.TempDir()
	repoDir := filepath.Join(tmp, "repo")
	if err := os.MkdirAll(filepath.Join(repoDir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	stubDir := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(stubDir, 0o755); err != nil {
		t.Fatal(err)
	}
	ran := filepath.Join(tmp, "git-ran")
	marker := filepath.Join(tmp, "sigpipe-ignored")
	gitStub := "#!/bin/sh\necho ran > \"$RAN_MARKER\"\nsh -c 'kill -PIPE $$'\nif [ \"$?\" -eq 0 ]; then\n  echo SIG_IGN > \"$SIG_MARKER\"\nfi\nexit 1\n"
	if err := os.WriteFile(filepath.Join(stubDir, "git"), []byte(gitStub), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), bin, "status", repoDir)
	cmd.Env = []string{
		"HOME=" + tmp,
		"PATH=" + stubDir + ":/usr/bin:/bin",
		"NO_COLOR=1",
		"RAN_MARKER=" + ran,
		"SIG_MARKER=" + marker,
	}
	_ = cmd.Run()
	if _, err := os.Stat(ran); err != nil {
		t.Fatalf("git stub never ran: %v", err)
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("dot leaked SIGPIPE=SIG_IGN to child git subprocess (err=%v)", err)
	}
}
