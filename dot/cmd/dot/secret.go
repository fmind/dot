package main

import (
	"context"
	"io"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/urfave/cli/v3"
	"golang.org/x/term"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/clix"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/secret"
)

//nolint:gosec // G101: CLI help text, not a credential.
const secretDesc = `Ignores dot.yaml. Injects NAME(s) into a child process environment only, checks secret presence and permissions, lists stored secret names, stores a secret via hidden TTY input, or deletes stored secrets.

Subcommands:
  dot secret check [-j|--json] NAME [NAME...]
  dot secret delete [-j|--json] NAME [NAME...]
  dot secret exec NAME [NAME...] -- COMMAND [ARGS...]
  dot secret list [-j|--json]
  dot secret set NAME

Exit codes: 0 ok/EPIPE/child exit 0; 1 missing, cancelled, unsafe secret, or exec error; 2 usage error (invalid NAME or retired UV_PUBLISH_TOKEN); 130 SIGINT; 143 SIGTERM; else child exit code.

Examples: dot secret list · dot secret check --json KEY · dot secret exec KEY_A KEY_B -- <command> · dot secret delete KEY`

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
		fd := -1
		if stdin == nil {
			fd = int(os.Stdin.Fd())
		} else if f, ok := stdin.(*os.File); ok {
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
		var wg sync.WaitGroup
		wg.Go(func() {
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
		})
		b, err := readPassword(fd)
		close(promptDone)
		wg.Wait()
		mu.Lock()
		if !canceled {
			_, _ = io.WriteString(stderr, "\n")
		}
		mu.Unlock()
		return string(b), err
	}
}

func secretDepsFrom(c *cli.Command, stdin io.Reader) secret.Deps {
	st := stateFrom(c, stdin, nil)
	return secret.Deps{
		Stdin:     stdin,
		Stdout:    st.Stdout,
		Stderr:    st.Stderr,
		NoColor:   st.NoColor,
		ColorMode: st.EffectiveColorMode(),
	}
}

func splitExecNamesAndCmd(rest []string) (names, cmd []string, ok bool) {
	ddIdx := slices.Index(rest, "--")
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

func secretExecCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:            "exec",
		Usage:           "Inject stored secret(s) into a child process environment only",
		ArgsUsage:       "NAME [NAME...] -- COMMAND [ARGS...]",
		Description:     "Reads each secret from env first or a 0600/0400 file under ~/.config/dot/secrets/. Use '--' before COMMAND when injecting multiple secrets or child flags.\n\nExamples: dot secret exec API_KEY -- env · dot secret exec KEY_A KEY_B -- sh -c 'run'",
		SkipFlagParsing: true,
		Metadata:        map[string]any{metaStopPrescanAtPositional: true}, //allow:dynamic-map required by urfave/cli/v3 Command.Metadata field type
		OnUsageError:    onUsage,
		Action: func(_ context.Context, c *cli.Command) error {
			rest := c.Args().Slice()
			if len(rest) == 1 && (rest[0] == "-h" || rest[0] == "--help") {
				return cli.ShowSubcommandHelp(c)
			}
			if len(rest) > 0 && strings.HasPrefix(rest[0], "-") && rest[0] != "--" {
				return errs.NewUsage("unknown flag: " + rest[0])
			}
			deps := secretDepsFrom(c, stdin)
			if names, cmd, ok := splitExecNamesAndCmd(rest); ok {
				if len(names) == 0 || len(cmd) == 0 {
					return errs.NewUsage("usage: dot secret exec NAME [NAME...] -- COMMAND [ARGS...]")
				}
				return secret.RunExecMany(names, cmd, deps)
			}
			if len(rest) < 2 {
				return errs.NewUsage("usage: dot secret exec NAME [--] COMMAND [ARGS...]")
			}
			return secret.RunExec(rest[0], rest[1:], deps)
		},
	}
}

func secretCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc, onExit func(int)) *cli.Command {
	return &cli.Command{
		Name:         "secret",
		Usage:        "Inject stored secret(s) into a child process, or check, delete, list, and set secrets",
		Description:  secretDesc,
		Flags:        nil,
		OnUsageError: onUsage,
		Action:       clix.MissingSubcommandAction("secret", []string{"check", "delete", "exec", "list", "set"}),
		Commands: []*cli.Command{
			{
				Name:         "check",
				Usage:        "Verify secret presence and permissions without executing a command",
				ArgsUsage:    "NAME [NAME...]",
				Description:  "Read-only. Exits 0 when every secret is present and safely permissioned, 1 otherwise.\n\nExamples: dot secret check API_KEY · dot secret check --json KEY_A KEY_B",
				Flags:        []cli.Flag{jsonFlag()},
				OnUsageError: onUsage,
				Action: func(_ context.Context, c *cli.Command) error {
					return secret.Check(c.Args().Slice(), c.Bool("json"), secretDepsFrom(c, stdin))
				},
			},
			{
				Name:         "delete",
				Aliases:      []string{"rm"},
				Usage:        "Delete stored secret file(s) from ~/.config/dot/secrets",
				ArgsUsage:    "NAME [NAME...]",
				Description:  "Removes named secret file(s) from ~/.config/dot/secrets/. Alias: rm.\n\nExamples: dot secret delete OLD_KEY · dot secret rm --json OLD_KEY",
				Flags:        []cli.Flag{jsonFlag()},
				OnUsageError: onUsage,
				Action: func(_ context.Context, c *cli.Command) error {
					return secret.Delete(c.Args().Slice(), c.Bool("json"), secretDepsFrom(c, stdin))
				},
			},
			secretExecCmd(stdin, onUsage),
			{
				Name:         "list",
				Aliases:      []string{"ls"},
				Usage:        "List stored secret names and permissions without reading values",
				Description:  "Read-only. Lists secret names and file modes in ~/.config/dot/secrets/. Alias: ls.\n\nExamples: dot secret list · dot secret ls --json",
				Flags:        []cli.Flag{jsonFlag()},
				OnUsageError: onUsage,
				Action: func(_ context.Context, c *cli.Command) error {
					if err := clix.NoArgs(c, "usage: dot secret list [-j|--json]"); err != nil {
						return err
					}
					return secret.List(c.Bool("json"), secretDepsFrom(c, stdin))
				},
			},
			{
				Name:         "set",
				Usage:        "Store one secret in ~/.config/dot/secrets/NAME (0600) without echoing",
				ArgsUsage:    "NAME",
				Description:  "Prompts via hidden TTY input and writes atomically with 0600 mode under 0700 ~/.config/dot/secrets/.\n\nExamples: dot secret set API_KEY",
				Flags:        nil,
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if c.Args().Len() != 1 {
						return errs.NewUsage("usage: dot secret set NAME")
					}
					deps := secretDepsFrom(c, stdin)
					if onExit != nil {
						deps.PromptFn = promptPasswordWithCancel(ctx, stdin, c.Root().ErrWriter, onExit)
					}
					err := secret.Set(ctx, c.Args().First(), deps)
					if err == nil && ctx.Err() != nil {
						return ctx.Err()
					}
					return err
				},
			},
		},
	}
}
