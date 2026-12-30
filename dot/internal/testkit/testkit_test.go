package testkit_test

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func TestMain(m *testing.M) {
	testkit.RunStubIfRequested(map[string]testkit.StubFunc{
		"echo-name": func(invokedPath string, args []string) int {
			_, _ = os.Stdout.WriteString(filepath.Base(invokedPath) + ":" + strings.Join(args, ","))
			return 7
		},
	})
	defer testkit.Cleanup()
	m.Run()
}

func TestRepoRootAndWorkflows(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	if _, err := os.Stat(filepath.Join(root, "mise.toml")); err != nil {
		t.Fatalf("expected mise.toml at repo root %s: %v", root, err)
	}
	if ver := testkit.CanonicalMiseVersion(t); ver == "" {
		t.Fatal("expected non-empty min_version")
	}
	workflows := testkit.WorkflowPaths(t)
	if len(workflows) < 4 {
		t.Fatalf("expected at least 4 workflows, got %d: %v", len(workflows), workflows)
	}
}

func TestBaseEnvAndCleanGitEnv(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	env := testkit.EnvMap(testkit.BaseEnv(t, home, "CUSTOM_FLAG=yes"))
	if env["HOME"] != home {
		t.Fatalf("HOME = %q, want %q", env["HOME"], home)
	}
	if env["NO_COLOR"] != "1" {
		t.Fatalf("NO_COLOR = %q, want 1", env["NO_COLOR"])
	}
	if env["CUSTOM_FLAG"] != "yes" {
		t.Fatalf("CUSTOM_FLAG = %q, want yes", env["CUSTOM_FLAG"])
	}
	for k := range env {
		if strings.HasPrefix(k, "GIT_") {
			t.Fatalf("expected GIT_* stripped, found %s", k)
		}
	}
	gitEnv := testkit.EnvMap(testkit.CleanGitEnv(home, "/usr/bin:/bin"))
	if gitEnv["GIT_CONFIG_NOSYSTEM"] != "1" || gitEnv["HOME"] != home {
		t.Fatalf("unexpected clean git env: %v", gitEnv)
	}
}

func TestNativeBinaryAndDotBinary(t *testing.T) {
	t.Parallel()
	py := testkit.RequireNativeBinary(t, "python3")
	if !filepath.IsAbs(py) {
		t.Fatalf("python3 path not absolute: %q", py)
	}
	dot := testkit.DotBinary(t)
	if info, err := os.Stat(dot); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("dot binary invalid at %s: %v", dot, err)
	}
}

func TestAcquireHeavy(t *testing.T) {
	t.Parallel()
	// Re-entrant calls from the same testing.TB must not deadlock on the 4-slot semaphore.
	for range 6 {
		testkit.AcquireHeavy(t)
	}
	py := testkit.RequireNativeBinary(t, "python3")
	res := testkit.Run(t, testkit.RunOpts{
		Env: testkit.BaseEnv(t, t.TempDir()),
	}, py, "-I", "-c", "print('ok')")
	if res.ExitCode != 0 || strings.TrimSpace(res.Stdout) != "ok" {
		t.Fatalf("expected python3 probe exit 0 with ok, got %d (%q): %s", res.ExitCode, res.Stdout, res.Stderr)
	}
}

type captureTB struct {
	testing.TB

	failed bool
}

func (c *captureTB) Fatalf(string, ...any) {
	c.failed = true
	runtime.Goexit()
}

func TestRunKillsProcessGroupOnTimeout(t *testing.T) {
	t.Parallel()
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	ftb := &captureTB{TB: t}
	start := time.Now()
	done := make(chan struct{})
	go func() {
		defer close(done)
		testkit.Run(ftb, testkit.RunOpts{
			Timeout: 500 * time.Millisecond,
			Env:     []string{"PATH=/usr/bin:/bin", "PIDFILE=" + pidFile},
		}, "sh", "-c", `sleep 5 & echo $! > "$PIDFILE.tmp" && mv "$PIDFILE.tmp" "$PIDFILE"; wait`)
	}()
	<-done
	elapsed := time.Since(start)
	if !ftb.failed {
		t.Fatal("expected timeout to fail test")
	}
	if elapsed > 2500*time.Millisecond {
		t.Fatalf("Run waited %s for grandchild process instead of killing process group", elapsed)
	}
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("read child pid: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatalf("parse pid %q: %v", raw, err)
	}
	// Allow brief kernel/subreaper reaping after SIGKILL returns.
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid, 0); err != nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	_ = syscall.Kill(pid, syscall.SIGKILL)
	t.Fatalf("grandchild pid %d survived Run timeout", pid)
}

