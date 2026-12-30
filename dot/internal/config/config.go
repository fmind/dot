// Package config loads, validates, and reports dot.yaml settings and built-in defaults.
package config

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/policy"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/yamlx"
)

const maxConfigBytes = 1024 * 1024

var loginProviders = []string{"gcp", "github", "workspace"}

var (
	workspacePathRe = regexp.MustCompile(`^(?:~|(?:~/|/)\S(?:[^\r\n]*\S)?)$`)
	gitHubOwnerRe   = regexp.MustCompile(`^[A-Za-z0-9](?:-?[A-Za-z0-9])*$`)
	pathPatternRe   = regexp.MustCompile(`^(?:~/|/)\S(?:[^\r\n]*\S)?$`)
	emailDomainRe   = regexp.MustCompile(`^[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+$`)
)

// PullConfig holds repository workspace discovery directories.
type PullConfig struct {
	Directories []string `json:"directories"`
}

// TrustConfig holds allowlisted GitHub owners and Antigravity Remote Control patterns.
type TrustConfig struct {
	GitHubOwners []string `json:"github_owners"`
	AgyProjects  []string `json:"agy_projects"`
}

// WorkspaceConfig holds extra Google Workspace OAuth scopes.
type WorkspaceConfig struct {
	ExtraScopes []string `json:"extra_scopes"`
}

