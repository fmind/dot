// Command tasks runs repository maintenance and verification helpers for fmind/dot.
//
// Usage:
//
//	go -C dot run ./cmd/tasks <command> [flags] [args...]
//
// Commands:
//
//	build            Build static, stamped dot binary under dot/dist/
//	check            Run one static repository check (chezmoi-render, fish, mise-audit, privacy, shell, shell-yaml, or tofu-validate)
//	completions      Generate Fish completions for installed CLI tools
//	coverage         Run the Go test suite with merged GOCOVERDIR coverage thresholds
//	deploy           Atomically install the built dot binary into ~/.local/bin
//	mise-refresh     Refresh, upgrade, or check the source-owned workstation mise lock
//	release-secrets  Verify or sync GitHub release environment secrets and v* tag policies
//	skill-contracts  Validate first-party skill contracts or sync guide indexes
//	template-pins    Verify or sync template versions against canonical repo pins
//	theme-pin        Advance the fmind/theme pin in .chezmoiexternal.toml.tmpl
//
// Exit codes:
//
//	0    success or broken pipe (EPIPE)
//	1    runtime failure or failed check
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
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
)

func newCommand(stdin io.Reader, stdout, stderr io.Writer, unknownCmd *string) *cli.Command {
	onUsage := func(_ context.Context, _ *cli.Command, err error, _ bool) error {
		return cli.Exit(errs.NewUsage(err.Error()), 2)
	}
	return &cli.Command{
		Name:            "tasks",
		Usage:           "Repository maintenance tasks for fmind/dot",
		Reader:          stdin,
		Writer:          stdout,
		ErrWriter:       stderr,
		ExitErrHandler:  func(context.Context, *cli.Command, error) {},
		OnUsageError:    onUsage,
		CommandNotFound: app.CaptureCommandNotFound(unknownCmd),
		Commands: []*cli.Command{
			buildCmd(onUsage),
			checkCmd(onUsage, stdin, stdout, stderr),
			completionsCmd(onUsage, stdout),
			coverageCmd(onUsage, stdout, stderr),
			deployCmd(onUsage),
			miseRefreshCmd(onUsage),
			releaseSecretsCmd(onUsage, stdout, stderr),
			skillContractsCmd(onUsage, stdout, stderr),
			templatePinsCmd(onUsage, stdout, stderr),
			themePinCmd(onUsage, stdout, stderr),
		},
	}
}

func buildCmd(onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "build",
		Usage:        "Build static, stamped dot binary under dot/dist/",
		OnUsageError: onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := app.NoArgs(c, ""); err != nil {
				return err
			}
			root, err := findRoot()
			if err != nil {
				return err
			}
			return buildBinary(ctx, root, runner.NewOSRunner())
		},
	}
}

func checkCmd(onUsage cli.OnUsageErrorFunc, stdin io.Reader, stdout, stderr io.Writer) *cli.Command {
	sub := func(name, usage string, fn func(context.Context, string, runner.Runner) error) *cli.Command {
		return &cli.Command{
			Name:         name,
			Usage:        usage,
			OnUsageError: onUsage,
			Action: func(ctx context.Context, c *cli.Command) error {
				if err := app.NoArgs(c, ""); err != nil {
					return err
				}
				root, err := findRoot()
				if err != nil {
					return err
				}
				return fn(ctx, root, runner.NewOSRunner())
			},
		}
	}
	return &cli.Command{
		Name:         "check",
		Usage:        "Run one static repository check",
		OnUsageError: onUsage,
		Action: func(_ context.Context, c *cli.Command) error {
			const expected = "expected chezmoi-render, fish, mise-audit, privacy, shell, shell-yaml, or tofu-validate"
			if c.Args().Len() > 0 {
				return errs.NewUsage("unknown check target: " + c.Args().First() + " (" + expected + ")")
			}
			return errs.NewUsage("missing check target (" + expected + ")")
		},
		Commands: []*cli.Command{
			sub("chezmoi-render", "Validate chezmoi init and dry-run apply", checkChezmoiRender),
			sub("fish", "Syntax-check every Fish script under dot_config/fish", checkFish),
			sub("mise-audit", "Audit repo and global mise lockfiles", func(ctx context.Context, root string, r runner.Runner) error {
				return checkMiseAudit(ctx, root, r, stderr)
			}),
			sub("privacy", "Scan repository working tree for privacy regressions", func(ctx context.Context, root string, r runner.Runner) error {
				return checkPrivacy(ctx, root, r, stdin, stdout, stderr)
			}),
			sub("shell", "Lint and format-check shell scripts and run_*.sh.tmpl templates", checkShell),
			sub("shell-yaml", "Lint managed shell blocks from configs/shell.yaml", checkShellYAML),
			sub("tofu-validate", "Stage and validate OpenTofu template directories", checkTofuValidate),
		},
	}
}

