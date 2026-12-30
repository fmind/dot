// Package runner executes bounded subprocesses with parallel fan-out and secret redaction.
package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
)

const (
	terminationGrace      = 2 * time.Second
	defaultMaxStdoutBytes = 64 << 20
	defaultMaxStderrBytes = 4 << 20
)

type limitedBuffer struct {
	buf      bytes.Buffer
	limit    int
	exceeded bool
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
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
	Dir                  string
	Input                string
	Env                  map[string]string
	UnsetEnv             []string
	ExactEnv             bool
	Timeout              time.Duration
	Check                bool
	StopAfterStdoutBytes int
}

// LocalGitDirEnvVars returns Git repository-locator environment variables that
// override -C / Dir when inherited from a parent Git hook or linked worktree,
// while leaving GIT_INDEX_FILE intact for staged pre-commit checks.
func LocalGitDirEnvVars() []string {
	return []string{
		"GIT_DIR",
		"GIT_WORK_TREE",
		"GIT_COMMON_DIR",
		"GIT_OBJECT_DIRECTORY",
		"GIT_ALTERNATE_OBJECT_DIRECTORIES",
		"GIT_PREFIX",
	}
}

// LocalGitEnvVars returns all local Git repository and index override variables
// that should be cleared when invoking git against an explicit target directory.
func LocalGitEnvVars() []string {
	return append(LocalGitDirEnvVars(), "GIT_INDEX_FILE")
}

// InteractiveOptions configures an interactive subprocess execution.
type InteractiveOptions struct {
	Dir      string
	Stdin    io.Reader
	Stdout   io.Writer
	Stderr   io.Writer
	Env      map[string]string
	UnsetEnv []string
	ExactEnv bool
}

// Runner executes external commands with bounded lifetimes and clean teardown.
type Runner interface {
	Which(command string) (string, bool)
	Run(ctx context.Context, args []string, opts RunOptions) (CommandResult, error)
	Interactive(ctx context.Context, args []string, opts InteractiveOptions) (int, error)
	RequiresTTY() bool
}

// OSRunner executes real subprocesses in isolated process groups.
type OSRunner struct {
	// TerminationGrace overrides the delay between SIGTERM and SIGKILL on timeout or cancellation.
	TerminationGrace time.Duration
}

// NewOSRunner returns the default subprocess runner.
func NewOSRunner() OSRunner { return OSRunner{} }

// RequiresTTY reports that real interactive auth flows require a terminal.
func (OSRunner) RequiresTTY() bool { return true }

// Which resolves command on PATH.
func (OSRunner) Which(command string) (string, bool) {
	p, err := exec.LookPath(command)
	if err != nil {
		return "", false
	}
	return p, true
}

func buildEnv(env map[string]string, unset []string, exact bool) []string {
	if exact {
		out := make([]string, 0, len(env))
		for k, v := range env {
			out = append(out, k+"="+v)
		}
		return out
	}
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

func startProcessGroupWatcher(ctx context.Context, pid int, grace time.Duration, onKill func()) (disableOnKill, stop func()) {
	done := make(chan struct{})
	var (
		mu         sync.Mutex
		once       sync.Once
		wg         sync.WaitGroup
		skipOnKill bool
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
				if onKill != nil && !skipOnKill {
					onKill()
				}
				mu.Unlock()
			}
		case <-done:
		}
	})
	disableOnKill = func() {
		mu.Lock()
		skipOnKill = true
		mu.Unlock()
	}
	stop = func() {
		once.Do(func() {
			mu.Lock()
			close(done)
			mu.Unlock()
		})
		wg.Wait()
	}
	return disableOnKill, stop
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
	cmd.Env = buildEnv(opts.Env, opts.UnsetEnv, opts.ExactEnv)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return signalProcessGroup(cmd, syscall.SIGTERM)
	}
	cmd.WaitDelay = grace + 500*time.Millisecond
	if opts.Input != "" {
		cmd.Stdin = strings.NewReader(opts.Input)
	}
	stderr := &limitedBuffer{limit: defaultMaxStderrBytes}
	cmd.Stderr = stderr
	if opts.StopAfterStdoutBytes > 0 {
		return runWithStdoutPrefix(ctx, runCtx, cmd, args[0], grace, stderr, opts)
	}
	stdout := &limitedBuffer{limit: defaultMaxStdoutBytes}
	cmd.Stdout = stdout

	if err := cmd.Start(); err != nil {
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			return CommandResult{}, &errs.TimeoutError{Command: args[0], Err: context.DeadlineExceeded}
		}
		if errors.Is(ctx.Err(), context.Canceled) {
			return CommandResult{}, context.Canceled
		}
		return CommandResult{}, fmt.Errorf("failed to run %s: %w", args[0], err)
	}
	_, stopWatcher := startProcessGroupWatcher(runCtx, cmd.Process.Pid, grace, nil)
	err := cmd.Wait()
	if errors.Is(err, exec.ErrWaitDelay) {
		killProcessGroup(cmd)
	}
	stopWatcher()
	return finalizeRunResult(ctx, runCtx, args[0], stdout.buf.String(), stderr.buf.String(), stdout.exceeded || stderr.exceeded, err, opts.Check)
}

