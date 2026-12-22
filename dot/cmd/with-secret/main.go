// Command with-secret injects stored secrets into a child process environment.
//
// Usage:
//
//	with-secret [--no-color] NAME [--] COMMAND [ARGS...]
//	with-secret [--no-color] --check [-j|--json] NAME [NAME...]
//	with-secret [--no-color] --list [-j|--json]
//	with-secret [--no-color] --set NAME
//
// Flags:
//
//	-h, --help     show help message and exit
//	-V, --version  print the version
//	-j, --json     emit structured JSON with --check or --list
//	--no-color     disable ANSI color output
//	--check        verify secret presence and permissions without running a command
//	--list         list stored secret names and permissions without reading values
//	--set          store one secret in ~/.config/dot/secrets/NAME (0600) via hidden TTY input
//
// Exit codes:
//
//	0    help, version, check/list/set ok, EPIPE, or child exit 0
//	1    missing, canceled, or unsafe secret, or exec error
//	2    invalid usage or arguments
//	130  interrupted by SIGINT
//	143  terminated by SIGTERM
//	*    child process exit code
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/term"

	"github.com/fmind/dot/dot/internal/buildinfo"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/secret"
)

const helpText = `usage: with-secret [--no-color] [-h] [-V] NAME [--] COMMAND [ARGS...]
       with-secret [--no-color] --check [-j|--json] NAME [NAME...]
       with-secret [--no-color] --list [-j|--json]
       with-secret [--no-color] --set NAME

Run COMMAND with NAME injected into its child environment only, verify
that secrets exist and satisfy safety checks, list stored secret names,
or store a secret via hidden TTY input.

options:
  -h, --help      show this help message and exit
  -V, --version   show program's version number and exit
  -j, --json      emit structured JSON with --check or --list
  --no-color      disable ANSI color output
  --check         verify secret presence and permissions without executing a command
  --list          list stored secret names and permissions without reading values
  --set           store one secret in ~/.config/dot/secrets/NAME (0600) without echoing

Exit codes: 0 help/version, check/list/set ok, EPIPE, or child exit 0;
1 missing, cancelled, or unsafe secret, or exec error;
2 usage error (missing args, invalid NAME, or retired UV_PUBLISH_TOKEN);
130 SIGINT; 143 SIGTERM; else child exit code.

Examples: with-secret --list · with-secret --check --json INOREADER_APP_KEY · with-secret --set INOREADER_APP_KEY · with-secret INOREADER_APP_KEY -- <command>
`

type parsedArgs struct {
	mode     string
	rest     []string
	noColor  bool
	asJSON   bool
	help     bool
	version  bool
	parseErr error
}

func parseArgs(args []string) parsedArgs {
	var p parsedArgs
	parsingFlags := true
	for _, arg := range args {
		if !parsingFlags {
			p.rest = append(p.rest, arg)
			continue
		}
		switch arg {
		case "-h", "--help":
			p.help = true
			return p
		case "-V", "--version":
			p.version = true
			return p
		case "--no-color":
			p.noColor = true
		case "-j", "--json":
			p.asJSON = true
		case "--check", "--list", "--set":
			if p.mode != "" {
				p.parseErr = errs.NewUsage("cannot combine --check, --list, and --set")
				return p
			}
			p.mode = arg
		case "--":
			parsingFlags = false
		default:
			p.rest = append(p.rest, arg)
			if p.mode == "" {
				parsingFlags = false
			}
		}
	}
	return p
}

func watchSignals(mode string, stdin io.Reader, stderr io.Writer, onExit func(int)) func() {
	if mode == "" || onExit == nil {
		return func() {}
	}
	var savedTerm *term.State
	termFD := -1
	if mode == "--set" {
		if f, ok := stdin.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
			termFD = int(f.Fd())
			savedTerm, _ = term.GetState(termFD)
		}
	}
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	done := make(chan struct{})
	go func() {
		select {
		case sig := <-sigCh:
			if savedTerm != nil && termFD >= 0 {
				_ = term.Restore(termFD, savedTerm)
				_, _ = io.WriteString(stderr, "\n")
			}
			if sig == syscall.SIGTERM {
				_, _ = io.WriteString(stderr, "Terminated.\n")
				onExit(143)
			} else {
				_, _ = io.WriteString(stderr, "Cancelled.\n")
				onExit(130)
			}
		case <-done:
		}
	}()
	return func() {
		signal.Stop(sigCh)
		close(done)
	}
}

func dispatch(p parsedArgs, deps secret.Deps) error {
	switch p.mode {
	case "--check":
		return secret.Check(p.rest, p.asJSON, deps)
	case "--list":
		if len(p.rest) != 0 {
			return errs.NewUsage("usage: with-secret --list [-j|--json]")
		}
		return secret.List(p.asJSON, deps)
	case "--set":
		if p.asJSON {
			return errs.NewUsage("--json is supported only with --check or --list")
		}
		if len(p.rest) != 1 {
			return errs.NewUsage("usage: with-secret --set NAME")
		}
		return secret.Set(p.rest[0], deps)
	default:
		if p.asJSON {
			return errs.NewUsage("--json is supported only with --check or --list")
		}
		if len(p.rest) < 2 {
			return errs.NewUsage("usage: with-secret [-h] [-V] NAME [--] COMMAND [ARGS...]")
		}
		name, cmd := p.rest[0], p.rest[1:]
		if cmd[0] == "--" {
			cmd = cmd[1:]
		}
		return secret.RunExec(name, cmd, deps)
	}
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return runWithExit(args, stdin, stdout, stderr, nil)
}

func runWithExit(args []string, stdin io.Reader, stdout, stderr io.Writer, onExit func(int)) int {
	p := parseArgs(args)
	if p.help {
		if _, err := io.WriteString(stdout, helpText); err != nil && !errors.Is(err, syscall.EPIPE) {
			return 1
		}
		return 0
	}
	if p.version {
		if _, err := fmt.Fprintf(stdout, "with-secret version %s\n", buildinfo.EffectiveVersion()); err != nil && !errors.Is(err, syscall.EPIPE) {
			return 1
		}
		return 0
	}
	if p.parseErr != nil {
		return reportErr(stderr, p.noColor, p.parseErr)
	}

	stop := watchSignals(p.mode, stdin, stderr, onExit)
	defer stop()

	deps := secret.Deps{
		Stdin:   stdin,
		Stdout:  stdout,
		Stderr:  stderr,
		NoColor: p.noColor,
	}
	if err := dispatch(p, deps); err != nil && !errors.Is(err, syscall.EPIPE) {
		return reportErr(stderr, p.noColor, err)
	}
	return 0
}

func reportErr(stderr io.Writer, noColor bool, err error) int {
	if se, ok := errors.AsType[*errs.SilentExitError](err); ok {
		return se.ExitCode()
	}
	code := 1
	if _, ok := errors.AsType[*errs.UsageError](err); ok {
		code = 2
	}
	prefix := report.Style("with-secret: error:", "fail", report.UseColor(stderr, noColor))
	_, _ = fmt.Fprintf(stderr, "%s %s\n", prefix, err)
	return code
}

func main() {
	// Convert broken stdout pipes to EPIPE errors so run exits 0 quietly.
	signal.Ignore(syscall.SIGPIPE)
	os.Exit(runWithExit(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, os.Exit))
}
