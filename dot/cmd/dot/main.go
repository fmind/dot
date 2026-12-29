// Command dot manages workstation dotfiles, configs, auth, and privacy checks.
//
// Usage:
//
//	dot [flags] <command> [flags] [args...]
//
// Commands:
//
//	check    Run read-only static checks (diff, mise, repo, skill)
//	config   Show, validate (--check), or initialize (init) workstation configuration
//	context  Measure global and project AGENTS.md, skill, and subagent discovery budgets
//	doctor   Check local workstation health (--deep or --only auth probes provider logins)
//	login    Authenticate configured providers (gcp, github, workspace)
//	privacy  Scan directories and Git history for unapproved emails, SSH comments, and local tokens
//	pull     Fast-forward configured repositories without merging, rebasing, or touching dirty checkouts
//	review   Run structured headless agy review(s) with preflight checks and fail-closed validation
//	secret   Inject stored secret(s) into a child process, or check, delete, list, and set secrets
//	status   Show repository status using cached upstream refs (--fetch refreshes them)
//	sync     Sync declarative JSON/JSONC configs, managed shell blocks, skill symlinks, and Fish completions
//	tool     Run compiled first-party skill helpers (github, go, gws, mise)
//	trust    Pre-accept, check, list, or prune folder trust in agy, copilot, and pi
//
// Global flags:
//
//	-c, --config string  path to configuration file (env: DOT_CONFIG_PATH)
//	--color string       color output mode: auto, always, or never
//	--no-color           disable ANSI color output
//	-V, --version        print the version
//
// Exit codes:
//
//	0    success or broken pipe (EPIPE)
//	1    failure or unhealthy result
//	2    invalid usage or arguments
//	130  interrupted by SIGINT
//	143  terminated by SIGTERM
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/urfave/cli/v3"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/auth"
	"github.com/fmind/dot/dot/internal/buildinfo"
	"github.com/fmind/dot/dot/internal/clix"
	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/configsync"
	"github.com/fmind/dot/dot/internal/contextbudget"
	"github.com/fmind/dot/dot/internal/doctor"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/privacy"
	"github.com/fmind/dot/dot/internal/repo"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/review"
	"github.com/fmind/dot/dot/internal/trust"
)

