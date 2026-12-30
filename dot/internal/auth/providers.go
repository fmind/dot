// Package auth reconciles and probes configured CLI provider logins and OAuth scopes.
package auth

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/policy"
)

// OneOffScopes validates and deduplicates one-off --grant scopes against configured defaults.
func OneOffScopes(grants, configured []string, expand func(string) string, validate func(string) bool, forbidden map[string]struct{}) ([]string, error) {
	var scopes []string
	for _, grant := range grants {
		if !policy.ScopeRe.MatchString(grant) {
			return nil, errs.NewUsage(fmt.Sprintf("--grant: invalid scope %q", grant))
		}
		scope := grant
		if expand != nil {
			scope = expand(grant)
		}
		valid := policy.ScopeRe.MatchString(scope)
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

func warnPlaintext(s *app.State, entry *GitHubEntry) {
	if GitHubTokenPlaintext(entry) && !GitHubPlaintextHeadlessOK(entry, s.Getenv) {
		notice(s, "Warning: the GitHub token is stored in plaintext hosts.yml; unlock the system keyring, then run gh auth logout and dot login github to move it to the keyring.", "warn")
	}
}

func tightenWorkspaceDir(s *app.State, dir string, unlinkNames []string) {
	for _, issue := range fsx.TightenPrivateDir(dir, unlinkNames) {
		notice(s, "Warning: could not tighten Workspace credential permissions ("+issue+").", "warn")
	}
}

type authPlan struct {
	cmds         [][]string
	extra        []string
	scopes       []string
	removeScopes []string
}

func planWorkspace(s *app.State, grants []string) (authPlan, error) {
	cfg, err := s.Config()
	if err != nil {
		return authPlan{}, err
	}
	configured := cfg.Auth.Workspace.Scopes()
	extra, err := OneOffScopes(grants, configured, policy.ExpandGoogleScope, policy.IsValidGoogleScope, policy.WorkspaceForbiddenScopes)
	if err != nil {
		return authPlan{}, err
	}
	all := append(slices.Clone(configured), extra...)
	if len(all) > policy.WorkspaceScopeLimit {
		return authPlan{}, fmt.Errorf("workspace login would request %d scopes, exceeding the %d-scope limit", len(all), policy.WorkspaceScopeLimit)
	}
	cmd := []string{"gws", "auth", "login", "--scopes", strings.Join(all, ",")}
	return authPlan{cmds: [][]string{cmd}, extra: extra, scopes: all}, nil
}

func planGitHub(s *app.State, grants []string, reconcile bool, observedRemove []string) (authPlan, error) {
	var extra []string
	var err error
	if !reconcile {
		extra, err = OneOffScopes(grants, policy.GitHubScopes, nil, nil, policy.GitHubForbiddenScopes)
		if err != nil {
			return authPlan{}, err
		}
	}
	scopes := append(slices.Clone(policy.GitHubScopes), extra...)
	removeSet := make(map[string]struct{}, len(policy.GitHubForbiddenScopes)+len(observedRemove))
	for bad := range policy.GitHubForbiddenScopes {
		removeSet[bad] = struct{}{}
	}
	if reconcile {
		for _, sc := range observedRemove {
			removeSet[sc] = struct{}{}
		}
	}
	removeList := slices.Sorted(maps.Keys(removeSet))
	headless := s != nil && IsHeadlessSSH(s.Getenv)
	web := []string{"gh", "auth", "login", "--hostname", GitHubHost, "--scopes", strings.Join(scopes, ","), "--web"}
	refresh := []string{"gh", "auth", "refresh", "--hostname", GitHubHost, "--scopes", strings.Join(scopes, ",")}
	if !headless {
		web = append(web, "--clipboard")
		refresh = append(refresh, "--clipboard")
	}
	if len(removeList) > 0 {
		refresh = append(refresh, "--remove-scopes", strings.Join(removeList, ","))
	}
	return authPlan{cmds: [][]string{web, refresh}, extra: extra, scopes: scopes, removeScopes: removeList}, nil
}

func planGCP(s *app.State) [][]string {
	var browserFlag []string
	if IsHeadlessSSH(s.Getenv) {
		browserFlag = []string{"--no-launch-browser"}
	}
	cliCmd := append([]string{"gcloud", "auth", "login"}, browserFlag...)
	adc := append(ADCCmd("login"), browserFlag...)
	return [][]string{cliCmd, adc}
}

func loginWorkspace(ctx context.Context, s *app.State, force bool, grants []string) error {
	plan, err := planWorkspace(s, grants)
	if err != nil {
		return err
	}
	cmds, extra := plan.cmds, plan.extra
	if err := rejectEnv(s, []string{"GOOGLE_WORKSPACE_CLI_TOKEN", "GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE"}, "external Workspace credentials override stored OAuth; unset GOOGLE_WORKSPACE_CLI_TOKEN or GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE before using dot login workspace"); err != nil {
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
	if err := s.RequireTools(cmds); err != nil {
		return err
	}
	if err := requireTTY(s, "gws"); err != nil {
		return err
	}
	if IsHeadlessSSH(s.Getenv) {
		notice(s, "Headless SSH detected: if OAuth redirects to localhost:<PORT>, run `curl -fsS '<URL>'` on this host.", "warn")
	}
	home, err := s.ResolveHome()
	if err != nil {
		return err
	}
	defaultGWS := filepath.Join(home, ".config", "gws")
	if xdg := strings.TrimSpace(s.Getenv("XDG_CONFIG_HOME")); xdg != "" && filepath.IsAbs(xdg) && fsx.IsRealHomeWith(home, s.Getenv) {
		defaultGWS = filepath.Join(xdg, "gws")
	}
	configDir := fsx.EnvPathWith("GOOGLE_WORKSPACE_CLI_CONFIG_DIR", defaultGWS, home, s.Getenv)
	if err := fsx.RejectSymlinkPath(configDir, home, "Workspace config directory"); err != nil {
		return err
	}
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		return fmt.Errorf("could not create Workspace config directory: %w", err)
	}
	dirFD, dirSt, err := fsx.OpenOwnedDir(configDir)
	if err != nil {
		return fmt.Errorf("workspace config directory must be owner-only (chmod 700): %w", err)
	}
	if dirSt.Mode&0o7777 != 0o700 {
		if cerr := unix.Fchmod(dirFD, 0o700); cerr != nil {
			_ = unix.Close(dirFD)
			return fmt.Errorf("could not secure Workspace config directory (chmod 700): %w", cerr)
		}
	}
	_ = unix.Close(dirFD)
	tightenWorkspaceDir(s, configDir, nil)
	defer tightenWorkspaceDir(s, configDir, nil)
	if err := executeInteractive(ctx, s, cmds[0]); err != nil {
		return err
	}
	tightenWorkspaceDir(s, configDir, []string{"token_cache.json", "sa_token_cache.json"})
	ready, err := WorkspaceReady(ctx, s, extra)
	if err != nil {
		return err
	}
	if !ready {
		return errors.New("workspace login did not satisfy the requested scopes; inspect gws auth status and retry")
	}
	if len(extra) > 0 {
		notice(s, "One-off Workspace scopes granted: "+strings.Join(extra, ", ")+". Run dot login workspace --force to reset.", "warn")
	}
	return nil
}

func loginGitHub(ctx context.Context, s *app.State, force bool, grants []string, reconcile bool) error {
	plan, err := planGitHub(s, grants, reconcile, nil)
	if err != nil {
		return err
	}
	cmds, extra := plan.cmds, plan.extra
	if err := rejectEnv(s, []string{"GH_TOKEN", "GITHUB_TOKEN"}, "an environment token controls GitHub authentication; update or unset it first"); err != nil {
		return err
	}
	var entry *GitHubEntry
	if !force {
		entry, _, err = GitHubStatus(ctx, s)
		if err != nil {
			return err
		}
		ready, err := GitHubReady(entry, reconcile, extra)
		if err != nil {
			return err
		}
		if ready {
			notice(s, "GitHub is already authenticated with the requested scope config.", "pass")
			warnPlaintext(s, entry)
			return nil
		}
	}
	if entry == nil {
		if err := executeInteractive(ctx, s, cmds[0]); err != nil {
			return err
		}
		entry, _, err = GitHubStatus(ctx, s)
		if err != nil {
			return err
		}
	}
	diff, err := GitHubScopeDiff(entry, reconcile, extra)
	if err != nil {
		return err
	}
	ready := entry != nil && !diff.HasGap()
	if !ready {
		observedRemove := append(slices.Clone(diff.Excess), diff.Forbidden...)
		refreshPlan, perr := planGitHub(s, grants, reconcile, observedRemove)
		if perr != nil {
			return perr
		}
		if err := executeInteractive(ctx, s, refreshPlan.cmds[1]); err != nil {
			return err
		}
		entry, _, err = GitHubStatus(ctx, s)
		if err != nil {
			return err
		}
		ready, err = GitHubReady(entry, reconcile, extra)
		if err != nil {
			return err
		}
	}
	if !ready {
		return errors.New("GitHub authentication did not satisfy the requested scope policy; inspect gh auth status and retry")
	}
	warnPlaintext(s, entry)
	if len(extra) > 0 {
		notice(s, "One-off GitHub scopes granted: "+strings.Join(extra, ", ")+"; run dot login github to restore defaults.", "warn")
	}
	return nil
}

func loginGCP(ctx context.Context, s *app.State, force bool) error {
	cmds := planGCP(s)
	if err := rejectEnv(s, []string{"GOOGLE_APPLICATION_CREDENTIALS", "CLOUDSDK_AUTH_CREDENTIAL_FILE_OVERRIDE", "CLOUDSDK_AUTH_ACCESS_TOKEN"}, "external credentials override Google Cloud or ADC; repair or unset the override before OAuth login"); err != nil {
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
		if err := executeInteractive(ctx, s, cmds[0]); err != nil {
			return err
		}
	}
	if !adcOK {
		if err := executeInteractive(ctx, s, cmds[1]); err != nil {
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
		return errors.New("gcloud login did not provide usable CLI and ADC credentials; inspect gcloud auth and retry")
	}
	return nil
}
