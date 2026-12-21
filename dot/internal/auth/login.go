package auth

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/policy"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/state"
)

// Schema is the versioned JSON schema identifier for `dot login --dry-run/--check --json`.
const Schema = "dot.login/v1"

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

type dryRunProvider struct {
	Provider     string     `json:"provider"`
	Host         string     `json:"host,omitempty"`
	Scopes       []string   `json:"scopes,omitempty"`
	RemoveScopes []string   `json:"remove_scopes,omitempty"`
	Commands     [][]string `json:"commands"`
}

type checkProvider struct {
	Provider  string `json:"provider"`
	Status    string `json:"status"`
	Error     string `json:"error,omitempty"`
	ErrorCode string `json:"error_code,omitempty"`
}

type loginJSONReport struct {
	Schema    string `json:"schema"`
	Mode      string `json:"mode"`
	Passed    *bool  `json:"passed,omitempty"`
	Providers any    `json:"providers"`
}

func requireTTY(s *state.State, tool string) error {
	if s.Runner.RequiresTTY() && (!report.IsReaderTTY(s.Stdin) || !report.IsTTY(s.Stdout)) {
		return errs.New(errs.CodeAuth, "interactive authentication for "+tool+" requires a terminal (TTY); run in a terminal or use --check / --dry-run")
	}
	return nil
}

func executeInteractive(ctx context.Context, s *state.State, args []string) error {
	if err := s.RequireTools([][]string{args}); err != nil {
		return err
	}
	if err := requireTTY(s, args[0]); err != nil {
		return err
	}
	defer s.ClearProbes()
	code, err := s.Runner.Interactive(ctx, args, runner.InteractiveOptions{
		Stdin:  s.Stdin,
		Stdout: s.Stdout,
		Stderr: s.Stderr,
	})
	if err != nil {
		return err
	}
	if code != 0 {
		return errs.New(errs.CodeAuth, fmt.Sprintf("command failed (%d): %s", code, args[0]))
	}
	return nil
}

func notice(s *state.State, msg, tone string) {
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

func writeDryRun(s *state.State, commands [][]string) error {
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
			return errs.New(errs.CodeAuth, msg)
		}
	}
	return nil
}

// OneOffScopes validates and deduplicates one-off --grant scopes against configured defaults.
func OneOffScopes(grants, configured []string, expand func(string) string, validate func(string) bool, forbidden map[string]struct{}) ([]string, error) {
	var scopes []string
	for _, grant := range grants {
		if !config.ScopeRe.MatchString(grant) {
			return nil, errs.NewUsage(fmt.Sprintf("--grant: invalid scope %q", grant))
		}
		scope := grant
		if expand != nil {
			scope = expand(grant)
		}
		valid := config.ScopeRe.MatchString(scope)
		if validate != nil {
			valid = validate(scope)
		}
		if !valid {
			return nil, errs.NewUsage(fmt.Sprintf("--grant: invalid scope %q", grant))
		}
		if _, bad := forbidden[strings.ToLower(scope)]; bad {
			return nil, errs.NewUsage(fmt.Sprintf("--grant: scope %q is forbidden by security policy", grant))
		}
		if !slices.Contains(configured, scope) && !slices.Contains(scopes, scope) {
			scopes = append(scopes, scope)
		}
	}
	return scopes, nil
}

func warnPlaintext(s *state.State, entry *GitHubEntry) {
	if GitHubTokenPlaintext(entry) && !GitHubPlaintextHeadlessOK(entry) {
		notice(s, "Warning: the GitHub token is stored in plaintext hosts.yml; unlock the system keyring, then run gh auth logout and dot login github to move it to the keyring.", "warn")
	}
}

func tightenWorkspaceDir(s *state.State, dir string, unlinkNames []string) {
	for _, issue := range fsx.TightenPrivateDir(dir, unlinkNames) {
		notice(s, "Warning: could not tighten Workspace credential permissions ("+issue+").", "warn")
	}
}

