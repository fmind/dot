package main

import (
	"context"
	"io"

	"github.com/urfave/cli/v3"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/diffcheck"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/misecheck"
	"github.com/fmind/dot/dot/internal/repocheck"
	"github.com/fmind/dot/dot/internal/skillcheck"
)

func checkCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc, flags *runFlags) *cli.Command {
	return &cli.Command{
		Name:         "check",
		Usage:        "Run read-only static checks (diff, mise, repo, skill)",
		Description:  "Read-only static audits without executing untrusted code.\n\nExamples: dot check repo -q · dot check diff --base origin/main · dot check mise --global · dot check skill <dir> --json",
		Flags:        nil,
		OnUsageError: onUsage,
		Action: func(_ context.Context, c *cli.Command) error {
			if c.Args().Len() > 0 {
				return errs.NewUsage("unknown check target: " + c.Args().First() + " (expected diff, mise, repo, or skill)")
			}
			return errs.NewUsage("missing check target (expected diff, mise, repo, or skill)")
		},
		Commands: []*cli.Command{
			{
				Name:        "diff",
				Usage:       "Audit Git diffs and untracked tests for skipped tests, suppressions, and weakened gates",
				ArgsUsage:   "[PATH]",
				Description: "Read-only. Flags Go/Python test skips, nolint/noqa/shellcheck/trivy suppressions, net assertion drops, and relaxed lint/security/mise/lefthook configs. --staged audits only staged index changes. Exit 0 clean, 1 findings, 2 usage error.\n\nExamples: dot check diff · dot check diff --staged · dot check diff --base origin/main --json · dot check diff -q ~/fmind/cli",
				Metadata:    fishMeta(true),
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "base", Usage: "Base Git ref to diff against (defaults to origin/$GITHUB_BASE_REF, origin/main, or HEAD)"},
					&cli.BoolFlag{Name: "staged", Usage: "Audit only staged Git index changes (cannot combine with --base)"},
					jsonFlag(),
					quietFlag(),
				},
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if c.Args().Len() > 1 {
						return errs.NewUsage("specify at most one repository path")
					}
					return diffcheck.Run(ctx, stateFrom(c, stdin, flags), diffcheck.Options{
						Path:   c.Args().First(),
						Base:   c.String("base"),
						Staged: c.Bool("staged"),
						AsJSON: c.Bool("json"),
						Quiet:  c.Bool("quiet"),
					})
				},
			},
			{
				Name:                      "mise",
				Usage:                     "Audit mise lockfiles, warning on unfixed advisories and failing on fixable ones",
				Description:               "Read-only (queries OSV via mise audit). Warns on unfixed advisories and exits 1 on fixable vulnerabilities (0 clean, 1 findings or error, 2 usage error).\n\nExamples: dot check mise · dot check mise --global · dot check mise --dir ~/fmind/cli --json",
				DisableSliceFlagSeparator: true,
				Metadata:                  fishMeta(false, "dir"),
				Flags: []cli.Flag{
					&cli.StringSliceFlag{Name: "dir", Usage: "Project directory containing mise.lock (repeatable; defaults to current directory)"},
					&cli.BoolFlag{Name: "global", Usage: "Also audit the global workstation mise lock"},
					jsonFlag(),
					quietFlag(),
				},
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if err := app.NoArgs(c, "usage: dot check mise [--dir DIR]... [--global] [--json] [--quiet]"); err != nil {
						return err
					}
					return misecheck.RunAudit(ctx, stateFrom(c, stdin, flags), misecheck.AuditOptions{
						Dirs:   c.StringSlice("dir"),
						Global: c.Bool("global"),
						AsJSON: c.Bool("json"),
						Quiet:  c.Bool("quiet"),
					})
				},
			},
			{
				Name:        "repo",
				Usage:       "Audit repositories for drift against canonical dot pins, baseline files, and context budgets",
				ArgsUsage:   "[PATH...]",
				Description: "Read-only. Compares mise.toml/mise.lock pins, required baseline configs, and local project context budgets (use 'dot context' to check global ~/.agents budgets too) in parallel against a dot source checkout. Exit 0 clean, 1 drift, 2 usage error.\n\nExamples: dot check repo -q · dot check repo --json · dot check repo --skip-context ~/fmind/cli",
				Metadata:    fishMeta(true, "source"),
				Flags: []cli.Flag{
					configFlag(),
					&cli.StringFlag{
						Name:    "source",
						Sources: cli.EnvVars("CHEZMOI_SOURCE_DIR"),
						Usage:   "dot repo root checkout (not dot/) containing mise.toml and mise.lock",
					},
					&cli.StringFlag{Name: "tier", Value: "auto", Usage: "Baseline tier to enforce: auto, lean, or standard"},
					&cli.BoolFlag{Name: "skip-context", Usage: "Skip in-process local context budget checks"},
					jsonFlag(),
					quietFlag(),
				},
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					return repocheck.Run(ctx, stateFrom(c, stdin, flags), repocheck.Options{
						Paths:       c.Args().Slice(),
						Source:      c.String("source"),
						Tier:        c.String("tier"),
						SkipContext: c.Bool("skip-context"),
						AsJSON:      c.Bool("json"),
						Quiet:       c.Bool("quiet"),
					})
				},
			},
			{
				Name:         "skill",
				Usage:        "Statically audit an untrusted skill directory without executing code",
				ArgsUsage:    "<dir>",
				Description:  "Read-only. Flags symlinks, .git metadata, binaries, bytecode, executables outside scripts/, unsafe Unicode, hooks, and risky patterns. Exit 0 clean, 1 findings, 2 usage error.\n\nExamples: dot check skill <dir> · dot check skill --json <dir>",
				Metadata:     fishMeta(true),
				Flags:        []cli.Flag{jsonFlag()},
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if c.Args().Len() != 1 {
						return errs.NewUsage("expected one skill directory")
					}
					return skillcheck.Run(ctx, stateFrom(c, stdin, flags), skillcheck.Options{
						Root:   c.Args().First(),
						AsJSON: c.Bool("json"),
					})
				},
			},
		},
	}
}
