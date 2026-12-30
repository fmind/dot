package main

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
)

const (
	metaAlwaysJSON              = "always_json"
	metaStopPrescanAtPositional = "stop_prescan_at_positional"
)

func alwaysJSONMeta() map[string]any {
	return map[string]any{metaAlwaysJSON: true}
}

func visibleSubcommands(cmds []*cli.Command) []*cli.Command {
	var out []*cli.Command
	for _, c := range cmds {
		if c.Hidden || c.Name == "help" {
			continue
		}
		out = append(out, c)
	}
	return out
}

func isLocalFlag(f cli.Flag) bool {
	lf, ok := f.(cli.LocalFlag)
	return ok && lf.IsLocal()
}

func noArgs(c *cli.Command, hint string) error {
	if c.Args().Len() == 0 {
		return nil
	}
	if hint != "" {
		return errs.NewUsage(hint)
	}
	return errs.NewUsage("unexpected argument: " + c.Args().First())
}

func captureCommandNotFound(dst *string) func(context.Context, *cli.Command, string) {
	return func(_ context.Context, _ *cli.Command, name string) {
		*dst = name
	}
}

func onUsageError(_ context.Context, _ *cli.Command, err error, _ bool) error {
	return errs.NewUsage(err.Error())
}

func missingSubcommandAction(group string, valid []string) cli.ActionFunc {
	expected := strings.Join(valid, ", ")
	return func(_ context.Context, c *cli.Command) error {
		if c.Args().Len() > 0 {
			return errs.NewUsage("unknown " + group + " command: " + c.Args().First() + " (expected " + expected + ")")
		}
		return errs.NewUsage("missing " + group + " command (expected " + expected + ")")
	}
}

type runFlags struct {
	asJSON         bool
	noColor        bool
	colorMode      report.ColorMode
	explicitConfig bool
}

func rootFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{
			Name:      "config",
			Aliases:   []string{"c"},
			Sources:   cli.EnvVars("DOT_CONFIG_PATH"),
			Local:     true,
			TakesFile: true,
			Usage:     "Path to the configuration file",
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
			Usage:   "Print the version",
		},
	}
}

// configFlag attaches --config to dot.yaml-consuming commands.
// Subcommand copies omit Sources so an explicit root --config always beats DOT_CONFIG_PATH.
func configFlag() cli.Flag {
	return &cli.StringFlag{
		Name:      "config",
		Aliases:   []string{"c"},
		TakesFile: true,
		Usage:     "Path to the configuration file",
	}
}

func localConfigFlag() cli.Flag {
	return &cli.StringFlag{
		Name:      "config",
		Aliases:   []string{"c"},
		Local:     true,
		TakesFile: true,
		Usage:     "Path to the configuration file",
	}
}

func jsonFlag() cli.Flag {
	return &cli.BoolFlag{
		Name:    "json",
		Aliases: []string{"j"},
		Usage:   "Emit deterministic structured JSON",
	}
}

func alwaysJSONFlag() cli.Flag {
	return &cli.BoolFlag{
		Name:    "json",
		Aliases: []string{"j"},
		Usage:   "Emit deterministic structured JSON (default; no-op)",
	}
}

func quietFlag() cli.Flag {
	return &cli.BoolFlag{
		Name:    "quiet",
		Aliases: []string{"q"},
		Usage:   "Emit only actionable findings (silent on clean text pass; filters --json payloads)",
	}
}

func dryRunFlag(usage string) cli.Flag {
	return &cli.BoolFlag{
		Name:    "dry-run",
		Aliases: []string{"n"},
		Usage:   usage,
	}
}