func planWorkspace(s *state.State, grants []string) (dryRunProvider, []string, error) {
	cfg, err := s.Config()
	if err != nil {
		return dryRunProvider{}, nil, err
	}
	configured := cfg.Auth.Workspace.Scopes()
	extra, err := OneOffScopes(grants, configured, config.ExpandGoogleScope, config.IsValidGoogleScope, policy.WorkspaceForbiddenScopes)
	if err != nil {
		return dryRunProvider{}, nil, err
	}
	all := append(slices.Clone(configured), extra...)
	if len(all) > config.WorkspaceScopeLimit {
		return dryRunProvider{}, nil, errs.New(errs.CodeAuth, fmt.Sprintf("Workspace login would request %d scopes, exceeding the %d-scope limit", len(all), config.WorkspaceScopeLimit))
	}
	cmd := []string{"gws", "auth", "login", "--scopes", strings.Join(all, ",")}
	return dryRunProvider{
		Provider: "workspace",
		Scopes:   all,
		Commands: [][]string{cmd},
	}, extra, nil
}

func planGitHub(grants []string, reconcile bool) (dryRunProvider, []string, error) {
	var extra []string
	var err error
	if !reconcile {
		extra, err = OneOffScopes(grants, policy.GitHubScopes, nil, nil, policy.GitHubForbiddenScopes)
		if err != nil {
			return dryRunProvider{}, nil, err
		}
	}
	scopes := append(slices.Clone(policy.GitHubScopes), extra...)
	removeList := slices.Clone(policy.GitHubRemoveScopes)
	if !reconcile {
		removeList = make([]string, 0, len(policy.GitHubForbiddenScopes))
		for k := range policy.GitHubForbiddenScopes {
			removeList = append(removeList, k)
		}
		slices.Sort(removeList)
	}
	web := []string{"gh", "auth", "login", "--hostname", GitHubHost, "--scopes", strings.Join(scopes, ","), "--web", "--clipboard"}
	refresh := []string{"gh", "auth", "refresh", "--hostname", GitHubHost, "--scopes", strings.Join(scopes, ","), "--clipboard", "--remove-scopes", strings.Join(removeList, ",")}
	return dryRunProvider{
		Provider:     "github",
		Host:         GitHubHost,
		Scopes:       scopes,
		RemoveScopes: removeList,
		Commands:     [][]string{web, refresh},
	}, extra, nil
}

func planGCP() dryRunProvider {
	var browserFlag []string
	if IsHeadlessSSH() {
		browserFlag = []string{"--no-launch-browser"}
	}
	cli := append([]string{"gcloud", "auth", "login"}, browserFlag...)
	adc := append(ADCCmd("login"), browserFlag...)
	return dryRunProvider{
		Provider: "gcp",
		Scopes:   slices.Clone(policy.GCPADCScopes),
		Commands: [][]string{cli, adc},
	}
}

func loginWorkspace(ctx context.Context, s *state.State, force bool, grants []string) error {
	plan, extra, err := planWorkspace(s, grants)
	if err != nil {
		return err
	}
	if err := rejectEnv([]string{"GOOGLE_WORKSPACE_CLI_TOKEN", "GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE"}, "external Workspace credentials override stored OAuth; unset GOOGLE_WORKSPACE_CLI_TOKEN or GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE before using dot login workspace"); err != nil {
		return err
	}
	if !force {
		ready, err := WorkspaceReady(ctx, s, extra)
		if err != nil {
			return err
		}
		if ready {
			notice(s, "Workspace is already authenticated with the requested scopes.", "pass")
			return nil
		}
	}
	if err := s.RequireTools(plan.Commands); err != nil {
		return err
	}
	if err := requireTTY(s, "gws"); err != nil {
		return err
	}
	if IsHeadlessSSH() {
		notice(s, "Headless SSH detected: if OAuth redirects to localhost:<PORT>, run `curl -fsS '<URL>'` on this host.", "warn")
	}
	configDir := config.EnvPath("GOOGLE_WORKSPACE_CLI_CONFIG_DIR", filepath.Join(s.HomeDir(), ".config", "gws"))
	if err := fsx.RejectSymlinkPath(configDir, s.HomeDir(), "Workspace config directory"); err != nil {
		return err
	}
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		return errs.New(errs.CodeAuth, fmt.Sprintf("could not create Workspace config directory: %v", err))
	}
	tightenWorkspaceDir(s, configDir, nil)
	defer tightenWorkspaceDir(s, configDir, nil)
	if err := executeInteractive(ctx, s, plan.Commands[0]); err != nil {
		return err
	}
	tightenWorkspaceDir(s, configDir, []string{"token_cache.json", "sa_token_cache.json"})
	ready, err := WorkspaceReady(ctx, s, extra)
	// `gws auth status` can recreate token_cache.json under default umask.
	tightenWorkspaceDir(s, configDir, nil)
	if err != nil {
		return err
	}
	if !ready {
		return errs.New(errs.CodeAuth, "Workspace login did not satisfy the requested scopes; inspect gws auth status and retry")
	}
	if len(extra) > 0 {
		notice(s, "One-off Workspace scopes granted: "+strings.Join(extra, ", ")+". Run dot login workspace --force to reset.", "warn")
	}
	return nil
}

