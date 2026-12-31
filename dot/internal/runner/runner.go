// Package runner executes bounded subprocesses with parallel fan-out and secret redaction.
package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/fmind/dot/dot/internal/errs"
)

const (
	terminationGrace      = 2 * time.Second
	defaultMaxStdoutBytes = 64 << 20
	defaultMaxStderrBytes = 4 << 20
)

type limitedBuffer struct {
	mu       sync.Mutex
	buf      bytes.Buffer
	limit    int
	exceeded bool
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.limit <= 0 {
		return l.buf.Write(p)
	}
	rem := l.limit - l.buf.Len()
	if rem > 0 {
		if len(p) <= rem {
			_, _ = l.buf.Write(p)
			return len(p), nil
		}
		_, _ = l.buf.Write(p[:rem])
	}
	l.exceeded = true
	return len(p), nil
}

func (l *limitedBuffer) snapshot() (string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String(), l.exceeded
}

// CommandResult stores captured output and exit code from a completed subprocess.
type CommandResult struct {
	Stdout     string
	Stderr     string
	ReturnCode int
}

// Diagnostic returns the first sanitized diagnostic line from Stderr, falling back to Stdout.
func (r CommandResult) Diagnostic(limit int) string {
	if detail := DiagnosticLine(r.Stderr, limit); detail != "" {
		return detail
	}
	return DiagnosticLine(r.Stdout, limit)
}

// RunOptions configures a non-interactive subprocess execution.
type RunOptions struct {
	Dir      string
	Input    string
	Env      map[string]string
	UnsetEnv []string
	Timeout  time.Duration
}

// LocalGitDirEnvVars returns Git repository-locator environment variables that
// override -C / Dir when inherited from a parent Git hook or linked worktree,
// while leaving GIT_INDEX_FILE intact for staged pre-commit checks.
func LocalGitDirEnvVars() []string {
	return []string{
		"GIT_ALTERNATE_OBJECT_DIRECTORIES",
		"GIT_COMMON_DIR",
		"GIT_DIR",
		"GIT_OBJECT_DIRECTORY",
		"GIT_PREFIX",
		"GIT_WORK_TREE",
	}
}

// LocalGitEnvVars returns all local Git repository and index override variables
// that should be cleared when invoking git against an explicit target directory.
func LocalGitEnvVars() []string {
	return append(LocalGitDirEnvVars(), "GIT_INDEX_FILE")
}

// Runner executes external commands with bounded lifetimes and clean teardown.
type Runner interface {
	Which(command string) (string, bool)
	Run(ctx context.Context, args []string, opts RunOptions) (CommandResult, error)
}

// OSRunner executes real subprocesses in isolated process groups.
type OSRunner struct {
	// TerminationGrace overrides the delay between SIGTERM and SIGKILL on timeout or cancellation.
	TerminationGrace time.Duration
}

// NewOSRunner returns the default subprocess runner.
func NewOSRunner() OSRunner { return OSRunner{} }

// Which resolves command on PATH.
func (OSRunner) Which(command string) (string, bool) {
	p, err := exec.LookPath(command)
	if err != nil {
		return "", false
	}
	return p, true
}

func buildEnv(env map[string]string, unset []string) []string {
	if len(env) == 0 && len(unset) == 0 {
		return nil
	}
	sysEnv := os.Environ()
	kv := make(map[string]string, len(sysEnv)+len(env))
	for _, entry := range sysEnv {
		if k, v, ok := strings.Cut(entry, "="); ok {
			kv[k] = v
		}
	}
	for _, k := range unset {
		delete(kv, k)
	}
	maps.Copy(kv, env)
	out := make([]string, 0, len(kv))
	for k, v := range kv {
		out = append(out, k+"="+v)
	}
	return out
}

func killProcessGroup(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}

func startProcessGroupWatcher(ctx context.Context, pid int, grace time.Duration) func() {
	done := make(chan struct{})
	var (
		mu   sync.Mutex
		once sync.Once
		wg   sync.WaitGroup
	)
	wg.Go(func() {
		select {
		case <-ctx.Done():
			timer := time.NewTimer(grace)
			defer timer.Stop()
			select {
			case <-done:
			case <-timer.C:
				mu.Lock()
				select {
				case <-done:
					mu.Unlock()
					return
				default:
				}
				_ = syscall.Kill(-pid, syscall.SIGKILL)
				mu.Unlock()
			}
		case <-done:
		}
	})
	return func() {
		once.Do(func() {
			mu.Lock()
			close(done)
			mu.Unlock()
		})
		wg.Wait()
	}
}

