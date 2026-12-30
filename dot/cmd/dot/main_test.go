package main_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/fmind/dot/dot/internal/testkit"
)

func TestMain(m *testing.M) {
	defer testkit.Cleanup()
	m.Run()
}

func buildDot(t *testing.T) string {
	t.Helper()
	return testkit.DotBinary(t)
}

func TestDotBinaryContracts(t *testing.T) {
	t.Parallel()

	bin := buildDot(t)
	home := t.TempDir()
	env := []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "NO_COLOR=1", "COLUMNS=80"}

	run := func(args ...string) (string, string, int) {
		t.Helper()
		res := testkit.Run(t, testkit.RunOpts{Env: env}, bin, args...)
		return res.Stdout, res.Stderr, res.ExitCode
	}

	out, errOut, code := run("--version")
	if code != 0 || !strings.HasPrefix(out, "dot version ") || errOut != "" {
		t.Fatalf("--version = (%q, %q, %d)", out, errOut, code)
	}

	help, _, code := run("--help")
	if code != 0 {
		t.Fatalf("--help exit %d", code)
	}
	for _, sub := range []string{"check", "config", "context", "doctor", "gws", "harness", "login", "privacy", "pull", "review", "status", "trust"} {
		if !strings.Contains(help, sub) {
			t.Fatalf("--help missing command %q:\n%s", sub, help)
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
	overrideRes := testkit.Run(t, testkit.RunOpts{
		Env: slices.Concat(env, []string{"DOT_CONFIG_PATH=" + filepath.Join(t.TempDir(), "missing.yaml")}),
	}, bin, "--config", overrideCfg, "config", "--no-color", "--json")
	if overrideRes.ExitCode != 0 {
		t.Fatalf("root --config override failed (%d): %s", overrideRes.ExitCode, overrideRes.Stderr)
	}
	var overrideDoc map[string]any
	if err := json.Unmarshal([]byte(overrideRes.Stdout), &overrideDoc); err != nil || overrideDoc["path"] != overrideCfg {
		t.Fatalf("root --config did not beat DOT_CONFIG_PATH: %v %s", err, overrideRes.Stdout)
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
	out, errOut, code = run("-c", "/nonexistent/dot.yaml", "harness", "nonexistent")
	if code != 2 || out != "" || !strings.Contains(errOut, "--config is not supported") {
		t.Fatalf("-c harness nonexistent = (%q, %q, %d), want --config usage error/2", out, errOut, code)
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
	readyFIFO := filepath.Join(stubDir, "started.fifo")
	if err := syscall.Mkfifo(readyFIFO, 0o600); err != nil {
		t.Fatal(err)
	}
	fifo, err := os.OpenFile(readyFIFO, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = fifo.Close() }()
	stub := filepath.Join(stubDir, "mise")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nprintf ok > "+readyFIFO+"\nexec sleep 10\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	sigCmd := exec.CommandContext(t.Context(), bin, "doctor", "--deep")
	sigCmd.Env = slices.Concat(env, []string{"PATH=" + stubDir + ":/usr/bin:/bin"})
	if err := sigCmd.Start(); err != nil {
		t.Fatal(err)
	}
	readDone := make(chan error, 1)
	go func() {
		var ready [2]byte
		_, rerr := io.ReadFull(fifo, ready[:])
		readDone <- rerr
	}()
	select {
	case rerr := <-readDone:
		if rerr != nil {
			_ = sigCmd.Process.Kill()
			_ = sigCmd.Wait()
			t.Fatalf("blocking stub never started: %v", rerr)
		}
	case <-time.After(5 * time.Second):
		_ = fifo.Close()
		_ = sigCmd.Process.Kill()
		_ = sigCmd.Wait()
		t.Fatal("blocking stub never started: timed out waiting for fifo")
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
	_ = testkit.Run(t, testkit.RunOpts{
		Env: []string{
			"HOME=" + tmp,
			"PATH=" + stubDir + ":/usr/bin:/bin",
			"NO_COLOR=1",
			"RAN_MARKER=" + ran,
			"SIG_MARKER=" + marker,
		},
	}, bin, "status", repoDir)
	if _, err := os.Stat(ran); err != nil {
		t.Fatalf("git stub never ran: %v", err)
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("dot leaked SIGPIPE=SIG_IGN to child git subprocess (err=%v)", err)
	}
}