func loginGitHub(ctx context.Context, s *state.State, force bool, grants []string, reconcile bool) error {
	plan, extra, err := planGitHub(grants, reconcile)
	if err != nil {
		return err
	}
	var entry *GitHubEntry
	if !force {
		entry, err = GitHubStatus(ctx, s)
		if err != nil {
			return err
		}
		ready, err := GitHubReady(entry, reconcile, extra)
		if err != nil {
			return err
		}
		if ready {
			notice(s, "GitHub is already authenticated with the requested scope policy.", "pass")
			warnPlaintext(s, entry)
			return nil
		}
	}
	if err := rejectEnv([]string{"GH_TOKEN", "GITHUB_TOKEN"}, "an environment token controls GitHub authentication; update or unset it first"); err != nil {
		return err
	}
	if entry == nil {
		if err := executeInteractive(ctx, s, plan.Commands[0]); err != nil {
			return err
		}
		entry, err = GitHubStatus(ctx, s)
		if err != nil {
			return err
		}
	}
	ready, err := GitHubReady(entry, reconcile, extra)
	if err != nil {
		return err
	}
	if !ready {
		if err := executeInteractive(ctx, s, plan.Commands[1]); err != nil {
			return err
		}
		entry, err = GitHubStatus(ctx, s)
		if err != nil {
			return err
		}
		ready, err = GitHubReady(entry, reconcile, extra)
		if err != nil {
			return err
		}
	}
	if !ready {
		return errs.New(errs.CodeAuth, "GitHub authentication did not satisfy the requested scope policy; inspect gh auth status and retry")
	}
	warnPlaintext(s, entry)
	if len(extra) > 0 {
		notice(s, "One-off GitHub scopes granted: "+strings.Join(extra, ", ")+"; run dot login github to restore defaults.", "warn")
	}
	return nil
}

func loginGCP(ctx context.Context, s *state.State, force bool) error {
	plan := planGCP()
	cliOK, adcOK := false, false
	var err error
	if !force {
		cliOK, err = GcloudReady(ctx, s, gcloudCLIToken)
		if err != nil {
			return err
		}
		adcOK, err = ADCReady(ctx, s)
		if err != nil {
			return err
		}
		if cliOK && adcOK {
			notice(s, "Google Cloud CLI and ADC already provide usable credentials.", "pass")
			return nil
		}
	}
	if err := rejectEnv([]string{"GOOGLE_APPLICATION_CREDENTIALS", "CLOUDSDK_AUTH_CREDENTIAL_FILE_OVERRIDE", "CLOUDSDK_AUTH_ACCESS_TOKEN"}, "external credentials override Google Cloud or ADC; repair or unset the override before OAuth login"); err != nil {
		return err
	}
	if !cliOK {
		if err := executeInteractive(ctx, s, plan.Commands[0]); err != nil {
			return err
		}
	}
	if !adcOK {
		if err := executeInteractive(ctx, s, plan.Commands[1]); err != nil {
			return err
		}
	}
	cliOK, err = GcloudReady(ctx, s, gcloudCLIToken)
	if err != nil {
		return err
	}
	adcOK, err = ADCReady(ctx, s)
	if err != nil {
		return err
	}
	if !cliOK || !adcOK {
		return errs.New(errs.CodeAuth, "Google Cloud login did not provide usable CLI and ADC credentials; inspect gcloud auth and retry")
	}
	return nil
}

