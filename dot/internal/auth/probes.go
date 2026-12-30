package auth

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/policy"
	"github.com/fmind/dot/dot/internal/runner"
)

const (
	// GitHubHost is the default GitHub hostname managed by `dot login github`.
	GitHubHost   = policy.GitHubHost
	probeTimeout = 45 * time.Second
)

var (
	gcloudCLIToken      = []string{"gcloud", "auth", "print-access-token"}
	gcloudActiveAccount = []string{"gcloud", "auth", "list", "--filter=status:ACTIVE", "--format=value(account)"}
	gcloudActiveProject = []string{"gcloud", "config", "get-value", "project"}
	gcpProjectIDRe      = regexp.MustCompile(`^[a-z][a-z0-9:.-]{2,62}$`)
	gceDMIProductPath   = "/sys/class/dmi/id/product_name"
	githubStatusCmd     = []string{"gh", "auth", "status", "--active", "--hostname", GitHubHost, "--no-refresh", "--json", "hosts"}
	workspaceStatusCmd  = []string{"gws", "auth", "status"}
)

// GitHubEntry describes the active host entry from `gh auth status --json hosts`.
type GitHubEntry struct {
	Active      bool   `json:"active"`
	State       string `json:"state"`
	Error       string `json:"error"`
	Login       string `json:"login"`
	Scopes      string `json:"scopes"`
	TokenSource string `json:"tokenSource"`
}

func probeTimeoutFor(s *app.State) time.Duration {
	return s.TimeoutOr(probeTimeout)
}

// ADCCmd returns the gcloud application-default command with bundled ADC scopes.
func ADCCmd(verb string) []string {
	return []string{"gcloud", "auth", "application-default", verb, "--scopes=" + strings.Join(policy.GCPADCScopes, ",")}
}

func probe(ctx context.Context, s *app.State, args []string) (runner.CommandResult, error) {
	if err := s.RequireTools([][]string{args}); err != nil {
		return runner.CommandResult{}, err
	}
	return s.Runner.Run(ctx, args, runner.RunOptions{
		Env:     map[string]string{"LC_ALL": "C"},
		Timeout: probeTimeoutFor(s),
		Check:   false,
	})
}

func probeJSON(ctx context.Context, s *app.State, args []string) ([]byte, error) {
	res, err := probe(ctx, s, args)
	if err != nil {
		return nil, err
	}
	if res.ReturnCode != 0 {
		return nil, errors.New(args[0] + " status failed (exit " + strconv.Itoa(res.ReturnCode) + "); inspect the provider directly and retry")
	}
	if strings.TrimSpace(res.Stdout) == "" {
		return nil, errors.New(args[0] + " returned invalid status JSON; inspect the provider directly and retry")
	}
	return []byte(res.Stdout), nil
}

func unknownProvider(provider string) error {
	return errors.New(provider + " authentication state is unknown; inspect native auth status or use dot login " + provider + " --force")
}

type workspaceStatusResp struct {
	User       string    `json:"user"`
	AuthMethod string    `json:"auth_method"`
	TokenValid *bool     `json:"token_valid"`
	Scopes     *[]string `json:"scopes"`
}

// WorkspaceStatus returns granted Workspace OAuth scopes, active user email, and whether a valid session exists.
func WorkspaceStatus(ctx context.Context, s *app.State) (scopes map[string]struct{}, user string, ok bool, err error) {
	raw, err := probeJSON(ctx, s, workspaceStatusCmd)
	if err != nil {
		return nil, "", false, err
	}
	var obj jsontext.Value
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, "", false, errors.New("gws returned invalid status JSON; inspect the provider directly and retry")
	}
	if obj.Kind() != '{' {
		return nil, "", false, unknownProvider("workspace")
	}
	var resp workspaceStatusResp
	if err := json.Unmarshal(obj, &resp); err != nil {
		return nil, "", false, unknownProvider("workspace")
	}
	user = strings.TrimSpace(resp.User)
	if resp.AuthMethod == "none" {
		return nil, "", false, nil
	}
	if resp.TokenValid != nil && !*resp.TokenValid {
		return nil, user, false, nil
	}
	if resp.TokenValid == nil || resp.Scopes == nil {
		return nil, "", false, unknownProvider("workspace")
	}
	out := make(map[string]struct{}, len(*resp.Scopes))
	for _, sc := range *resp.Scopes {
		if !policy.ScopeRe.MatchString(sc) {
			return nil, "", false, unknownProvider("workspace")
		}
		expanded := policy.ExpandGoogleScope(sc)
		if !policy.IsValidGoogleScope(expanded) {
			return nil, "", false, unknownProvider("workspace")
		}
		out[expanded] = struct{}{}
	}
	return out, user, true, nil
}

