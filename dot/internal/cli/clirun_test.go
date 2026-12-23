package cli_test

import (
	"context"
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
	if err := runWith([]string{"extra"}, ""); errs.CodeOf(err) != errs.CodeUsage {
		t.Fatalf("expected usage error for extra arg, got %v", err)
	}
	if err := runWith([]string{"extra"}, "custom hint"); errs.CodeOf(err) != errs.CodeUsage || err.Error() != "custom hint" {
		t.Fatalf("expected custom hint usage error, got %v", err)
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
