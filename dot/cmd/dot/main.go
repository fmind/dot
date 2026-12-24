// Command dot manages workstation dotfiles, configs, auth, and privacy checks.
//
// Usage:
//
//	dot [flags] <command> [flags] [args...]
//
// Commands:
//
//	check    Run read-only static security, diff, and repository alignment checks
//	config   Show the resolved configuration file path and effective settings
//	context  Measure AGENTS.md, skill, and subagent discovery costs and duplicates
//	doctor   Check local workstation health (--deep probes auth and tool versions)
//	login    Authenticate configured providers (gcp, github, workspace)
//	privacy  Scan directories and Git history for private identifiers
//	pull     Fast-forward configured repositories without merging or rebasing
//	review   Run a structured headless agy review with fail-closed validation
//	secret   Inject stored secret(s) into a child process, or list, check, store, and delete secrets
//	status   Show repository status using cached upstream refs
//	sync     Sync declarative JSON/JSONC configs, shell blocks, and skill links
//	tool     Run compiled first-party skill helper commands
//	trust    Pre-accept folder trust in agy, copilot, and pi
//
// Global flags:
//
//	-c, --config string  path to configuration file (env: DOT_CONFIG_PATH)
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

	"github.com/fmind/dot/dot/internal/auth"
	"github.com/fmind/dot/dot/internal/buildinfo"
	dotcli "github.com/fmind/dot/dot/internal/cli"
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

func loginFlags() []cli.Flag {
	return append(sharedFlags(),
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
		jsonFlag(),
		quietFlag(),
	)
}

func contextCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:        "context",
		Usage:       "Measure AGENTS.md, skill, and subagent discovery costs and duplicate names",
		Description: "Read-only. --json emits discovery counts, budgets, duplicates, and warnings (-q trims entries). Exit 0 on report or passing --check; 1 on failed --check or invalid input; 2 on usage error (--quiet with --details).\n\nExamples: dot context --check · dot context --source . --project . --details · dot context --check --json",
		Metadata:    fishMeta(false, "project", "source"),
		Flags: append(sharedFlags(),
			&cli.StringFlag{Name: "project", Aliases: []string{"p"}, Value: ".", Usage: "Project root to measure"},
			&cli.StringFlag{Name: "source", Usage: "Measure a dot source checkout instead of installed global files"},
			&cli.BoolFlag{Name: "check", Usage: "Exit 1 at 5,000 instruction+skill or 2,000 subagent tokens per scope, or on duplicates"},
			&cli.BoolFlag{Name: "details", Usage: "Include source paths and on-demand file costs in text output"},
			jsonFlag(),
			quietFlag(),
		),
		OnUsageError: onUsage,
		Action: func(_ context.Context, c *cli.Command) error {
			if err := checkNoArgs(c); err != nil {
				return err
			}
			return contextbudget.Run(stateFrom(c, stdin), contextbudget.Options{
				Project: c.String("project"),
				Source:  c.String("source"),
				Check:   c.Bool("check"),
				Details: c.Bool("details"),
				AsJSON:  c.Bool("json"),
				Quiet:   c.Bool("quiet"),
			})
		},
	}
}

func stateFrom(c *cli.Command, stdin io.Reader) *dotcli.State {
	return dotcli.New(effectiveString(c, "config"), effectiveBool(c, "no-color"), stdin, c.Root().Writer, c.Root().ErrWriter)
}

func handleRootVersion(ctx context.Context, c *cli.Command) (context.Context, error) {
	if !c.Bool("version") {
		return ctx, nil
	}
	if c.Args().Len() > 0 {
		return ctx, errs.NewUsage("unexpected argument with --version: " + c.Args().First())
	}
	if _, err := fmt.Fprintf(c.Root().Writer, "dot version %s\n", c.Root().Version); err != nil {
		return ctx, err
	}
	return ctx, &errs.SilentExitError{Code: 0}
}

func configCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "config",
		Usage:        "Show the resolved configuration file path and effective settings",
		Description:  "Read-only. --json emits effective settings with bundled and extra scope catalogs. Falls back to built-in defaults when ~/.config/dot.yaml is absent.\n\nExamples: dot config · dot config --json · dot config -c ~/.config/dot.yaml",
		Flags:        append(sharedFlags(), jsonFlag()),
		OnUsageError: onUsage,
		Action: func(_ context.Context, c *cli.Command) error {
			if err := checkNoArgs(c); err != nil {
				return err
			}
			st := stateFrom(c, stdin)
			res, err := st.LoadResult()
			if err != nil {
				return err
			}
			home, err := st.ResolveHome()
			if err != nil {
				return err
			}
			return config.WriteReport(res, c.Root().Writer, home, effectiveBool(c, "no-color"), c.Bool("json"))
		},
	}
}

func loginCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc) *cli.Command {
	providerCmd := func(name, usage string, withGrant bool) *cli.Command {
		flags := loginFlags()
		desc := "Read-only with --check or --dry-run (--json supported); otherwise runs interactive provider authentication."
		if withGrant {
			flags = append(flags, &cli.StringSliceFlag{
				Name:  "grant",
				Usage: "Also request this one-off scope; repeat for several",
			})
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
			Flags:        flags,
			OnUsageError: onUsage,
			Action: func(ctx context.Context, c *cli.Command) error {
				if err := checkNoArgs(c); err != nil {
					return err
				}
				return auth.Run(ctx, stateFrom(c, stdin), auth.Options{
					Provider: name,
					Force:    effectiveBool(c, "force"),
					DryRun:   effectiveBool(c, "dry-run"),
					Check:    effectiveBool(c, "check"),
					AsJSON:   effectiveBool(c, "json"),
					Quiet:    effectiveBool(c, "quiet"),
					Grants:   c.StringSlice("grant"),
				})
			},
		}
	}
	return &cli.Command{
		Name:         "login",
		Usage:        "Log in where needed to configured providers, or to one named provider",
		Description:  "Read-only with --check or --dry-run (--json supported); otherwise runs interactive provider authentication.\n\nExamples: dot login --check --json · dot login gcp --dry-run --json · dot login workspace --grant analytics.readonly",
		Flags:        loginFlags(),
		OnUsageError: onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			if c.Args().Len() > 0 {
				return errs.NewUsage("unknown provider: " + c.Args().First() + " (expected github, gcp, or workspace)")
			}
			return auth.Run(ctx, stateFrom(c, stdin), auth.Options{
				Force:  effectiveBool(c, "force"),
				DryRun: effectiveBool(c, "dry-run"),
				Check:  effectiveBool(c, "check"),
				AsJSON: effectiveBool(c, "json"),
				Quiet:  effectiveBool(c, "quiet"),
			})
		},
		Commands: []*cli.Command{
			providerCmd("gcp", "Ensure Google Cloud and ADC both have usable credentials", false),
			providerCmd("github", "Ensure GitHub OAuth authentication and requested scopes", true),
			providerCmd("workspace", "Authenticate Google Workspace OAuth with configured scopes", true),
		},
	}
}

func syncCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:        "sync",
		Usage:       "Sync declarative JSON/JSONC configs, managed shell blocks, and skill symlinks",
		Description: "Read-only with --diff or --check; otherwise atomically updates drifted targets while preserving host state. --json reports apply or --check outcomes (cannot combine with --diff).\n\nExamples: dot sync · dot sync --diff · dot sync --check --json",
		Metadata:    fishMeta(false, "source"),
		Flags: append(sharedFlags(),
			&cli.StringFlag{
				Name:    "source",
				Sources: cli.EnvVars("CHEZMOI_SOURCE_DIR"),
				Usage:   "Chezmoi source directory containing configs/ and skills/",
			},
			&cli.BoolFlag{Name: "diff", Usage: "Show unified diffs for pending changes without writing"},
			&cli.BoolFlag{Name: "check", Usage: "Exit 1 if any managed configuration file would change"},
			jsonFlag(),
			quietFlag(),
		),
		OnUsageError: onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := checkNoArgs(c); err != nil {
				return err
			}
			return configsync.Run(ctx, stateFrom(c, stdin), configsync.Options{
				Source: c.String("source"),
				Diff:   c.Bool("diff"),
				Check:  c.Bool("check"),
				AsJSON: c.Bool("json"),
				Quiet:  c.Bool("quiet"),
			})
		},
	}
}

func trustCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:        "trust",
		Usage:       "Pre-accept folder trust in agy, copilot, and pi and add agy Remote Control projects",
		Description: "Read-only with --check or --dry-run; otherwise updates local Antigravity, Copilot, and Pi trust settings. --json emits check, dry-run, or apply outcomes. 'all' cannot be combined with --check.\n\nExamples: dot trust . · dot trust --check --json . · dot trust --dry-run all",
		Metadata:    fishMeta(true),
		Flags: append(sharedFlags(),
			&cli.BoolFlag{Name: "check", Usage: "Exit 1 unless every target is trusted across all installed harnesses"},
			dryRunFlag("Preview trust updates without writing"),
			jsonFlag(),
			quietFlag(),
		),
		OnUsageError: onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			return trust.Run(ctx, stateFrom(c, stdin), trust.Options{
				Targets: c.Args().Slice(),
				Check:   c.Bool("check"),
				DryRun:  c.Bool("dry-run"),
				AsJSON:  c.Bool("json"),
				Quiet:   c.Bool("quiet"),
			})
		},
	}
}

