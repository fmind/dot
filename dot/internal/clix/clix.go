// Package clix holds shared urfave/cli/v3 command wiring helpers.
package clix

import (
	"context"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/fmind/dot/dot/internal/errs"
)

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

// OnUsageError adapts urfave/cli/v3 flag and argument parse errors into UsageError with exit code 2.
func OnUsageError(_ context.Context, _ *cli.Command, err error, _ bool) error {
	return cli.Exit(errs.NewUsage(err.Error()), 2)
}

// MissingSubcommandAction returns a CLI action rejecting missing or unknown subcommands with exit code 2.
func MissingSubcommandAction(group string, valid []string) cli.ActionFunc {
	expected := strings.Join(valid, ", ")
	return func(_ context.Context, c *cli.Command) error {
		if c.Args().Len() > 0 {
			return errs.NewUsage("unknown " + group + " command: " + c.Args().First() + " (expected " + expected + ")")
		}
		return errs.NewUsage("missing " + group + " command (expected " + expected + ")")
	}
}