func localDryRunFlag(usage string) cli.Flag {
	return &cli.BoolFlag{
		Name:    "dry-run",
		Aliases: []string{"n"},
		Local:   true,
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
	return c.Bool(name)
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

func commandFlagSpecs(cmd *cli.Command) (localVal, inheritedVal map[string]bool, localJSON, inheritedJSON bool) {
	localVal = make(map[string]bool)
	inheritedVal = make(map[string]bool)
	for _, f := range cmd.Flags {
		local := isLocalFlag(f)
		takesVal := false
		if doc, ok := f.(cli.DocGenerationFlag); ok {
			takesVal = doc.TakesValue()
		}
		for _, n := range f.Names() {
			if n == "json" {
				if local {
					localJSON = true
				} else {
					inheritedJSON = true
				}
			}
			if !takesVal {
				continue
			}
			flagTok := "--" + n
			if len(n) == 1 {
				flagTok = "-" + n
			}
			if local {
				localVal[flagTok] = true
			} else {
				inheritedVal[flagTok] = true
			}
		}
	}
	return localVal, inheritedVal, localJSON, inheritedJSON
}

func findSubcommand(cmd *cli.Command, name string) *cli.Command {
	for _, sub := range cmd.Commands {
		if sub.Name == name || slices.Contains(sub.Aliases, name) {
			return sub
		}
	}
	return nil
}

func applyPrescanFlag(a string, seenJSON, noColor *bool, colorMode *report.ColorMode) {
	switch {
	case a == "--json" || a == "-j":
		*seenJSON = true
	case strings.HasPrefix(a, "--json="):
		if b, err := strconv.ParseBool(strings.TrimPrefix(a, "--json=")); err == nil {
			*seenJSON = b
		}
	case a == "--no-color":
		*noColor = true
	case strings.HasPrefix(a, "--no-color="):
		if b, err := strconv.ParseBool(strings.TrimPrefix(a, "--no-color=")); err == nil {
			*noColor = b
		}
	case strings.HasPrefix(a, "--color="):
		if m, err := report.ParseColorMode(strings.TrimPrefix(a, "--color=")); err == nil {
			*colorMode = m
		}
	}
}

func isAlwaysJSONCommand(cmd *cli.Command) bool {
	if cmd == nil || cmd.Metadata == nil {
		return false
	}
	v, _ := cmd.Metadata[metaAlwaysJSON].(bool)
	return v
}

func stopsPrescanAtPositional(cmd *cli.Command) bool {
	if cmd == nil || cmd.Metadata == nil {
		return false
	}
	v, _ := cmd.Metadata[metaStopPrescanAtPositional].(bool)
	return v
}

func isExplicitConfigFlag(a string) bool {
	return a == "-c" || a == "--config" || strings.HasPrefix(a, "-c=") || strings.HasPrefix(a, "--config=")
}

func hasConfigFlag(cmd *cli.Command) bool {
	for _, f := range cmd.Flags {
		if slices.Contains(f.Names(), "config") {
			return true
		}
	}
	return false
}

func descendantsAcceptConfig(cmd *cli.Command) bool {
	for _, sub := range visibleSubcommands(cmd.Commands) {
		if hasConfigFlag(sub) || descendantsAcceptConfig(sub) {
			return true
		}
	}
	return false
}

func subtreeAcceptsConfig(c *cli.Command) bool {
	if c == nil {
		return false
	}
	root := c.Root()
	for _, cmd := range c.Lineage() {
		if cmd == root {
			continue
		}
		if hasConfigFlag(cmd) {
			return true
		}
	}
	return descendantsAcceptConfig(c)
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

type prescanState struct {
	cur          *cli.Command
	inheritedVal map[string]bool
	activeVal    map[string]bool
	inheritedJS  bool
	hasJSON      bool
}

func newPrescanState(root *cli.Command) prescanState {
	localVal, sharedVal, localJS, sharedJS := commandFlagSpecs(root)
	active := make(map[string]bool, len(localVal)+len(sharedVal))
	maps.Copy(active, sharedVal)
	maps.Copy(active, localVal)
	return prescanState{
		cur:          root,
		inheritedVal: sharedVal,
		activeVal:    active,
		inheritedJS:  sharedJS,
		hasJSON:      localJS || sharedJS,
	}
}

func (p *prescanState) descend(name string) {
	sub := findSubcommand(p.cur, name)
	if sub == nil {
		return
	}
	localVal, sharedVal, localJS, sharedJS := commandFlagSpecs(sub)
	maps.Copy(p.inheritedVal, sharedVal)
	p.activeVal = make(map[string]bool, len(p.inheritedVal)+len(localVal))
	maps.Copy(p.activeVal, p.inheritedVal)
	maps.Copy(p.activeVal, localVal)
	p.inheritedJS = p.inheritedJS || sharedJS
	p.hasJSON = p.inheritedJS || localJS
	p.cur = sub
}

func prescanRunFlags(root *cli.Command, args []string) runFlags {
	st := newPrescanState(root)
	seenJSON := false
	noColor := false
	colorMode := report.ColorAuto
	explicitConfig := false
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
		if st.activeVal[a] {
			i++
			continue
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			if st.cur == root && (a == "--version" || a == "-V") {
				return runFlags{asJSON: false, noColor: noColor, colorMode: finalizePrescanColor(noColor, colorMode), explicitConfig: explicitConfig}
			}
			applyPrescanFlag(a, &seenJSON, &noColor, &colorMode)
			continue
		}
		st.descend(a)
		if stopsPrescanAtPositional(st.cur) {
			break
		}
	}
	return runFlags{
		asJSON:         isAlwaysJSONCommand(st.cur) || (st.hasJSON && seenJSON),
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
	if errors.Is(err, os.ErrPermission) {
		return "io_error", ""
	}
	if _, ok := errors.AsType[*fs.PathError](err); ok {
		return "io_error", ""
	}
	if _, ok := errors.AsType[*os.LinkError](err); ok {
		return "io_error", ""
	}
	if exitCode == 2 {
		return "usage_error", "Run with --help for usage."
	}
	return "runtime_error", ""
}