func newCommand(stdin io.Reader, stdout, stderr io.Writer, unknownCmd *string, flags *runFlags) *cli.Command {
	return newCommandWithExit(stdin, stdout, stderr, unknownCmd, flags, nil)
}

func newCommandWithExit(stdin io.Reader, stdout, stderr io.Writer, unknownCmd *string, flags *runFlags, onExit func(int)) *cli.Command {
	capture := func(c *cli.Command) {
		if c == nil || flags == nil || c.SkipFlagParsing {
			return
		}
		if c.Root() == c {
			flags.noColor = c.Bool("no-color")
			return
		}
		flags.noColor = effectiveBool(c, "no-color")
		flags.asJSON = effectiveBool(c, "json") || isAlwaysJSONCommand(c)
	}
	onUsage := func(_ context.Context, _ *cli.Command, err error, _ bool) error {
		return cli.Exit(errs.NewUsage(err.Error()), 2)
	}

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
		ConfigureShellCompletionCommand: configureFishCompletion,
		ExitErrHandler:                  func(context.Context, *cli.Command, error) {},
		OnUsageError:                    onUsage,
		CommandNotFound:                 dotcli.CaptureCommandNotFound(unknownCmd),
		Metadata:                        fishMeta(false, "config"),
		Flags:                           rootFlags(),
		Before:                          handleRootVersion,
		Commands: []*cli.Command{
			checkCmd(stdin, onUsage),
			configCmd(stdin, onUsage),
			contextCmd(stdin, onUsage),
			{
				Name:        "doctor",
				Usage:       "Check local workstation health; --deep also probes provider authentication",
				Description: "Read-only unless --fix is set. --json emits check outcomes and pass status. --details requires --headroom and rejects --quiet. Exit 1 on any failed check (disk <10 GiB free, warns <20; --headroom also fails <1 GiB memory).\n\nExamples: dot doctor --deep · dot doctor --headroom --details · dot doctor -q --json",
				Flags: append(sharedFlags(),
					jsonFlag(),
					quietFlag(),
					&cli.BoolFlag{Name: "fix", Usage: "Repair local secret-file permissions"},
					&cli.BoolFlag{Name: "deep", Usage: "Also probe provider authentication and tool versions"},
					&cli.BoolFlag{Name: "headroom", Usage: "Only check disk (>=10 GiB) and memory (>=1 GiB) headroom"},
					&cli.BoolFlag{Name: "details", Usage: "Include cache sizes with --headroom"},
				),
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if err := checkNoArgs(c); err != nil {
						return err
					}
					return doctor.Run(ctx, stateFrom(c, stdin), doctor.Options{
						Fix:      c.Bool("fix"),
						Deep:     c.Bool("deep"),
						Headroom: c.Bool("headroom"),
						Details:  c.Bool("details"),
						AsJSON:   c.Bool("json"),
						Quiet:    c.Bool("quiet"),
					})
				},
			},
			loginCmd(stdin, onUsage),
			{
				Name:        "privacy",
				Usage:       "Scan directories and Git history for unapproved emails, SSH comments, and local tokens",
				Description: "Read-only. --json emits scanned targets and findings. Reads untracked ~/.config/dot.yaml, ~/.config/dot.*.yaml, and ~/.config/git/config.* to catch private identifiers.\n\nExamples: dot privacy · dot privacy --staged -q · dot privacy ~/fmind/www --json",
				Metadata:    fishMeta(true),
				Flags: append(sharedFlags(),
					&cli.BoolFlag{Name: "staged", Usage: "Scan staged Git index blobs instead of working-tree files"},
					jsonFlag(),
					quietFlag(),
				),
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					return privacy.Run(ctx, stateFrom(c, stdin), privacy.Options{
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
				Description: "Mutating (fast-forward only) unless --dry-run is set. Skips dirty worktrees and branches without an upstream; exits 1 on failure or divergence. --json emits pull outcomes (-q keeps actionable repositories).\n\nExamples: dot pull · dot pull --dry-run -q · dot pull --json ~/fmind/dot",
				Metadata:    fishMeta(true),
				Flags: append(sharedFlags(),
					dryRunFlag("Preview pending fast-forwards using cached refs without fetching or merging"),
					jsonFlag(),
					quietFlag(),
				),
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					return repo.RunPull(ctx, stateFrom(c, stdin), repo.PullOptions{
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
				Description:               "Read-only against target files (captures frozen diff in temp dir). Always emits validated JSON (single verdict or aggregated multi-agent report). Defaults to gemini-helium at medium effort.\n\nExamples: dot review · dot review --base origin/main --agent code --agent security · dot review --mode factcheck --extract /path/to/extract.md",
				DisableSliceFlagSeparator: true,
				Metadata:                  fishMeta(false, "extract", "schema"),
				Flags: append(sharedFlags(),
					&cli.StringFlag{Name: "mode", Value: "code", Usage: "Review mode: code or factcheck"},
					&cli.StringSliceFlag{Name: "agent", Usage: "Reviewer agent name or short role alias (repeatable for parallel fan-out)"},
					&cli.StringFlag{Name: "base", Usage: "Base Git ref to diff against in code mode"},
					&cli.StringFlag{Name: "model", Usage: "Model alias for agy --model (defaults to gemini-helium)"},
					&cli.StringFlag{Name: "effort", Usage: "Reasoning effort for agy --effort (defaults to medium when model lacks suffix)"},
					&cli.StringFlag{Name: "timeout", Value: "20m", Usage: "Value for agy --print-timeout (e.g. 15m, 20m, 120s)"},
					&cli.StringFlag{Name: "schema", Usage: "Path to custom JSON schema file (defaults to embedded review.schema.json)"},
					&cli.StringFlag{Name: "extract", Usage: "Sanitized extract file for --mode factcheck"},
					&cli.StringFlag{Name: "prompt", Usage: "Override default review prompt"},
					&cli.BoolFlag{Name: "skip-context-check", Usage: "Skip in-process context budget check in code mode"},
					&cli.BoolFlag{Name: "allow-repo-mcp", Usage: "Allow root .agents/mcp_config.json when running built-in fmind-review-* agents (inheritMcp: false)"},
					jsonFlag(),
				),
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if err := checkNoArgs(c); err != nil {
						return err
					}
					return review.Run(ctx, stateFrom(c, stdin), review.Options{
						Mode:             c.String("mode"),
						Agents:           c.StringSlice("agent"),
						Base:             c.String("base"),
						Model:            c.String("model"),
						Effort:           c.String("effort"),
						Timeout:          c.String("timeout"),
						Schema:           c.String("schema"),
						Extract:          c.String("extract"),
						Prompt:           c.String("prompt"),
						SkipContextCheck: c.Bool("skip-context-check"),
						AllowRepoMCP:     c.Bool("allow-repo-mcp"),
					})
				},
			},
			secretCmd(stdin, onUsage, onExit, flags),
			{
				Name:        "status",
				Usage:       "Show repository status using cached upstream refs (--fetch refreshes them)",
				Description: "Read-only (cached refs unless --fetch refreshes remotes). --json emits repository status records. Exits 1 when any repository cannot be inspected.\n\nExamples: dot status -q · dot status --fetch --json",
				Metadata:    fishMeta(true),
				Flags: append(sharedFlags(),
					jsonFlag(),
					quietFlag(),
					&cli.BoolFlag{Name: "fetch", Aliases: []string{"f"}, Usage: "Fetch remotes first so ahead/behind are current"},
				),
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					return repo.RunStatus(ctx, stateFrom(c, stdin), repo.StatusOptions{
						Paths:  c.Args().Slice(),
						AsJSON: c.Bool("json"),
						Quiet:  c.Bool("quiet"),
						Fetch:  c.Bool("fetch"),
					})
				},
			},
			syncCmd(stdin, onUsage),
			toolCmd(stdin, onUsage),
			trustCmd(stdin, onUsage),
		},
	}
	attachFlagCapture(root, capture)
	return root
}

func runCLI(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return runCLIWithExit(args, stdin, stdout, stderr, nil)
}

func runCLIWithExit(args []string, stdin io.Reader, stdout, stderr io.Writer, onExit func(int)) int {
	ctx, stop := dotcli.SignalContext()
	defer stop()

	var unknownCmd string
	var flags runFlags
	rootCmd := newCommandWithExit(stdin, stdout, stderr, &unknownCmd, &flags, onExit)
	flags = prescanRunFlags(rootCmd, args[1:])
	err := rootCmd.Run(ctx, args)
	if err == nil && unknownCmd != "" {
		err = errs.NewUsage("unknown command: " + unknownCmd)
	}
	if code, handled := dotcli.HandleEarlyExit(ctx, err, stderr); handled {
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
		prefix := report.Style("dot:", "fail", report.UseColor(stderr, flags.noColor))
		_, _ = fmt.Fprintf(stderr, "%s %s\n", prefix, err)
	}
	return 1
}

func main() {
	// Handle SIGPIPE in Go so broken pipes return EPIPE without leaking SIG_IGN to child processes.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	os.Exit(runCLIWithExit(os.Args, os.Stdin, os.Stdout, os.Stderr, os.Exit))
}