func signalProcessGroup(cmd *exec.Cmd, sig syscall.Signal) error {
	if cmd.Process == nil {
		return os.ErrProcessDone
	}
	err := syscall.Kill(-cmd.Process.Pid, sig)
	if errors.Is(err, syscall.ESRCH) {
		return os.ErrProcessDone
	}
	return err
}

// Run executes an argv-only command in its own process group with timeout and cleanup.
func (r OSRunner) Run(ctx context.Context, args []string, opts RunOptions) (CommandResult, error) {
	if len(args) == 0 {
		return CommandResult{}, errors.New("cannot run an empty command")
	}
	grace := r.grace()
	runCtx := ctx
	var cancel context.CancelFunc
	if opts.Timeout > 0 {
		runCtx, cancel = context.WithTimeout(ctx, opts.Timeout)
		defer cancel()
	}
	//nolint:gosec // G204: central argv-only subprocess wrapper with no shell interpolation.
	cmd := exec.CommandContext(runCtx, args[0], args[1:]...)
	cmd.Dir = opts.Dir
	cmd.Env = buildEnv(opts.Env, opts.UnsetEnv)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return signalProcessGroup(cmd, syscall.SIGTERM)
	}
	cmd.WaitDelay = grace + 500*time.Millisecond
	if opts.Input != "" {
		cmd.Stdin = strings.NewReader(opts.Input)
	}
	stderr := &limitedBuffer{limit: defaultMaxStderrBytes}
	stdout := &limitedBuffer{limit: defaultMaxStdoutBytes}
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	if err := cmd.Start(); err != nil {
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			return CommandResult{}, &errs.TimeoutError{Command: args[0], Err: context.DeadlineExceeded}
		}
		if errors.Is(ctx.Err(), context.Canceled) {
			return CommandResult{}, context.Canceled
		}
		return CommandResult{}, fmt.Errorf("failed to run %s: %w", args[0], err)
	}
	stopWatcher := startProcessGroupWatcher(runCtx, cmd.Process.Pid, grace)
	err := cmd.Wait()
	if errors.Is(err, exec.ErrWaitDelay) {
		killProcessGroup(cmd)
	}
	stopWatcher()
	var stdoutStr, stderrStr string
	var exceeded bool
	if !errors.Is(err, exec.ErrWaitDelay) && runCtx.Err() == nil && ctx.Err() == nil {
		var outEx, errEx bool
		stdoutStr, outEx = stdout.snapshot()
		stderrStr, errEx = stderr.snapshot()
		exceeded = outEx || errEx
	}
	return finalizeRunResult(ctx, runCtx, args[0], stdoutStr, stderrStr, exceeded, err)
}

func finalizeRunResult(ctx, runCtx context.Context, name, stdoutStr, stderrStr string, exceeded bool, err error) (CommandResult, error) {
	res := CommandResult{Stdout: stdoutStr, Stderr: stderrStr}
	if err == nil {
		if exceeded {
			return CommandResult{}, errors.New(name + ": output exceeded size limit")
		}
		return res, nil
	}
	if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		return CommandResult{}, &errs.TimeoutError{Command: name, Err: context.DeadlineExceeded}
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		return CommandResult{}, context.Canceled
	}
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		res.ReturnCode = exitErr.ExitCode()
		if exceeded {
			return CommandResult{}, errors.New(name + ": output exceeded size limit")
		}
		return res, nil
	}
	return CommandResult{}, fmt.Errorf("failed to run %s: %w", name, err)
}

func (r OSRunner) grace() time.Duration {
	if r.TerminationGrace > 0 {
		return r.TerminationGrace
	}
	return terminationGrace
}

// RunParallel executes fn over items with bounded concurrency, preserving input order.
func RunParallel[T, R any](ctx context.Context, limit int, items []T, fn func(context.Context, T) (R, error)) ([]R, error) {
	if limit < 1 {
		return nil, errors.New("workers must be at least 1")
	}
	results := make([]R, len(items))
	if len(items) == 0 {
		return results, nil
	}
	if len(items) == 1 {
		r, err := fn(ctx, items[0])
		if err != nil {
			return nil, err
		}
		results[0] = r
		return results, nil
	}
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(min(limit, len(items)))
	for i, item := range items {
		g.Go(func() error {
			r, err := fn(gctx, item)
			if err != nil {
				return err
			}
			results[i] = r
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	return results, nil
}

// CanceledErr returns ctx.Err() or context.Canceled when cancellation caused failure, or nil otherwise.
func CanceledErr(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, context.Canceled) {
		return err
	}
	return nil
}
