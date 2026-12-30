package main

import (
	"context"
	"io"
	"slices"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/secret"
)

//nolint:gosec // G101: CLI help text, not a credential.
const secretDesc = `Ignores dot.yaml. Injects NAME(s) into a child process environment only, checks secret presence and permissions, lists stored secret names, stores a secret via hidden TTY input, or deletes stored secrets.

Subcommands:
  dot secret check [-j|--json] [-q|--quiet] NAME [NAME...]
  dot secret delete [-j|--json] [-q|--quiet] NAME [NAME...]
  dot secret exec NAME [NAME...] -- COMMAND [ARGS...]
  dot secret list [-j|--json] [-q|--quiet]
  dot secret set NAME

Exit codes: 0 ok/EPIPE/child exit 0; 1 missing, cancelled, unsafe secret, or exec error; 2 usage error (invalid NAME or missing --); 130 SIGINT; 143 SIGTERM; else child exit code.

Examples: dot secret list · dot secret check --json KEY · dot secret exec KEY_A KEY_B -- <command> · dot secret delete KEY`

func splitExecNamesAndCmd(rest []string) (names, cmd []string, ok bool) {
	ddIdx := slices.Index(rest, "--")
	if ddIdx <= 0 || ddIdx+1 >= len(rest) {
		return nil, nil, false
	}
	return rest[:ddIdx], rest[ddIdx+1:], true
}

func secretExecCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:            "exec",
		Usage:           "Inject stored secret(s) into a child process environment only",
		ArgsUsage:       "NAME [NAME...] -- COMMAND [ARGS...]",
		Description:     "Reads each secret from env first or a 0600/0400 file under ~/.config/dot/secrets/. Always separate secret names from COMMAND with '--'.\n\nExamples: dot secret exec API_KEY -- env · dot secret exec KEY_A KEY_B -- sh -c 'run'",
		SkipFlagParsing: true,
		Metadata:        map[string]any{metaStopPrescanAtPositional: true},
		OnUsageError:    onUsage,
		Action: func(_ context.Context, c *cli.Command) error {
			rest := c.Args().Slice()
			if len(rest) == 1 && (rest[0] == "-h" || rest[0] == "--help") {
				return cli.ShowSubcommandHelp(c)
			}
			if len(rest) > 0 && strings.HasPrefix(rest[0], "-") && rest[0] != "--" {
				return errs.NewUsage("unknown flag: " + rest[0])
			}
			names, cmd, ok := splitExecNamesAndCmd(rest)
			if !ok {
				return errs.NewUsage("usage: dot secret exec NAME [NAME...] -- COMMAND [ARGS...]")
			}
			return secret.RunExecMany(runctxFrom(c, stdin), names, cmd)
		},
	}
}

func secretCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "secret",
		Usage:        "Inject stored secret(s) into a child process, or check, delete, list, and set secrets",
		Description:  secretDesc,
		Flags:        nil,
		OnUsageError: onUsage,
		Action:       missingSubcommandAction("secret", []string{"check", "delete", "exec", "list", "set"}),
		Commands: []*cli.Command{
			{
				Name:         "check",
				Usage:        "Verify secret presence and permissions without executing a command",
				ArgsUsage:    "NAME [NAME...]",
				Description:  "Read-only. Exits 0 when every secret is present and safely permissioned, 1 otherwise.\n\nExamples: dot secret check API_KEY · dot secret check --json KEY_A KEY_B",
				Flags:        []cli.Flag{jsonFlag(), quietFlag()},
				OnUsageError: onUsage,
				Action: func(_ context.Context, c *cli.Command) error {
					return secret.Check(runctxFrom(c, stdin), c.Args().Slice(), secret.CheckOptions{
						AsJSON: c.Bool("json"),
						Quiet:  c.Bool("quiet"),
					})
				},
			},
			{
				Name:         "delete",
				Aliases:      []string{"rm"},
				Usage:        "Delete stored secret file(s) from ~/.config/dot/secrets",
				ArgsUsage:    "NAME [NAME...]",
				Description:  "Removes named secret file(s) from ~/.config/dot/secrets/. Alias: rm.\n\nExamples: dot secret delete OLD_KEY · dot secret rm --json OLD_KEY",
				Flags:        []cli.Flag{jsonFlag(), quietFlag()},
				OnUsageError: onUsage,
				Action: func(_ context.Context, c *cli.Command) error {
					return secret.Delete(runctxFrom(c, stdin), c.Args().Slice(), secret.DeleteOptions{
						AsJSON: c.Bool("json"),
						Quiet:  c.Bool("quiet"),
					})
				},
			},
			secretExecCmd(stdin, onUsage),
			{
				Name:         "list",
				Aliases:      []string{"ls"},
				Usage:        "List stored secret names and permissions without reading values",
				Description:  "Read-only. Lists secret names and file modes in ~/.config/dot/secrets/. Alias: ls.\n\nExamples: dot secret list · dot secret ls --json",
				Flags:        []cli.Flag{jsonFlag(), quietFlag()},
				OnUsageError: onUsage,
				Action: func(_ context.Context, c *cli.Command) error {
					if err := noArgs(c, "usage: dot secret list [-j|--json] [-q|--quiet]"); err != nil {
						return err
					}
					return secret.List(runctxFrom(c, stdin), secret.ListOptions{
						AsJSON: c.Bool("json"),
						Quiet:  c.Bool("quiet"),
					})
				},
			},
			{
				Name:         "set",
				Usage:        "Store one secret in ~/.config/dot/secrets/NAME (0600) without echoing",
				ArgsUsage:    "NAME",
				Description:  "Prompts via hidden TTY input and writes atomically with 0600 mode under 0700 ~/.config/dot/secrets/.\n\nExamples: dot secret set API_KEY",
				Flags:        nil,
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if c.Args().Len() != 1 {
						return errs.NewUsage("usage: dot secret set NAME")
					}
					err := secret.Set(ctx, runctxFrom(c, stdin), c.Args().First(), secret.SetOptions{})
					if err == nil && ctx.Err() != nil {
						return ctx.Err()
					}
					return err
				},
			},
		},
	}
}
