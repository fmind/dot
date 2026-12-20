package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/urfave/cli/v3"

	"github.com/fmind/dot/dot/internal/buildinfo"
	"github.com/fmind/dot/dot/internal/clirun"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/state"
	"github.com/fmind/dot/dot/internal/tasks"
)

func newCommand(stdin io.Reader, stdout, stderr io.Writer, unknownCmd *string) *cli.Command {
	onUsage := func(_ context.Context, _ *cli.Command, err error, _ bool) error {
		return cli.Exit(errs.NewUsage(err.Error()), 2)
	}
	return &cli.Command{
		Name:            "dot-tasks",
		Usage:           "Repository maintenance tasks for fmind/dot",
		Reader:          stdin,
		Writer:          stdout,
		ErrWriter:       stderr,
		ExitErrHandler:  func(context.Context, *cli.Command, error) {},
		OnUsageError:    onUsage,
		CommandNotFound: clirun.CaptureCommandNotFound(unknownCmd),
		Commands: []*cli.Command{
			{
				Name:         "completions",
				Usage:        "Generate or validate Fish completions for installed CLI tools",
				Flags:        []cli.Flag{&cli.BoolFlag{Name: "check", Usage: "Validate generators in a temporary directory"}},
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if err := clirun.NoArgs(c, ""); err != nil {
						return err
					}
					return tasks.RunCompletions(ctx, state.New("", false, stdin, stdout, stderr), c.Bool("check"))
				},
			},
			{
				Name:  "mise-refresh",
				Usage: "Refresh, upgrade, or check the source-owned workstation mise lock",
				Flags: []cli.Flag{
					&cli.BoolFlag{Name: "check", Usage: "Check staged lock and exact_locks/ offline"},
					&cli.BoolFlag{Name: "bump", Usage: "Resolve latest versions instead of retaining locked versions"},
					&cli.StringSliceFlag{Name: "tool", Usage: "Resolve only named tools"},
				},
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					root, err := tasks.FindRoot()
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
						return tasks.CheckMiseGlobal(ctx, root, runner.NewOSRunner())
					}
					return tasks.RefreshMiseLock(ctx, root, runner.NewOSRunner(), c.Bool("bump"), tools)
				},
			},
			{
				Name:         "repo-checks",
				Usage:        "Run one static repository check (chezmoi, shell-yaml, or mise-audit)",
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if c.Args().Len() != 1 {
						return errs.NewUsage("usage: dot-tasks repo-checks <chezmoi|shell-yaml|mise-audit>")
					}
					root, err := tasks.FindRoot()
					if err != nil {
						return err
					}
					r := runner.NewOSRunner()
					switch c.Args().First() {
					case "chezmoi":
						return tasks.CheckChezmoi(ctx, root, r)
					case "shell-yaml":
						return tasks.CheckShellYAML(ctx, root, r)
					case "mise-audit":
						return tasks.CheckMiseAudit(ctx, root, r, stderr)
					default:
						return errs.NewUsage("unknown check target: " + c.Args().First())
					}
				},
			},
			{
				Name:         "skill-contracts",
				Usage:        "Validate first-party skill contracts or sync guide indexes",
				Flags:        []cli.Flag{&cli.BoolFlag{Name: "sync", Usage: "Refresh marked guide indexes"}},
				OnUsageError: onUsage,
				Action: func(_ context.Context, c *cli.Command) error {
					if err := clirun.NoArgs(c, ""); err != nil {
						return err
					}
					root, err := tasks.FindRoot()
					if err != nil {
						return err
					}
					return tasks.RunSkillContracts(root, c.Bool("sync"), stdout, stderr)
				},
			},
			{
				Name:         "theme-pin",
				Usage:        "Advance the fmind/theme pin in .chezmoiexternal.toml.tmpl",
				Flags:        []cli.Flag{&cli.StringFlag{Name: "revision", Usage: "Commit SHA to pin instead of upstream main"}},
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if err := clirun.NoArgs(c, ""); err != nil {
						return err
					}
					root, err := tasks.FindRoot()
					if err != nil {
						return err
					}
					return tasks.RunThemePin(ctx, root, runner.NewOSRunner(), c.String("revision"), stdout, stderr)
				},
			},
			{
				Name:         "source-digest",
				Usage:        "Print the deterministic SHA-256 digest of the dot/ Go source tree",
				OnUsageError: onUsage,
				Action: func(_ context.Context, c *cli.Command) error {
					if err := clirun.NoArgs(c, ""); err != nil {
						return err
					}
					root, err := tasks.FindRoot()
					if err != nil {
						return err
					}
					dig, err := buildinfo.ComputeSourceDigest(filepath.Join(root, "dot"))
					if err != nil {
						return err
					}
					_, err = fmt.Fprintln(stdout, dig)
					return err
				},
			},
		},
	}
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	ctx, stop := clirun.SignalContext()
	defer stop()

	var unknownCmd string
	err := newCommand(stdin, stdout, stderr, &unknownCmd).Run(ctx, args)
	if err == nil && unknownCmd != "" {
		err = errs.NewUsage("unknown command: " + unknownCmd)
	}
	if err != nil {
		if errors.Is(err, syscall.EPIPE) {
			return 0
		}
		if errors.Is(err, context.Canceled) {
			if code, msg, ok := clirun.ExitCodeForSignal(ctx); ok {
				_, _ = io.WriteString(stderr, msg)
				return code
			}
			return 130
		}
		if _, ok := errors.AsType[*errs.UsageError](err); ok {
			_, _ = fmt.Fprintf(stderr, "dot-tasks: %s\n", err)
			return 2
		}
		if ec, ok := errors.AsType[cli.ExitCoder](err); ok {
			_, _ = fmt.Fprintf(stderr, "dot-tasks: %s\n", err)
			return ec.ExitCode()
		}
		_, _ = fmt.Fprintf(stderr, "dot-tasks: %s\n", err)
		return 1
	}
	return 0
}

func main() {
	signal.Ignore(syscall.SIGPIPE)
	os.Exit(run(os.Args, os.Stdin, os.Stdout, os.Stderr))
}
