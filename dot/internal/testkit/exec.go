package testkit

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sync/singleflight"
)

const (
	defaultTimeout   = 30 * time.Second
	terminationGrace = 2 * time.Second
)

// Result captures stdout, stderr, and exit code of a completed subprocess.
type Result struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

// RunOpts configures a subprocess invocation.
type RunOpts struct {
	Dir     string
	Env     []string
	Stdin   string
	Timeout time.Duration
}

func newSubprocessCmd(ctx context.Context, name string, args []string, opts RunOpts, stdout, stderr *bytes.Buffer) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
	}
	cmd.WaitDelay = terminationGrace
	if opts.Dir != "" {
		cmd.Dir = opts.Dir
	}
	if opts.Env != nil {
		cmd.Env = opts.Env
	}
	if opts.Stdin != "" {
		cmd.Stdin = strings.NewReader(opts.Stdin)
	}
	stdout.Reset()
	stderr.Reset()
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	return cmd
}

// Run executes name with args using exec.CommandContext and returns captured output and exit code.
func Run(tb testing.TB, opts RunOpts, name string, args ...string) Result {
	tb.Helper()
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	ctx, cancel := context.WithTimeout(tb.Context(), timeout)
	defer cancel()

	var stdout, stderr bytes.Buffer
	var err error
	for attempt := range 5 {
		cmd := newSubprocessCmd(ctx, name, args, opts, &stdout, &stderr)
		execForkMu.RLock()
		err = cmd.Start()
		execForkMu.RUnlock()
		if err == nil {
			err = cmd.Wait()
		}
		if err == nil {
			return Result{Stdout: stdout.String(), Stderr: stderr.String(), ExitCode: 0}
		}
		if ctx.Err() != nil {
			if cmd.Process != nil {
				_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			}
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				tb.Fatalf("command timed out after %s: %s %v\nstdout: %s\nstderr: %s", timeout, name, args, stdout.String(), stderr.String())
			}
			tb.Fatalf("command canceled: %s %v\nstdout: %s\nstderr: %s", name, args, stdout.String(), stderr.String())
		}
		// Retry transient Linux ETXTBSY caused by concurrent fork() in t.Parallel() tests,
		// including when a shell wrapper fails to exec a freshly written stub.
		base := filepath.Base(name)
		if attempt < 4 && (errors.Is(err, syscall.ETXTBSY) || ((base == "sh" || base == "bash") && strings.Contains(stderr.String(), ": Text file busy"))) {
			time.Sleep(time.Duration(attempt+1) * 10 * time.Millisecond)
			continue
		}
		break
	}
	ee, ok := errors.AsType[*exec.ExitError](err)
	if !ok {
		tb.Fatalf("exec %s %v: %v", name, args, err)
	}
	return Result{
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
		ExitCode: ee.ExitCode(),
	}
}

var (
	nativeCacheMu sync.Mutex
	nativeCache   = make(map[string]nativeLookup)
	nativeGroup   singleflight.Group
)

type nativeLookup struct {
	path string
	ok   bool
}

// NativeBinary resolves a command, unwrapping a mise shim against the snapshotted real environment.
func NativeBinary(name string) (string, bool) {
	nativeCacheMu.Lock()
	if cached, found := nativeCache[name]; found {
		nativeCacheMu.Unlock()
		return cached.path, cached.ok
	}
	nativeCacheMu.Unlock()

	v, _, _ := nativeGroup.Do(name, func() (any, error) {
		res := resolveNativeBinary(name)
		nativeCacheMu.Lock()
		nativeCache[name] = res
		nativeCacheMu.Unlock()
		return res, nil
	})
	res, _ := v.(nativeLookup)
	return res.path, res.ok
}

func resolveNativeBinary(name string) nativeLookup {
	executable, err := exec.LookPath(name)
	if err != nil {
		return nativeLookup{}
	}
	resolved, err := filepath.EvalSymlinks(executable)
	if err != nil {
		resolved = executable
	}
	if name == "mise" || filepath.Base(resolved) != "mise" {
		return nativeLookup{path: executable, ok: true}
	}

	env := EnvMap(os.Environ())
	maps.Copy(env, realEnv)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, resolved, "which", name)
	cmd.Env = MapToEnv(env)
	out, err := cmd.Output()
	if err != nil {
		return nativeLookup{}
	}
	p := strings.TrimSpace(string(out))
	if !filepath.IsAbs(p) {
		return nativeLookup{}
	}
	info, err := os.Stat(p)
	if err != nil || !info.Mode().IsRegular() {
		return nativeLookup{}
	}
	return nativeLookup{path: p, ok: true}
}

// RequireNativeBinary resolves a native binary or fails the test.
func RequireNativeBinary(tb testing.TB, name string) string {
	tb.Helper()
	p, ok := NativeBinary(name)
	if !ok {
		tb.Fatalf("`%s` binary not found; run mise install", name)
	}
	return p
}

// RunChezmoi runs chezmoi against a synthetic source and returns stdout, failing on non-zero exit or stderr.
func RunChezmoi(tb testing.TB, source, configPath, stdin string, env []string, args ...string) string {
	tb.Helper()
	bin := "chezmoi"
	if p, ok := NativeBinary("chezmoi"); ok {
		bin = p
	}
	if configPath == "" {
		configPath = os.DevNull
	}
	cmdArgs := make([]string, 0, len(args)+6)
	cmdArgs = append(cmdArgs, "--source", source, "--config", configPath, "--config-format", "toml")
	cmdArgs = append(cmdArgs, args...)
	res := Run(tb, RunOpts{Env: env, Stdin: stdin}, bin, cmdArgs...)
	if res.ExitCode != 0 || res.Stderr != "" {
		tb.Fatalf("chezmoi failed (exit %d): %s %v\nstdout: %s\nstderr: %s", res.ExitCode, bin, cmdArgs, res.Stdout, res.Stderr)
	}
	return res.Stdout
}
