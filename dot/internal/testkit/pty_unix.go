//go:build linux || darwin

package testkit

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

// PTYOpts configures RunPTY execution against a pseudoterminal.
type PTYOpts struct {
	Dir     string
	Env     []string
	Stdin   string
	PipeIn  bool
	Timeout time.Duration
}

// RunPTY runs name with args attached to a pseudoterminal on stdout/stderr (and stdin unless PipeIn or Stdin is set).
// Output has CRLF normalized to LF.
func RunPTY(tb testing.TB, opts PTYOpts, name string, args ...string) Result {
	tb.Helper()
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	master, slave, err := openPTY()
	if err != nil {
		tb.Fatalf("openPTY: %v", err)
	}
	defer func() { _ = master.Close() }()

	ctx, cancel := context.WithTimeout(tb.Context(), timeout)
	defer cancel()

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
	if opts.PipeIn || opts.Stdin != "" {
		cmd.Stdin = strings.NewReader(opts.Stdin)
	} else {
		cmd.Stdin = slave
	}
	cmd.Stdout = slave
	cmd.Stderr = slave

	if err := cmd.Start(); err != nil {
		_ = slave.Close()
		tb.Fatalf("start %s %v: %v", name, args, err)
	}
	_ = slave.Close()

	// Drain master concurrently with Wait so large output cannot fill the PTY buffer.
	outCh := make(chan []byte, 1)
	go func() {
		var buf bytes.Buffer
		tmp := make([]byte, 4096)
		for {
			n, rerr := master.Read(tmp)
			if n > 0 {
				buf.Write(tmp[:n])
			}
			if rerr != nil {
				// Linux returns EIO on the master after the last slave fd closes.
				if errors.Is(rerr, io.EOF) || errors.Is(rerr, syscall.EIO) {
					break
				}
				break
			}
		}
		outCh <- buf.Bytes()
	}()

	waitErr := cmd.Wait()
	if ctx.Err() != nil {
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		_ = master.Close()
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			tb.Fatalf("pty command timed out after %s: %s %v", timeout, name, args)
		}
		tb.Fatalf("pty command canceled: %s %v", name, args)
	}
	raw := <-outCh
	stdout := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if waitErr == nil {
		return Result{Stdout: stdout, ExitCode: 0}
	}
	ee, ok := errors.AsType[*exec.ExitError](waitErr)
	if !ok {
		tb.Fatalf("wait %s %v: %v", name, args, waitErr)
	}
	return Result{Stdout: stdout, ExitCode: ee.ExitCode()}
}
