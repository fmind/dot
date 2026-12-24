package main

import (
	"context"
	"errors"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/urfave/cli/v3"

	dotcli "github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/errs"
)

type runFlags struct {
	asJSON  bool
	noColor bool
}

func rootFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{
			Name:    "config",
			Aliases: []string{"c"},
			Sources: cli.EnvVars("DOT_CONFIG_PATH"),
			Usage:   "Path to the configuration file",
		},
		&cli.BoolFlag{
			Name:  "no-color",
			Usage: "Disable ANSI color output",
		},
		&cli.BoolFlag{
			Name:    "version",
			Aliases: []string{"V"},
			Local:   true,
			Usage:   "print the version",
		},
	}
}

// Subcommand copies omit Sources so an explicit root --config always beats DOT_CONFIG_PATH.
func sharedFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{
			Name:    "config",
			Aliases: []string{"c"},
			Usage:   "Path to the configuration file",
		},
		&cli.BoolFlag{
			Name:  "no-color",
			Usage: "Disable ANSI color output",
		},
	}
}

func jsonFlag() cli.Flag {
	return &cli.BoolFlag{
		Name:    "json",
		Aliases: []string{"j"},
		Usage:   "Emit deterministic structured JSON",
	}
}

func quietFlag() cli.Flag {
	return &cli.BoolFlag{
		Name:    "quiet",
		Aliases: []string{"q"},
		Usage:   "Emit concise output (also filters or trims --json payloads)",
	}
}

func dryRunFlag(usage string) cli.Flag {
	return &cli.BoolFlag{
		Name:    "dry-run",
		Aliases: []string{"n"},
		Usage:   usage,
	}
}

func effectiveString(c *cli.Command, name string) string {
	for _, cmd := range c.Lineage() {
		if cmd.IsSet(name) {
			return cmd.String(name)
		}
	}
	return c.Root().String(name)
}

func effectiveBool(c *cli.Command, name string) bool {
	for _, cmd := range c.Lineage() {
		if cmd.IsSet(name) {
			return cmd.Bool(name)
		}
	}
	return c.Root().Bool(name)
}

func attachFlagCapture(cmd *cli.Command, capture func(*cli.Command)) {
	prevBefore := cmd.Before
	cmd.Before = func(ctx context.Context, c *cli.Command) (context.Context, error) {
		capture(c)
		if prevBefore != nil {
			return prevBefore(ctx, c)
		}
		return ctx, nil
	}
	for _, sub := range cmd.Commands {
		attachFlagCapture(sub, capture)
	}
}

func commandFlagSpecs(cmd *cli.Command) (valueFlags map[string]bool, hasJSON bool) {
	valueFlags = make(map[string]bool)
	for _, f := range cmd.Flags {
		takesVal := false
		if doc, ok := f.(cli.DocGenerationFlag); ok {
			takesVal = doc.TakesValue()
		}
		for _, n := range f.Names() {
			if n == "json" {
				hasJSON = true
			}
			if !takesVal {
				continue
			}
			if len(n) == 1 {
				valueFlags["-"+n] = true
			} else {
				valueFlags["--"+n] = true
			}
		}
	}
	return valueFlags, hasJSON
}

func findSubcommand(cmd *cli.Command, name string) *cli.Command {
	for _, sub := range cmd.Commands {
		if sub.Name == name || slices.Contains(sub.Aliases, name) {
			return sub
		}
	}
	return nil
}

func parseBoolToken(v string) (val, ok bool) {
	switch strings.ToLower(v) {
	case "1", "true", "t":
		return true, true
	case "0", "false", "f":
		return false, true
	default:
		return false, false
	}
}

func applyPrescanFlag(a string, seenJSON, noColor *bool) {
	switch {
	case a == "--json" || a == "-j":
		*seenJSON = true
	case strings.HasPrefix(a, "--json="):
		if b, ok := parseBoolToken(strings.TrimPrefix(a, "--json=")); ok {
			*seenJSON = b
		}
	case a == "--no-color":
		*noColor = true
	case strings.HasPrefix(a, "--no-color="):
		if b, ok := parseBoolToken(strings.TrimPrefix(a, "--no-color=")); ok {
			*noColor = b
		}
	}
}

func isAlwaysJSONPath(path []string) bool {
	if len(path) == 1 && path[0] == "review" {
		return true
	}
	if len(path) == 3 && path[0] == "tool" {
		switch path[1] {
		case "github":
			return path[2] == "baseline"
		case "gws":
			return path[2] == "chat-body" || path[2] == "docs-text" || path[2] == "pages"
		case "mail":
			return path[2] == "draft"
		}
	}
	return false
}

func isAlwaysJSONCommand(cmd *cli.Command) bool {
	if cmd == nil {
		return false
	}
	lin := cmd.Lineage()
	if len(lin) < 2 {
		return false
	}
	path := make([]string, 0, len(lin)-1)
	for i := len(lin) - 2; i >= 0; i-- {
		path = append(path, lin[i].Name)
	}
	return isAlwaysJSONPath(path)
}

func isSecretModeFlag(cur *cli.Command, a string) bool {
	return cur.Name == "secret" && (a == "--check" || a == "--list" || a == "--set" || a == "--delete")
}

func prescanRunFlags(root *cli.Command, args []string) runFlags {
	cur := root
	var path []string
	valueFlags, hasJSON := commandFlagSpecs(cur)
	seenJSON := false
	noColor := false
	secretModeSeen := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			break
		}
		if valueFlags[a] {
			i++
			continue
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			if cur == root && (a == "--version" || a == "-V") {
				return runFlags{asJSON: false, noColor: noColor}
			}
			secretModeSeen = secretModeSeen || isSecretModeFlag(cur, a)
			applyPrescanFlag(a, &seenJSON, &noColor)
			continue
		}
		if cur.Name == "secret" && !secretModeSeen {
			break
		}
		if sub := findSubcommand(cur, a); sub != nil {
			cur = sub
			path = append(path, sub.Name)
			subVal, subJSON := commandFlagSpecs(cur)
			maps.Copy(valueFlags, subVal)
			hasJSON = hasJSON || subJSON
		}
	}
	return runFlags{
		asJSON:  isAlwaysJSONPath(path) || (hasJSON && seenJSON),
		noColor: noColor,
	}
}

func errorEnvelopeFor(err error, exitCode int) (code, hint string) {
	if coded, ok := errors.AsType[*errs.CodedError](err); ok {
		return coded.Code, coded.Hint
	}
	if _, ok := errors.AsType[*errs.UsageError](err); ok {
		return "usage_error", "Run with --help for usage."
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout", ""
	}
	if _, ok := errors.AsType[*errs.TimeoutError](err); ok {
		return "timeout", ""
	}
	if _, ok := errors.AsType[*errs.NotGitWorkTreeError](err); ok {
		return "not_git_work_tree", "Run inside a Git repository or pass a repository path."
	}
	if errors.Is(err, os.ErrNotExist) {
		return "not_found", ""
	}
	if exitCode == 2 {
		return "usage_error", "Run with --help for usage."
	}
	return "runtime_error", ""
}

func errorCodeFor(err error, exitCode int) string {
	code, _ := errorEnvelopeFor(err, exitCode)
	return code
}

func checkNoArgs(c *cli.Command) error {
	return dotcli.NoArgs(c, "")
}