// WorkspaceGranted returns granted Workspace OAuth scopes and whether a valid session exists.
func WorkspaceGranted(ctx context.Context, s *app.State) (map[string]struct{}, bool, error) {
	scopes, _, ok, err := WorkspaceStatus(ctx, s)
	return scopes, ok, err
}

// WorkspaceReady reports whether Workspace holds all configured plus extra scopes and no excess/forbidden scopes.
func WorkspaceReady(ctx context.Context, s *app.State, grants []string) (bool, error) {
	granted, ok, err := WorkspaceGranted(ctx, s)
	if err != nil || !ok {
		return false, err
	}
	cfg, err := s.Config()
	if err != nil {
		return false, err
	}
	diff := WorkspaceScopeDiff(granted, cfg.Auth.Workspace.Scopes(), grants)
	if len(grants) == 0 {
		return !diff.HasGap(), nil
	}
	return len(diff.Missing) == 0 && len(diff.Forbidden) == 0, nil
}

// ParseGitHubEntry extracts the active github.com entry from `gh auth status --json hosts`.
func ParseGitHubEntry(raw []byte) (*GitHubEntry, bool, error) {
	var top struct {
		Hosts map[string][]*GitHubEntry `json:"hosts"`
	}
	if err := json.Unmarshal(raw, &top); err != nil {
		return nil, false, unknownProvider("github")
	}
	if top.Hosts == nil {
		return nil, false, unknownProvider("github")
	}
	rawEntries, exists := top.Hosts[GitHubHost]
	if !exists || len(rawEntries) == 0 {
		return nil, false, nil
	}
	var active []GitHubEntry
	for _, item := range rawEntries {
		if item == nil {
			return nil, false, unknownProvider("github")
		}
		if !item.Active {
			continue
		}
		entry := *item
		entry.Login = strings.TrimSpace(entry.Login)
		active = append(active, entry)
	}
	if len(active) != 1 {
		return nil, false, unknownProvider("github")
	}
	entry := active[0]
	if entry.State == "success" {
		return &entry, true, nil
	}
	if entry.State == "error" {
		low := strings.ToLower(entry.Error)
		if strings.Contains(low, "token is invalid") || strings.Contains(low, "http 401") || strings.Contains(low, "401 unauthorized") {
			return nil, false, nil
		}
	}
	return nil, false, unknownProvider("github")
}

// GitHubStatus probes and returns the active GitHub CLI host entry.
func GitHubStatus(ctx context.Context, s *app.State) (*GitHubEntry, bool, error) {
	raw, err := probeJSON(ctx, s, githubStatusCmd)
	if err != nil {
		return nil, false, err
	}
	return ParseGitHubEntry(raw)
}

// ScopeDiff summarizes missing, excess, and forbidden OAuth scopes without exposing credentials.
type ScopeDiff struct {
	Missing   []string
	Excess    []string
	Forbidden []string
}

// HasGap reports whether any required scope is missing, any forbidden scope is present, or any removable scope remains.
func (d ScopeDiff) HasGap() bool {
	return len(d.Missing) > 0 || len(d.Excess) > 0 || len(d.Forbidden) > 0
}

// WorkspaceScopeDiff computes missing, excess, and forbidden scopes against configured Workspace defaults.
func WorkspaceScopeDiff(granted map[string]struct{}, configured, grants []string) ScopeDiff {
	reqSet := make(map[string]struct{}, len(configured)+len(grants))
	var d ScopeDiff
	for _, s := range configured {
		exp := policy.ExpandGoogleScope(s)
		reqSet[exp] = struct{}{}
		if _, ok := granted[exp]; !ok {
			d.Missing = append(d.Missing, exp)
		}
	}
	for _, s := range grants {
		exp := policy.ExpandGoogleScope(s)
		if _, dup := reqSet[exp]; dup {
			continue
		}
		reqSet[exp] = struct{}{}
		if _, ok := granted[exp]; !ok {
			d.Missing = append(d.Missing, exp)
		}
	}
	for g := range granted {
		if _, bad := policy.WorkspaceForbiddenScopes[strings.ToLower(g)]; bad {
			d.Forbidden = append(d.Forbidden, g)
			continue
		}
		if _, want := reqSet[g]; !want {
			d.Excess = append(d.Excess, g)
		}
	}
	slices.Sort(d.Missing)
	slices.Sort(d.Excess)
	slices.Sort(d.Forbidden)
	return d
}

