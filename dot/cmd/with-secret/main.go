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
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"

	"golang.org/x/term"

	"github.com/fmind/dot/dot/internal/buildinfo"
	dotcli "github.com/fmind/dot/dot/internal/cli"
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
			if strings.HasPrefix(arg, "-") && arg != "-" {
				p.parseErr = errs.NewUsage("unknown flag: " + arg)
				return p
			}
			p.rest = append(p.rest, arg)
			if p.mode == "" {
				parsingFlags = false
			}
		}
	}
	return p
}

// promptPasswordWithCancel restores terminal echo and exits only while blocked inside ReadPassword,
// guaranteeing no async exit can fire after prompting returns during atomic file writes.
func promptPasswordWithCancel(ctx context.Context, stdin io.Reader, stderr io.Writer, onExit func(int)) func(string) (string, error) {
	return promptPasswordWithCancelReader(ctx, stdin, stderr, onExit, term.ReadPassword)
}

func promptPasswordWithCancelReader(
	ctx context.Context,
	stdin io.Reader,
	stderr io.Writer,
	onExit func(int),
	readPassword func(int) ([]byte, error),
) func(string) (string, error) {
	return func(prompt string) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		fd := int(os.Stdin.Fd())
		if f, ok := stdin.(*os.File); ok {
			fd = int(f.Fd())
		}
		var savedTerm *term.State
		if term.IsTerminal(fd) {
			savedTerm, _ = term.GetState(fd)
		}
		// Write the prompt synchronously before launching the cancel watcher so stderr writes never race.
		_, _ = io.WriteString(stderr, prompt)
		var mu sync.Mutex
		canceled := false
		promptDone := make(chan struct{})
		watcherDone := make(chan struct{})
		go func() {
			defer close(watcherDone)
			select {
			case <-ctx.Done():
				mu.Lock()
				canceled = true
				if savedTerm != nil {
					_ = term.Restore(fd, savedTerm)
					_, _ = io.WriteString(stderr, "\n")
				}
				if code, msg, ok := dotcli.ExitCodeForSignal(ctx); ok {
					_, _ = io.WriteString(stderr, msg)
					mu.Unlock()
					onExit(code)
					return
				}
				_, _ = io.WriteString(stderr, "Cancelled.\n")
				mu.Unlock()
				onExit(130)
			case <-promptDone:
			}
		}()
		b, err := readPassword(fd)
		close(promptDone)
		<-watcherDone
		mu.Lock()
		if !canceled {
			_, _ = io.WriteString(stderr, "\n")
		}
		mu.Unlock()
		return string(b), err
	}
}

func dispatch(ctx context.Context, p parsedArgs, deps secret.Deps) error {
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
		return secret.Set(ctx, p.rest[0], deps)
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

func runWithContext(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, onExit func(int)) int {
	p := parseArgs(args)
	if p.help {
		if _, err := io.WriteString(stdout, helpText); err != nil && !errors.Is(err, syscall.EPIPE) {
			return 1
		}
		return 0
	}
	if p.version {
		if p.parseErr != nil || p.mode != "" || p.asJSON || len(p.rest) > 0 {
			return reportErr(stderr, p.noColor, p.asJSON, errs.NewUsage("usage: with-secret [-V|--version]"))
		}
		if _, err := fmt.Fprintf(stdout, "with-secret version %s\n", buildinfo.EffectiveVersion()); err != nil && !errors.Is(err, syscall.EPIPE) {
			return 1
		}
		return 0
	}
	if p.parseErr != nil {
		return reportErr(stderr, p.noColor, p.asJSON, p.parseErr)
	}

	deps := secret.Deps{
		Stdin:   stdin,
		Stdout:  stdout,
		Stderr:  stderr,
		NoColor: p.noColor,
	}
	if p.mode == "--set" && onExit != nil {
		deps.PromptFn = promptPasswordWithCancel(ctx, stdin, stderr, onExit)
	}
	err := dispatch(ctx, p, deps)
	if err == nil && p.mode != "" && ctx.Err() != nil {
		err = ctx.Err()
	}
	if code, handled := dotcli.HandleEarlyExit(ctx, err, stderr); handled {
		return code
	}
	return reportErr(stderr, p.noColor, p.asJSON, err)
}

func reportErr(stderr io.Writer, noColor, asJSON bool, err error) int {
	code := 1
	errCode := "runtime_error"
	hint := ""
	if _, ok := errors.AsType[*errs.UsageError](err); ok {
		code = 2
		errCode = "usage_error"
		hint = "Run with-secret --help for usage."
	}
	if asJSON {
		_ = report.WriteJSONError(stderr, errCode, err.Error(), hint)
		return code
	}
	prefix := report.Style("with-secret: error:", "fail", report.UseColor(stderr, noColor))
	_, _ = fmt.Fprintf(stderr, "%s %s\n", prefix, err)
	return code
}

func main() {
	// Handle SIGPIPE in Go so broken pipes return EPIPE without leaking SIG_IGN to child processes.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	ctx := context.Background()
	stop := func() {}
	if p := parseArgs(os.Args[1:]); p.mode != "" {
		ctx, stop = dotcli.SignalContext()
	}
	code := runWithContext(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr, os.Exit)
	stop()
	os.Exit(code)
}