func completionsCmd(onUsage cli.OnUsageErrorFunc, stdout io.Writer) *cli.Command {
	return &cli.Command{
		Name:         "completions",
		Usage:        "Generate Fish completions for installed CLI tools",
		Flags:        []cli.Flag{&cli.BoolFlag{Name: "check", Usage: "Validate generators in a temp directory without writing ~/.config/fish/completions"}},
		OnUsageError: onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := app.NoArgs(c, ""); err != nil {
				return err
			}
			return runCompletions(ctx, runner.NewOSRunner(), "", c.Bool("check"), stdout)
		},
	}
}

func coverageCmd(onUsage cli.OnUsageErrorFunc, stdout, stderr io.Writer) *cli.Command {
	return &cli.Command{
		Name:  "coverage",
		Usage: "Run the Go test suite with merged unit and GOCOVERDIR black-box coverage thresholds",
		Flags: []cli.Flag{
			&cli.Float64Flag{Name: "min", Value: defaultMinTotalCoverage, Usage: "Minimum total statement coverage percentage"},
			&cli.Float64Flag{Name: "min-pkg", Value: defaultMinPackageCoverage, Usage: "Minimum per-package statement coverage percentage"},
		},
		OnUsageError: onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := app.NoArgs(c, ""); err != nil {
				return err
			}
			root, err := findRoot()
			if err != nil {
				return err
			}
			return runCoverage(ctx, root, runner.NewOSRunner(), coverageOptions{
				MinTotal:   c.Float64("min"),
				MinPackage: c.Float64("min-pkg"),
			}, stdout, stderr)
		},
	}
}

func deployCmd(onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "deploy",
		Usage:        "Atomically install the built dot binary into ~/.local/bin",
		OnUsageError: onUsage,
		Action: func(_ context.Context, c *cli.Command) error {
			if err := app.NoArgs(c, ""); err != nil {
				return err
			}
			root, err := findRoot()
			if err != nil {
				return err
			}
			return deployBinary(root, "")
		},
	}
}

func miseRefreshCmd(onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:  "mise-refresh",
		Usage: "Refresh, upgrade, or check the source-owned workstation mise lock",
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "check", Usage: "Check staged lock and exact_locks/ offline"},
			&cli.BoolFlag{Name: "bump", Usage: "Resolve latest versions instead of retaining locked versions"},
			&cli.StringSliceFlag{Name: "tool", Usage: "Resolve only named tools"},
		},
		OnUsageError: onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			root, err := findRoot()
			if err != nil {
				return err
			}
			tools := append([]string(nil), c.StringSlice("tool")...)
			if len(tools) > 0 {
				tools = append(tools, c.Args().Slice()...)
			} else if c.Args().Len() > 0 {
				return errs.NewUsage("unexpected arguments; pass tool names with --tool")
			}
			if c.Bool("check") && (c.Bool("bump") || len(tools) > 0) {
				return errs.NewUsage("--check cannot be combined with --bump or --tool")
			}
			if c.Bool("check") {
				return checkMiseGlobal(ctx, root, runner.NewOSRunner())
			}
			return refreshMiseLock(ctx, root, runner.NewOSRunner(), c.Bool("bump"), tools)
		},
	}
}

