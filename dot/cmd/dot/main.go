// Command dot manages workstation dotfiles, configs, auth, and privacy checks.
//
// Usage:
//
//	dot [flags] <command> [flags] [args...]
//
// Commands:
//
//	check    Run read-only static security and hygiene checks
//	config   Show the resolved configuration file path and effective settings
//	context  Measure AGENTS.md, skill, and subagent discovery costs and duplicates
//	doctor   Check local workstation health (--deep probes auth and tool versions)
//	login    Authenticate configured providers (gcp, github, workspace)
//	privacy  Scan directories and Git history for private identifiers
//	pull     Fast-forward configured repositories without merging or rebasing
//	review   Run a structured headless agy review with fail-closed validation
//	secret   Inject a stored secret into a child process, or list, check, and store secrets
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
	"maps"
	"os"
	"os/signal"
	"slices"
	"strings"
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
	"github.com/fmind/dot/dot/internal/skillcheck"
	"github.com/fmind/dot/dot/internal/trust"
)

const rootDescription = `Exit codes: 0 success or broken pipe; 1 failure or unhealthy result; 2 usage error; 130 SIGINT; 143 SIGTERM.
Reports go to stdout; prompts and errors go to stderr.

Commands supporting --json (-j) emit one JSON object on stdout and JSON error envelopes on stderr.
Run dot COMMAND --help for contract details and examples.`

func rootFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{
			Name:    "config",
			Aliases: []string{"c"},
			Sources: cli.EnvVars("DOT_CONFIG_PATH"),
			Usage:   "Path to the configuration file",
		},
		&cli.BoolFlag{
			Name:  "no-color",
			Usage: "Disable ANSI color output",
		},
		&cli.BoolFlag{
			Name:    "version",
			Aliases: []string{"V"},
			Local:   true,
			Usage:   "print the version",
		},
	}
}

// Subcommand copies omit Sources so an explicit root --config always beats DOT_CONFIG_PATH.
func sharedFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{
			Name:    "config",
			Aliases: []string{"c"},
			Usage:   "Path to the configuration file",
		},
		&cli.BoolFlag{
			Name:  "no-color",
			Usage: "Disable ANSI color output",
		},
	}
}

func jsonFlag() cli.Flag {
	return &cli.BoolFlag{
		Name:    "json",
		Aliases: []string{"j"},
		Usage:   "Emit structured JSON",
	}
}

func quietFlag() cli.Flag {
	return &cli.BoolFlag{
		Name:    "quiet",
		Aliases: []string{"q"},
		Usage:   "Emit concise output (also filters or trims --json payloads)",
	}
}

func loginFlags() []cli.Flag {
	return append(sharedFlags(),
		&cli.BoolFlag{
			Name:    "force",
			Aliases: []string{"f"},
			Usage:   "Run authentication even when already ready or state is unknown",
		},
		&cli.BoolFlag{
			Name:    "dry-run",
			Aliases: []string{"n"},
			Usage:   "Show planned commands without running probes or making changes",
		},
		&cli.BoolFlag{
			Name:  "check",
			Usage: "Only probe readiness and exit 1 when a login is needed; never opens a login flow",
		},
		jsonFlag(),
		quietFlag(),
	)
}

func effectiveString(c *cli.Command, name string) string {
	for _, cmd := range c.Lineage() {
		if cmd.IsSet(name) {
			return cmd.String(name)
		}
	}
	return c.Root().String(name)
}

func effectiveBool(c *cli.Command, name string) bool {
	for _, cmd := range c.Lineage() {
		if cmd.IsSet(name) {
			return cmd.Bool(name)
		}
	}
	return c.Root().Bool(name)
}

func contextCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:        "context",
		Usage:       "Measure AGENTS.md, skill, and subagent discovery costs and duplicate names",
		Description: "Read-only. --json emits discovery counts, budgets, duplicates, and warnings (-q trims entries). Exit 0 on report or passing --check; 1 on failed --check or invalid input; 2 on usage error (--quiet with --details).\n\nExamples: dot context --check · dot context --source . --project . --details · dot context --check --json",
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
			if err := dotcli.NoArgs(c, ""); err != nil {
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
			if err := dotcli.NoArgs(c, ""); err != nil {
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
				desc += "\n\nA --grant scope skips --remove-scopes removal for that run; dot login github reconciles defaults again."
			}
		}
		return &cli.Command{
			Name:         name,
			Usage:        usage,
			Description:  desc,
			Flags:        flags,
			OnUsageError: onUsage,
			Action: func(ctx context.Context, c *cli.Command) error {
				if err := dotcli.NoArgs(c, ""); err != nil {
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
			if err := dotcli.NoArgs(c, ""); err != nil {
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
		Flags: append(sharedFlags(),
			&cli.BoolFlag{Name: "check", Usage: "Exit 1 unless every target is trusted across all installed harnesses"},
			&cli.BoolFlag{Name: "dry-run", Aliases: []string{"n"}, Usage: "Preview trust updates without writing"},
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

type runFlags struct {
	asJSON  bool
	noColor bool
}

func attachFlagCapture(cmd *cli.Command, capture func(*cli.Command)) {
	prevBefore := cmd.Before
	cmd.Before = func(ctx context.Context, c *cli.Command) (context.Context, error) {
		capture(c)
		if prevBefore != nil {
			return prevBefore(ctx, c)
		}
		return ctx, nil
	}
	for _, sub := range cmd.Commands {
		attachFlagCapture(sub, capture)
	}
}

func commandFlagSpecs(cmd *cli.Command) (valueFlags map[string]bool, hasJSON bool) {
	valueFlags = make(map[string]bool)
	for _, f := range cmd.Flags {
		takesVal := false
		if doc, ok := f.(cli.DocGenerationFlag); ok {
			takesVal = doc.TakesValue()
		}
		for _, n := range f.Names() {
			if n == "json" {
				hasJSON = true
			}
			if !takesVal {
				continue
			}
			if len(n) == 1 {
				valueFlags["-"+n] = true
			} else {
				valueFlags["--"+n] = true
			}
		}
	}
	return valueFlags, hasJSON
}

func findSubcommand(cmd *cli.Command, name string) *cli.Command {
	for _, sub := range cmd.Commands {
		if sub.Name == name || slices.Contains(sub.Aliases, name) {
			return sub
		}
	}
	return nil
}

func parseBoolToken(v string) (val, ok bool) {
	switch strings.ToLower(v) {
	case "1", "true", "t":
		return true, true
	case "0", "false", "f":
		return false, true
	default:
		return false, false
	}
}

func applyPrescanFlag(a string, seenJSON, noColor *bool) {
	switch {
	case a == "--json" || a == "-j":
		*seenJSON = true
	case strings.HasPrefix(a, "--json="):
		if b, ok := parseBoolToken(strings.TrimPrefix(a, "--json=")); ok {
			*seenJSON = b
		}
	case a == "--no-color":
		*noColor = true
	case strings.HasPrefix(a, "--no-color="):
		if b, ok := parseBoolToken(strings.TrimPrefix(a, "--no-color=")); ok {
			*noColor = b
		}
	}
}

func isAlwaysJSONPath(path []string) bool {
	if len(path) == 1 && path[0] == "review" {
		return true
	}
	return len(path) == 3 && path[0] == "tool" && path[1] == "github" && path[2] == "baseline"
}

func isAlwaysJSONCommand(cmd *cli.Command) bool {
	if cmd == nil {
		return false
	}
	lin := cmd.Lineage()
	if len(lin) < 2 {
		return false
	}
	path := make([]string, 0, len(lin)-1)
	for i := len(lin) - 2; i >= 0; i-- {
		path = append(path, lin[i].Name)
	}
	return isAlwaysJSONPath(path)
}

func isSecretModeFlag(cur *cli.Command, a string) bool {
	return cur.Name == "secret" && (a == "--check" || a == "--list" || a == "--set")
}

func prescanRunFlags(root *cli.Command, args []string) runFlags {
	cur := root
	var path []string
	valueFlags, hasJSON := commandFlagSpecs(cur)
	seenJSON := false
	noColor := false
	secretModeSeen := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			break
		}
		if valueFlags[a] {
			i++
			continue
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			if cur == root && (a == "--version" || a == "-V") {
				return runFlags{asJSON: false, noColor: noColor}
			}
			secretModeSeen = secretModeSeen || isSecretModeFlag(cur, a)
			applyPrescanFlag(a, &seenJSON, &noColor)
			continue
		}
		if cur.Name == "secret" && !secretModeSeen {
			break
		}
		if sub := findSubcommand(cur, a); sub != nil {
			cur = sub
			path = append(path, sub.Name)
			subVal, subJSON := commandFlagSpecs(cur)
			maps.Copy(valueFlags, subVal)
			hasJSON = hasJSON || subJSON
		}
	}
	return runFlags{
		asJSON:  isAlwaysJSONPath(path) || (hasJSON && seenJSON),
		noColor: noColor,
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
		Flags:                           rootFlags(),
		Before:                          handleRootVersion,
		Commands: []*cli.Command{
			{
				Name:         "check",
				Usage:        "Run read-only static security and hygiene checks",
				Description:  "Read-only static audits without executing untrusted code.\n\nExamples: dot check skill <dir> · dot check skill --json <dir>",
				Flags:        sharedFlags(),
				OnUsageError: onUsage,
				Action: func(_ context.Context, c *cli.Command) error {
					if c.Args().Len() > 0 {
						return errs.NewUsage("unknown check target: " + c.Args().First() + " (expected skill)")
					}
					return errs.NewUsage("missing check target (expected skill)")
				},
				Commands: []*cli.Command{
					{
						Name:         "skill",
						Usage:        "Statically audit an untrusted skill directory without executing code",
						ArgsUsage:    "<dir>",
						Description:  "Read-only. Flags symlinks, .git metadata, binaries, bytecode, executables outside scripts/, unsafe Unicode, hooks, and risky patterns. Exit 0 clean, 1 findings, 2 usage error.\n\nExamples: dot check skill <dir> · dot check skill --json <dir>",
						Flags:        append(sharedFlags(), jsonFlag()),
						OnUsageError: onUsage,
						Action: func(_ context.Context, c *cli.Command) error {
							if c.Args().Len() != 1 {
								return errs.NewUsage("expected one skill directory")
							}
							return skillcheck.Run(stateFrom(c, stdin), skillcheck.Options{
								Root:   c.Args().First(),
								AsJSON: c.Bool("json"),
							})
						},
					},
				},
			},
			configCmd(stdin, onUsage),
			contextCmd(stdin, onUsage),
			{
				Name:        "doctor",
				Usage:       "Check local workstation health; --deep also probes provider authentication",
				Description: "Read-only unless --fix is set. --json emits check outcomes and pass status. Exit 1 on any failed check (disk <10 GiB free, warns <20; --headroom also fails <1 GiB memory).\n\nExamples: dot doctor --deep · dot doctor --headroom · dot doctor -q --json",
				Flags: append(sharedFlags(),
					jsonFlag(),
					quietFlag(),
					&cli.BoolFlag{Name: "fix", Usage: "Repair local secret-file permissions"},
					&cli.BoolFlag{Name: "deep", Usage: "Also probe provider authentication and tool versions"},
					&cli.BoolFlag{Name: "headroom", Usage: "Only check disk (>=10 GiB) and memory (>=1 GiB) headroom"},
				),
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if err := dotcli.NoArgs(c, ""); err != nil {
						return err
					}
					return doctor.Run(ctx, stateFrom(c, stdin), doctor.Options{
						Fix:      c.Bool("fix"),
						Deep:     c.Bool("deep"),
						Headroom: c.Bool("headroom"),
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
				Description: "Mutating (fast-forward only). Skips dirty worktrees and branches without an upstream; exits 1 on failure or divergence. --json emits pull outcomes (-q keeps actionable repositories).\n\nExamples: dot pull · dot pull -q · dot pull --json ~/fmind/dot",
				Flags: append(sharedFlags(),
					jsonFlag(),
					quietFlag(),
				),
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					return repo.RunPull(ctx, stateFrom(c, stdin), repo.PullOptions{
						Paths:  c.Args().Slice(),
						AsJSON: c.Bool("json"),
						Quiet:  c.Bool("quiet"),
					})
				},
			},
			{
				Name:        "review",
				Usage:       "Run a structured headless agy review with preflight checks and fail-closed validation",
				Description: "Read-only against target files (captures frozen diff in temp dir). Emits validated structured_output JSON. Exit 0 valid verdict, 1 operational/preflight/verdict failure, 2 usage error.\n\nExamples: dot review --mode code --model gemini-helium --effort medium · dot review --mode factcheck --extract /path/to/extract.md --model gemini-helium --effort medium",
				Flags: append(sharedFlags(),
					&cli.StringFlag{Name: "mode", Value: "code", Usage: "Review mode: code or factcheck"},
					&cli.StringFlag{Name: "agent", Usage: "Reviewer agent name (defaults by mode)"},
					&cli.StringFlag{Name: "model", Usage: "Model alias for agy --model (required)"},
					&cli.StringFlag{Name: "effort", Usage: "Reasoning effort for agy --effort (none, low, medium, high, xhigh, max)"},
					&cli.StringFlag{Name: "timeout", Value: "20m", Usage: "Value for agy --print-timeout (e.g. 15m, 20m, 120s)"},
					&cli.StringFlag{Name: "schema", Usage: "Path to custom JSON schema file (defaults to embedded review.schema.json)"},
					&cli.StringFlag{Name: "extract", Usage: "Sanitized extract file for --mode factcheck"},
					&cli.StringFlag{Name: "prompt", Usage: "Override default review prompt"},
					&cli.BoolFlag{Name: "skip-context-check", Usage: "Skip in-process context budget check in code mode"},
				),
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if err := dotcli.NoArgs(c, ""); err != nil {
						return err
					}
					return review.Run(ctx, stateFrom(c, stdin), review.Options{
						Mode:             c.String("mode"),
						Agent:            c.String("agent"),
						Model:            c.String("model"),
						Effort:           c.String("effort"),
						Timeout:          c.String("timeout"),
						Schema:           c.String("schema"),
						Extract:          c.String("extract"),
						Prompt:           c.String("prompt"),
						SkipContextCheck: c.Bool("skip-context-check"),
					})
				},
			},
			secretCmd(stdin, onUsage, onExit, flags),
			{
				Name:        "status",
				Usage:       "Show repository status using cached upstream refs (--fetch refreshes them)",
				Description: "Read-only (cached refs unless --fetch refreshes remotes). --json emits repository status records. Exits 1 when any repository cannot be inspected.\n\nExamples: dot status -q · dot status --fetch --json",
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

func errorCodeFor(err error, exitCode int) string {
	if _, ok := errors.AsType[*errs.UsageError](err); ok {
		return "usage_error"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	if _, ok := errors.AsType[*errs.TimeoutError](err); ok {
		return "timeout"
	}
	if _, ok := errors.AsType[*errs.NotGitWorkTreeError](err); ok {
		return "not_git_work_tree"
	}
	if exitCode == 2 {
		return "usage_error"
	}
	return "runtime_error"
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
			_ = report.WriteJSONError(stderr, "usage_error", usageErr.Error(), "Run with --help for usage.")
		} else {
			_, _ = fmt.Fprintf(stderr, "dot: %s\n", usageErr.Error())
		}
		return 2
	}
	if ec, ok := errors.AsType[cli.ExitCoder](err); ok {
		if msg := err.Error(); msg != "" {
			if flags.asJSON {
				_ = report.WriteJSONError(stderr, errorCodeFor(err, ec.ExitCode()), msg, "")
			} else {
				_, _ = fmt.Fprintf(stderr, "dot: %s\n", msg)
			}
		}
		return ec.ExitCode()
	}
	if flags.asJSON {
		_ = report.WriteJSONError(stderr, errorCodeFor(err, 1), err.Error(), "")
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