func runWithStdoutPrefix(ctx, runCtx context.Context, cmd *exec.Cmd, name string, grace time.Duration, stderr *limitedBuffer, opts RunOptions) (CommandResult, error) {
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return CommandResult{}, fmt.Errorf("failed to open stdout pipe for %s: %w", name, err)
	}
	if err := cmd.Start(); err != nil {
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			return CommandResult{}, &errs.TimeoutError{Command: name, Err: context.DeadlineExceeded}
		}
		if errors.Is(ctx.Err(), context.Canceled) {
			return CommandResult{}, context.Canceled
		}
		return CommandResult{}, fmt.Errorf("failed to run %s: %w", name, err)
	}
	var closeOnce sync.Once
	closePipe := func() {
		closeOnce.Do(func() { _ = pipe.Close() })
	}
	disablePipeClose, stopWatcher := startProcessGroupWatcher(runCtx, cmd.Process.Pid, grace, closePipe)
	buf := make([]byte, opts.StopAfterStdoutBytes)
	n, readErr := io.ReadFull(pipe, buf)
	if readErr == nil {
		killProcessGroup(cmd)
		stopWatcher()
		_ = cmd.Wait()
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			return CommandResult{}, &errs.TimeoutError{Command: name, Err: context.DeadlineExceeded}
		}
		if errors.Is(ctx.Err(), context.Canceled) {
			return CommandResult{}, context.Canceled
		}
		if stderr.exceeded {
			return CommandResult{}, errors.New(name + ": output exceeded size limit")
		}
		return CommandResult{Stdout: string(buf[:n]), Stderr: stderr.buf.String()}, nil
	}
	if !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) && runCtx.Err() == nil {
		killProcessGroup(cmd)
		stopWatcher()
		_ = cmd.Wait()
		return CommandResult{}, fmt.Errorf("failed to read stdout from %s: %w", name, readErr)
	}
	// Prevent the watcher from closing the pipe concurrently with cmd.Wait while keeping SIGKILL active.
	disablePipeClose()
	waitErr := cmd.Wait()
	if errors.Is(waitErr, exec.ErrWaitDelay) {
		killProcessGroup(cmd)
	}
	stopWatcher()
	return finalizeRunResult(ctx, runCtx, name, string(buf[:n]), stderr.buf.String(), stderr.exceeded, waitErr, opts.Check)
}

func finalizeRunResult(ctx, runCtx context.Context, name, stdoutStr, stderrStr string, exceeded bool, err error, check bool) (CommandResult, error) {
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
		if check {
			return res, errors.New(formatExitFailure(name, res))
		}
		if exceeded {
			return CommandResult{}, errors.New(name + ": output exceeded size limit")
		}
		return res, nil
	}
	return CommandResult{}, fmt.Errorf("failed to run %s: %w", name, err)
}

func formatExitFailure(name string, res CommandResult) string {
	msg := "command failed (" + strconv.Itoa(res.ReturnCode) + "): " + name
	if detail := res.Diagnostic(160); detail != "" {
		return msg + ": " + detail
	}
	return msg
}

// Interactive attaches a subprocess to the caller streams and returns its exit code.
func (r OSRunner) Interactive(ctx context.Context, args []string, opts InteractiveOptions) (int, error) {
	if len(args) == 0 {
		return 1, errors.New("cannot run an empty command")
	}
	grace := r.grace()
	stdin, stdout, stderr := opts.Stdin, opts.Stdout, opts.Stderr
	if stdin == nil {
		stdin = os.Stdin
	}
	if stdout == nil {
		stdout = os.Stdout
	}
	if stderr == nil {
		stderr = os.Stderr
	}
	detached := !report.IsReaderTTY(stdin) && !report.IsTTY(stdout) && !report.IsTTY(stderr)
	//nolint:gosec // G204: central argv-only interactive wrapper with no shell interpolation.
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = opts.Dir
	cmd.Env = buildEnv(opts.Env, opts.UnsetEnv, opts.ExactEnv)
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	cmd.WaitDelay = grace + 500*time.Millisecond
	if detached {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Cancel = func() error {
			return signalProcessGroup(cmd, syscall.SIGTERM)
		}
	} else {
		cmd.Cancel = func() error {
			if cmd.Process == nil {
				return os.ErrProcessDone
			}
			return cmd.Process.Signal(os.Interrupt)
		}
	}
	if err := cmd.Start(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return 1, &errs.TimeoutError{Command: args[0], Err: context.DeadlineExceeded}
		}
		if errors.Is(ctx.Err(), context.Canceled) {
			return 130, context.Canceled
		}
		return 1, fmt.Errorf("failed to run %s: %w", args[0], err)
	}
	var stopWatcher func()
	if detached {
		_, stopWatcher = startProcessGroupWatcher(ctx, cmd.Process.Pid, grace, nil)
	}
	err := cmd.Wait()
	if detached && errors.Is(err, exec.ErrWaitDelay) {
		killProcessGroup(cmd)
	}
	if stopWatcher != nil {
		stopWatcher()
	}
	if err == nil {
		return 0, nil
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return 1, &errs.TimeoutError{Command: args[0], Err: context.DeadlineExceeded}
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		return 130, context.Canceled
	}
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		return exitErr.ExitCode(), nil
	}
	return 1, fmt.Errorf("failed to run %s: %w", args[0], err)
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