func releaseSecretsCmd(onUsage cli.OnUsageErrorFunc, stdout, stderr io.Writer) *cli.Command {
	return &cli.Command{
		Name:  "release-secrets",
		Usage: "Verify or sync GitHub release environment secrets and v* tag policies",
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "check", Usage: "Verify remote environments, v* tag policies, and secret names without writing"},
			&cli.StringSliceFlag{Name: "repo", Usage: "Limit to named repository (repeatable)"},
		},
		OnUsageError: onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := app.NoArgs(c, ""); err != nil {
				return err
			}
			return runReleaseSecrets(ctx, runner.NewOSRunner(), "", releaseSecretsOptions{
				Check: c.Bool("check"),
				Repos: c.StringSlice("repo"),
			}, stdout, stderr)
		},
	}
}

func skillContractsCmd(onUsage cli.OnUsageErrorFunc, stdout, stderr io.Writer) *cli.Command {
	return &cli.Command{
		Name:         "skill-contracts",
		Usage:        "Validate first-party skill contracts or sync guide indexes",
		Flags:        []cli.Flag{&cli.BoolFlag{Name: "sync", Usage: "Refresh marked guide indexes"}},
		OnUsageError: onUsage,
		Action: func(_ context.Context, c *cli.Command) error {
			if err := app.NoArgs(c, ""); err != nil {
				return err
			}
			root, err := findRoot()
			if err != nil {
				return err
			}
			return runSkillContracts(root, c.Bool("sync"), stdout, stderr)
		},
	}
}

func templatePinsCmd(onUsage cli.OnUsageErrorFunc, stdout, stderr io.Writer) *cli.Command {
	return &cli.Command{
		Name:  "template-pins",
		Usage: "Verify or sync template versions against canonical repo pins",
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "check", Usage: "Fail if template pins drift from canonical repo pins (default)"},
			&cli.BoolFlag{Name: "sync", Usage: "Rewrite non-digest template pins to match canonical repo pins"},
		},
		OnUsageError: onUsage,
		Action: func(_ context.Context, c *cli.Command) error {
			if err := app.NoArgs(c, ""); err != nil {
				return err
			}
			if c.Bool("check") && c.Bool("sync") {
				return errs.NewUsage("--check cannot be combined with --sync")
			}
			root, err := findRoot()
			if err != nil {
				return err
			}
			return runTemplatePins(root, c.Bool("sync"), stdout, stderr)
		},
	}
}

func themePinCmd(onUsage cli.OnUsageErrorFunc, stdout, stderr io.Writer) *cli.Command {
	return &cli.Command{
		Name:         "theme-pin",
		Usage:        "Advance the fmind/theme pin in .chezmoiexternal.toml.tmpl",
		Flags:        []cli.Flag{&cli.StringFlag{Name: "revision", Usage: "Commit SHA or release tag to pin instead of the latest vX.Y.Z tag"}},
		OnUsageError: onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := app.NoArgs(c, ""); err != nil {
				return err
			}
			root, err := findRoot()
			if err != nil {
				return err
			}
			return runThemePin(ctx, root, runner.NewOSRunner(), c.String("revision"), stdout, stderr)
		},
	}
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	ctx, stop := app.SignalContext()
	defer stop()

	var unknownCmd string
	err := newCommand(stdin, stdout, stderr, &unknownCmd).Run(ctx, args)
	if err == nil && unknownCmd != "" {
		err = errs.NewUsage("unknown command: " + unknownCmd)
	}
	if code, handled := app.HandleEarlyExit(ctx, err, stderr); handled {
		return code
	}
	if msg := err.Error(); msg != "" {
		_, _ = fmt.Fprintf(stderr, "tasks: %s\n", msg)
	}
	if _, ok := errors.AsType[*errs.UsageError](err); ok {
		return 2
	}
	if ec, ok := errors.AsType[cli.ExitCoder](err); ok {
		return ec.ExitCode()
	}
	return 1
}

func main() {
	// Handle SIGPIPE in Go so broken pipes return EPIPE without leaking SIG_IGN to child processes.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	os.Exit(run(os.Args, os.Stdin, os.Stdout, os.Stderr))
}
