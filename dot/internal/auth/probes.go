package auth

import (
	"context"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/runner"
)

const (
	// GitHubHost is the default GitHub hostname managed by `dot login github`.
	GitHubHost   = config.GitHubHost
	probeTimeout = 45 * time.Second
)

var (
	gcloudCLIToken      = []string{"gcloud", "auth", "print-access-token"}
	gcloudActiveAccount = []string{"gcloud", "auth", "list", "--filter=status:ACTIVE", "--format=value(account)"}
	gceDMIProductPath   = "/sys/class/dmi/id/product_name"
	githubStatusCmd     = []string{"gh", "auth", "status", "--active", "--hostname", GitHubHost, "--json", "hosts"}
	workspaceStatusCmd  = []string{"gws", "auth", "status"}
)

// GitHubEntry describes the active host entry from `gh auth status --json hosts`.
type GitHubEntry struct {
	Active      bool   `json:"active"`
	State       string `json:"state"`
	Error       string `json:"error"`
	Scopes      string `json:"scopes"`
	TokenSource string `json:"tokenSource"`
}

// ADCCmd returns the gcloud application-default command with bundled ADC scopes.
func ADCCmd(verb string) []string {
	return []string{"gcloud", "auth", "application-default", verb, "--scopes=" + strings.Join(config.GCPADCScopes, ",")}
}

func probe(ctx context.Context, s *cli.State, args []string) (runner.CommandResult, error) {
	key := strings.Join(args, "\x00")
	return s.RunProbe(ctx, key, func(c context.Context) (runner.CommandResult, error) {
		if err := s.RequireTools([][]string{args}); err != nil {
			return runner.CommandResult{}, err
		}
		return s.Runner.Run(c, args, runner.RunOptions{Timeout: probeTimeout, Check: false})
	})
}

