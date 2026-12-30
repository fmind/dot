// Command dot manages workstation privacy, repo sync, folder trust, context budgets, and agent harnesses.
//
// Usage:
//
//	dot [flags] <command> [flags] [args...]
//
// Commands:
//
//	config   Show effective workstation configuration from ~/.config/dot.yaml and defaults
//	context  Measure global and project AGENTS.md, skill, and subagent discovery budgets
//	doctor   Check secret permissions, chezmoi sync, and agent hygiene
//	harness  Launch a coding-agent harness with clean mise shims and non-interactive defaults
//	privacy  Scan directories and Git history for unapproved emails, SSH comments, and local tokens
//	pull     Fast-forward configured repositories without merging, rebasing, or touching dirty checkouts
//	status   Show repository status using cached upstream refs (--fetch refreshes them)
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
	"github.com/fmind/dot/dot/internal/buildinfo"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
)

const rootDescription = `Exit codes: 0 success or broken pipe; 1 failure or unhealthy result; 2 usage error; 130 SIGINT; 143 SIGTERM.
Reports go to stdout; prompts and errors go to stderr.

-j/--json emits one deterministic JSON object on stdout and structured JSON error envelopes on stderr.
Run dot COMMAND --help for contract details and examples.`

func stateFrom(c *cli.Command, stdin io.Reader, configExplicit bool) *app.State {
	st := app.New(effectiveString(c, "config"), effectiveBool(c, "no-color"), stdin, c.Root().Writer, c.Root().ErrWriter)
	st.ConfigExplicit = configExplicit
	if mode, err := resolveColorMode(c); err == nil {
		st.ColorMode = mode
	}
	return st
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

func newCommand(stdin io.Reader, stdout, stderr io.Writer, unknownCmd *string, flags *runFlags) *cli.Command {
	onUsage := onUsageError
	capture := func(c *cli.Command) error {
		if c == nil || c.SkipFlagParsing {
			return nil
		}
		mode, err := resolveColorMode(c)
		if err != nil {
			return err
		}
		flags.noColor = effectiveBool(c, "no-color")
		flags.colorMode = mode
		if effectiveBool(c, "json") {
			flags.asJSON = true
		}
		return nil
	}

	stateOf := func(c *cli.Command) *app.State {
		return stateFrom(c, stdin, flags.configExplicit)
	}

	root := &cli.Command{
		Name:                            "dot",
		Usage:                           "Manage workstation privacy, repositories, and agent setup",
		Description:                     rootDescription,
		Version:                         buildinfo.EffectiveVersion(),
		HideVersion:                     true,
		Reader:                          stdin,
		Writer:                          stdout,
		ErrWriter:                       stderr,
		EnableShellCompletion:           true,
		ConfigureShellCompletionCommand: func(c *cli.Command) { attachBefore(c, capture) },
		ExitErrHandler:                  func(context.Context, *cli.Command, error) {},
		OnUsageError:                    onUsage,
		CommandNotFound:                 func(_ context.Context, _ *cli.Command, name string) { *unknownCmd = name },
		Flags:                           rootFlags(),
		Before:                          handleRootVersion,
		Commands: []*cli.Command{
			configCmd(stateOf, onUsage),
			contextCmd(stateOf, onUsage),
			doctorCmd(stateOf, onUsage),
			harnessCmd(stateOf, onUsage),
			privacyCmd(stateOf, onUsage),
			pullCmd(stateOf, onUsage),
			statusCmd(stateOf, onUsage),
			trustCmd(stateOf, onUsage),
		},
	}
	attachBefore(root, capture)
	return root
}

func runCLI(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	ctx, stop := app.SignalContext()
	defer stop()

	var unknownCmd string
	flags := scanErrorFlags(args[1:])
	rootCmd := newCommand(stdin, stdout, stderr, &unknownCmd, &flags)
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
	os.Exit(runCLI(os.Args, os.Stdin, os.Stdout, os.Stderr))
}
