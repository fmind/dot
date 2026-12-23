package cli

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"

	"github.com/urfave/cli/v3"

	"github.com/fmind/dot/dot/internal/errs"
)

var (
	errSIGINT  = errors.New("interrupted by SIGINT")
	errSIGTERM = errors.New("terminated by SIGTERM")
)

// SignalContext returns a context canceled on SIGINT or SIGTERM with its signal cause.
func SignalContext() (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(context.Background())
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	done := make(chan struct{})
	go func() {
		select {
		case sig := <-sigCh:
			// Restore default OS signal handling immediately so a second interrupt exits at once.
			signal.Stop(sigCh)
			if sig == syscall.SIGTERM {
				cancel(errSIGTERM)
			} else {
				cancel(errSIGINT)
			}
		case <-done:
		}
	}()
	stop := func() {
		signal.Stop(sigCh)
		close(done)
		cancel(nil)
	}
	return ctx, stop
}

// ExitCodeForSignal maps a canceled signal context to 130 (SIGINT) or 143 (SIGTERM).
func ExitCodeForSignal(ctx context.Context) (int, string, bool) {
	cause := context.Cause(ctx)
	if errors.Is(cause, errSIGTERM) {
		return 143, "Terminated.\n", true
	}
	if errors.Is(cause, errSIGINT) {
		return 130, "Cancelled.\n", true
	}
	return 0, "", false
}

// NoArgs rejects unexpected positional arguments with a usage error (exit 2).
func NoArgs(c *cli.Command, hint string) error {
	if c.Args().Len() == 0 {
		return nil
	}
	if hint != "" {
		return errs.NewUsage(hint)
	}
	return errs.NewUsage("unexpected argument: " + c.Args().First())
}

// CaptureCommandNotFound records an unknown subcommand name so callers can return exit 2.
func CaptureCommandNotFound(dst *string) func(context.Context, *cli.Command, string) {
	return func(_ context.Context, _ *cli.Command, name string) {
		*dst = name
	}
}