func probeJSON(ctx context.Context, s *cli.State, args []string) ([]byte, error) {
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

// WorkspaceGranted returns granted Workspace OAuth scopes and whether a valid session exists.
func WorkspaceGranted(ctx context.Context, s *cli.State) (map[string]struct{}, bool, error) {
	raw, err := probeJSON(ctx, s, workspaceStatusCmd)
	if err != nil {
		return nil, false, err
	}
	var generic map[string]any
	if err := json.Unmarshal(raw, &generic); err != nil || generic == nil {
		if err != nil {
			return nil, false, errors.New("gws returned invalid status JSON; inspect the provider directly and retry")
		}
		return nil, false, unknownProvider("workspace")
	}
	if authMethod, ok := generic["auth_method"].(string); ok && authMethod == "none" {
		return nil, false, nil
	}
	tokenValid, hasValid := generic["token_valid"].(bool)
	if hasValid && !tokenValid {
		return nil, false, nil
	}
	if !hasValid {
		return nil, false, unknownProvider("workspace")
	}
	rawScopes, ok := generic["scopes"].([]any)
	if !ok {
		return nil, false, unknownProvider("workspace")
	}
	out := make(map[string]struct{}, len(rawScopes))
	for _, item := range rawScopes {
		sc, ok := item.(string)
		if !ok || !config.ScopeRe.MatchString(sc) {
			return nil, false, unknownProvider("workspace")
		}
		expanded := config.ExpandGoogleScope(sc)
		if !config.IsValidGoogleScope(expanded) {
			return nil, false, unknownProvider("workspace")
		}
		out[expanded] = struct{}{}
	}
	return out, true, nil
}

// WorkspaceReady reports whether Workspace holds all configured plus extra scopes and no forbidden scopes.
func WorkspaceReady(ctx context.Context, s *cli.State, grants []string) (bool, error) {
	granted, ok, err := WorkspaceGranted(ctx, s)
	if err != nil || !ok {
		return false, err
	}
	cfg, err := s.Config()
	if err != nil {
		return false, err
	}
	for g := range granted {
		if _, bad := config.WorkspaceForbiddenScopes[strings.ToLower(g)]; bad {
			return false, nil
		}
	}
	for _, req := range cfg.Auth.Workspace.Scopes() {
		if _, ok := granted[config.ExpandGoogleScope(req)]; !ok {
			return false, nil
		}
	}
	for _, req := range grants {
		if _, ok := granted[config.ExpandGoogleScope(req)]; !ok {
			return false, nil
		}
	}
	return true, nil
}

// ParseGitHubEntry extracts the active github.com entry from `gh auth status --json hosts`.
func ParseGitHubEntry(raw []byte) (*GitHubEntry, bool, error) {
	var top struct {
		Hosts map[string][]map[string]any `json:"hosts"`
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
	for _, item := range rawEntries {
		if item == nil {
			return nil, false, unknownProvider("github")
		}
	}
	var active []GitHubEntry
	for _, item := range rawEntries {
		isActive, _ := item["active"].(bool)
		if !isActive {
			continue
		}
		stateStr, _ := item["state"].(string)
		errStr, _ := item["error"].(string)
		scopesStr, _ := item["scopes"].(string)
		tokenSrc, _ := item["tokenSource"].(string)
		active = append(active, GitHubEntry{
			Active:      true,
			State:       stateStr,
			Error:       errStr,
			Scopes:      scopesStr,
			TokenSource: tokenSrc,
		})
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
func GitHubStatus(ctx context.Context, s *cli.State) (*GitHubEntry, bool, error) {
	raw, err := probeJSON(ctx, s, githubStatusCmd)
	if err != nil {
		return nil, false, err
	}
	return ParseGitHubEntry(raw)
}

// GitHubReady reports whether the GitHub CLI entry satisfies policy defaults and optional grants.
func GitHubReady(entry *GitHubEntry, reconcile bool, grants []string) (bool, error) {
	if entry == nil {
		return false, nil
	}
	if strings.TrimSpace(entry.Scopes) == "" {
		return false, errors.New("GitHub did not report OAuth scopes; inspect gh auth status before changing authentication")
	}
	scopes := make(map[string]struct{})
	granted := make(map[string]struct{})
	for raw := range strings.SplitSeq(entry.Scopes, ",") {
		sc := strings.TrimSpace(raw)
		if sc == "" {
			continue
		}
		scopes[sc] = struct{}{}
		granted[sc] = struct{}{}
		for _, imp := range config.GitHubImpliedScopes[sc] {
			granted[imp] = struct{}{}
		}
	}
	for _, req := range config.GitHubScopes {
		if _, ok := granted[req]; !ok {
			return false, nil
		}
	}
	for _, req := range grants {
		if _, ok := granted[req]; !ok {
			return false, nil
		}
	}
	for bad := range config.GitHubForbiddenScopes {
		if _, ok := granted[bad]; ok {
			return false, nil
		}
	}
	if reconcile {
		for _, rem := range config.GitHubRemoveScopes {
			if _, ok := scopes[rem]; ok {
				return false, nil
			}
		}
	}
	return true, nil
}

// GitHubTokenPlaintext reports whether `gh` stores its active token in plaintext hosts.yml.
func GitHubTokenPlaintext(entry *GitHubEntry) bool {
	if entry == nil || entry.TokenSource == "" {
		return false
	}
	return filepath.Base(entry.TokenSource) == "hosts.yml"
}

// GitHubPlaintextHeadlessOK reports whether plaintext hosts.yml is acceptable on a headless GCE VM (0600, owned).
func GitHubPlaintextHeadlessOK(entry *GitHubEntry) bool {
	if !IsGCEVM() || !IsHeadlessSSH() || entry == nil || entry.TokenSource == "" {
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
func IsHeadlessSSH() bool {
	if os.Getenv("SSH_TTY") != "" || os.Getenv("SSH_CONNECTION") != "" {
		return true
	}
	return runtime.GOOS == "linux" && os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == ""
}

func activeGcloudIsServiceAccount(ctx context.Context, s *cli.State, provider string) (bool, error) {
	if !IsGCEVM() || os.Getenv("CLOUDSDK_AUTH_CREDENTIAL_FILE_OVERRIDE") != "" || os.Getenv("CLOUDSDK_AUTH_ACCESS_TOKEN") != "" {
		return false, nil
	}
	res, err := probe(ctx, s, gcloudActiveAccount)
	if err != nil {
		return false, err
	}
	if res.ReturnCode != 0 {
		return false, unknownProvider(provider)
	}
	acct := strings.ToLower(strings.TrimSpace(res.Stdout))
	return acct != "" && strings.HasSuffix(acct, ".gserviceaccount.com"), nil
}

// GcloudReady reports whether a gcloud token probe succeeded for a non-metadata user account.
func GcloudReady(ctx context.Context, s *cli.State, args []string) (bool, error) {
	res, err := probe(ctx, s, args)
	if err != nil {
		return false, err
	}
	if res.ReturnCode == 0 && strings.TrimSpace(res.Stdout) != "" {
		if slices.Equal(args, gcloudCLIToken) {
			isSA, err := activeGcloudIsServiceAccount(ctx, s, "gcp")
			if err != nil {
				return false, err
			}
			return !isSA, nil
		}
		return true, nil
	}
	if res.ReturnCode != 0 {
		low := strings.ToLower(res.Stderr)
		for _, marker := range config.GCPLoginMarkers {
			if strings.Contains(low, marker) {
				return false, nil
			}
		}
	}
	return false, unknownProvider("gcp")
}

// ADCReady reports whether Application Default Credentials satisfy bundled GCP scopes.
func ADCReady(ctx context.Context, s *cli.State) (bool, error) {
	if IsGCEVM() && os.Getenv("GOOGLE_APPLICATION_CREDENTIALS") == "" {
		fallback := ""
		if os.Getenv("CLOUDSDK_CONFIG") == "" {
			home, err := fsx.ResolveHome(s.HomeDir())
			if err != nil {
				return false, err
			}
			fallback = filepath.Join(home, ".config", "gcloud")
		}
		gcloudDir := config.EnvPath("CLOUDSDK_CONFIG", fallback, s.HomeDir())
		adcFile := filepath.Join(gcloudDir, "application_default_credentials.json")
		if info, err := os.Stat(adcFile); err != nil || !info.Mode().IsRegular() {
			return false, nil //nolint:nilerr // missing ADC file means login needed
		}
	}
	return GcloudReady(ctx, s, ADCCmd("print-access-token"))
}

// GcloudCLITokenCmd returns the gcloud CLI access token probe argv.
func GcloudCLITokenCmd() []string {
	return slices.Clone(gcloudCLIToken)
}
