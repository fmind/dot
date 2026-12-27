package testkit

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sync/singleflight"
)

// DefaultTimeout bounds subprocess execution inside tests so a hung tool fails fast.
const (
	DefaultTimeout   = 30 * time.Second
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

func hasEnvKey(env []string, key string) bool {
	prefix := key + "="
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			return true
		}
	}
	return false
}

// PrepareCoverDir isolates one subprocess invocation in a private subdir under DOT_TEST_GOCOVERDIR
// so parallel instrumented binaries never race Go's PID-less tmp.covmeta.<hash><UnixNano> path.
// Call the returned flush function after the subprocess exits to promote covmeta/covcounters files.
func PrepareCoverDir() (string, func()) {
	root := strings.TrimSpace(os.Getenv("DOT_TEST_GOCOVERDIR"))
	if root == "" {
		return "", func() {}
	}
	//nolint:gosec // G703: DOT_TEST_GOCOVERDIR is controlled by the test harness.
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return root, func() {}
	}
	subDir, err := os.MkdirTemp(root, ".run-*")
	if err != nil {
		return root, func() {}
	}
	var once sync.Once
	flush := func() {
		once.Do(func() {
			//nolint:gosec // G703: subDir is created via os.MkdirTemp under the harness cover dir.
			defer func() { _ = os.RemoveAll(subDir) }()
			entries, err := os.ReadDir(subDir)
			if err != nil {
				return
			}
			for _, e := range entries {
				if e.IsDir() {
					continue
				}
				name := e.Name()
				if strings.HasPrefix(name, "covmeta.") || strings.HasPrefix(name, "covcounters.") {
					//nolint:gosec // G703: promotes Go covmeta/covcounters files within the harness cover dir.
					_ = os.Rename(filepath.Join(subDir, name), filepath.Join(root, name))
				}
			}
		})
	}
	return subDir, flush
}

func newSubprocessCmd(ctx context.Context, name string, args []string, opts RunOpts, coverDir string, stdout, stderr *bytes.Buffer) *exec.Cmd {
	//nolint:gosec // G204: test harness intentionally runs requested commands.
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
	if coverDir != "" {
		if opts.Env == nil {
			cmd.Env = EnvWith(os.Environ(), "GOCOVERDIR="+coverDir)
		} else if !hasEnvKey(opts.Env, "GOCOVERDIR") {
			cmd.Env = append(slices.Clone(opts.Env), "GOCOVERDIR="+coverDir)
		}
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
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(tb.Context(), timeout)
	defer cancel()

	var coverDir string
	if !hasEnvKey(opts.Env, "GOCOVERDIR") {
		var flushCover func()
		coverDir, flushCover = PrepareCoverDir()
		defer flushCover()
	}

	var stdout, stderr bytes.Buffer
	var err error
	for attempt := range 5 {
		cmd := newSubprocessCmd(ctx, name, args, opts, coverDir, &stdout, &stderr)
		err = cmd.Run()
		if err == nil {
			return Result{Stdout: stdout.String(), Stderr: stderr.String(), ExitCode: 0}
		}
		if ctx.Err() != nil {
			if cmd.Process != nil {
				_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			}
			tb.Fatalf("command timed out after %s: %s %v\nstdout: %s\nstderr: %s", timeout, name, args, stdout.String(), stderr.String())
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

// RunPythonScript executes a standalone Python script under `python3 -I`.
func RunPythonScript(tb testing.TB, scriptPath string, opts RunOpts, args ...string) Result {
	tb.Helper()
	if !filepath.IsAbs(scriptPath) {
		scriptPath = filepath.Join(RepoRoot(tb), scriptPath)
	}
	py := RequireNativeBinary(tb, "python3")
	fullArgs := make([]string, 0, len(args)+2)
	fullArgs = append(fullArgs, "-I", scriptPath)
	fullArgs = append(fullArgs, args...)
	return Run(tb, opts, py, fullArgs...)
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

	//nolint:gosec // G204: unwrapping a mise shim discovered on PATH.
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