func parseGitHubScopeSets(rawList string) (scopes, granted map[string]struct{}) {
	scopes = make(map[string]struct{})
	granted = make(map[string]struct{})
	for raw := range strings.SplitSeq(rawList, ",") {
		sc := strings.ToLower(strings.TrimSpace(raw))
		if sc == "" {
			continue
		}
		scopes[sc] = struct{}{}
		granted[sc] = struct{}{}
		for _, imp := range policy.GitHubImpliedScopes[sc] {
			granted[strings.ToLower(imp)] = struct{}{}
		}
	}
	return scopes, granted
}

// GitHubScopeDiff computes missing, removable (excess), and forbidden scopes for a GitHub CLI token entry.
func GitHubScopeDiff(entry *GitHubEntry, reconcile bool, grants []string) (ScopeDiff, error) {
	if entry == nil {
		return ScopeDiff{}, nil
	}
	if strings.TrimSpace(entry.Scopes) == "" {
		return ScopeDiff{}, errors.New("GitHub did not report OAuth scopes; inspect gh auth status before changing authentication")
	}
	scopes, granted := parseGitHubScopeSets(entry.Scopes)
	var d ScopeDiff
	seenMissing := make(map[string]struct{})
	addMissing := func(items []string) {
		for _, req := range items {
			key := strings.ToLower(strings.TrimSpace(req))
			if key == "" {
				continue
			}
			if _, ok := granted[key]; ok {
				continue
			}
			if _, dup := seenMissing[key]; !dup {
				seenMissing[key] = struct{}{}
				d.Missing = append(d.Missing, key)
			}
		}
	}
	addMissing(policy.GitHubScopes)
	addMissing(grants)
	for bad := range policy.GitHubForbiddenScopes {
		if _, ok := granted[bad]; ok {
			d.Forbidden = append(d.Forbidden, bad)
		}
	}
	if reconcile {
		allowSet := make(map[string]struct{}, len(policy.GitHubScopes)+len(grants))
		for _, req := range policy.GitHubScopes {
			allowSet[strings.ToLower(strings.TrimSpace(req))] = struct{}{}
		}
		for _, g := range grants {
			allowSet[strings.ToLower(strings.TrimSpace(g))] = struct{}{}
		}
		for sc := range scopes {
			if _, bad := policy.GitHubForbiddenScopes[sc]; bad {
				continue
			}
			if _, allowed := allowSet[sc]; !allowed {
				d.Excess = append(d.Excess, sc)
			}
		}
	}
	slices.Sort(d.Missing)
	slices.Sort(d.Excess)
	slices.Sort(d.Forbidden)
	return d, nil
}

// GitHubReady reports whether the GitHub CLI entry satisfies policy defaults and optional grants.
func GitHubReady(entry *GitHubEntry, reconcile bool, grants []string) (bool, error) {
	if entry == nil {
		return false, nil
	}
	diff, err := GitHubScopeDiff(entry, reconcile, grants)
	if err != nil {
		return false, err
	}
	return !diff.HasGap(), nil
}

// GitHubTokenPlaintext reports whether `gh` stores its active token in plaintext hosts.yml.
func GitHubTokenPlaintext(entry *GitHubEntry) bool {
	if entry == nil || entry.TokenSource == "" {
		return false
	}
	return filepath.Base(entry.TokenSource) == "hosts.yml"
}

// GitHubPlaintextHeadlessOK reports whether plaintext hosts.yml is acceptable on a headless GCE VM (0600, owned).
func GitHubPlaintextHeadlessOK(entry *GitHubEntry, getenv func(string) string) bool {
	if !IsGCEVM() || !IsHeadlessSSH(getenv) || entry == nil || entry.TokenSource == "" {
		return false
	}
	info, err := os.Lstat(entry.TokenSource)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	if info.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky) != 0 {
		return false
	}
	return info.Mode().Perm()&^0o600 == 0 && fsx.IsOwnedByCurrentUser(info)
}

// IsGCEVM reports whether the host is a Google Compute Engine VM.
func IsGCEVM() bool {
	data, err := os.ReadFile(gceDMIProductPath)
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(strings.TrimSpace(string(data))), "google compute engine")
}

