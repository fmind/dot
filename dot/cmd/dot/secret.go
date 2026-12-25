package main

import (
	"context"
	"io"
	"os"
	"strings"
	"sync"

	"github.com/urfave/cli/v3"
	"golang.org/x/term"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/secret"
)

//nolint:gosec // G101: CLI help text, not a credential.
const secretDesc = `Ignores dot.yaml. Injects NAME(s) into a child process environment only, checks secret presence and permissions, lists stored secret names, stores a secret via hidden TTY input, or deletes stored secrets.

Forms:
  dot secret NAME [--] COMMAND [ARGS...]
  dot secret NAME [NAME...] -- COMMAND [ARGS...]
  dot secret --check [-j|--json] NAME [NAME...]
  dot secret --delete [-j|--json] NAME [NAME...]
  dot secret --list [-j|--json]
  dot secret --set NAME

Exit codes: 0 ok/EPIPE/child exit 0; 1 missing, cancelled, unsafe secret, or exec error; 2 usage error (invalid NAME or retired UV_PUBLISH_TOKEN); 130 SIGINT; 143 SIGTERM; else child exit code.

Examples: dot secret --list · dot secret --check --json KEY · dot secret KEY_A KEY_B -- <command> · dot secret --delete KEY`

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
				if code, msg, ok := app.ExitCodeForSignal(ctx); ok {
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

type secretArgs struct {
	mode       string
	rest       []string
	noColor    bool
	noColorSet bool
	colorMode  report.ColorMode
	colorSet   bool
	asJSON     bool
	help       bool
	parseErr   error
}

func applySecretBoolFlag(raw, name string, dst *bool) error {
	val, ok := parseBoolToken(raw)
	if !ok {
		return errs.NewUsage("invalid boolean value for " + name + ": " + raw)
	}
	*dst = val
	return nil
}

func parseSecretFlag(args []string, i *int, p *secretArgs) (done bool) {
	arg := args[*i]
	switch {
	case arg == "-h" || arg == "--help":
		p.help = true
		return true
	case arg == "--no-color":
		p.noColor = true
		p.noColorSet = true
	case strings.HasPrefix(arg, "--no-color="):
		if err := applySecretBoolFlag(strings.TrimPrefix(arg, "--no-color="), "--no-color", &p.noColor); err != nil {
			p.parseErr = err
			return true
		}
		p.noColorSet = true
	case arg == "--color":
		if *i+1 >= len(args) {
			p.parseErr = errs.NewUsage("--color requires a value (auto, always, or never)")
			return true
		}
		*i++
		m, err := report.ParseColorMode(args[*i])
		if err != nil {
			p.parseErr = errs.NewUsage(err.Error())
			return true
		}
		p.colorMode = m
		p.colorSet = true
	case strings.HasPrefix(arg, "--color="):
		m, err := report.ParseColorMode(strings.TrimPrefix(arg, "--color="))
		if err != nil {
			p.parseErr = errs.NewUsage(err.Error())
			return true
		}
		p.colorMode = m
		p.colorSet = true
	case arg == "-j" || arg == "--json":
		p.asJSON = true
	case strings.HasPrefix(arg, "--json="):
		if err := applySecretBoolFlag(strings.TrimPrefix(arg, "--json="), "--json", &p.asJSON); err != nil {
			p.parseErr = err
			return true
		}
	case arg == "--check" || arg == "--delete" || arg == "--list" || arg == "--set":
		if p.mode != "" {
			p.parseErr = errs.NewUsage("cannot combine --check, --delete, --list, and --set")
			return true
		}
		p.mode = arg
	default:
		p.parseErr = errs.NewUsage("unknown flag: " + arg)
		return true
	}
	return false
}

func parseSecretArgs(args []string) secretArgs {
	var p secretArgs
	parsingFlags := true
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !parsingFlags {
			p.rest = append(p.rest, arg)
			continue
		}
		if arg == "--" {
			parsingFlags = false
			continue
		}
		if strings.HasPrefix(arg, "-") && arg != "-" {
			if parseSecretFlag(args, &i, &p) {
				return p
			}
			continue
		}
		p.rest = append(p.rest, arg)
		if p.mode == "" {
			// Stop parsing at positional NAME so child flags (for example -c, -n, --json, --help) pass through verbatim.
			parsingFlags = false
		}
	}
	return p
}