// ProviderReady reports whether one provider satisfies local authentication readiness.
func ProviderReady(ctx context.Context, s *state.State, provider string, reconcile bool) (bool, error) {
	switch provider {
	case "github":
		entry, err := GitHubStatus(ctx, s)
		if err != nil {
			return false, err
		}
		return GitHubReady(entry, reconcile, nil)
	case "gcp":
		cliOK, err := GcloudReady(ctx, s, gcloudCLIToken)
		if err != nil || !cliOK {
			return false, err
		}
		return ADCReady(ctx, s)
	case "workspace":
		return WorkspaceReady(ctx, s, nil)
	default:
		return false, errs.NewUsage("unknown provider: " + provider)
	}
}

// Run executes `dot login` or `dot login <provider>`.
func Run(ctx context.Context, s *state.State, opts Options) error {
	if opts.Check && (opts.Force || opts.DryRun) {
		return errs.NewUsage("--check cannot be combined with --force or --dry-run")
	}
	if opts.Check && len(opts.Grants) > 0 {
		return errs.NewUsage("--check cannot be combined with --grant")
	}
	if opts.AsJSON && !opts.Check && !opts.DryRun {
		return errs.NewUsage("--json requires --check or --dry-run")
	}
	if len(opts.Grants) > 0 && opts.Provider != "github" && opts.Provider != "workspace" {
		return errs.NewUsage("--grant is supported only on github and workspace")
	}

	var providers []string
	remedy := "dot login"
	if opts.Provider != "" {
		providers = []string{opts.Provider}
		remedy = "dot login " + opts.Provider
	} else {
		cfg, err := s.Config()
		if err != nil {
			return err
		}
		for _, p := range LoginOrder {
			if slices.Contains(cfg.Auth.Login, p) {
				providers = append(providers, p)
			}
		}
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
		var err error
		switch p {
		case "github":
			reconcile := len(opts.Grants) == 0
			err = loginGitHub(ctx, s, opts.Force, opts.Grants, reconcile)
		case "workspace":
			err = loginWorkspace(ctx, s, opts.Force, opts.Grants)
		case "gcp":
			err = loginGCP(ctx, s, opts.Force)
		default:
			return errs.NewUsage("unknown provider: " + p)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func runDryRun(s *state.State, providers []string, opts Options) error {
	plans := make([]dryRunProvider, 0, len(providers))
	var allCmds [][]string
	for _, p := range providers {
		var plan dryRunProvider
		var err error
		switch p {
		case "github":
			plan, _, err = planGitHub(opts.Grants, len(opts.Grants) == 0)
		case "workspace":
			plan, _, err = planWorkspace(s, opts.Grants)
		case "gcp":
			plan = planGCP()
		default:
			return errs.NewUsage("unknown provider: " + p)
		}
		if err != nil {
			return err
		}
		plans = append(plans, plan)
		allCmds = append(allCmds, plan.Commands...)
	}
	if opts.AsJSON {
		return report.WriteJSON(s.Stdout, loginJSONReport{
			Schema:    Schema,
			Mode:      "dry_run",
			Providers: plans,
		})
	}
	return writeDryRun(s, allCmds)
}

func runCheck(ctx context.Context, s *state.State, providers []string, remedy string, opts Options) error {
	results, err := runner.RunParallel(ctx, max(1, len(providers)), providers, func(c context.Context, p string) (checkProvider, error) {
		ready, err := ProviderReady(c, s, p, true)
		if err != nil {
			if errors.Is(err, context.Canceled) || c.Err() != nil {
				return checkProvider{}, c.Err()
			}
			return checkProvider{Provider: p, Status: "unknown", Error: err.Error(), ErrorCode: errs.CodeOf(err)}, nil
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
		if err := report.WriteJSON(s.Stdout, loginJSONReport{
			Schema:    Schema,
			Mode:      "check",
			Passed:    &passed,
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

func writeCheckText(s *state.State, shown []checkProvider, passed bool, remedy string) error {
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
