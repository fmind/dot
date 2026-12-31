package main

import (
	"context"
	"errors"
	"io/fs"
	"os"

	"github.com/urfave/cli/v3"

	"github.com/fmind/dot/dot/internal/errs"
)

func noArgs(c *cli.Command, hint string) error {
	if c.Args().Len() == 0 {
		return nil
	}
	if hint != "" {
		return errs.NewUsage(hint)
	}
	return errs.NewUsage("unexpected argument: " + c.Args().First())
}

func rootFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{
			Name:      "config",
			Aliases:   []string{"c"},
			Sources:   cli.EnvVars("DOT_CONFIG_PATH"),
			TakesFile: true,
			Usage:     "Path to the configuration file",
		},
		&cli.BoolFlag{
			Name:  "no-color",
			Usage: "Disable ANSI color output",
		},
		&cli.BoolFlag{
			Name:    "version",
			Aliases: []string{"V"},
			Local:   true,
			Usage:   "Print the version",
		},
	}
}

func jsonFlag() cli.Flag {
	return &cli.BoolFlag{
		Name:    "json",
		Aliases: []string{"j"},
		Usage:   "Emit deterministic structured JSON",
	}
}

func quietFlag() cli.Flag {
	return &cli.BoolFlag{
		Name:    "quiet",
		Aliases: []string{"q"},
		Usage:   "Emit only actionable findings (silent on clean text pass; filters --json payloads)",
	}
}

func dryRunFlag(usage string) cli.Flag {
	return &cli.BoolFlag{
		Name:    "dry-run",
		Aliases: []string{"n"},
		Usage:   usage,
	}
}

func textHintFor(err error) string {
	if coded, ok := errors.AsType[*errs.CodedError](err); ok {
		return coded.Hint
	}
	if _, ok := errors.AsType[*errs.NotGitWorkTreeError](err); ok {
		return "Run inside a Git repository or pass a repository path."
	}
	return ""
}

func errorEnvelopeFor(err error, exitCode int) (code, hint string) {
	if coded, ok := errors.AsType[*errs.CodedError](err); ok {
		return coded.Code, coded.Hint
	}
	if _, ok := errors.AsType[*errs.UsageError](err); ok || exitCode == 2 {
		return "usage_error", "Run with --help for usage."
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout", ""
	}
	if _, ok := errors.AsType[*errs.TimeoutError](err); ok {
		return "timeout", ""
	}
	if _, ok := errors.AsType[*errs.NotGitWorkTreeError](err); ok {
		return "not_git_work_tree", "Run inside a Git repository or pass a repository path."
	}
	if errors.Is(err, os.ErrNotExist) {
		return "not_found", ""
	}
	if _, ok := errors.AsType[*fs.PathError](err); ok || errors.Is(err, os.ErrPermission) {
		return "io_error", ""
	}
	if _, ok := errors.AsType[*os.LinkError](err); ok {
		return "io_error", ""
	}
	return "runtime_error", ""
}
