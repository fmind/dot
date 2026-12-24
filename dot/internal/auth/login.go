package auth

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
)

// LoginOrder fixes authentication order across providers.
var LoginOrder = []string{"github", "gcp", "workspace"}

var providerTool = map[string]string{
	"github":    "gh",
	"gcp":       "gcloud",
	"workspace": "gws",
}

// Options configures `dot login` and `dot login <provider>`.
type Options struct {
	Provider string // empty means all configured providers
	Force    bool
	DryRun   bool
	Check    bool
	AsJSON   bool
	Quiet    bool
	Grants   []string
}

type checkProvider struct {
	Provider string `json:"provider"`
	Status   string `json:"status"`
	Error    string `json:"error,omitempty"`
}

type dryRunProvider struct {
	Provider string     `json:"provider"`
	Commands [][]string `json:"commands"`
}

func requireTTY(s *cli.State, tool string) error {
	if s.Runner.RequiresTTY() && (!report.IsReaderTTY(s.Stdin) || !report.IsTTY(s.Stdout)) {
		return errors.New("interactive authentication for " + tool + " requires a terminal (TTY); run in a terminal or use --check / --dry-run")
	}
	return nil
}

func executeInteractive(ctx context.Context, s *cli.State, args []string) error {
	if err := s.RequireTools([][]string{args}); err != nil {
		return err
	}
	if err := requireTTY(s, args[0]); err != nil {
		return err
	}
	code, err := s.Runner.Interactive(ctx, args, runner.InteractiveOptions{
		Stdin:  s.Stdin,
		Stdout: s.Stdout,
		Stderr: s.Stderr,
	})
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("command failed (%d): %s", code, args[0])
	}
	return nil
}

func notice(s *cli.State, msg, tone string) {
	_, _ = io.WriteString(s.Stderr, report.Style(msg, tone, report.UseColor(s.Stderr, s.NoColor))+"\n")
}

func shellQuote(arg string) string {
	if arg == "" {
		return "''"
	}
	safe := true
	for i := range len(arg) {
		c := arg[i]
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && !strings.ContainsRune("_@%+=:,./-", rune(c)) {
			safe = false
			break
		}
	}
	if safe {
		return arg
	}
	return "'" + strings.ReplaceAll(arg, "'", `'"'"'`) + "'"
}

func writeDryRun(s *cli.State, commands [][]string) error {
	prompt := report.Style("$", "dim", report.UseColor(s.Stdout, s.NoColor))
	for _, cmd := range commands {
		quoted := make([]string, len(cmd))
		for i, a := range cmd {
			quoted[i] = shellQuote(a)
		}
		if _, err := io.WriteString(s.Stdout, prompt+" "+strings.Join(quoted, " ")+"\n"); err != nil {
			return err
		}
	}
	return nil
}

func rejectEnv(names []string, msg string) error {
	for _, n := range names {
		if os.Getenv(n) != "" {
			return errors.New(msg)
		}
	}
	return nil
}

func validateLoginOptions(opts Options) error {
	if opts.Check && (opts.Force || opts.DryRun) {
		return errs.NewUsage("--check cannot be combined with --force or --dry-run")
	}
	if opts.Check && len(opts.Grants) > 0 {
		return errs.NewUsage("--check cannot be combined with --grant")
	}
	if opts.AsJSON && !opts.Check && !opts.DryRun {
		return errs.NewUsage("--json is supported only with --check or --dry-run")
	}
	if len(opts.Grants) > 0 && opts.Provider != "github" && opts.Provider != "workspace" {
		return errs.NewUsage("--grant is supported only on github and workspace")
	}
	return nil
}

func resolveLoginProviders(s *cli.State, provider string) (providers []string, remedy string, err error) {
	if provider != "" {
		return []string{provider}, "dot login " + provider, nil
	}
	cfg, err := s.Config()
	if err != nil {
		return nil, "", err
	}
	for _, p := range LoginOrder {
		if slices.Contains(cfg.Auth.Login, p) {
			providers = append(providers, p)
		}
	}
	return providers, "dot login", nil
}

func runProviderLogin(ctx context.Context, s *cli.State, provider string, opts Options) error {
	switch provider {
	case "github":
		return loginGitHub(ctx, s, opts.Force, opts.Grants, len(opts.Grants) == 0)
	case "workspace":
		return loginWorkspace(ctx, s, opts.Force, opts.Grants)
	case "gcp":
		return loginGCP(ctx, s, opts.Force)
	default:
		return errs.NewUsage("unknown provider: " + provider)
	}
}

