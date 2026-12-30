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
	for _, sub := range []string{"check", "config", "context", "doctor", "harness", "login", "privacy", "pull", "review", "secret", "status", "sync", "tool", "trust"} {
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
	if err := fifo.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	var ready [2]byte
	if _, err := io.ReadFull(fifo, ready[:]); err != nil {
		_ = sigCmd.Process.Kill()
		_ = sigCmd.Wait()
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

func TestDotSecretBinaryContracts(t *testing.T) {
	t.Parallel()

	bin := buildDot(t)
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
		res := testkit.Run(t, testkit.RunOpts{Env: env}, bin, append([]string{"secret"}, args...)...)
		return res.Stdout, res.Stderr, res.ExitCode
	}

	out, _, code := run("list", "--json")
	if code != 0 {
		t.Fatalf("list --json exit %d", code)
	}
	var listDoc struct {
		Mode   string `json:"mode"`
		Passed bool   `json:"passed"`
	}
	if err := json.Unmarshal([]byte(out), &listDoc); err != nil || listDoc.Mode != "list" || !listDoc.Passed {
		t.Fatalf("unexpected list --json: %v %s", err, out)
	}

	out, _, code = run("check", "--json", "DEMO_SECRET")
	if code != 0 || !strings.Contains(out, `"source":"file"`) {
		t.Fatalf("check --json = (%q, %d)", out, code)
	}
	out, _, code = run("check", "--", "DEMO_SECRET")
	if code != 0 || !strings.Contains(out, "DEMO_SECRET") {
		t.Fatalf("check -- DEMO_SECRET = (%q, %d)", out, code)
	}

	_, errOut, code := run("exec", "DEMO_SECRET", "sh", "-c", "true")
	if code != 2 || !strings.Contains(errOut, "--") {
		t.Fatalf("exec without -- = (%q, %d), want exit 2", errOut, code)
	}

	out, _, code = run("exec", "DEMO_SECRET", "--", "sh", "-c", `printf '%s' "$DEMO_SECRET"`)
	if code != 0 || out != "topsecret" {
		t.Fatalf("exec = (%q, %d)", out, code)
	}

	// Child flags (including -c and --) pass through cleanly after the separator.
	out, _, code = run("exec", "DEMO_SECRET", "--", "sh", "-c", `printf '%s' "$1"`, "--", "-n")
	if code != 0 || out != "-n" {
		t.Fatalf("exec child flags = (%q, %d)", out, code)
	}

	// Multi-secret exec injects multiple secrets before "--", and delete removes one cleanly.
	if err := os.WriteFile(filepath.Join(secDir, "OTHER_SECRET"), []byte("second\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, _, code = run("exec", "DEMO_SECRET", "OTHER_SECRET", "--", "sh", "-c", `printf '%s:%s' "$DEMO_SECRET" "$OTHER_SECRET"`)
	if code != 0 || out != "topsecret:second" {
		t.Fatalf("multi-secret exec = (%q, %d)", out, code)
	}
	out, _, code = run("delete", "--json", "OTHER_SECRET")
	if code != 0 || !strings.Contains(out, `"mode":"delete"`) || !strings.Contains(out, `"OTHER_SECRET"`) {
		t.Fatalf("delete --json = (%q, %d)", out, code)
	}
	if _, err := os.Stat(filepath.Join(secDir, "OTHER_SECRET")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected OTHER_SECRET to be deleted, stat err = %v", err)
	}

	// SIGTERM and SIGINT terminate exec'd child cleanly with matching signal.
	for _, sig := range []os.Signal{os.Interrupt, syscall.SIGTERM} {
		readyFIFO := filepath.Join(t.TempDir(), "ready.fifo")
		if err := syscall.Mkfifo(readyFIFO, 0o600); err != nil {
			t.Fatal(err)
		}
		fifo, err := os.OpenFile(readyFIFO, os.O_RDWR, 0)
		if err != nil {
			t.Fatal(err)
		}
		sigCmd := exec.CommandContext(t.Context(), bin, "secret", "exec", "DEMO_SECRET", "--", "sh", "-c", "printf ok > "+readyFIFO+"; exec sleep 10")
		sigCmd.Env = env
		if err := sigCmd.Start(); err != nil {
			_ = fifo.Close()
			t.Fatal(err)
		}
		if err := fifo.SetReadDeadline(time.Now().Add(15 * time.Second)); err != nil {
			_ = fifo.Close()
			t.Fatal(err)
		}
		var ready [2]byte
		if _, err := io.ReadFull(fifo, ready[:]); err != nil {
			_ = fifo.Close()
			_ = sigCmd.Process.Kill()
			_ = sigCmd.Wait()
			t.Fatalf("exec child never started for %v: %v", sig, err)
		}
		_ = fifo.Close()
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