// IsHeadlessSSH reports whether no desktop browser can handle local OAuth callbacks.
// A nil getenv defaults to os.Getenv.
func IsHeadlessSSH(getenv func(string) string) bool {
	if getenv == nil {
		getenv = os.Getenv
	}
	if getenv("SSH_TTY") != "" || getenv("SSH_CONNECTION") != "" {
		return true
	}
	return runtime.GOOS == "linux" && getenv("DISPLAY") == "" && getenv("WAYLAND_DISPLAY") == ""
}

func evalGcloudServiceAccount(res runner.CommandResult, err error, provider string) (bool, error) {
	if err != nil {
		return false, err
	}
	if res.ReturnCode != 0 {
		return false, unknownProvider(provider)
	}
	acct := strings.ToLower(strings.TrimSpace(res.Stdout))
	return acct != "" && strings.HasSuffix(acct, ".gserviceaccount.com"), nil
}

func activeGcloudIsServiceAccount(ctx context.Context, s *app.State, provider string) (bool, error) {
	if !IsGCEVM() || s.Getenv("CLOUDSDK_AUTH_CREDENTIAL_FILE_OVERRIDE") != "" || s.Getenv("CLOUDSDK_AUTH_ACCESS_TOKEN") != "" {
		return false, nil
	}
	res, err := probe(ctx, s, gcloudActiveAccount)
	return evalGcloudServiceAccount(res, err, provider)
}

func evalGcloudTokenProbe(ctx context.Context, s *app.State, args []string, res runner.CommandResult, err error, acctRes runner.CommandResult, acctErr error, hasAcct bool) (bool, error) {
	if err != nil {
		return false, err
	}
	if res.ReturnCode != 0 {
		low := strings.ToLower(res.Stderr)
		for _, marker := range policy.GCPLoginMarkers {
			if strings.Contains(low, marker) {
				return false, nil
			}
		}
		return false, unknownProvider("gcp")
	}
	if strings.TrimSpace(res.Stdout) == "" {
		return false, unknownProvider("gcp")
	}
	if !slices.Equal(args, gcloudCLIToken) || !IsGCEVM() || s.Getenv("CLOUDSDK_AUTH_CREDENTIAL_FILE_OVERRIDE") != "" || s.Getenv("CLOUDSDK_AUTH_ACCESS_TOKEN") != "" {
		return true, nil
	}
	var isSA bool
	if hasAcct {
		isSA, err = evalGcloudServiceAccount(acctRes, acctErr, "gcp")
	} else {
		isSA, err = activeGcloudIsServiceAccount(ctx, s, "gcp")
	}
	if err != nil {
		return false, err
	}
	return !isSA, nil
}

// GcloudReady reports whether a gcloud token probe succeeded for a non-metadata user account.
func GcloudReady(ctx context.Context, s *app.State, args []string) (bool, error) {
	res, err := probe(ctx, s, args)
	return evalGcloudTokenProbe(ctx, s, args, res, err, runner.CommandResult{}, nil, false)
}

func hasLocalADCFile(s *app.State) (bool, error) {
	home, err := s.ResolveHome()
	if err != nil {
		return false, err
	}
	gcloudDir := fsx.EnvPathWith("CLOUDSDK_CONFIG", filepath.Join(home, ".config", "gcloud"), home, s.Getenv)
	info, err := os.Lstat(filepath.Join(gcloudDir, "application_default_credentials.json"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return info.Mode().IsRegular(), nil
}

// ADCReady reports whether Application Default Credentials satisfy bundled GCP scopes.
func ADCReady(ctx context.Context, s *app.State) (bool, error) {
	if IsGCEVM() && s.Getenv("GOOGLE_APPLICATION_CREDENTIALS") == "" {
		ok, err := hasLocalADCFile(s)
		if err != nil || !ok {
			return false, err
		}
	}
	return GcloudReady(ctx, s, ADCCmd("print-access-token"))
}

// GcloudCLITokenCmd returns the gcloud CLI access token probe argv.
func GcloudCLITokenCmd() []string {
	return slices.Clone(gcloudCLIToken)
}

func validGcloudAccount(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.ContainsAny(s, " \t\r\n") || !strings.Contains(s, "@") {
		return ""
	}
	return s
}

func validGcloudProject(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || s == "(unset)" || strings.HasPrefix(s, "ya29.") || !gcpProjectIDRe.MatchString(s) {
		return ""
	}
	return s
}
