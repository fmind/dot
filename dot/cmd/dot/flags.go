package main

import (
	"context"
	"errors"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
)

type runFlags struct {
	asJSON         bool
	noColor        bool
	colorMode      report.ColorMode
	explicitConfig bool
}

func rootFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{
			Name:    "config",
			Aliases: []string{"c"},
			Sources: cli.EnvVars("DOT_CONFIG_PATH"),
			Local:   true,
			Usage:   "Path to the configuration file",
		},
		&cli.StringFlag{
			Name:  "color",
			Value: string(report.ColorAuto),
			Usage: "Color output mode: auto, always, or never",
			Validator: func(v string) error {
				if _, err := report.ParseColorMode(v); err != nil {
					return errs.NewUsage(err.Error())
				}
				return nil
			},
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

// configFlag attaches --config to dot.yaml-consuming commands.
// Subcommand copies omit Sources so an explicit root --config always beats DOT_CONFIG_PATH.
func configFlag() cli.Flag {
	return &cli.StringFlag{
		Name:    "config",
		Aliases: []string{"c"},
		Usage:   "Path to the configuration file",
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

func resolveColorMode(c *cli.Command) (report.ColorMode, error) {
	mode, err := report.ParseColorMode(effectiveString(c, "color"))
	if err != nil {
		return "", errs.NewUsage(err.Error())
	}
	if c.Bool("no-color") && mode == report.ColorAlways {
		return "", errs.NewUsage("cannot combine --color=always with --no-color")
	}
	if c.Bool("no-color") {
		return report.ColorNever, nil
	}
	return mode, nil
}

func applyTimeout(c *cli.Command, st *app.State) error {
	for _, cmd := range c.Lineage() {
		if cmd.IsSet("timeout") {
			d := cmd.Duration("timeout")
			if d <= 0 {
				return errs.NewUsage("--timeout must be positive")
			}
			st.Timeout = d
			return nil
		}
	}
	return nil
}

func attachFlagCapture(cmd *cli.Command, capture func(*cli.Command) error) {
	prevBefore := cmd.Before
	cmd.Before = func(ctx context.Context, c *cli.Command) (context.Context, error) {
		if err := capture(c); err != nil {
			return ctx, err
		}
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

func applyPrescanFlag(a string, seenJSON, noColor *bool, colorMode *report.ColorMode) {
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
	case strings.HasPrefix(a, "--color="):
		if m, err := report.ParseColorMode(strings.TrimPrefix(a, "--color=")); err == nil {
			*colorMode = m
		}
	}
}

func isAlwaysJSONPath(path []string) bool {
	if len(path) == 3 && path[0] == "tool" {
		switch path[1] {
		case "github":
			return path[2] == "baseline"
		case "gws":
			return path[2] == "chat-body" || path[2] == "docs-text"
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

func isExplicitConfigFlag(a string) bool {
	return a == "-c" || a == "--config" || strings.HasPrefix(a, "-c=") || strings.HasPrefix(a, "--config=")
}

func commandAcceptsConfig(c *cli.Command) bool {
	if c == nil {
		return false
	}
	root := c.Root()
	for _, cmd := range c.Lineage() {
		if cmd == root {
			continue
		}
		for _, f := range cmd.Flags {
			if slices.Contains(f.Names(), "config") {
				return true
			}
		}
	}
	return false
}

func consumePrescanColor(args []string, i *int, colorMode *report.ColorMode) bool {
	if args[*i] != "--color" || *i+1 >= len(args) {
		return false
	}
	if m, err := report.ParseColorMode(args[*i+1]); err == nil {
		*colorMode = m
	}
	*i++
	return true
}

func finalizePrescanColor(noColor bool, colorMode report.ColorMode) report.ColorMode {
	if noColor {
		return report.ColorNever
	}
	return colorMode
}

func descendPrescanSubcommand(cur *cli.Command, a string, path *[]string, valueFlags map[string]bool, hasJSON *bool) *cli.Command {
	sub := findSubcommand(cur, a)
	if sub == nil {
		return cur
	}
	*path = append(*path, sub.Name)
	subVal, subJSON := commandFlagSpecs(sub)
	maps.Copy(valueFlags, subVal)
	*hasJSON = *hasJSON || subJSON
	return sub
}

func prescanRunFlags(root *cli.Command, args []string) runFlags {
	cur := root
	var path []string
	valueFlags, hasJSON := commandFlagSpecs(cur)
	seenJSON := false
	noColor := false
	colorMode := report.ColorAuto
	explicitConfig := false
	secretModeSeen := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			break
		}
		if isExplicitConfigFlag(a) {
			explicitConfig = true
		}
		if consumePrescanColor(args, &i, &colorMode) {
			continue
		}
		if valueFlags[a] {
			i++
			continue
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			if cur == root && (a == "--version" || a == "-V") {
				return runFlags{asJSON: false, noColor: noColor, colorMode: finalizePrescanColor(noColor, colorMode), explicitConfig: explicitConfig}
			}
			secretModeSeen = secretModeSeen || isSecretModeFlag(cur, a)
			applyPrescanFlag(a, &seenJSON, &noColor, &colorMode)
			continue
		}
		if cur.Name == "secret" && !secretModeSeen {
			break
		}
		cur = descendPrescanSubcommand(cur, a, &path, valueFlags, &hasJSON)
	}
	return runFlags{
		asJSON:         isAlwaysJSONPath(path) || (hasJSON && seenJSON),
		noColor:        noColor,
		colorMode:      finalizePrescanColor(noColor, colorMode),
		explicitConfig: explicitConfig,
	}
}

func textHintFor(err error) string {
	if coded, ok := errors.AsType[*errs.CodedError](err); ok {
		return coded.Hint
	}
	if _, ok := errors.AsType[*errs.NotGitWorkTreeError](err); ok {
		return "Run inside a Git repository or pass a repository path."
	}
	return ""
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
