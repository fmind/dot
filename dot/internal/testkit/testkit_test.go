package testkit_test

import (
	"errors"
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

func TestDotBinaryAndRunPropagateGOCOVERDIR(t *testing.T) {
	coverDir := t.TempDir()
	t.Setenv("DOT_TEST_GOCOVERDIR", coverDir)

	dot := testkit.DotBinary(t)
	res := testkit.Run(t, testkit.RunOpts{Env: testkit.BaseEnv(t, t.TempDir())}, dot, "--version")
	if res.ExitCode != 0 || res.Stderr != "" {
		t.Fatalf("instrumented dot --version = (exit=%d, stdout=%q, stderr=%q), want 0/empty stderr", res.ExitCode, res.Stdout, res.Stderr)
	}
	entries, err := os.ReadDir(coverDir)
	if err != nil {
		t.Fatal(err)
	}
	var hasMeta, hasCounters, hasRunDirs bool
	for _, e := range entries {
		switch {
		case strings.HasPrefix(e.Name(), "covmeta."):
			hasMeta = true
		case strings.HasPrefix(e.Name(), "covcounters."):
			hasCounters = true
		case e.IsDir() && strings.HasPrefix(e.Name(), ".run-"):
			hasRunDirs = true
		}
	}
	if !hasMeta || !hasCounters || hasRunDirs {
		t.Fatalf("expected covmeta and covcounters only in %s (meta=%v counters=%v runDirs=%v), got %v",
			coverDir, hasMeta, hasCounters, hasRunDirs, entries)
	}

	t.Run("parallel", func(t *testing.T) {
		for i := range 16 {
			t.Run("p-"+strconv.Itoa(i), func(t *testing.T) {
				t.Parallel()
				r := testkit.Run(t, testkit.RunOpts{Env: testkit.BaseEnv(t, t.TempDir())}, dot, "--version")
				if r.ExitCode != 0 || r.Stderr != "" {
					t.Fatalf("parallel dot --version = (exit=%d, stdout=%q, stderr=%q), want 0/empty stderr", r.ExitCode, r.Stdout, r.Stderr)
				}
			})
		}
	})

	afterEntries, err := os.ReadDir(coverDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range afterEntries {
		if e.IsDir() && strings.HasPrefix(e.Name(), ".run-") {
			t.Fatalf("leftover coverage run directory %s in %s", e.Name(), coverDir)
		}
	}
}

func TestPrepareCoverDirIsolatesAndFlushes(t *testing.T) {
	coverRoot := t.TempDir()
	t.Setenv("DOT_TEST_GOCOVERDIR", coverRoot)

	subDir, flush := testkit.PrepareCoverDir()
	if filepath.Dir(subDir) != coverRoot || !strings.HasPrefix(filepath.Base(subDir), ".run-") {
		t.Fatalf("PrepareCoverDir() = %q, want .run-* subdir under %s", subDir, coverRoot)
	}
	for name, content := range map[string]string{
		"covmeta.abc":     "meta",
		"covcounters.123": "counters",
		"ignore.txt":      "noise",
	} {
		if err := os.WriteFile(filepath.Join(subDir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	flush()
	flush() // idempotent

	if _, err := os.Stat(subDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected subdir %s removed after flush, err=%v", subDir, err)
	}
	entries, err := os.ReadDir(coverRoot)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(entries))
	for _, e := range entries {
		got = append(got, e.Name())
	}
	if len(got) != 2 || got[0] != "covcounters.123" || got[1] != "covmeta.abc" {
		t.Fatalf("coverRoot entries = %v, want [covcounters.123 covmeta.abc]", got)
	}
}
