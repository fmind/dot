package runctx_test

import (
	"bytes"
	"context"
	"errors"
	"syscall"
	"testing"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runctx"
)

func TestSignalContextAndExitCodeForSignal(t *testing.T) { //nolint:paralleltest // sends live SIGTERM to the test process
	ctx, stop := runctx.SignalContext()
	if code, msg, ok := runctx.ExitCodeForSignal(ctx); ok || code != 0 || msg != "" {
		t.Fatalf("active context = (%d, %q, %v), want (0, %q, false)", code, msg, ok, "")
	}
	stop()
	stop()

	plainCtx, cancel := context.WithCancel(t.Context())
	cancel()
	if code, msg, ok := runctx.ExitCodeForSignal(plainCtx); ok || code != 0 || msg != "" {
		t.Fatalf("non-signal cancel = (%d, %q, %v), want (0, %q, false)", code, msg, ok, "")
	}

	// Verify real SIGTERM and SIGINT exit mapping through SignalContext.
	termCtx, termStop := runctx.SignalContext()
	defer termStop()
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	<-termCtx.Done()
	if code, msg, ok := runctx.ExitCodeForSignal(termCtx); !ok || code != 143 || msg != "Terminated.\n" {
		t.Fatalf("SIGTERM ExitCodeForSignal = (%d, %q, %v), want (143, Terminated., true)", code, msg, ok)
	}
	var termBuf bytes.Buffer
	if code, handled := runctx.HandleEarlyExit(termCtx, context.Canceled, &termBuf); !handled || code != 143 || termBuf.String() != "Terminated.\n" {
		t.Fatalf("SIGTERM HandleEarlyExit = (%d, %v, %q)", code, handled, termBuf.String())
	}
}

func TestHandleEarlyExit(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name        string
		err         error
		wantCode    int
		wantHandled bool
		wantStderr  string
	}{
		{"nil", nil, 0, true, ""},
		{"epipe", syscall.EPIPE, 0, true, ""},
		{"canceled", context.Canceled, 130, true, "Cancelled.\n"},
		{"silent_exit", &errs.SilentExitError{Code: 1}, 1, true, ""},
		{"regular_error", errors.New("boom"), 0, false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var errBuf bytes.Buffer
			code, handled := runctx.HandleEarlyExit(t.Context(), tc.err, &errBuf)
			if code != tc.wantCode || handled != tc.wantHandled || errBuf.String() != tc.wantStderr {
				t.Fatalf("HandleEarlyExit(%v) = (%d, %v, %q), want (%d, %v, %q)",
					tc.err, code, handled, errBuf.String(), tc.wantCode, tc.wantHandled, tc.wantStderr)
			}
		})
	}
}