// Scopes returns deduplicated bundled plus extra expanded Google Workspace scopes.
func (w WorkspaceConfig) Scopes() []string {
	seen := make(map[string]struct{}, len(policy.WorkspaceScopes)+len(w.ExtraScopes))
	out := make([]string, 0, len(policy.WorkspaceScopes)+len(w.ExtraScopes))
	add := func(s string) {
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	for _, s := range policy.WorkspaceScopes {
		add(s)
	}
	for _, s := range w.ExtraScopes {
		add(policy.ExpandGoogleScope(s))
	}
	return out
}

// AuthConfig holds workstation authentication providers and Workspace overrides.
type AuthConfig struct {
	Login     []string        `json:"login"`
	Workspace WorkspaceConfig `json:"workspace"`
}

// PrivacyConfig holds allowlisted, explicitly denied, and approved email domains for privacy checks.
type PrivacyConfig struct {
	AllowedTokens       []string `json:"allowed_tokens"`
	DenyTokens          []string `json:"deny_tokens"`
	AllowedEmailDomains []string `json:"allowed_email_domains"`
}

// ReviewConfig holds default settings for `dot review`.
type ReviewConfig struct {
	Harness string `json:"harness"`
	Model   string `json:"model"`
	Effort  string `json:"effort"`
	Timeout string `json:"timeout"`
}

// Config is the validated top-level dot.yaml configuration.
type Config struct {
	Auth    AuthConfig    `json:"auth"`
	Pull    PullConfig    `json:"pull"`
	Trust   TrustConfig   `json:"trust"`
	Privacy PrivacyConfig `json:"privacy"`
	Review  ReviewConfig  `json:"review"`
}

// Clone returns a copy of c with independent slice backing arrays.
func (c Config) Clone() Config {
	return Config{
		Auth: AuthConfig{
			Login:     slices.Clone(c.Auth.Login),
			Workspace: WorkspaceConfig{ExtraScopes: slices.Clone(c.Auth.Workspace.ExtraScopes)},
		},
		Pull: PullConfig{Directories: slices.Clone(c.Pull.Directories)},
		Trust: TrustConfig{
			GitHubOwners: slices.Clone(c.Trust.GitHubOwners),
			AgyProjects:  slices.Clone(c.Trust.AgyProjects),
		},
		Privacy: PrivacyConfig{
			AllowedTokens:       slices.Clone(c.Privacy.AllowedTokens),
			DenyTokens:          slices.Clone(c.Privacy.DenyTokens),
			AllowedEmailDomains: slices.Clone(c.Privacy.AllowedEmailDomains),
		},
		Review: c.Review,
	}
}

// LoadResult reports the resolved path, whether a file existed, explicit overrides, and the effective Config.
type LoadResult struct {
	Path      string
	Exists    bool
	Overrides map[string]bool
	Config    Config
}

// Clone returns an independent copy of r.
func (r LoadResult) Clone() LoadResult {
	return LoadResult{
		Path:      r.Path,
		Exists:    r.Exists,
		Overrides: maps.Clone(r.Overrides),
		Config:    r.Config.Clone(),
	}
}

// ValidationError reports a config schema failure without echoing invalid input values.
type ValidationError struct {
	Path   []string
	Reason string
}

// Error formats the dotted config key path and reason.
func (e *ValidationError) Error() string {
	dotted := strings.Join(e.Path, ".")
	if dotted == "" {
		dotted = "<root>"
	}
	return dotted + ": " + e.Reason
}

// Default returns built-in dot configuration defaults.
func Default() Config {
	return Config{
		Auth: AuthConfig{
			Login:     []string{"github", "gcp", "workspace"},
			Workspace: WorkspaceConfig{ExtraScopes: []string{}},
		},
		Pull: PullConfig{Directories: []string{"~/fmind"}},
		Trust: TrustConfig{
			GitHubOwners: []string{"fmind"},
			AgyProjects:  []string{"~/.local/share/chezmoi"},
		},
		Privacy: PrivacyConfig{
			AllowedTokens:       []string{},
			DenyTokens:          []string{},
			AllowedEmailDomains: []string{"fmind.dev", "fmind.ai"},
		},
		Review: ReviewConfig{
			Harness: DefaultReviewHarness,
			Model:   DefaultReviewModel,
			Effort:  DefaultReviewEffort,
			Timeout: DefaultReviewTimeout,
		},
	}
}

func filePathInHome(arg, home string) (string, bool, error) {
	if arg == "" {
		if home == "" {
			resolved, err := os.UserHomeDir()
			if err != nil || resolved == "" {
				return "", true, errors.New("home directory is not set; set HOME or pass --config")
			}
			home = resolved
		}
		return filepath.Join(home, ".config", "dot.yaml"), true, nil
	}
	if (arg == "~" || strings.HasPrefix(arg, "~/")) && home == "" {
		resolved, err := os.UserHomeDir()
		if err != nil || resolved == "" {
			return "", false, errors.New("home directory is not set; set HOME or pass an absolute --config")
		}
		home = resolved
	}
	return fsx.ExpandPath(arg, home), false, nil
}

func checkNotExistConfig(resolved string, implicit bool, origErr error) error {
	if _, lerr := os.Lstat(resolved); lerr == nil {
		return fmt.Errorf("failed to read config file at %s: broken symlink", resolved)
	}
	if implicit {
		return nil
	}
	return fmt.Errorf("failed to read config file at %s: %w", resolved, origErr)
}

func readConfigFile(resolved string, implicit bool) ([]byte, bool, error) {
	data, err := fsx.ReadRegularFollowingSafe(resolved, "config file", maxConfigBytes)
	if err != nil {
		if errors.Is(err, fsx.ErrTooLarge) {
			return nil, false, fmt.Errorf("failed to read config file at %s: exceeds maximum config size (1 MiB)", resolved)
		}
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, checkNotExistConfig(resolved, implicit, err)
		}
		return nil, false, fmt.Errorf("failed to read config file at %s: %w", resolved, err)
	}
	return data, true, nil
}

