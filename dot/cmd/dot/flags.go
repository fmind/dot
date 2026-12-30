package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"strconv"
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
	configExplicit bool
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

func onUsageError(_ context.Context, _ *cli.Command, err error, _ bool) error {
	return errs.NewUsage(err.Error())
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
	if effectiveBool(c, "no-color") && mode == report.ColorAlways {
		return "", errs.NewUsage("cannot combine --color=always with --no-color")
	}
	if effectiveBool(c, "no-color") {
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

func attachBefore(cmd *cli.Command, hook func(*cli.Command) error) {
	prev := cmd.Before
	cmd.Before = func(ctx context.Context, c *cli.Command) (context.Context, error) {
		if err := hook(c); err != nil {
			return ctx, err
		}
		if prev != nil {
			return prev(ctx, c)
		}
		return ctx, nil
	}
	for _, sub := range cmd.Commands {
		attachBefore(sub, hook)
	}
}

// scanErrorFlags extracts minimal --json/--color/--no-color hints for pre-dispatch error formatting.
func scanErrorFlags(args []string) runFlags {
	out := runFlags{colorMode: report.ColorAuto}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" || a == "harness" {
			break
		}
		switch {
		case a == "-c" || a == "--config":
			out.configExplicit = true
			if i+1 < len(args) {
				i++
			}
		case strings.HasPrefix(a, "--config=") || (strings.HasPrefix(a, "-c") && len(a) > 2 && !strings.HasPrefix(a, "--")):
			out.configExplicit = true
		case a == "-j" || a == "--json":
			out.asJSON = true
		case strings.HasPrefix(a, "--json="):
			if b, err := strconv.ParseBool(strings.TrimPrefix(a, "--json=")); err == nil {
				out.asJSON = b
			}
		case a == "--no-color":
			out.noColor = true
		case strings.HasPrefix(a, "--no-color="):
			if b, err := strconv.ParseBool(strings.TrimPrefix(a, "--no-color=")); err == nil {
				out.noColor = b
			}
		case a == "--color" && i+1 < len(args):
			if m, err := report.ParseColorMode(args[i+1]); err == nil {
				out.colorMode = m
			}
			i++
		case strings.HasPrefix(a, "--color="):
			if m, err := report.ParseColorMode(strings.TrimPrefix(a, "--color=")); err == nil {
				out.colorMode = m
			}
		}
	}
	if out.noColor {
		out.colorMode = report.ColorNever
	}
	return out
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
