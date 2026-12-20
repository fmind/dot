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
  -j, --json      emit structured JSON (dot.secret/v1) with --check or --list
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

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	noColor := false
	asJSON := false
	mode := ""
	var rest []string
	parsingFlags := true
	for _, arg := range args {
		if !parsingFlags {
			rest = append(rest, arg)
			continue
		}
		switch arg {
		case "-h", "--help":
			if _, err := io.WriteString(stdout, helpText); err != nil && !errors.Is(err, syscall.EPIPE) {
				return 1
			}
			return 0
		case "-V", "--version":
			if _, err := fmt.Fprintf(stdout, "with-secret version %s\n", buildinfo.EffectiveVersion()); err != nil && !errors.Is(err, syscall.EPIPE) {
				return 1
			}
			return 0
		case "--no-color":
			noColor = true
		case "-j", "--json":
			asJSON = true
		case "--check", "--list", "--set":
			if mode != "" {
				return reportErr(stderr, noColor, errs.NewUsage("cannot combine --check, --list, and --set"))
			}
			mode = arg
		case "--":
			parsingFlags = false
		default:
			rest = append(rest, arg)
			if mode == "" {
				parsingFlags = false
			}
		}
	}

	deps := secret.Deps{
		Stdin:   stdin,
		Stdout:  stdout,
		Stderr:  stderr,
		NoColor: noColor,
	}

	var savedTerm *term.State
	termFD := -1
	if mode == "--set" {
		if f, ok := stdin.(*os.File); ok && term.IsTerminal(int(f.Fd())) { // #nosec G115 -- fd fits int
			termFD = int(f.Fd()) // #nosec G115 -- fd fits int
			savedTerm, _ = term.GetState(termFD)
		}
	}
	sigCh := make(chan os.Signal, 1)
	if mode != "" {
		signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
		done := make(chan struct{})
		defer func() {
			signal.Stop(sigCh)
			close(done)
		}()
		go func() {
			select {
			case sig := <-sigCh:
				if savedTerm != nil && termFD >= 0 {
					_ = term.Restore(termFD, savedTerm)
					_, _ = io.WriteString(stderr, "\n")
				}
				if sig == syscall.SIGTERM {
					_, _ = io.WriteString(stderr, "Terminated.\n")
					os.Exit(143)
				}
				_, _ = io.WriteString(stderr, "Cancelled.\n")
				os.Exit(130)
			case <-done:
			}
		}()
	}

	var err error
	switch mode {
	case "--check":
		err = secret.Check(rest, asJSON, deps)
	case "--list":
		if len(rest) != 0 {
			err = errs.NewUsage("usage: with-secret --list [-j|--json]")
		} else {
			err = secret.List(asJSON, deps)
		}
	case "--set":
		if asJSON {
			err = errs.NewUsage("--json is supported only with --check or --list")
		} else if len(rest) != 1 {
			err = errs.NewUsage("usage: with-secret --set NAME")
		} else {
			err = secret.Set(rest[0], deps)
		}
	default:
		if asJSON {
			err = errs.NewUsage("--json is supported only with --check or --list")
		} else if len(rest) < 2 {
			err = errs.NewUsage("usage: with-secret [-h] [-V] NAME [--] COMMAND [ARGS...]")
		} else {
			name := rest[0]
			cmd := rest[1:]
			if cmd[0] == "--" {
				cmd = cmd[1:]
			}
			err = secret.RunExec(name, cmd, deps)
		}
	}
	if err == nil || errors.Is(err, syscall.EPIPE) {
		return 0
	}
	return reportErr(stderr, noColor, err)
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
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