// LoadInHome reads, strictly parses, and validates dot.yaml scoped to home.
func LoadInHome(arg, home string) (LoadResult, error) {
	resolved, implicit, err := filePathInHome(arg, home)
	if err != nil {
		return LoadResult{}, err
	}
	data, exists, err := readConfigFile(resolved, implicit)
	if err != nil {
		return LoadResult{}, err
	}
	if !exists {
		return LoadResult{Path: resolved, Exists: false, Config: Default()}, nil
	}
	node, ok, err := yamlx.DecodeSingleDocument(data, resolved)
	if err != nil {
		return LoadResult{}, err
	}
	if !ok {
		return LoadResult{Path: resolved, Exists: true, Config: Default()}, nil
	}
	cfg, overrides, err := parseConfigNode(node)
	if err != nil {
		return LoadResult{}, fmt.Errorf("invalid config file at %s (validation error): %w; fix %s", resolved, err, resolved)
	}
	return LoadResult{Path: resolved, Exists: true, Overrides: overrides, Config: cfg}, nil
}

func isYAMLNull(v *yaml.Node) bool {
	return v.Kind == yaml.ScalarNode && v.Tag == "!!null"
}

func decodeStrictString(v *yaml.Node, path []string) (string, error) {
	if v.Kind != yaml.ScalarNode || v.Tag != "!!str" {
		return "", &ValidationError{Path: path, Reason: "must be a string"}
	}
	return v.Value, nil
}

func appendPath(base []string, segment string) []string {
	out := make([]string, len(base)+1)
	copy(out, base)
	out[len(base)] = segment
	return out
}

func decodeStrictStringList(v *yaml.Node, path []string) ([]string, error) {
	if v.Kind != yaml.SequenceNode {
		return nil, &ValidationError{Path: path, Reason: "must be a list"}
	}
	out := make([]string, len(v.Content))
	for i, item := range v.Content {
		s, err := decodeStrictString(item, appendPath(path, strconv.Itoa(i)))
		if err != nil {
			return nil, err
		}
		out[i] = s
	}
	return out, nil
}

type fieldSpec struct {
	list   *[]string
	str    *string
	nested map[string]fieldSpec
}

func applySchema(node *yaml.Node, path []string, schema map[string]fieldSpec, overrides map[string]bool) error {
	if node.Kind != yaml.MappingNode {
		return &ValidationError{Path: path, Reason: "must be a mapping"}
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		k, v := node.Content[i], node.Content[i+1]
		childPath := appendPath(path, k.Value)
		spec, ok := schema[k.Value]
		if !ok {
			return &ValidationError{Path: childPath, Reason: "unknown setting"}
		}
		if isYAMLNull(v) {
			continue
		}
		switch {
		case spec.nested != nil:
			if err := applySchema(v, childPath, spec.nested, overrides); err != nil {
				return err
			}
		case spec.list != nil:
			items, err := decodeStrictStringList(v, childPath)
			if err != nil {
				return err
			}
			*spec.list = items
			overrides[strings.Join(childPath, ".")] = true
		case spec.str != nil:
			s, err := decodeStrictString(v, childPath)
			if err != nil {
				return err
			}
			*spec.str = strings.TrimSpace(s)
			overrides[strings.Join(childPath, ".")] = true
		}
	}
	return nil
}

func parseConfigNode(node *yaml.Node) (Config, map[string]bool, error) {
	cfg := Default()
	overrides := make(map[string]bool)
	schema := map[string]fieldSpec{
		"auth": {nested: map[string]fieldSpec{
			"login":     {list: &cfg.Auth.Login},
			"workspace": {nested: map[string]fieldSpec{"extra_scopes": {list: &cfg.Auth.Workspace.ExtraScopes}}},
		}},
		"pull":  {nested: map[string]fieldSpec{"directories": {list: &cfg.Pull.Directories}}},
		"trust": {nested: map[string]fieldSpec{"github_owners": {list: &cfg.Trust.GitHubOwners}, "agy_projects": {list: &cfg.Trust.AgyProjects}}},
		"privacy": {nested: map[string]fieldSpec{
			"allowed_tokens":        {list: &cfg.Privacy.AllowedTokens},
			"deny_tokens":           {list: &cfg.Privacy.DenyTokens},
			"allowed_email_domains": {list: &cfg.Privacy.AllowedEmailDomains},
		}},
		"review": {nested: map[string]fieldSpec{
			"harness": {str: &cfg.Review.Harness},
			"model":   {str: &cfg.Review.Model},
			"effort":  {str: &cfg.Review.Effort},
			"timeout": {str: &cfg.Review.Timeout},
		}},
	}
	if err := applySchema(node, nil, schema, overrides); err != nil {
		return cfg, nil, err
	}
	if err := validateConfig(&cfg, overrides); err != nil {
		return cfg, nil, err
	}
	return cfg, overrides, nil
}