func splitExecNamesAndCmd(rest []string) (names, cmd []string, ok bool) {
	ddIdx := indexDashDash(rest)
	if ddIdx <= 0 {
		return nil, nil, false
	}
	if ddIdx > 1 {
		for _, tok := range rest[:ddIdx] {
			if secret.ValidateName(tok) != nil && tok != "UV_PUBLISH_TOKEN" {
				return nil, nil, false
			}
		}
	}
	return rest[:ddIdx], rest[ddIdx+1:], true
}

func indexDashDash(args []string) int {
	for i, a := range args {
		if a == "--" {
			return i
		}
	}
	return -1
}

func dispatchSecretExec(p secretArgs, deps secret.Deps) error {
	if p.asJSON {
		return errs.NewUsage("--json is supported only with --check, --delete, or --list")
	}
	if names, cmd, ok := splitExecNamesAndCmd(p.rest); ok {
		if len(names) == 0 || len(cmd) == 0 {
			return errs.NewUsage("usage: dot secret NAME [NAME...] -- COMMAND [ARGS...]")
		}
		return secret.RunExecMany(names, cmd, deps)
	}
	if len(p.rest) < 2 {
		return errs.NewUsage("usage: dot secret NAME [--] COMMAND [ARGS...]")
	}
	return secret.RunExec(p.rest[0], p.rest[1:], deps)
}

func dispatchSecret(ctx context.Context, c *cli.Command, stdin io.Reader, onExit func(int), flags *runFlags) error {
	rawArgs := c.Args().Slice()
	p := parseSecretArgs(rawArgs)
	if p.help {
		return cli.ShowSubcommandHelp(c)
	}
	if flags != nil && flags.explicitConfig {
		return errs.NewUsage("flag --config is not supported by secret")
	}
	if p.parseErr != nil {
		return p.parseErr
	}
	effectiveNoColor := c.Bool("no-color")
	if p.noColorSet {
		effectiveNoColor = p.noColor
	}
	effectiveColor := report.ColorAuto
	if p.colorSet {
		effectiveColor = p.colorMode
	} else if m, err := report.ParseColorMode(effectiveString(c, "color")); err == nil {
		effectiveColor = m
	}
	if effectiveNoColor && effectiveColor == report.ColorAlways {
		return errs.NewUsage("cannot combine --color=always with --no-color")
	}
	if effectiveNoColor {
		effectiveColor = report.ColorNever
	}
	if flags != nil {
		flags.asJSON = p.asJSON
		flags.noColor = effectiveNoColor
		flags.colorMode = effectiveColor
	}
	deps := secret.Deps{
		Stdin:     stdin,
		Stdout:    c.Root().Writer,
		Stderr:    c.Root().ErrWriter,
		NoColor:   effectiveNoColor,
		ColorMode: effectiveColor,
	}
	switch p.mode {
	case "--check":
		return secret.Check(p.rest, p.asJSON, deps)
	case "--delete":
		return secret.Delete(p.rest, p.asJSON, deps)
	case "--list":
		if len(p.rest) != 0 {
			return errs.NewUsage("usage: dot secret --list [-j|--json]")
		}
		return secret.List(p.asJSON, deps)
	case "--set":
		if p.asJSON {
			return errs.NewUsage("--json is supported only with --check, --delete, or --list")
		}
		if len(p.rest) != 1 {
			return errs.NewUsage("usage: dot secret --set NAME")
		}
		if onExit != nil {
			deps.PromptFn = promptPasswordWithCancel(ctx, stdin, c.Root().ErrWriter, onExit)
		}
		err := secret.Set(ctx, p.rest[0], deps)
		if err == nil && ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	default:
		return dispatchSecretExec(p, deps)
	}
}

func secretCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc, onExit func(int), flags *runFlags) *cli.Command {
	return &cli.Command{
		Name:            "secret",
		Usage:           "Inject stored secret(s) into a child process, or list, check, store, and delete secrets",
		ArgsUsage:       "NAME [NAME...] -- COMMAND [ARGS...]",
		Description:     secretDesc,
		SkipFlagParsing: true,
		OnUsageError:    onUsage,
		Flags: []cli.Flag{
			jsonFlag(),
			&cli.BoolFlag{Name: "check", Usage: "Verify secret presence and permissions without executing a command"},
			&cli.BoolFlag{Name: "delete", Usage: "Delete stored secret file(s) from ~/.config/dot/secrets"},
			&cli.BoolFlag{Name: "list", Usage: "List stored secret names and permissions without reading values"},
			&cli.BoolFlag{Name: "set", Usage: "Store one secret in ~/.config/dot/secrets/NAME (0600) without echoing"},
		},
		Action: func(ctx context.Context, c *cli.Command) error {
			return dispatchSecret(ctx, c, stdin, onExit, flags)
		},
	}
}
