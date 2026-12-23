package testkit_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/fmind/dot/dot/internal/testkit"
)

func TestMain(m *testing.M) {
	code := m.Run()
	testkit.Cleanup()
	os.Exit(code)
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
	res := testkit.RunPythonScript(t, "skills/finops/scripts/tco_model.py", testkit.RunOpts{
		Env: testkit.BaseEnv(t, t.TempDir()),
	}, "--help")
	if res.ExitCode != 0 {
		t.Fatalf("expected --help exit 0, got %d: %s", res.ExitCode, res.Stderr)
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
			Timeout: 150 * time.Millisecond,
			Env:     []string{"PATH=/usr/bin:/bin", "PIDFILE=" + pidFile},
		}, "sh", "-c", `sleep 5 & echo $! > "$PIDFILE"; wait`)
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
