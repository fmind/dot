package main

import (
	"context"
	"io"

	"github.com/urfave/cli/v3"

	"github.com/fmind/dot/dot/internal/auth"
	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/configsync"
	"github.com/fmind/dot/dot/internal/contextbudget"
	"github.com/fmind/dot/dot/internal/doctor"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/privacy"
	"github.com/fmind/dot/dot/internal/repo"
	"github.com/fmind/dot/dot/internal/review"
	"github.com/fmind/dot/dot/internal/trust"
)

const configDescription = `Read-only unless running init. Shows editable settings (with file vs default origin) separately from read-only policy catalogs, validates dot.yaml/profiles with --check, or initializes a starter file with init. Falls back to built-in defaults when ~/.config/dot.yaml is absent.

Run dot config init --dry-run for the annotated ~/.config/dot.yaml schema and built-in defaults (top-level sections: auth, pull, trust, privacy, review; lists replace defaults except auth.workspace.extra_scopes).

Client or host profiles named ~/.config/dot.<name>.yaml are selected with -c/--config or DOT_CONFIG_PATH and scanned automatically by dot privacy.

Examples: dot config · dot config show · dot config --json · dot config init --dry-run · dot config -c ~/.config/dot.yaml`

func loginFlags() []cli.Flag {
	return []cli.Flag{
		configFlag(),
		&cli.BoolFlag{
			Name:    "force",
			Aliases: []string{"f"},
			Usage:   "Run authentication even when already ready or state is unknown",
		},
		dryRunFlag("Show planned commands without running probes or making changes"),
		&cli.BoolFlag{
			Name:  "check",
			Usage: "Only probe readiness and exit 1 when a login is needed; never opens a login flow",
		},
		&cli.DurationFlag{
			Name:  "timeout",
			Usage: "Per-probe timeout override (e.g. 15s, 1m)",
		},
		jsonFlag(),
		quietFlag(),
	}
}

func contextCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc, flags *runFlags) *cli.Command {
	return &cli.Command{
		Name:        "context",
		Usage:       "Measure global and project AGENTS.md, skill, and subagent discovery budgets",
		ArgsUsage:   "[PATH]",
		Description: "Read-only. Measures global (~/.agents or --source) and project scopes; unlike 'dot check repo' (local only), checks both budgets and duplicates. --json emits discovery counts, budgets, duplicates, and warnings (omits entries unless --details is set). Exit 0 on report or passing --check; 1 on failed --check or invalid input; 2 on usage error (--quiet with --details).\n\nExamples: dot context --check · dot context . --details · dot context --source . --project . --details · dot context --check --json",
		Metadata:    fishMeta(true),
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
			return contextbudget.Run(ctx, stateFrom(c, stdin, flags), contextbudget.Options{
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

func runConfigShow(c *cli.Command, stdin io.Reader, flags *runFlags) error {
	st := stateFrom(c, stdin, flags)
	res, err := st.LoadResult()
	if err != nil {
		return err
	}
	return config.WriteReport(res, c.Root().Writer, st.Home, st.EffectiveColorMode(), effectiveBool(c, "json"), effectiveBool(c, "quiet"))
}

func configCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc, flags *runFlags) *cli.Command {
	return &cli.Command{
		Name:        "config",
		Usage:       "Show, validate (--check), or initialize (init) workstation configuration",
		Description: configDescription,
		Flags: []cli.Flag{
			configFlag(),
			&cli.BoolFlag{Name: "check", Local: true, Usage: "Validate ~/.config/dot.yaml and ~/.config/dot.*.yaml profiles (or explicit -c)"},
			jsonFlag(),
			&cli.BoolFlag{Name: "quiet", Aliases: []string{"q"}, Local: true, Usage: "Omit read-only policy catalog (or show only failing files with --check)"},
		},
		OnUsageError: onUsage,
		Action: func(_ context.Context, c *cli.Command) error {
			if err := noArgs(c, ""); err != nil {
				return err
			}
			if c.Bool("check") {
				st := stateFrom(c, stdin, flags)
				home, err := st.ResolveHome()
				if err != nil && st.ConfigArg == "" {
					return err
				}
				return config.RunCheck(config.CheckOptions{
					Home:      home,
					ConfigArg: st.ConfigArg,
					Explicit:  st.ConfigExplicit,
					Stdout:    c.Root().Writer,
					ColorMode: st.EffectiveColorMode(),
					AsJSON:    c.Bool("json"),
					Quiet:     c.Bool("quiet"),
				})
			}
			return runConfigShow(c, stdin, flags)
		},
		Commands: []*cli.Command{
			{
				Name:        "init",
				Usage:       "Write an annotated starter ~/.config/dot.yaml (0600) if absent",
				Description: "Creates ~/.config/dot.yaml (or -c path) with 0600 permissions. Fails with conflict if the file already exists unless --force is passed. --dry-run prints the starter YAML without writing; --json emits structured status.\n\nExamples: dot config init --dry-run · dot config init --json · dot config init --force",
				Flags: []cli.Flag{
					configFlag(),
					dryRunFlag("Preview starter YAML without writing"),
					&cli.BoolFlag{Name: "force", Aliases: []string{"f"}, Usage: "Overwrite an existing configuration file"},
					jsonFlag(),
				},
				OnUsageError: onUsage,
				Action: func(_ context.Context, c *cli.Command) error {
					if err := noArgs(c, ""); err != nil {
						return err
					}
					st := stateFrom(c, stdin, flags)
					home, err := st.ResolveHome()
					if err != nil && st.ConfigArg == "" {
						return err
					}
					return config.RunInit(config.InitOptions{
						Home:      home,
						ConfigArg: st.ConfigArg,
						Stdout:    c.Root().Writer,
						ColorMode: st.EffectiveColorMode(),
						DryRun:    c.Bool("dry-run"),
						Force:     c.Bool("force"),
						AsJSON:    effectiveBool(c, "json"),
					})
				},
			},
			{
				Name:         "show",
				Usage:        "Show resolved workstation settings and policy catalogs",
				Description:  "Read-only. Equivalent to running 'dot config' without flags.\n\nExamples: dot config show · dot config show -q --json · dot config show -c ~/.config/dot.yaml",
				Flags:        []cli.Flag{configFlag(), jsonFlag(), quietFlag()},
				OnUsageError: onUsage,
				Action: func(_ context.Context, c *cli.Command) error {
					if err := noArgs(c, ""); err != nil {
						return err
					}
					return runConfigShow(c, stdin, flags)
				},
			},
		},
	}
}

func doctorCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc, flags *runFlags) *cli.Command {
	return &cli.Command{
		Name:        "doctor",
		Usage:       "Check local workstation health (--deep or --only auth probes provider logins)",
		Description: "Read-only unless --fix is set. Runs auth (with --deep or --only auth), secrets, sync, systemd, docker, resources, tools, install, and agents groups. --only filters groups. --json emits check outcomes and pass status. Exit 1 on any failed check (disk <10 GiB free, warns <20; --headroom also fails <1 GiB memory).\n\nExamples: dot doctor --deep · dot doctor --only auth · dot doctor --only sync,agents,secrets · dot doctor --headroom · dot doctor -q --json",
		Flags: []cli.Flag{
			configFlag(),
			jsonFlag(),
			quietFlag(),
			&cli.BoolFlag{Name: "fix", Usage: "Repair local secret-file permissions"},
			&cli.BoolFlag{Name: "deep", Usage: "Also probe provider authentication and tool versions"},
			&cli.BoolFlag{Name: "headroom", Usage: "Only check disk (>=10 GiB) and memory (>=1 GiB) headroom"},
			&cli.StringSliceFlag{Name: "only", Usage: "Limit checks to comma-separated or repeated groups (auth, secrets, sync, systemd, docker, resources, tools, install, agents)"},
			&cli.DurationFlag{Name: "timeout", Usage: "Per-probe timeout override (e.g. 15s, 1m)"},
		},
		OnUsageError: onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := noArgs(c, ""); err != nil {
				return err
			}
			st := stateFrom(c, stdin, flags)
			if err := applyTimeout(c, st); err != nil {
				return err
			}
			return doctor.Run(ctx, st, doctor.Options{
				Fix:      c.Bool("fix"),
				Deep:     c.Bool("deep"),
				Headroom: c.Bool("headroom"),
				Only:     c.StringSlice("only"),
				AsJSON:   c.Bool("json"),
				Quiet:    c.Bool("quiet"),
			})
		},
	}
}

func loginCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc, flags *runFlags) *cli.Command {
	providerCmd := func(name, usage string, withGrant bool) *cli.Command {
		var pFlags []cli.Flag
		desc := "Read-only with --check or --dry-run (--json supported); otherwise runs interactive provider authentication."
		if withGrant {
			pFlags = []cli.Flag{&cli.StringSliceFlag{
				Name:  "grant",
				Usage: "Also request this one-off scope; repeat for several",
			}}
			if name == "workspace" {
				desc += "\n\nA --grant scope lasts until dot login workspace --force restores defaults."
			} else {
				desc += "\n\nA --grant scope keeps an extra scope for that run instead of removing it with gh auth refresh; dot login github reconciles defaults again."
			}
		}
		return &cli.Command{
			Name:         name,
			Usage:        usage,
			Description:  desc,
			Flags:        pFlags,
			OnUsageError: onUsage,
			Action: func(ctx context.Context, c *cli.Command) error {
				if err := noArgs(c, ""); err != nil {
					return err
				}
				st := stateFrom(c, stdin, flags)
				if err := applyTimeout(c, st); err != nil {
					return err
				}
				return auth.Run(ctx, st, auth.Options{
					Provider: name,
					Force:    c.Bool("force"),
					DryRun:   c.Bool("dry-run"),
					Check:    c.Bool("check"),
					AsJSON:   c.Bool("json"),
					Quiet:    c.Bool("quiet"),
					Grants:   c.StringSlice("grant"),
				})
			},
		}
	}
	return &cli.Command{
		Name:         "login",
		Usage:        "Authenticate configured providers (gcp, github, workspace)",
		Description:  "Read-only with --check or --dry-run (--json supported); otherwise runs interactive provider authentication.\n\nExamples: dot login --check --json · dot login gcp --dry-run --json · dot login workspace --grant analytics.readonly",
		Flags:        loginFlags(),
		OnUsageError: onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			if c.Args().Len() > 0 {
				return errs.NewUsage("unknown provider: " + c.Args().First() + " (expected github, gcp, or workspace)")
			}
			st := stateFrom(c, stdin, flags)
			if err := applyTimeout(c, st); err != nil {
				return err
			}
			return auth.Run(ctx, st, auth.Options{
				Force:  c.Bool("force"),
				DryRun: c.Bool("dry-run"),
				Check:  c.Bool("check"),
				AsJSON: c.Bool("json"),
				Quiet:  c.Bool("quiet"),
			})
		},
		Commands: []*cli.Command{
			providerCmd("gcp", "Ensure Google Cloud and ADC both have usable credentials", false),
			providerCmd("github", "Ensure GitHub OAuth authentication and requested scopes", true),
			providerCmd("workspace", "Authenticate Google Workspace OAuth with configured scopes", true),
		},
	}
}

func privacyCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc, flags *runFlags) *cli.Command {
	return &cli.Command{
		Name:        "privacy",
		Usage:       "Scan directories and Git history for unapproved emails, SSH comments, and local tokens",
		ArgsUsage:   "[PATH...]",
		Description: "Read-only. --json emits scanned targets and findings. Reads untracked ~/.config/dot.yaml, ~/.config/dot.*.yaml, and ~/.config/git/config.* to catch private identifiers.\n\nExamples: dot privacy · dot privacy --staged -q · dot privacy ~/fmind/www --json",
		Metadata:    fishMeta(true),
		Flags: []cli.Flag{
			configFlag(),
			&cli.BoolFlag{Name: "staged", Usage: "Scan staged Git index blobs instead of working-tree files"},
			jsonFlag(),
			quietFlag(),
		},
		OnUsageError: onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			return privacy.Run(ctx, stateFrom(c, stdin, flags), privacy.Options{
				Paths:  c.Args().Slice(),
				Staged: c.Bool("staged"),
				AsJSON: c.Bool("json"),
				Quiet:  c.Bool("quiet"),
			})
		},
	}
}

func pullCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc, flags *runFlags) *cli.Command {
	return &cli.Command{
		Name:        "pull",
		Usage:       "Fast-forward configured repositories; never merges, rebases, or touches dirty checkouts",
		ArgsUsage:   "[PATH...]",
		Description: "Mutating (fast-forward only) unless --dry-run is set. Skips dirty worktrees and branches without an upstream; exits 1 on failure or divergence. --json emits pull outcomes (-q keeps actionable repositories).\n\nExamples: dot pull · dot pull --dry-run -q · dot pull --json ~/fmind/dot",
		Metadata:    fishMeta(true),
		Flags: []cli.Flag{
			configFlag(),
			dryRunFlag("Preview pending fast-forwards using cached refs without fetching or merging"),
			&cli.DurationFlag{Name: "timeout", Usage: "Per-repository Git timeout override (e.g. 30s, 2m)"},
			jsonFlag(),
			quietFlag(),
		},
		OnUsageError: onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			st := stateFrom(c, stdin, flags)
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

func reviewCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc, flags *runFlags) *cli.Command {
	return &cli.Command{
		Name:                      "review",
		Usage:                     "Run structured headless reviews (agy, pi, or copilot) with preflight checks and fail-closed validation",
		Description:               "Read-only against target files (captures frozen diff in temp dir). Prints a human-readable summary by default; pass -j/--json for validated JSON (single verdict or aggregated multi-agent report). --harness selects agy (default; supports code and factcheck), pi, or copilot (code mode only). --fail-on exits 1 when the verdict meets block or revise; --dry-run runs preflight and captures evidence without invoking the harness; -q/--quiet trims output. Uses dot.yaml review.{harness,model,effort,timeout} defaults.\n\nExamples: dot review · dot review --dry-run · dot review --harness pi --agent security · dot review --fail-on block --json · dot review --base origin/main --agent code --agent security · dot review --mode factcheck --extract /path/to/extract.md",
		DisableSliceFlagSeparator: true,
		Flags: []cli.Flag{
			configFlag(),
			&cli.StringFlag{Name: "harness", Usage: "Review harness: agy (default), pi, or copilot (factcheck requires agy)"},
			&cli.StringFlag{Name: "mode", Value: "code", Usage: "Review mode: code or factcheck"},
			&cli.StringSliceFlag{Name: "agent", Usage: "Reviewer agent name or role alias (e.g. code, design, security; repeatable)"},
			&cli.StringFlag{Name: "base", Usage: "Base Git ref to diff against in code mode"},
			&cli.StringFlag{Name: "model", Usage: "Model override for the selected harness (agy defaults to dot.yaml review.model or gemini-helium)"},
			&cli.StringFlag{Name: "effort", Usage: "Reasoning effort (agy defaults to dot.yaml review.effort or medium when model lacks suffix)"},
			&cli.StringFlag{Name: "timeout", Usage: "Per-agent review timeout (defaults to dot.yaml review.timeout or 20m)"},
			&cli.StringFlag{Name: "schema", TakesFile: true, Usage: "Path to custom JSON schema file (defaults to embedded review.schema.json)"},
			&cli.BoolFlag{Name: "print-schema", Usage: "Print the embedded review.schema.json and exit"},
			&cli.StringFlag{Name: "extract", TakesFile: true, Usage: "Sanitized extract file for --mode factcheck"},
			&cli.StringFlag{Name: "prompt", Usage: "Override default review prompt"},
			&cli.StringFlag{Name: "fail-on", Usage: "Exit 1 when verdict meets or exceeds severity: block or revise"},
			dryRunFlag("Run preflight, capture evidence, and show review plan without invoking the harness"),
			&cli.BoolFlag{Name: "skip-context-check", Usage: "Skip in-process context budget check in code mode"},
			&cli.BoolFlag{Name: "allow-repo-mcp", Usage: "Allow root .agents/mcp_config.json when running built-in fmind-review-* agents (inheritMcp: false)"},
			jsonFlag(),
			quietFlag(),
		},
		OnUsageError: onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := noArgs(c, ""); err != nil {
				return err
			}
			return review.Run(ctx, stateFrom(c, stdin, flags), review.Options{
				Harness:          c.String("harness"),
				Mode:             c.String("mode"),
				Agents:           c.StringSlice("agent"),
				Base:             c.String("base"),
				Model:            c.String("model"),
				Effort:           c.String("effort"),
				Timeout:          c.String("timeout"),
				Schema:           c.String("schema"),
				PrintSchema:      c.Bool("print-schema"),
				Extract:          c.String("extract"),
				Prompt:           c.String("prompt"),
				FailOn:           c.String("fail-on"),
				DryRun:           c.Bool("dry-run"),
				AsJSON:           c.Bool("json"),
				Quiet:            c.Bool("quiet"),
				SkipContextCheck: c.Bool("skip-context-check"),
				AllowRepoMCP:     c.Bool("allow-repo-mcp"),
			})
		},
	}
}

func statusCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc, flags *runFlags) *cli.Command {
	return &cli.Command{
		Name:        "status",
		Usage:       "Show repository status using cached upstream refs (--fetch refreshes them)",
		ArgsUsage:   "[PATH...]",
		Description: "Read-only (cached refs unless --fetch refreshes remotes). --json emits repository status records. Exits 1 when any repository cannot be inspected.\n\nExamples: dot status -q · dot status --fetch --json",
		Metadata:    fishMeta(true),
		Flags: []cli.Flag{
			configFlag(),
			jsonFlag(),
			quietFlag(),
			&cli.BoolFlag{Name: "fetch", Aliases: []string{"f"}, Usage: "Fetch remotes first so ahead/behind are current"},
			&cli.DurationFlag{Name: "timeout", Usage: "Per-repository Git timeout override (e.g. 15s, 1m)"},
		},
		OnUsageError: onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			st := stateFrom(c, stdin, flags)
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

func syncCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc, flags *runFlags) *cli.Command {
	return &cli.Command{
		Name:        "sync",
		Usage:       "Sync declarative JSON/JSONC configs, managed shell blocks, skill symlinks, and Fish completions",
		Description: "Read-only with --dry-run, --diff, or --check; otherwise atomically updates drifted targets while preserving host state. --dry-run exits 0; --check exits 1 on drift. --json reports apply, dry_run, or check outcomes (cannot combine with --diff). Use 'dot sync completions' to regenerate Fish completions for installed CLIs.\n\nExamples: dot sync · dot sync --dry-run --json · dot sync --diff · dot sync --check --json · dot sync completions --check",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:      "source",
				Sources:   cli.EnvVars("CHEZMOI_SOURCE_DIR"),
				Local:     true,
				TakesFile: true,
				Usage:     "dot repo root checkout (not dot/) containing configs/ and skills/",
			},
			localDryRunFlag("Preview pending updates without writing (exit 0; supports --json)"),
			&cli.BoolFlag{Name: "diff", Local: true, Usage: "Show unified diffs for pending changes without writing"},
			&cli.BoolFlag{Name: "check", Local: true, Usage: "Exit 1 if any managed configuration file would change"},
			jsonFlag(),
			quietFlag(),
		},
		OnUsageError: onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := noArgs(c, ""); err != nil {
				return err
			}
			return configsync.Run(ctx, stateFrom(c, stdin, flags), configsync.Options{
				Source: c.String("source"),
				Diff:   c.Bool("diff"),
				Check:  c.Bool("check"),
				DryRun: c.Bool("dry-run"),
				AsJSON: c.Bool("json"),
				Quiet:  c.Bool("quiet"),
			})
		},
		Commands: []*cli.Command{
			{
				Name:        "completions",
				Usage:       "Generate and syntax-check Fish completions for installed CLI tools",
				Description: "Writes active CLI completions atomically to ~/.config/fish/completions and prunes stale regular .fish files. With --check, validates active generators into a temporary directory without changing installed files.\n\nExamples: dot sync completions · dot sync completions --check · dot sync completions --check --json -q",
				Flags: []cli.Flag{
					&cli.BoolFlag{Name: "check", Usage: "Validate generators in a temp directory without writing ~/.config/fish/completions"},
					jsonFlag(),
					quietFlag(),
				},
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if err := noArgs(c, ""); err != nil {
						return err
					}
					return configsync.RunCompletions(ctx, stateFrom(c, stdin, flags), configsync.CompletionsOptions{
						Check:  c.Bool("check"),
						AsJSON: effectiveBool(c, "json"),
						Quiet:  effectiveBool(c, "quiet"),
					})
				},
			},
		},
	}
}

func trustCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc, flags *runFlags) *cli.Command {
	return &cli.Command{
		Name:        "trust",
		Usage:       "Pre-accept, check, list, or prune folder trust in agy, copilot, and pi",
		ArgsUsage:   "[PATH...|all]",
		Description: "Updates local Antigravity, Copilot, and Pi trust settings unless --dry-run or a read-only subcommand (check, list) is used. 'all' trusts configured repositories.\n\nExamples: dot trust . · dot trust --dry-run all · dot trust check . · dot trust list · dot trust prune --dry-run",
		Metadata:    fishMeta(true),
		Flags: []cli.Flag{
			localConfigFlag(),
			localDryRunFlag("Preview trust updates without writing"),
			jsonFlag(),
			quietFlag(),
		},
		OnUsageError: onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			return trust.RunApply(ctx, stateFrom(c, stdin, flags), trust.ApplyOptions{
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
				Description:  "Read-only. Verifies target folders and registered agy Remote Control projects across installed harnesses. 'all' is not supported.\n\nExamples: dot trust check . · dot trust check --json ~/fmind/dot",
				Metadata:     fishMeta(true),
				Flags:        []cli.Flag{configFlag(), jsonFlag(), quietFlag()},
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					return trust.RunCheck(ctx, stateFrom(c, stdin, flags), trust.CheckOptions{
						Targets: c.Args().Slice(),
						AsJSON:  effectiveBool(c, "json"),
						Quiet:   effectiveBool(c, "quiet"),
					})
				},
			},
			{
				Name:         "list",
				Aliases:      []string{"ls"},
				Usage:        "List existing harness trust entries and agy Remote Control projects",
				Description:  "Read-only. Flags stale, temp, and forbidden entries; exits 1 on forbidden entries. Alias: ls.\n\nExamples: dot trust list · dot trust ls --json · dot trust list -q",
				Flags:        []cli.Flag{jsonFlag(), quietFlag()},
				OnUsageError: onUsage,
				Action: func(_ context.Context, c *cli.Command) error {
					if err := noArgs(c, "usage: dot trust list [-j|--json] [-q|--quiet]"); err != nil {
						return err
					}
					return trust.RunList(stateFrom(c, stdin, flags), trust.ListOptions{
						AsJSON: effectiveBool(c, "json"),
						Quiet:  effectiveBool(c, "quiet"),
					})
				},
			},
			{
				Name:         "prune",
				Usage:        "Remove stale, temp, and forbidden trust entries across harnesses",
				Description:  "Removes stale, temp, and local forbidden entries (--dry-run previews). Exits 1 when non-local forbidden project files require manual removal.\n\nExamples: dot trust prune --dry-run · dot trust prune --json",
				Flags:        []cli.Flag{dryRunFlag("Preview trust entries that would be pruned without writing"), jsonFlag(), quietFlag()},
				OnUsageError: onUsage,
				Action: func(_ context.Context, c *cli.Command) error {
					if err := noArgs(c, "usage: dot trust prune [-n|--dry-run] [-j|--json] [-q|--quiet]"); err != nil {
						return err
					}
					return trust.RunPrune(stateFrom(c, stdin, flags), trust.PruneOptions{
						DryRun: c.Bool("dry-run"),
						AsJSON: effectiveBool(c, "json"),
						Quiet:  effectiveBool(c, "quiet"),
					})
				},
			},
		},
	}
}
