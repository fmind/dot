package main

import (
	"context"
	"io"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/harness"
)

func harnessCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:            "harness",
		Usage:           "Launch a coding-agent harness with clean mise shims and non-interactive defaults",
		ArgsUsage:       "TOOL [ARGS...]",
		Description:     "Ignores dot.yaml. Deactivates active mise repo env, puts mise shims first while stripping mise/installs/*, bypasses mise shims via mise which, restores global mise [env] defaults via mise env --json without overriding caller env, disables prompts and pagers, and replaces the process via exec.\n\nExit codes: 2 usage error; 127 missing tool or mise; else replaced by TOOL.\n\nExamples: dot harness agy · dot harness copilot -p hi · dot harness pi --version",
		SkipFlagParsing: true,
		Metadata:        map[string]any{metaStopPrescanAtPositional: true},
		OnUsageError:    onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			rest := c.Args().Slice()
			if len(rest) == 1 && (rest[0] == "-h" || rest[0] == "--help") {
				return cli.ShowSubcommandHelp(c)
			}
			if len(rest) > 0 && rest[0] == "--" {
				rest = rest[1:]
			} else if len(rest) > 0 && strings.HasPrefix(rest[0], "-") {
				return errs.NewUsage("unknown flag: " + rest[0])
			}
			if len(rest) == 0 {
				return errs.NewUsage("usage: dot harness TOOL [ARGS...]")
			}
			return harness.Run(ctx, rest[0], rest[1:], runctxFrom(c, stdin))
		},
	}
}