func validatePatternList(items, path []string, pattern *regexp.Regexp, maxLen int) error {
	for i, s := range items {
		ip := appendPath(path, strconv.Itoa(i))
		if maxLen > 0 && len(s) > maxLen {
			return &ValidationError{Path: ip, Reason: fmt.Sprintf("must be at most %d characters", maxLen)}
		}
		if pattern != nil && !pattern.MatchString(s) {
			return &ValidationError{Path: ip, Reason: "does not match required format"}
		}
	}
	return nil
}

func validatePrivacyTokens(field string, tokens []string, minLen int) error {
	seen := make(map[string]struct{}, len(tokens))
	for i, tok := range tokens {
		ip := []string{"privacy", field, strconv.Itoa(i)}
		if tok == "" || tok != strings.TrimSpace(tok) {
			return &ValidationError{Path: ip, Reason: "must be non-empty without surrounding whitespace"}
		}
		if len(tok) < minLen {
			return &ValidationError{Path: ip, Reason: fmt.Sprintf("must be at least %d characters", minLen)}
		}
		if report.HasASCIIControl(tok) {
			return &ValidationError{Path: ip, Reason: "must not contain control characters"}
		}
		key := strings.ToLower(tok)
		if _, dup := seen[key]; dup {
			return &ValidationError{Path: ip, Reason: "duplicate token"}
		}
		seen[key] = struct{}{}
	}
	return nil
}

func validateEmailDomains(domains []string) error {
	seen := make(map[string]struct{}, len(domains))
	for i, dom := range domains {
		ip := []string{"privacy", "allowed_email_domains", strconv.Itoa(i)}
		cleaned := strings.ToLower(strings.TrimSpace(dom))
		if dom != cleaned || !emailDomainRe.MatchString(cleaned) {
			return &ValidationError{Path: ip, Reason: "must be a lowercase domain name like example.com"}
		}
		if _, dup := seen[cleaned]; dup {
			return &ValidationError{Path: ip, Reason: "duplicate domain"}
		}
		seen[cleaned] = struct{}{}
	}
	return nil
}

func validateReviewConfig(cfg *ReviewConfig, overrides map[string]bool) error {
	cfg.Harness = strings.ToLower(strings.TrimSpace(cfg.Harness))
	if !IsValidReviewHarness(cfg.Harness) {
		return &ValidationError{Path: []string{"review", "harness"}, Reason: "must be one of agy, pi, copilot"}
	}
	isAgy := cfg.Harness == DefaultReviewHarness
	if !isAgy {
		if !overrides["review.model"] {
			cfg.Model = ""
		}
		if !overrides["review.effort"] {
			cfg.Effort = ""
		}
	}
	if (isAgy || overrides["review.model"]) && !IsValidReviewModel(cfg.Model) {
		return &ValidationError{Path: []string{"review", "model"}, Reason: "must be a non-empty model name without leading '-' or control characters"}
	}
	hasSuffix := cfg.Model != "" && HasModelEffortSuffix(cfg.Model)
	if hasSuffix && overrides["review.effort"] {
		return &ValidationError{Path: []string{"review", "effort"}, Reason: "cannot be set when review.model has an effort suffix"}
	}
	if hasSuffix && overrides["review.model"] && !overrides["review.effort"] {
		cfg.Effort = ""
	}
	if cfg.Effort != "" && !IsValidReviewEffort(cfg.Effort) {
		return &ValidationError{Path: []string{"review", "effort"}, Reason: "must be one of none, low, medium, high, xhigh, max"}
	}
	if (isAgy || overrides["review.effort"]) && cfg.Effort == "" && !hasSuffix {
		return &ValidationError{Path: []string{"review", "effort"}, Reason: "must not be empty unless review.model has an effort suffix"}
	}
	canon, _, err := ParseReviewTimeout(cfg.Timeout)
	if err != nil {
		return &ValidationError{Path: []string{"review", "timeout"}, Reason: "must be a duration between 1s and 24h (e.g. 15m, 20m, 120s)"}
	}
	cfg.Timeout = canon
	return nil
}

