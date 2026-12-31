// Command dot manages workstation privacy, repo sync, folder trust, and context budgets.
//
// Usage:
//
//	dot [flags] <command> [flags] [args...]
//
// Commands:
//
//	config   Show effective workstation configuration from ~/.config/dot.yaml and defaults
//	context  Measure global and project AGENTS.md, skill, and subagent discovery budgets
//	doctor   Check chezmoi sync, Git SSH signing, and agent hygiene
//	privacy  Scan directories and Git history for unapproved emails, SSH comments, and local tokens
//	pull     Fast-forward configured repositories without merging, rebasing, or touching dirty checkouts
//	status   Show repository status using cached upstream refs (--fetch refreshes them)
//	trust    Pre-accept, list, or prune folder trust in agy, copilot, and pi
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
	"regexp"
	"runtime/debug"
	"strings"
	"syscall"

	"github.com/urfave/cli/v3"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
)

const (
	defaultVersion  = "dev"
	rootDescription = `Exit codes: 0 success or broken pipe; 1 failure or unhealthy result; 2 usage error; 130 SIGINT; 143 SIGTERM.
Reports go to stdout; prompts and errors go to stderr.

-j/--json emits one deterministic JSON object on stdout and structured JSON error envelopes on stderr.
Run dot COMMAND --help for contract details and examples.`
)

var (
	// version is set via -ldflags "-X main.version=...".
	version   = ""
	versionRe = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z._+-]*$`)
)

func effectiveVersion() string {
	if v := strings.TrimPrefix(strings.TrimSpace(version), "v"); versionRe.MatchString(v) {
		return v
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return strings.TrimPrefix(info.Main.Version, "v")
	}
	return defaultVersion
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

func newCommand(stdin io.Reader, stdout, stderr io.Writer, unknownCmd *string, asJSON, noColor *bool) *cli.Command {
	recordOutput := func(c *cli.Command) {
		if c == nil {
			return
		}
		if c.Bool("json") {
			*asJSON = true
		}
		if c.Bool("no-color") {
			*noColor = true
		}
	}
	stateOf := func(c *cli.Command) *app.State {
		recordOutput(c)
		return app.New(c.String("config"), c.Bool("no-color"), c.Root().Writer, c.Root().ErrWriter)
	}
	usageErr := func(_ context.Context, c *cli.Command, err error, _ bool) error {
		recordOutput(c)
		return errs.NewUsage(err.Error())
	}
	return &cli.Command{
		Name:                  "dot",
		Usage:                 "Manage workstation privacy, repositories, and agent setup",
		Description:           rootDescription,
		Version:               effectiveVersion(),
		HideVersion:           true,
		Reader:                stdin,
		Writer:                stdout,
		ErrWriter:             stderr,
		EnableShellCompletion: true,
		ExitErrHandler:        func(context.Context, *cli.Command, error) {},
		OnUsageError:          usageErr,
		CommandNotFound:       func(_ context.Context, _ *cli.Command, name string) { *unknownCmd = name },
		Flags:                 rootFlags(),
		Before:                handleRootVersion,
		Commands: []*cli.Command{
			configCmd(stateOf, usageErr),
			contextCmd(stateOf, usageErr),
			doctorCmd(stateOf, usageErr),
			privacyCmd(stateOf, usageErr),
			pullCmd(stateOf, usageErr),
			statusCmd(stateOf, usageErr),
			trustCmd(stateOf, usageErr),
		},
	}
}

func runCLI(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	ctx, stop := app.SignalContext()
	defer stop()

	var unknownCmd string
	var asJSON, noColor bool
	rootCmd := newCommand(stdin, stdout, stderr, &unknownCmd, &asJSON, &noColor)
	err := rootCmd.Run(ctx, args)
	if err == nil && unknownCmd != "" {
		err = errs.NewUsage("unknown command: " + unknownCmd)
	}
	if code, handled := app.HandleEarlyExit(ctx, err, stderr); handled {
		return code
	}
	if usageErr, ok := errors.AsType[*errs.UsageError](err); ok {
		if asJSON {
			_, hint := errorEnvelopeFor(usageErr, 2)
			_ = report.WriteJSONError(stderr, "usage_error", usageErr.Error(), hint)
		} else {
			_, _ = fmt.Fprintf(stderr, "dot: %s\n", usageErr.Error())
		}
		return 2
	}
	if ec, ok := errors.AsType[cli.ExitCoder](err); ok {
		if msg := err.Error(); msg != "" {
			if asJSON {
				code, hint := errorEnvelopeFor(err, ec.ExitCode())
				_ = report.WriteJSONError(stderr, code, msg, hint)
			} else {
				_, _ = fmt.Fprintf(stderr, "dot: %s\n", msg)
			}
		}
		return ec.ExitCode()
	}
	if asJSON {
		code, hint := errorEnvelopeFor(err, 1)
		_ = report.WriteJSONError(stderr, code, err.Error(), hint)
	} else {
		prefix := report.Style("dot:", "fail", report.UseColor(stderr, noColor))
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
