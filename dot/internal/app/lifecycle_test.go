package app_test

import (
	"bytes"
	"context"
	"errors"
	"syscall"
	"testing"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
)

func TestSignalContextAndExitCodeForSignal(t *testing.T) {
	t.Parallel()

	ctx, stop := app.SignalContext()
	if code, msg, ok := app.ExitCodeForSignal(ctx); ok || code != 0 || msg != "" {
		t.Fatalf("active context = (%d, %q, %v), want (0, %q, false)", code, msg, ok, "")
	}
	stop()
	stop() // idempotent double stop must not panic

	plainCtx, cancel := context.WithCancel(t.Context())
	cancel()
	if code, msg, ok := app.ExitCodeForSignal(plainCtx); ok || code != 0 || msg != "" {
		t.Fatalf("non-signal cancel = (%d, %q, %v), want (0, %q, false)", code, msg, ok, "")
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
			code, handled := app.HandleEarlyExit(t.Context(), tc.err, &errBuf)
			if code != tc.wantCode || handled != tc.wantHandled || errBuf.String() != tc.wantStderr {
				t.Fatalf("HandleEarlyExit(%v) = (%d, %v, %q), want (%d, %v, %q)",
					tc.err, code, handled, errBuf.String(), tc.wantCode, tc.wantHandled, tc.wantStderr)
			}
		})
	}
}
