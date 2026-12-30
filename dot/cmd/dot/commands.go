package main

import (
	"context"

	"github.com/urfave/cli/v3"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/contextbudget"
	"github.com/fmind/dot/dot/internal/doctor"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/privacy"
	"github.com/fmind/dot/dot/internal/repo"
	"github.com/fmind/dot/dot/internal/trust"
)

type stateFactory func(*cli.Command) *app.State

func configCmd(stateOf stateFactory, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "config",
		Usage:        "Show effective workstation settings from ~/.config/dot.yaml and defaults",
		Description:  "Read-only. Shows effective pull, trust, and privacy settings with file vs default origin. Falls back to built-in defaults when ~/.config/dot.yaml is absent.\n\nExamples: dot config · dot config --json · dot config -c ~/.config/dot.yaml",
		Flags:        []cli.Flag{configFlag(), jsonFlag()},
		OnUsageError: onUsage,
		Action: func(_ context.Context, c *cli.Command) error {
			if err := noArgs(c, ""); err != nil {
				return err
			}
			st := stateOf(c)
			res, err := st.LoadResult()
			if err != nil {
				return err
			}
			return config.WriteReport(res, c.Root().Writer, st.Home, st.EffectiveColorMode(), effectiveBool(c, "json"))
		},
	}
}

func contextCmd(stateOf stateFactory, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:        "context",
		Usage:       "Measure global and project AGENTS.md, skill, and subagent discovery budgets",
		ArgsUsage:   "[PATH]",
		Description: "Read-only. Measures global (~/.agents or --source) and project scopes, checking budgets and duplicate names. --json emits discovery counts, budgets, duplicates, and warnings (omits entries unless --details is set). Exit 0 on report or passing --check; 1 on failed --check or invalid input; 2 on usage error (--quiet with --details).\n\nExamples: dot context --check · dot context . --details · dot context --source . --project . --details · dot context --check --json",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "project", Aliases: []string{"p"}, Value: ".", TakesFile: true, Usage: "Project root to measure (alternative to positional PATH)"},
			&cli.StringFlag{Name: "source", TakesFile: true, Usage: "dot repo root checkout (not dot/) to measure instead of installed ~/.agents"},
			&cli.BoolFlag{Name: "check", Usage: "Exit 1 at 5,000 instruction+skill or 2,000 subagent tokens per scope, or on duplicates"},
			&cli.BoolFlag{Name: "details", Usage: "Include per-file discovery and on-demand costs in text and --json output"},
			jsonFlag(),
			quietFlag(),
		},
		OnUsageError: onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			if c.Args().Len() > 1 {
				return errs.NewUsage("specify at most one project path")
			}
			project := c.String("project")
			if c.Args().Len() == 1 {
				if c.IsSet("project") {
					return errs.NewUsage("cannot combine positional path with --project")
				}
				project = c.Args().First()
			}
			return contextbudget.Run(ctx, stateOf(c), contextbudget.Options{
				Project: project,
				Source:  c.String("source"),
				Check:   c.Bool("check"),
				Details: c.Bool("details"),
				AsJSON:  c.Bool("json"),
				Quiet:   c.Bool("quiet"),
			})
		},
	}
}

func doctorCmd(stateOf stateFactory, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:        "doctor",
		Usage:       "Check secret permissions, chezmoi sync, and agent hygiene",
		Description: "Read-only unless --fix is set. Runs secrets (0600/0700 + git signing), sync (chezmoi status + skill links), and agents (discovery + global context + trust hygiene) groups. --json emits check outcomes and pass status. Exit 1 on any failed check.\n\nExamples: dot doctor · dot doctor --fix · dot doctor --only secrets,agents · dot doctor -q --json",
		Flags: []cli.Flag{
			jsonFlag(),
			quietFlag(),
			&cli.BoolFlag{Name: "fix", Usage: "Repair local secret-file permissions"},
			&cli.StringSliceFlag{Name: "only", Usage: "Limit checks to comma-separated or repeated groups (secrets, sync, agents)"},
			&cli.DurationFlag{Name: "timeout", Usage: "Per-probe timeout override (e.g. 15s, 1m)"},
		},
		OnUsageError: onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := noArgs(c, ""); err != nil {
				return err
			}
			st := stateOf(c)
			if err := applyTimeout(c, st); err != nil {
				return err
			}
			return doctor.Run(ctx, st, doctor.Options{
				Fix:    c.Bool("fix"),
				Only:   c.StringSlice("only"),
				AsJSON: c.Bool("json"),
				Quiet:  c.Bool("quiet"),
			})
		},
	}
}

func privacyCmd(stateOf stateFactory, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:        "privacy",
		Usage:       "Scan directories and Git history for unapproved emails, SSH comments, and local tokens",
		ArgsUsage:   "[PATH...]",
		Description: "Read-only. --json emits scanned targets and findings. Reads untracked ~/.config/dot.yaml, ~/.config/dot.*.yaml, and ~/.config/git/config.* to catch private identifiers.\n\nExamples: dot privacy · dot privacy --staged -q · dot privacy ~/fmind/www --json",
		Flags: []cli.Flag{
			configFlag(),
			&cli.BoolFlag{Name: "staged", Usage: "Scan staged Git index blobs instead of working-tree files"},
			jsonFlag(),
			quietFlag(),
		},
		OnUsageError: onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			return privacy.Run(ctx, stateOf(c), privacy.Options{
				Paths:  c.Args().Slice(),
				Staged: c.Bool("staged"),
				AsJSON: c.Bool("json"),
				Quiet:  c.Bool("quiet"),
			})
		},
	}
}