const rootDescription = `Exit codes: 0 success or broken pipe; 1 failure or unhealthy result; 2 usage error; 130 SIGINT; 143 SIGTERM.
Reports go to stdout; prompts and errors go to stderr.

-j/--json emits one deterministic JSON object on stdout and structured JSON error envelopes on stderr.
Run dot COMMAND --help for contract details and examples.`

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
		Metadata:    fishMeta(true, "project", "source"),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "project", Aliases: []string{"p"}, Value: ".", Usage: "Project root to measure (alternative to positional PATH)"},
			&cli.StringFlag{Name: "source", Usage: "dot repo root checkout (not dot/) to measure instead of installed ~/.agents"},
			&cli.BoolFlag{Name: "check", Usage: "Exit 1 at 5,000 instruction+skill or 2,000 subagent tokens per scope, or on duplicates"},
			&cli.BoolFlag{Name: "details", Usage: "Include per-file discovery and on-demand costs in text and --json output"},
			jsonFlag(),
			quietFlag(),
		},
		OnUsageError: onUsage,
		Action: func(_ context.Context, c *cli.Command) error {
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
			return contextbudget.Run(stateFrom(c, stdin, flags), contextbudget.Options{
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

func stateFrom(c *cli.Command, stdin io.Reader, flags *runFlags) *app.State {
	st := app.New(effectiveString(c, "config"), c.Bool("no-color"), stdin, c.Root().Writer, c.Root().ErrWriter)
	if mode, err := report.ParseColorMode(effectiveString(c, "color")); err == nil {
		st.ColorMode = mode
	}
	if flags != nil {
		st.ConfigExplicit = flags.explicitConfig
	}
	return st
}

func handleRootVersion(ctx context.Context, c *cli.Command, flags *runFlags) (context.Context, error) {
	if !c.Bool("version") {
		return ctx, nil
	}
	if flags != nil && flags.explicitConfig {
		return ctx, errs.NewUsage("flag --config is not supported with --version")
	}
	if c.Args().Len() > 0 {
		return ctx, errs.NewUsage("unexpected argument with --version: " + c.Args().First())
	}
	if _, err := fmt.Fprintf(c.Root().Writer, "dot version %s\n", c.Root().Version); err != nil {
		return ctx, err
	}
	return ctx, &errs.SilentExitError{Code: 0}
}

func runConfigShow(c *cli.Command, stdin io.Reader, flags *runFlags) error {
	st := stateFrom(c, stdin, flags)
	res, err := st.LoadResult()
	if err != nil {
		return err
	}
	return config.WriteReport(res, c.Root().Writer, st.Home, st.EffectiveColorMode(), c.Bool("json"), c.Bool("quiet"))
}

func resolveConfigHome(st *app.State) (string, error) {
	if st.Home != "" {
		return st.Home, nil
	}
	resolved, err := st.ResolveHome()
	if err != nil {
		if st.ConfigArg == "" {
			return "", err
		}
		return "", nil
	}
	return resolved, nil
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
			if err := clix.NoArgs(c, ""); err != nil {
				return err
			}
			if c.Bool("check") {
				st := stateFrom(c, stdin, flags)
				home, err := resolveConfigHome(st)
				if err != nil {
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
					if err := clix.NoArgs(c, ""); err != nil {
						return err
					}
					st := stateFrom(c, stdin, flags)
					home, err := resolveConfigHome(st)
					if err != nil {
						return err
					}
					return config.RunInit(config.InitOptions{
						Home:      home,
						ConfigArg: st.ConfigArg,
						Stdout:    c.Root().Writer,
						ColorMode: st.EffectiveColorMode(),
						DryRun:    c.Bool("dry-run"),
						Force:     c.Bool("force"),
						AsJSON:    c.Bool("json"),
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
					if err := clix.NoArgs(c, ""); err != nil {
						return err
					}
					return runConfigShow(c, stdin, flags)
				},
			},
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
				if err := clix.NoArgs(c, ""); err != nil {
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

func syncCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc, flags *runFlags) *cli.Command {
	return &cli.Command{
		Name:        "sync",
		Usage:       "Sync declarative JSON/JSONC configs, managed shell blocks, skill symlinks, and Fish completions",
		Description: "Read-only with --dry-run, --diff, or --check; otherwise atomically updates drifted targets while preserving host state. --dry-run exits 0; --check exits 1 on drift. --json reports apply, dry_run, or check outcomes (cannot combine with --diff). Use 'dot sync completions' to regenerate Fish completions for installed CLIs.\n\nExamples: dot sync · dot sync --dry-run --json · dot sync --diff · dot sync --check --json · dot sync completions --check",
		Metadata:    fishMeta(false, "source"),
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "source",
				Sources: cli.EnvVars("CHEZMOI_SOURCE_DIR"),
				Local:   true,
				Usage:   "dot repo root checkout (not dot/) containing configs/ and skills/",
			},
			localDryRunFlag("Preview pending updates without writing (exit 0; supports --json)"),
			&cli.BoolFlag{Name: "diff", Local: true, Usage: "Show unified diffs for pending changes without writing"},
			&cli.BoolFlag{Name: "check", Local: true, Usage: "Exit 1 if any managed configuration file would change"},
			jsonFlag(),
			quietFlag(),
		},
		OnUsageError: onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := clix.NoArgs(c, ""); err != nil {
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
					if err := clix.NoArgs(c, ""); err != nil {
						return err
					}
					return configsync.RunCompletions(ctx, stateFrom(c, stdin, flags), configsync.CompletionsOptions{
						Check:  c.Bool("check"),
						AsJSON: c.Bool("json"),
						Quiet:  c.Bool("quiet"),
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
			configFlag(),
			localDryRunFlag("Preview trust updates without writing"),
			jsonFlag(),
			quietFlag(),
		},
		OnUsageError: onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			return trust.Run(ctx, stateFrom(c, stdin, flags), trust.Options{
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
					return trust.Run(ctx, stateFrom(c, stdin, flags), trust.Options{
						Targets: c.Args().Slice(),
						Check:   true,
						AsJSON:  c.Bool("json"),
						Quiet:   c.Bool("quiet"),
					})
				},
			},
			{
				Name:         "list",
				Aliases:      []string{"ls"},
				Usage:        "List existing harness trust entries and agy Remote Control projects",
				Description:  "Read-only. Flags stale, temp, and forbidden entries; exits 1 on forbidden entries. Alias: ls.\n\nExamples: dot trust list · dot trust ls --json · dot trust list -q",
				Flags:        []cli.Flag{configFlag(), jsonFlag(), quietFlag()},
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if err := clix.NoArgs(c, "usage: dot trust list [-j|--json] [-q|--quiet]"); err != nil {
						return err
					}
					return trust.Run(ctx, stateFrom(c, stdin, flags), trust.Options{
						List:   true,
						AsJSON: c.Bool("json"),
						Quiet:  c.Bool("quiet"),
					})
				},
			},
			{
				Name:         "prune",
				Usage:        "Remove stale, temp, and forbidden trust entries across harnesses",
				Description:  "Removes stale, temp, and local forbidden entries (--dry-run previews). Exits 1 when non-local forbidden project files require manual removal.\n\nExamples: dot trust prune --dry-run · dot trust prune --json",
				Flags:        []cli.Flag{configFlag(), dryRunFlag("Preview trust entries that would be pruned without writing"), jsonFlag(), quietFlag()},
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if err := clix.NoArgs(c, "usage: dot trust prune [-n|--dry-run] [-j|--json] [-q|--quiet]"); err != nil {
						return err
					}
					return trust.Run(ctx, stateFrom(c, stdin, flags), trust.Options{
						Prune:  true,
						DryRun: c.Bool("dry-run"),
						AsJSON: c.Bool("json"),
						Quiet:  c.Bool("quiet"),
					})
				},
			},
		},
	}
}

func captureRunFlags(c *cli.Command, flags *runFlags) error {
	if c == nil || flags == nil || c.SkipFlagParsing {
		return nil
	}
	mode, err := resolveColorMode(c)
	if err != nil {
		return err
	}
	flags.noColor = c.Bool("no-color")
	flags.colorMode = mode
	if c.Root() == c {
		return nil
	}
	leaf := len(visibleSubcommands(c.Commands)) == 0
	if leaf || c.Bool("json") || isAlwaysJSONCommand(c) {
		flags.asJSON = c.Bool("json") || isAlwaysJSONCommand(c)
	}
	if flags.explicitConfig && (leaf || c.Name == "tool" || c.Name == "secret" || c.Name == "sync") && !commandAcceptsConfig(c) {
		return errs.NewUsage("flag --config is not supported by " + c.FullName())
	}
	return nil
}

func newCommandWithExit(stdin io.Reader, stdout, stderr io.Writer, unknownCmd *string, flags *runFlags, onExit func(int)) *cli.Command {
	capture := func(c *cli.Command) error {
		return captureRunFlags(c, flags)
	}
	onUsage := clix.OnUsageError

	root := &cli.Command{
		Name:                            "dot",
		Usage:                           "Manage workstation tools, repositories, and agent setup",
		Description:                     rootDescription,
		Version:                         buildinfo.EffectiveVersion(),
		HideVersion:                     true,
		Reader:                          stdin,
		Writer:                          stdout,
		ErrWriter:                       stderr,
		EnableShellCompletion:           true,
		ConfigureShellCompletionCommand: func(c *cli.Command) { configureFishCompletionWithFlags(c, flags) },
		ExitErrHandler:                  func(context.Context, *cli.Command, error) {},
		OnUsageError:                    onUsage,
		CommandNotFound:                 clix.CaptureCommandNotFound(unknownCmd),
		Metadata:                        fishMeta(false, "config"),
		Flags:                           rootFlags(),
		Before: func(ctx context.Context, c *cli.Command) (context.Context, error) {
			return handleRootVersion(ctx, c, flags)
		},
		Commands: []*cli.Command{
			checkCmd(stdin, onUsage, flags),
			configCmd(stdin, onUsage, flags),
			contextCmd(stdin, onUsage, flags),
			{
				Name:        "doctor",
				Usage:       "Check local workstation health (--deep or --only auth probes provider logins)",
				Description: "Read-only unless --fix is set. Runs auth (with --deep or --only auth), secrets, sync, systemd, docker, resources, tools, install, and agents groups. --only filters groups. --json emits check outcomes and pass status. --details requires --headroom and rejects --quiet. Exit 1 on any failed check (disk <10 GiB free, warns <20; --headroom also fails <1 GiB memory).\n\nExamples: dot doctor --deep · dot doctor --only auth · dot doctor --only sync,agents,secrets · dot doctor --headroom --details · dot doctor -q --json",
				Flags: []cli.Flag{
					configFlag(),
					jsonFlag(),
					quietFlag(),
					&cli.BoolFlag{Name: "fix", Usage: "Repair local secret-file permissions"},
					&cli.BoolFlag{Name: "deep", Usage: "Also probe provider authentication and tool versions"},
					&cli.BoolFlag{Name: "headroom", Usage: "Only check disk (>=10 GiB) and memory (>=1 GiB) headroom"},
					&cli.BoolFlag{Name: "details", Usage: "Include cache sizes with --headroom"},
					&cli.StringSliceFlag{Name: "only", Usage: "Limit checks to comma-separated or repeated groups (auth, secrets, sync, systemd, docker, resources, tools, install, agents)"},
					&cli.DurationFlag{Name: "timeout", Usage: "Per-probe timeout override (e.g. 15s, 1m)"},
				},
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if err := clix.NoArgs(c, ""); err != nil {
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
						Details:  c.Bool("details"),
						Only:     c.StringSlice("only"),
						AsJSON:   c.Bool("json"),
						Quiet:    c.Bool("quiet"),
					})
				},
			},
			loginCmd(stdin, onUsage, flags),
			{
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
			},
			{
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
			},
			{
				Name:                      "review",
				Usage:                     "Run structured headless agy review(s) with preflight checks and fail-closed validation",
				Description:               "Read-only against target files (captures frozen diff in temp dir). Prints a human-readable summary by default; pass -j/--json for validated JSON (single verdict or aggregated multi-agent report). --fail-on exits 1 when the verdict meets block or revise; --dry-run runs preflight and captures evidence without invoking agy; -q/--quiet trims output. Uses dot.yaml review.{model,effort,timeout} defaults (falling back to gemini-helium, medium, 20m).\n\nExamples: dot review · dot review --dry-run · dot review --fail-on block --json · dot review --base origin/main --agent code --agent security · dot review --mode factcheck --extract /path/to/extract.md",
				DisableSliceFlagSeparator: true,
				Metadata:                  fishMeta(false, "extract", "schema"),
				Flags: []cli.Flag{
					configFlag(),
					&cli.StringFlag{Name: "mode", Value: "code", Usage: "Review mode: code or factcheck"},
					&cli.StringSliceFlag{Name: "agent", Usage: "Reviewer agent name or role alias (code, design, factcheck, human, project, security, uiux, visuals; repeatable)"},
					&cli.StringFlag{Name: "base", Usage: "Base Git ref to diff against in code mode"},
					&cli.StringFlag{Name: "model", Usage: "Model alias for agy --model (defaults to dot.yaml review.model or gemini-helium)"},
					&cli.StringFlag{Name: "effort", Usage: "Reasoning effort for agy --effort (defaults to dot.yaml review.effort or medium when model lacks suffix)"},
					&cli.StringFlag{Name: "timeout", Usage: "Value for agy --print-timeout (defaults to dot.yaml review.timeout or 20m)"},
					&cli.StringFlag{Name: "schema", Usage: "Path to custom JSON schema file (defaults to embedded review.schema.json)"},
					&cli.BoolFlag{Name: "print-schema", Usage: "Print the embedded review.schema.json and exit"},
					&cli.StringFlag{Name: "extract", Usage: "Sanitized extract file for --mode factcheck"},
					&cli.StringFlag{Name: "prompt", Usage: "Override default review prompt"},
					&cli.StringFlag{Name: "fail-on", Usage: "Exit 1 when verdict meets or exceeds severity: block or revise"},
					dryRunFlag("Run preflight, capture evidence, and show review plan without invoking agy"),
					&cli.BoolFlag{Name: "skip-context-check", Usage: "Skip in-process context budget check in code mode"},
					&cli.BoolFlag{Name: "allow-repo-mcp", Usage: "Allow root .agents/mcp_config.json when running built-in fmind-review-* agents (inheritMcp: false)"},
					jsonFlag(),
					quietFlag(),
				},
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if err := clix.NoArgs(c, ""); err != nil {
						return err
					}
					return review.Run(ctx, stateFrom(c, stdin, flags), review.Options{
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
			},
			secretCmd(stdin, onUsage, onExit),
			{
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
			},
			syncCmd(stdin, onUsage, flags),
			toolCmd(stdin, onUsage),
			trustCmd(stdin, onUsage, flags),
		},
	}
	attachFlagCapture(root, capture)
	return root
}

func runCLIWithExit(args []string, stdin io.Reader, stdout, stderr io.Writer, onExit func(int)) int {
	ctx, stop := app.SignalContext()
	defer stop()

	var unknownCmd string
	var flags runFlags
	rootCmd := newCommandWithExit(stdin, stdout, stderr, &unknownCmd, &flags, onExit)
	flags = prescanRunFlags(rootCmd, args[1:])
	err := rootCmd.Run(ctx, args)
	if err == nil && unknownCmd != "" {
		err = errs.NewUsage("unknown command: " + unknownCmd)
	}
	if code, handled := app.HandleEarlyExit(ctx, err, stderr); handled {
		return code
	}
	if usageErr, ok := errors.AsType[*errs.UsageError](err); ok {
		if flags.asJSON {
			_, hint := errorEnvelopeFor(usageErr, 2)
			_ = report.WriteJSONError(stderr, "usage_error", usageErr.Error(), hint)
		} else {
			_, _ = fmt.Fprintf(stderr, "dot: %s\n", usageErr.Error())
		}
		return 2
	}
	if ec, ok := errors.AsType[cli.ExitCoder](err); ok {
		if msg := err.Error(); msg != "" {
			if flags.asJSON {
				code, hint := errorEnvelopeFor(err, ec.ExitCode())
				_ = report.WriteJSONError(stderr, code, msg, hint)
			} else {
				_, _ = fmt.Fprintf(stderr, "dot: %s\n", msg)
			}
		}
		return ec.ExitCode()
	}
	if flags.asJSON {
		code, hint := errorEnvelopeFor(err, 1)
		_ = report.WriteJSONError(stderr, code, err.Error(), hint)
	} else {
		colorMode := flags.colorMode
		if flags.noColor {
			colorMode = report.ColorNever
		}
		prefix := report.Style("dot:", "fail", report.UseColorMode(stderr, colorMode))
		_, _ = fmt.Fprintf(stderr, "%s %s\n", prefix, err)
		if hint := textHintFor(err); hint != "" {
			_, _ = fmt.Fprintf(stderr, "hint: %s\n", hint)
		}
	}
	return 1
}

func main() {
	// Handle SIGPIPE in Go so broken pipes return EPIPE without leaking SIG_IGN to child processes.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	os.Exit(runCLIWithExit(os.Args, os.Stdin, os.Stdout, os.Stderr, os.Exit))
}