func validateConfig(cfg *Config, overrides map[string]bool) error {
	if len(cfg.Auth.Login) == 0 {
		return &ValidationError{Path: []string{"auth", "login"}, Reason: "must contain at least one provider"}
	}
	seenProviders := make(map[string]struct{}, len(cfg.Auth.Login))
	for i, p := range cfg.Auth.Login {
		ip := []string{"auth", "login", strconv.Itoa(i)}
		if !slices.Contains(loginProviders, p) {
			return &ValidationError{Path: ip, Reason: "must be one of " + strings.Join(loginProviders, ", ")}
		}
		if _, dup := seenProviders[p]; dup {
			return &ValidationError{Path: ip, Reason: "duplicate provider"}
		}
		seenProviders[p] = struct{}{}
	}
	if err := validateWorkspaceScopes(cfg.Auth.Workspace); err != nil {
		return err
	}
	if err := validatePatternList(cfg.Pull.Directories, []string{"pull", "directories"}, workspacePathRe, 0); err != nil {
		return err
	}
	if err := validatePatternList(cfg.Trust.GitHubOwners, []string{"trust", "github_owners"}, gitHubOwnerRe, 39); err != nil {
		return err
	}
	if err := validatePatternList(cfg.Trust.AgyProjects, []string{"trust", "agy_projects"}, pathPatternRe, 0); err != nil {
		return err
	}
	if err := validatePrivacyTokens("allowed_tokens", cfg.Privacy.AllowedTokens, 1); err != nil {
		return err
	}
	if err := validatePrivacyTokens("deny_tokens", cfg.Privacy.DenyTokens, 2); err != nil {
		return err
	}
	if err := validateEmailDomains(cfg.Privacy.AllowedEmailDomains); err != nil {
		return err
	}
	return validateReviewConfig(&cfg.Review, overrides)
}

func validateWorkspaceScopes(ws WorkspaceConfig) error {
	p := []string{"auth", "workspace", "extra_scopes"}
	for i, s := range ws.ExtraScopes {
		ip := appendPath(p, strconv.Itoa(i))
		if s == "" {
			return &ValidationError{Path: ip, Reason: "must not be empty"}
		}
		if !policy.ScopeRe.MatchString(s) {
			return &ValidationError{Path: ip, Reason: "does not match required format"}
		}
		exp := policy.ExpandGoogleScope(s)
		if !policy.IsValidGoogleScope(exp) {
			return &ValidationError{Path: ip, Reason: "contains an invalid Google OAuth scope"}
		}
		if _, forbidden := policy.WorkspaceForbiddenScopes[strings.ToLower(exp)]; forbidden {
			names := slices.Sorted(maps.Keys(policy.WorkspaceForbiddenScopes))
			return &ValidationError{
				Path:   ip,
				Reason: "contains a forbidden high-risk scope (" + strings.Join(names, ", ") + ")",
			}
		}
	}
	if total := len(ws.Scopes()); total > policy.WorkspaceScopeLimit {
		return &ValidationError{
			Path:   p,
			Reason: fmt.Sprintf("workspace scopes cannot exceed %d entries (%d)", policy.WorkspaceScopeLimit, total),
		}
	}
	return nil
}