func TestFakeRunnerAndTTYHelpers(t *testing.T) {
	t.Parallel()

	fr := &testkit.FakeRunner{
		NeedTTY: true,
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{Stdout: strings.Join(args, " ")}, nil
		},
		InteractiveFn: func(args []string, _ runner.InteractiveOptions) (int, error) {
			return len(args), nil
		},
	}
	if p, ok := fr.Which("git"); !ok || p != "/usr/bin/git" {
		t.Fatalf("default Which(git) = (%q, %v)", p, ok)
	}
	if !fr.RequiresTTY() {
		t.Fatal("expected RequiresTTY=true")
	}
	res, err := fr.Run(t.Context(), []string{"git", "status"}, runner.RunOptions{Dir: "/tmp"})
	if err != nil || res.Stdout != "git status" {
		t.Fatalf("Run = (%+v, %v)", res, err)
	}
	if code, ierr := fr.Interactive(t.Context(), []string{"gh", "auth"}, runner.InteractiveOptions{}); ierr != nil || code != 2 {
		t.Fatalf("Interactive = (%d, %v)", code, ierr)
	}
	if len(fr.Calls()) != 1 || len(fr.InteractiveCalls()) != 1 {
		t.Fatalf("unexpected recorded calls: run=%v interactive=%v", fr.Calls(), fr.InteractiveCalls())
	}
	fr.ResetCalls()
	if len(fr.Calls()) != 0 || len(fr.InteractiveCalls()) != 0 {
		t.Fatalf("expected ResetCalls to clear slices")
	}

	frBins := &testkit.FakeRunner{Bins: map[string]string{"git": "/custom/git"}}
	if p, ok := frBins.Which("git"); !ok || p != "/custom/git" {
		t.Fatalf("Bins Which(git) = (%q, %v)", p, ok)
	}
	if _, ok := frBins.Which("missing"); ok {
		t.Fatal("expected missing bin not found when Bins is set")
	}

	var tw testkit.TTYBuffer
	if !tw.IsTTY() {
		t.Fatal("expected TTYBuffer.IsTTY() == true")
	}
	tr := testkit.NewTTYReader("hi")
	if !tr.IsTTY() || tr.Len() != 2 {
		t.Fatalf("unexpected TTYReader: tty=%v len=%d", tr.IsTTY(), tr.Len())
	}
}

func TestDotBinaryBuildsAndRuns(t *testing.T) {
	t.Parallel()
	dot := testkit.DotBinary(t)
	res := testkit.Run(t, testkit.RunOpts{Env: testkit.BaseEnv(t, t.TempDir())}, dot, "--version")
	if res.ExitCode != 0 || res.Stderr != "" {
		t.Fatalf("dot --version = (exit=%d, stdout=%q, stderr=%q), want 0/empty stderr", res.ExitCode, res.Stdout, res.Stderr)
	}
}

func TestRunPTYAndStubs(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	// Custom stub preserves invoked symlink name, args, and exit code.
	stub := testkit.WriteStub(t, filepath.Join(dir, "custom-tool"), "echo-name")
	res := testkit.Run(t, testkit.RunOpts{}, stub, "a", "b c")
	if res.ExitCode != 7 || res.Stdout != "custom-tool:a,b c" {
		t.Fatalf("custom stub = %+v, want exit 7 / custom-tool:a,b c", res)
	}

	// Argv recorder captures args and honors exit env var.
	argvOut := filepath.Join(dir, "argv.json")
	argvBin := testkit.WriteArgvRecorder(t, filepath.Join(dir, "rec-argv"), argvOut, "REC_EXIT")
	if r := testkit.Run(t, testkit.RunOpts{Env: []string{"REC_EXIT=3"}}, argvBin, "one", "two words"); r.ExitCode != 3 {
		t.Fatalf("argv recorder exit = %d, want 3 (stderr=%q)", r.ExitCode, r.Stderr)
	}
	rawArgv, err := os.ReadFile(argvOut)
	if err != nil {
		t.Fatal(err)
	}
	var gotArgv []string
	if err := json.Unmarshal(rawArgv, &gotArgv); err != nil || len(gotArgv) != 2 || gotArgv[0] != "one" || gotArgv[1] != "two words" {
		t.Fatalf("argv recorder = (err=%v, got=%v, raw=%q)", err, gotArgv, string(rawArgv))
	}

	// Argv+stdin recorder captures raw stdin verbatim.
	inArgvOut := filepath.Join(dir, "in-argv.json")
	inBytesOut := filepath.Join(dir, "in-bytes")
	inBin := testkit.WriteArgvStdinRecorder(t, filepath.Join(dir, "rec-in"), inArgvOut, inBytesOut, "")
	if r := testkit.Run(t, testkit.RunOpts{Stdin: "line1\nline2 "}, inBin, "flag"); r.ExitCode != 0 {
		t.Fatalf("argv-stdin recorder = %+v", r)
	}
	gotIn, err := os.ReadFile(inBytesOut)
	if err != nil || string(gotIn) != "line1\nline2 " {
		t.Fatalf("stdin recorder = (err=%v, got=%q)", err, string(gotIn))
	}

	// RunPTY attaches a real terminal and normalizes CRLF to LF.
	ptyRes := testkit.RunPTY(t, testkit.PTYOpts{Timeout: 10 * time.Second}, "sh", "-c", "test -t 0 && test -t 1 && printf 'pty\\nok\\n'")
	if ptyRes.ExitCode != 0 || ptyRes.Stdout != "pty\nok\n" {
		t.Fatalf("RunPTY tty probe = %+v, want exit 0 / pty\\nok\\n", ptyRes)
	}
	pipeRes := testkit.RunPTY(t, testkit.PTYOpts{Stdin: "hello", PipeIn: true, Timeout: 10 * time.Second}, "sh", "-c", "test ! -t 0 && test -t 1 && cat")
	if pipeRes.ExitCode != 0 || pipeRes.Stdout != "hello" {
		t.Fatalf("RunPTY piped stdin = %+v, want exit 0 / hello", pipeRes)
	}
}
