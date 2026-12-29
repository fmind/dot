package clix_test

import (
	"context"
	"errors"
	"testing"

	"github.com/urfave/cli/v3"

	"github.com/fmind/dot/dot/internal/clix"
	"github.com/fmind/dot/dot/internal/errs"
)

func TestNoArgs(t *testing.T) {
	t.Parallel()

	runWith := func(args []string, hint string) error {
		t.Helper()
		var got error
		cmd := &cli.Command{
			Name: "demo",
			Action: func(_ context.Context, c *cli.Command) error {
				got = clix.NoArgs(c, hint)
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
	cb := clix.CaptureCommandNotFound(&unknown)
	cb(t.Context(), &cli.Command{Name: "demo"}, "missing")
	if unknown != "missing" {
		t.Fatalf("unknown = %q, want %q", unknown, "missing")
	}
}

func TestOnUsageError(t *testing.T) {
	t.Parallel()

	err := clix.OnUsageError(t.Context(), &cli.Command{Name: "demo"}, errors.New("bad flag"), false)
	ec, ok := errors.AsType[cli.ExitCoder](err)
	if !ok || ec.ExitCode() != 2 {
		t.Fatalf("OnUsageError = %v, want exit code 2", err)
	}
	if u, ok := errors.AsType[*errs.UsageError](err); !ok || u.Error() != "bad flag" {
		t.Fatalf("OnUsageError wrapped = %T %q, want UsageError(\"bad flag\")", err, err.Error())
	}
}

func TestMissingSubcommandAction(t *testing.T) {
	t.Parallel()

	runWith := func(args []string) error {
		t.Helper()
		var got error
		cmd := &cli.Command{
			Name: "tool",
			Action: func(ctx context.Context, c *cli.Command) error {
				got = clix.MissingSubcommandAction("tool", []string{"a", "b"})(ctx, c)
				return nil
			},
		}
		if err := cmd.Run(t.Context(), append([]string{"tool"}, args...)); err != nil {
			t.Fatalf("cmd.Run: %v", err)
		}
		return got
	}

	if u, ok := errors.AsType[*errs.UsageError](runWith(nil)); !ok || u.Error() != "missing tool command (expected a, b)" {
		t.Fatalf("missing = (%v, %v)", u, ok)
	}
	if u, ok := errors.AsType[*errs.UsageError](runWith([]string{"nope"})); !ok || u.Error() != "unknown tool command: nope (expected a, b)" {
		t.Fatalf("unknown = (%v, %v)", u, ok)
	}
}
