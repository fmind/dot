package cli_test

import (
	"bytes"
	"context"
	"errors"
	"syscall"
	"testing"

	"github.com/urfave/cli/v3"

	dotcli "github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/errs"
)

func TestSignalContextAndExitCodeForSignal(t *testing.T) {
	t.Parallel()

	ctx, stop := dotcli.SignalContext()
	if code, msg, ok := dotcli.ExitCodeForSignal(ctx); ok || code != 0 || msg != "" {
		t.Fatalf("active context = (%d, %q, %v), want (0, %q, false)", code, msg, ok, "")
	}
	stop()
	stop() // idempotent double stop must not panic

	plainCtx, cancel := context.WithCancel(t.Context())
	cancel()
	if code, msg, ok := dotcli.ExitCodeForSignal(plainCtx); ok || code != 0 || msg != "" {
		t.Fatalf("non-signal cancel = (%d, %q, %v), want (0, %q, false)", code, msg, ok, "")
	}
}

func TestNoArgs(t *testing.T) {
	t.Parallel()

	runWith := func(args []string, hint string) error {
		t.Helper()
		var got error
		cmd := &cli.Command{
			Name: "demo",
			Action: func(_ context.Context, c *cli.Command) error {
				got = dotcli.NoArgs(c, hint)
				return nil
			},
		}
		if err := cmd.Run(t.Context(), append([]string{"demo"}, args...)); err != nil {
			t.Fatalf("cmd.Run: %v", err)
		}
		return got
	}

	if err := runWith(nil, ""); err != nil {
		t.Fatalf("expected nil for 0 args, got %v", err)
	}
	if _, ok := errors.AsType[*errs.UsageError](runWith([]string{"extra"}, "")); !ok {
		t.Fatal("expected usage error for extra arg")
	}
	if u, ok := errors.AsType[*errs.UsageError](runWith([]string{"extra"}, "custom hint")); !ok || u.Error() != "custom hint" {
		t.Fatalf("expected custom hint usage error, got (%v, %v)", u, ok)
	}
}

func TestCaptureCommandNotFound(t *testing.T) {
	t.Parallel()

	var unknown string
	cb := dotcli.CaptureCommandNotFound(&unknown)
	cb(t.Context(), &cli.Command{Name: "demo"}, "missing")
	if unknown != "missing" {
		t.Fatalf("unknown = %q, want %q", unknown, "missing")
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
			code, handled := dotcli.HandleEarlyExit(t.Context(), tc.err, &errBuf)
			if code != tc.wantCode || handled != tc.wantHandled || errBuf.String() != tc.wantStderr {
				t.Fatalf("HandleEarlyExit(%v) = (%d, %v, %q), want (%d, %v, %q)",
					tc.err, code, handled, errBuf.String(), tc.wantCode, tc.wantHandled, tc.wantStderr)
			}
		})
	}
}
