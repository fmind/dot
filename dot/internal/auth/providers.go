package auth

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/policy"
	"github.com/fmind/dot/dot/internal/state"
)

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
	fallback := ""
	if os.Getenv("GOOGLE_WORKSPACE_CLI_CONFIG_DIR") == "" {
		home, err := fsx.ResolveHome(s.HomeDir())
		if err != nil {
			return err
		}
		fallback = filepath.Join(home, ".config", "gws")
	}
	configDir := config.EnvPath("GOOGLE_WORKSPACE_CLI_CONFIG_DIR", fallback)
	if err := fsx.RejectSymlinkPath(configDir, s.HomeDir(), "Workspace config directory"); err != nil {
		return err
	}
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		return errs.New(errs.CodeAuth, fmt.Sprintf("could not create Workspace config directory: %v", err))
	}
	dirFD, dirSt, err := fsx.OpenOwnedDir(configDir)
	if err != nil {
		return errs.New(errs.CodeAuth, fmt.Sprintf("Workspace config directory must be owner-only (chmod 700): %v", err))
	}
	if uint64(dirSt.Mode&0o7777)&^0o700 != 0 {
		if cerr := unix.Fchmod(dirFD, 0o700); cerr != nil {
			_ = unix.Close(dirFD)
			return errs.New(errs.CodeAuth, fmt.Sprintf("could not secure Workspace config directory (chmod 700): %v", cerr))
		}
	}
	_ = unix.Close(dirFD)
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
	if err := rejectEnv([]string{"GH_TOKEN", "GITHUB_TOKEN"}, "an environment token controls GitHub authentication; update or unset it first"); err != nil {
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
	if err := rejectEnv([]string{"GOOGLE_APPLICATION_CREDENTIALS", "CLOUDSDK_AUTH_CREDENTIAL_FILE_OVERRIDE", "CLOUDSDK_AUTH_ACCESS_TOKEN"}, "external credentials override Google Cloud or ADC; repair or unset the override before OAuth login"); err != nil {
		return err
	}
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