func pullCmd(stateOf stateFactory, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:        "pull",
		Usage:       "Fast-forward configured repositories; never merges, rebases, or touches dirty checkouts",
		ArgsUsage:   "[PATH...]",
		Description: "Mutating (fast-forward only) unless --dry-run is set. Skips dirty worktrees and branches without an upstream; exits 1 on failure or divergence. --json emits pull outcomes (-q keeps actionable repositories).\n\nExamples: dot pull · dot pull --dry-run -q · dot pull --json ~/fmind/dot",
		Flags: []cli.Flag{
			configFlag(),
			dryRunFlag("Preview pending fast-forwards using cached refs without fetching or merging"),
			&cli.DurationFlag{Name: "timeout", Usage: "Per-repository Git timeout override (e.g. 30s, 2m)"},
			jsonFlag(),
			quietFlag(),
		},
		OnUsageError: onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			st := stateOf(c)
			if err := applyTimeout(c, st); err != nil {
				return err
			}
			return repo.RunPull(ctx, st, repo.PullOptions{
				Paths:  c.Args().Slice(),
				DryRun: c.Bool("dry-run"),
				AsJSON: c.Bool("json"),
				Quiet:  c.Bool("quiet"),
			})
		},
	}
}

func statusCmd(stateOf stateFactory, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:        "status",
		Usage:       "Show repository status using cached upstream refs (--fetch refreshes them)",
		ArgsUsage:   "[PATH...]",
		Description: "Read-only (cached refs unless --fetch refreshes remotes). --json emits repository status records. Exits 1 when any repository cannot be inspected.\n\nExamples: dot status -q · dot status --fetch --json",
		Flags: []cli.Flag{
			configFlag(),
			jsonFlag(),
			quietFlag(),
			&cli.BoolFlag{Name: "fetch", Aliases: []string{"f"}, Usage: "Fetch remotes first so ahead/behind are current"},
			&cli.DurationFlag{Name: "timeout", Usage: "Per-repository Git timeout override (e.g. 15s, 1m)"},
		},
		OnUsageError: onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			st := stateOf(c)
			if err := applyTimeout(c, st); err != nil {
				return err
			}
			return repo.RunStatus(ctx, st, repo.StatusOptions{
				Paths:  c.Args().Slice(),
				AsJSON: c.Bool("json"),
				Quiet:  c.Bool("quiet"),
				Fetch:  c.Bool("fetch"),
			})
		},
	}
}

func trustCmd(stateOf stateFactory, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:        "trust",
		Usage:       "Pre-accept, check, list, or prune folder trust in agy, copilot, and pi",
		ArgsUsage:   "[PATH...|all]",
		Description: "Updates local Antigravity, Copilot, and Pi trust settings unless --dry-run or a read-only subcommand (check, list) is used. 'all' trusts configured repositories.\n\nExamples: dot trust . · dot trust --dry-run all · dot trust check . · dot trust list · dot trust prune --dry-run",
		Flags: []cli.Flag{
			localConfigFlag(),
			localDryRunFlag("Preview trust updates without writing"),
			jsonFlag(),
			quietFlag(),
		},
		OnUsageError: onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			return trust.RunApply(ctx, stateOf(c), trust.ApplyOptions{
				Targets: c.Args().Slice(),
				DryRun:  c.Bool("dry-run"),
				AsJSON:  c.Bool("json"),
				Quiet:   c.Bool("quiet"),
			})
		},
		Commands: []*cli.Command{
			{
				Name:         "check",
				Usage:        "Exit 1 unless every target is trusted across all installed harnesses",
				ArgsUsage:    "[PATH...]",
				Description:  "Read-only. Verifies target folders across installed harnesses. 'all' is not supported.\n\nExamples: dot trust check . · dot trust check --json ~/fmind/dot",
				Flags:        []cli.Flag{configFlag(), jsonFlag(), quietFlag()},
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					return trust.RunCheck(ctx, stateOf(c), trust.CheckOptions{
						Targets: c.Args().Slice(),
						AsJSON:  effectiveBool(c, "json"),
						Quiet:   effectiveBool(c, "quiet"),
					})
				},
			},
			{
				Name:         "list",
				Aliases:      []string{"ls"},
				Usage:        "List existing harness trust entries",
				Description:  "Read-only. Flags stale, temp, and forbidden entries; exits 1 on forbidden entries. Alias: ls.\n\nExamples: dot trust list · dot trust ls --json · dot trust list -q",
				Flags:        []cli.Flag{jsonFlag(), quietFlag()},
				OnUsageError: onUsage,
				Action: func(_ context.Context, c *cli.Command) error {
					if err := noArgs(c, "usage: dot trust list [-j|--json] [-q|--quiet]"); err != nil {
						return err
					}
					return trust.RunList(stateOf(c), trust.ListOptions{
						AsJSON: effectiveBool(c, "json"),
						Quiet:  effectiveBool(c, "quiet"),
					})
				},
			},
			{
				Name:         "prune",
				Usage:        "Remove stale, temp, and forbidden trust entries across harnesses",
				Description:  "Removes stale, temp, and forbidden entries (--dry-run previews).\n\nExamples: dot trust prune --dry-run · dot trust prune --json",
				Flags:        []cli.Flag{dryRunFlag("Preview trust entries that would be pruned without writing"), jsonFlag(), quietFlag()},
				OnUsageError: onUsage,
				Action: func(_ context.Context, c *cli.Command) error {
					if err := noArgs(c, "usage: dot trust prune [-n|--dry-run] [-j|--json] [-q|--quiet]"); err != nil {
						return err
					}
					return trust.RunPrune(stateOf(c), trust.PruneOptions{
						DryRun: c.Bool("dry-run"),
						AsJSON: effectiveBool(c, "json"),
						Quiet:  effectiveBool(c, "quiet"),
					})
				},
			},
		},
	}
}
