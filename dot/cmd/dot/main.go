// Command dot manages workstation dotfiles, configs, auth, and privacy checks.
//
// Usage:
//
//	dot [flags] <command> [flags] [args...]
//
// Commands:
//
//	check    Run read-only static repository checks (repo)
//	config   Show, validate (--check), or initialize (init) workstation configuration
//	context  Measure global and project AGENTS.md, skill, and subagent discovery budgets
//	doctor   Check local workstation health (--deep or --only auth probes provider logins)
//	harness  Launch a coding-agent harness with clean mise shims and non-interactive defaults
//	login    Authenticate configured providers (gcp, github, workspace)
//	privacy  Scan directories and Git history for unapproved emails, SSH comments, and local tokens
//	pull     Fast-forward configured repositories without merging, rebasing, or touching dirty checkouts
//	review   Run structured headless agy review(s) with preflight checks and fail-closed validation
//	secret   Inject stored secret(s) into a child process, or check, delete, list, and set secrets
//	status   Show repository status using cached upstream refs (--fetch refreshes them)
//	sync     Sync declarative JSON/JSONC configs, managed shell blocks, skill symlinks, and Fish completions
//	tool     Run compiled first-party skill helpers (github, gws)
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
	"github.com/fmind/dot/dot/internal/runctx"
)

const rootDescription = `Exit codes: 0 success or broken pipe; 1 failure or unhealthy result; 2 usage error; 130 SIGINT; 143 SIGTERM.
Reports go to stdout; prompts and errors go to stderr.

-j/--json emits one deterministic JSON object on stdout and structured JSON error envelopes on stderr.
Run dot COMMAND --help for contract details and examples.`

func stateFrom(c *cli.Command, stdin io.Reader, flags *runFlags) *app.State {
	st := app.New(effectiveString(c, "config"), effectiveBool(c, "no-color"), stdin, c.Root().Writer, c.Root().ErrWriter)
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

func captureRunFlags(c *cli.Command, flags *runFlags) error {
	if c == nil || flags == nil {
		return nil
	}
	if c.Root() != c && flags.explicitConfig && !subtreeAcceptsConfig(c) {
		return errs.NewUsage("flag --config is not supported by " + c.FullName())
	}
	if c.SkipFlagParsing {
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
	jsonSet := effectiveBool(c, "json")
	if leaf || jsonSet || isAlwaysJSONCommand(c) {
		flags.asJSON = jsonSet || isAlwaysJSONCommand(c)
	}
	return nil
}

func newCommand(stdin io.Reader, stdout, stderr io.Writer, unknownCmd *string, flags *runFlags) *cli.Command {
	capture := func(c *cli.Command) error {
		return captureRunFlags(c, flags)
	}
	onUsage := onUsageError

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
		ConfigureShellCompletionCommand: func(c *cli.Command) { configureFishCompletion(c, capture) },
		ExitErrHandler:                  func(context.Context, *cli.Command, error) {},
		OnUsageError:                    onUsage,
		CommandNotFound:                 captureCommandNotFound(unknownCmd),
		Flags:                           rootFlags(),
		Before: func(ctx context.Context, c *cli.Command) (context.Context, error) {
			return handleRootVersion(ctx, c, flags)
		},
		Commands: []*cli.Command{
			checkCmd(stdin, onUsage, flags),
			configCmd(stdin, onUsage, flags),
			contextCmd(stdin, onUsage, flags),
			doctorCmd(stdin, onUsage, flags),
			harnessCmd(stdin, onUsage),
			loginCmd(stdin, onUsage, flags),
			privacyCmd(stdin, onUsage, flags),
			pullCmd(stdin, onUsage, flags),
			reviewCmd(stdin, onUsage, flags),
			secretCmd(stdin, onUsage),
			statusCmd(stdin, onUsage, flags),
			syncCmd(stdin, onUsage, flags),
			toolCmd(stdin, onUsage),
			trustCmd(stdin, onUsage, flags),
		},
	}
	attachFlagCapture(root, capture)
	return root
}

func runCLI(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	ctx, stop := runctx.SignalContext()
	defer stop()

	var unknownCmd string
	var flags runFlags
	rootCmd := newCommand(stdin, stdout, stderr, &unknownCmd, &flags)
	flags = prescanRunFlags(rootCmd, args[1:])
	err := rootCmd.Run(ctx, args)
	if err == nil && unknownCmd != "" {
		err = errs.NewUsage("unknown command: " + unknownCmd)
	}
	if code, handled := runctx.HandleEarlyExit(ctx, err, stderr); handled {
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
