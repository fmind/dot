package auth

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"golang.org/x/sync/errgroup"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/policy"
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
	Provider        string   `json:"provider"`
	Status          string   `json:"status"`
	Account         string   `json:"account,omitempty"`
	Project         string   `json:"project,omitempty"`
	Error           string   `json:"error,omitempty"`
	MissingScopes   []string `json:"missing_scopes,omitempty"`
	ExcessScopes    []string `json:"excess_scopes,omitempty"`
	ForbiddenScopes []string `json:"forbidden_scopes,omitempty"`
	Remedy          string   `json:"remedy,omitempty"`
}

type dryRunProvider struct {
	Provider     string     `json:"provider"`
	Host         string     `json:"host,omitempty"`
	Commands     [][]string `json:"commands"`
	Scopes       []string   `json:"scopes,omitempty"`
	RemoveScopes []string   `json:"remove_scopes,omitempty"`
}

func requireTTY(s *app.State, tool string) error {
	if s.Runner.RequiresTTY() && (!report.IsReaderTTY(s.Stdin) || !report.IsTTY(s.Stdout)) {
		return errors.New("interactive authentication for " + tool + " requires a terminal (TTY); run in a terminal or use --check / --dry-run")
	}
	return nil
}

func executeInteractive(ctx context.Context, s *app.State, args []string) error {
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

func notice(s *app.State, msg, tone string) {
	_, _ = io.WriteString(s.Stderr, report.Style(msg, tone, s.UseColor(s.Stderr))+"\n")
}

func writeDryRun(s *app.State, commands [][]string, quiet bool) error {
	prompt := report.Style("$", "dim", s.UseColor(s.Stdout))
	for _, cmd := range commands {
		quoted := make([]string, len(cmd))
		for i, a := range cmd {
			quoted[i] = runner.ShellQuote(a)
		}
		line := strings.Join(quoted, " ") + "\n"
		if !quiet {
			line = prompt + " " + line
		}
		if _, err := io.WriteString(s.Stdout, line); err != nil {
			return err
		}
	}
	return nil
}

func rejectEnv(s *app.State, names []string, msg string) error {
	for _, n := range names {
		if s.Getenv(n) != "" {
			return errors.New(msg)
		}
	}
	return nil
}

func validateLoginOptions(opts Options) error {
	if opts.Provider != "" && !slices.Contains(LoginOrder, opts.Provider) {
		return errs.NewUsage("unknown provider: " + opts.Provider)
	}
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

func resolveLoginProviders(s *app.State, provider string) (providers []string, remedy string, err error) {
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

func runProviderLogin(ctx context.Context, s *app.State, provider string, opts Options) error {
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
func Run(ctx context.Context, s *app.State, opts Options) error {
	if err := validateLoginOptions(opts); err != nil {
		return err
	}
	if s.ConfigExplicit {
		if _, err := s.Config(); err != nil {
			return err
		}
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

func planProviderDryRun(s *app.State, p string, grants []string) (dryRunProvider, error) {
	switch p {
	case "github":
		plan, err := planGitHub(s, grants, len(grants) == 0, nil)
		if err != nil {
			return dryRunProvider{}, err
		}
		return dryRunProvider{Provider: p, Host: GitHubHost, Commands: plan.cmds, Scopes: plan.scopes, RemoveScopes: plan.removeScopes}, nil
	case "workspace":
		plan, err := planWorkspace(s, grants)
		if err != nil {
			return dryRunProvider{}, err
		}
		return dryRunProvider{Provider: p, Commands: plan.cmds, Scopes: plan.scopes}, nil
	case "gcp":
		return dryRunProvider{Provider: p, Commands: planGCP(s), Scopes: slices.Clone(policy.GCPADCScopes)}, nil
	default:
		return dryRunProvider{}, errs.NewUsage("unknown provider: " + p)
	}
}

func runDryRun(s *app.State, providers []string, opts Options) error {
	var allCmds [][]string
	planned := make([]dryRunProvider, 0, len(providers))
	for _, p := range providers {
		dp, err := planProviderDryRun(s, p, opts.Grants)
		if err != nil {
			return err
		}
		if dp.Commands == nil {
			dp.Commands = [][]string{}
		}
		if opts.Quiet {
			dp.Scopes = nil
			dp.RemoveScopes = nil
		}
		planned = append(planned, dp)
		allCmds = append(allCmds, dp.Commands...)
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
	return writeDryRun(s, allCmds, opts.Quiet)
}

func inspectCheckProvider(ctx context.Context, s *app.State, p string) (checkProvider, error) {
	remedy := "dot login " + p
	switch p {
	case "github":
		entry, _, err := GitHubStatus(ctx, s)
		if err != nil {
			return checkProvider{}, err
		}
		if entry == nil {
			return checkProvider{Provider: p, Status: "login_needed", Remedy: remedy}, nil
		}
		diff, err := GitHubScopeDiff(entry, true, nil)
		if err != nil {
			return checkProvider{}, err
		}
		if !diff.HasGap() {
			return checkProvider{Provider: p, Status: "ready", Account: entry.Login}, nil
		}
		return checkProvider{
			Provider:        p,
			Status:          "login_needed",
			Account:         entry.Login,
			MissingScopes:   diff.Missing,
			ExcessScopes:    diff.Excess,
			ForbiddenScopes: diff.Forbidden,
			Remedy:          remedy,
		}, nil
	case "workspace":
		granted, user, ok, err := WorkspaceStatus(ctx, s)
		if err != nil {
			return checkProvider{}, err
		}
		if !ok {
			return checkProvider{Provider: p, Status: "login_needed", Account: user, Remedy: remedy}, nil
		}
		cfg, err := s.Config()
		if err != nil {
			return checkProvider{}, err
		}
		diff := WorkspaceScopeDiff(granted, cfg.Auth.Workspace.Scopes(), nil)
		if !diff.HasGap() {
			return checkProvider{Provider: p, Status: "ready", Account: user}, nil
		}
		return checkProvider{
			Provider:        p,
			Status:          "login_needed",
			Account:         user,
			MissingScopes:   diff.Missing,
			ExcessScopes:    diff.Excess,
			ForbiddenScopes: diff.Forbidden,
			Remedy:          remedy,
		}, nil
	case "gcp":
		return inspectCheckGCP(ctx, s, p, remedy)
	default:
		return checkProvider{}, errs.NewUsage("unknown provider: " + p)
	}
}

func inspectCheckGCP(ctx context.Context, s *app.State, p, remedy string) (checkProvider, error) {
	var (
		tokRes, acctRes runner.CommandResult
		tokErr, acctErr error
		adcOK           bool
		project         string
	)
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		tokRes, tokErr = probe(gctx, s, gcloudCLIToken)
		return nil
	})
	g.Go(func() error {
		var err error
		adcOK, err = ADCReady(gctx, s)
		return err
	})
	g.Go(func() error {
		acctRes, acctErr = probe(gctx, s, gcloudActiveAccount)
		return nil
	})
	g.Go(func() error {
		res, err := probe(gctx, s, gcloudActiveProject)
		if err == nil && res.ReturnCode == 0 {
			project = validGcloudProject(res.Stdout)
		}
		return nil
	})
	if err := g.Wait(); err != nil {
		return checkProvider{}, err
	}
	account := ""
	if acctErr == nil && acctRes.ReturnCode == 0 {
		account = validGcloudAccount(acctRes.Stdout)
	}
	cliOK, err := evalGcloudTokenProbe(ctx, s, gcloudCLIToken, tokRes, tokErr, acctRes, acctErr, true)
	if err != nil {
		return checkProvider{}, err
	}
	if cliOK && adcOK {
		return checkProvider{Provider: p, Status: "ready", Account: account, Project: project}, nil
	}
	return checkProvider{Provider: p, Status: "login_needed", Account: account, Project: project, Remedy: remedy}, nil
}

func runCheck(ctx context.Context, s *app.State, providers []string, remedy string, opts Options) error {
	results, err := runner.RunParallel(ctx, max(1, len(providers)), providers, func(c context.Context, p string) (checkProvider, error) {
		res, err := inspectCheckProvider(c, s, p)
		if err != nil {
			if cerr := runner.CanceledErr(c, err); cerr != nil {
				return checkProvider{}, cerr
			}
			return checkProvider{Provider: p, Status: "unknown", Error: err.Error(), Remedy: "dot login " + p + " --force"}, nil
		}
		return res, nil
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

func formatScopeSummary(r checkProvider) string {
	var parts []string
	if n := len(r.MissingScopes); n > 0 {
		parts = append(parts, fmt.Sprintf("missing %d", n))
	}
	if n := len(r.ExcessScopes); n > 0 {
		parts = append(parts, fmt.Sprintf("excess %d", n))
	}
	if n := len(r.ForbiddenScopes); n > 0 {
		parts = append(parts, fmt.Sprintf("forbidden %d", n))
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, ", ") + " scopes"
}

func formatProviderDetail(r checkProvider, scopeSummary string) string {
	var parts []string
	if r.Account != "" {
		parts = append(parts, report.SanitizeText(r.Account))
	}
	if r.Project != "" {
		parts = append(parts, "project: "+report.SanitizeText(r.Project))
	}
	idPart := strings.Join(parts, ", ")
	if idPart != "" && scopeSummary != "" {
		return " (" + idPart + "; " + scopeSummary + ")"
	}
	if idPart != "" {
		return " (" + idPart + ")"
	}
	if scopeSummary != "" {
		return " (" + scopeSummary + ")"
	}
	return ""
}

func writeCheckText(s *app.State, shown []checkProvider, passed bool, remedy string) error {
	color := s.UseColor(s.Stdout)
	for _, r := range shown {
		verdict := "ready" + formatProviderDetail(r, "")
		tone := "pass"
		switch r.Status {
		case "login_needed":
			verdict = "login needed" + formatProviderDetail(r, formatScopeSummary(r))
			tone = "warn"
		case "unknown":
			verdict = "unknown (" + report.SanitizeText(r.Error) + ")"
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