// Run executes `dot login` or `dot login <provider>`.
func Run(ctx context.Context, s *cli.State, opts Options) error {
	if err := validateLoginOptions(opts); err != nil {
		return err
	}
	providers, remedy, err := resolveLoginProviders(s, opts.Provider)
	if err != nil {
		return err
	}
	if opts.DryRun {
		return runDryRun(s, providers, opts)
	}
	if opts.Check {
		return runCheck(ctx, s, providers, remedy, opts)
	}
	if opts.Provider == "" {
		cmds := make([][]string, len(providers))
		for i, p := range providers {
			cmds[i] = []string{providerTool[p]}
		}
		if err := s.RequireTools(cmds); err != nil {
			return err
		}
	}
	for _, p := range providers {
		if err := runProviderLogin(ctx, s, p, opts); err != nil {
			return err
		}
	}
	return nil
}

func runDryRun(s *cli.State, providers []string, opts Options) error {
	var allCmds [][]string
	planned := make([]dryRunProvider, 0, len(providers))
	for _, p := range providers {
		var cmds [][]string
		var err error
		switch p {
		case "github":
			cmds, _, err = planGitHub(opts.Grants, len(opts.Grants) == 0)
		case "workspace":
			cmds, _, err = planWorkspace(s, opts.Grants)
		case "gcp":
			cmds = planGCP()
		default:
			return errs.NewUsage("unknown provider: " + p)
		}
		if err != nil {
			return err
		}
		if cmds == nil {
			cmds = [][]string{}
		}
		planned = append(planned, dryRunProvider{Provider: p, Commands: cmds})
		allCmds = append(allCmds, cmds...)
	}
	if opts.AsJSON {
		return report.WriteJSON(s.Stdout, struct {
			Mode      string           `json:"mode"`
			Providers []dryRunProvider `json:"providers"`
		}{
			Mode:      "dry_run",
			Providers: planned,
		})
	}
	return writeDryRun(s, allCmds)
}

func runCheck(ctx context.Context, s *cli.State, providers []string, remedy string, opts Options) error {
	results, err := runner.RunParallel(ctx, max(1, len(providers)), providers, func(c context.Context, p string) (checkProvider, error) {
		ready, err := ProviderReady(c, s, p, true)
		if err != nil {
			if cerr := runner.CanceledErr(c, err); cerr != nil {
				return checkProvider{}, cerr
			}
			return checkProvider{Provider: p, Status: "unknown", Error: err.Error()}, nil
		}
		if ready {
			return checkProvider{Provider: p, Status: "ready"}, nil
		}
		return checkProvider{Provider: p, Status: "login_needed"}, nil
	})
	if err != nil {
		return err
	}
	passed := allProvidersReady(results)
	shown := filterCheckProviders(results, opts.Quiet)
	if opts.AsJSON {
		if err := report.WriteJSON(s.Stdout, struct {
			Mode      string          `json:"mode"`
			Passed    bool            `json:"passed"`
			Providers []checkProvider `json:"providers"`
		}{
			Mode:      "check",
			Passed:    passed,
			Providers: shown,
		}); err != nil {
			return err
		}
	} else if err := writeCheckText(s, shown, passed, remedy); err != nil {
		return err
	}
	if !passed {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}

func allProvidersReady(results []checkProvider) bool {
	for _, r := range results {
		if r.Status != "ready" {
			return false
		}
	}
	return true
}

func filterCheckProviders(results []checkProvider, quiet bool) []checkProvider {
	if !quiet {
		return results
	}
	shown := make([]checkProvider, 0, len(results))
	for _, r := range results {
		if r.Status != "ready" {
			shown = append(shown, r)
		}
	}
	return shown
}

func writeCheckText(s *cli.State, shown []checkProvider, passed bool, remedy string) error {
	color := report.UseColor(s.Stdout, s.NoColor)
	for _, r := range shown {
		verdict := "ready"
		tone := "pass"
		switch r.Status {
		case "login_needed":
			verdict = "login needed"
			tone = "warn"
		case "unknown":
			verdict = "unknown (" + r.Error + ")"
			tone = "fail"
		}
		line := report.Style(r.Provider, "bold", color) + ": " + report.Style(verdict, tone, color) + "\n"
		if _, err := io.WriteString(s.Stdout, line); err != nil {
			return err
		}
	}
	if !passed {
		notice(s, "Run "+remedy+" in a terminal to authenticate.", "warn")
	}
	return nil
}
