package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/policy"
)

// LoginProviders lists the supported authentication provider names.
var LoginProviders = []string{"gcp", "github", "workspace"}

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
		add(ExpandGoogleScope(s))
	}
	return out
}

// AuthConfig holds workstation authentication providers and Workspace overrides.
type AuthConfig struct {
	Login     []string        `json:"login"`
	Workspace WorkspaceConfig `json:"workspace"`
}

// PrivacyConfig holds allowlisted workstation tokens exempted from privacy checks.
type PrivacyConfig struct {
	AllowedTokens []string `json:"allowed_tokens"`
}

// Config is the validated top-level dot.yaml configuration.
type Config struct {
	SchemaVersion int           `json:"schema_version"`
	Auth          AuthConfig    `json:"auth"`
	Pull          PullConfig    `json:"pull"`
	Trust         TrustConfig   `json:"trust"`
	Privacy       PrivacyConfig `json:"privacy"`
}

// LoadResult reports the resolved path, whether a file existed, and the effective Config.
type LoadResult struct {
	Path   string
	Exists bool
	Config Config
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

// Default returns built-in dot configuration defaults (schema_version 3).
func Default() Config {
	return Config{
		SchemaVersion: 3,
		Auth: AuthConfig{
			Login:     []string{"github", "gcp", "workspace"},
			Workspace: WorkspaceConfig{ExtraScopes: []string{}},
		},
		Pull: PullConfig{Directories: []string{"~/fmind"}},
		Trust: TrustConfig{
			GitHubOwners: []string{"fmind"},
			AgyProjects:  []string{"~/.local/share/chezmoi"},
		},
		Privacy: PrivacyConfig{AllowedTokens: []string{}},
	}
}

// ExpandPath expands a leading ~ against home (or the current user's home directory).
func ExpandPath(value, home string) string {
	if home == "" {
		if h, err := os.UserHomeDir(); err == nil {
			home = h
		}
	}
	if value == "~" {
		return home
	}
	if strings.HasPrefix(value, "~/") {
		return filepath.Join(home, strings.TrimLeft(value[2:], "/"))
	}
	return value
}

// EnvPath resolves an environment path override, expanding ~/.
func EnvPath(name, fallback string) string {
	if raw := os.Getenv(name); raw != "" {
		return ExpandPath(raw, "")
	}
	return fallback
}

// FilePath returns the resolved dot.yaml path and whether it is the implicit default.
func FilePath(arg string) (string, bool) {
	p, implicit, _ := FilePathInHome(arg, "")
	return p, implicit
}

// FilePathInHome resolves dot.yaml relative to home (falling back to os.UserHomeDir if empty).
func FilePathInHome(arg, home string) (string, bool, error) {
	if arg == "" {
		if home == "" {
			resolved, err := os.UserHomeDir()
			if err != nil || resolved == "" {
				return "", true, errs.New(errs.CodeConfig, "home directory is not set; set HOME or pass --config")
			}
			home = resolved
		}
		return filepath.Join(home, ".config", "dot.yaml"), true, nil
	}
	if (arg == "~" || strings.HasPrefix(arg, "~/")) && home == "" {
		resolved, err := os.UserHomeDir()
		if err != nil || resolved == "" {
			return "", false, errs.New(errs.CodeConfig, "home directory is not set; set HOME or pass an absolute --config")
		}
		home = resolved
	}
	return ExpandPath(arg, home), false, nil
}

// Load reads, strictly parses, and validates dot.yaml, falling back to defaults if the implicit file is absent.
func Load(arg string) (LoadResult, error) {
	return LoadInHome(arg, "")
}

// LoadInHome reads, strictly parses, and validates dot.yaml scoped to home.
func LoadInHome(arg, home string) (LoadResult, error) {
	resolved, implicit, err := FilePathInHome(arg, home)
	if err != nil {
		return LoadResult{}, err
	}
	// #nosec G304 -- user-configured dot.yaml path is intentional.
	data, err := os.ReadFile(resolved)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) && implicit {
			return LoadResult{Path: resolved, Exists: false, Config: Default()}, nil
		}
		if errors.Is(err, os.ErrNotExist) {
			return LoadResult{}, errs.New(errs.CodeConfig, "failed to read config file at "+resolved)
		}
		return LoadResult{}, errs.Wrap(errs.CodeConfig, fmt.Sprintf("failed to read config file at %s: %v", resolved, err), err)
	}
	node, err := DecodeSingleYAMLDocument(data, resolved)
	if err != nil {
		return LoadResult{}, errs.Wrap(errs.CodeConfig, err.Error(), err)
	}
	if node == nil {
		return LoadResult{Path: resolved, Exists: true, Config: Default()}, nil
	}
	cfg, err := ParseNode(node)
	if err != nil {
		return LoadResult{}, errs.Wrap(errs.CodeConfig, fmt.Sprintf("invalid config file at %s (validation error): %s; fix %s", resolved, err, resolved), err)
	}
	return LoadResult{Path: resolved, Exists: true, Config: cfg}, nil
}

// DecodeSingleYAMLDocument parses exactly one YAML document with duplicate-key checking enabled.
func DecodeSingleYAMLDocument(data []byte, path string) (*yaml.Node, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to parse config file at %s: invalid YAML%s", path, yamlLocation(err))
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); err == nil {
		return nil, fmt.Errorf("config file at %s must contain exactly one YAML document", path)
	} else if !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("failed to parse config file at %s: invalid YAML%s", path, yamlLocation(err))
	}
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		root := doc.Content[0]
		if root.Kind == yaml.ScalarNode && root.Tag == "!!null" {
			return nil, nil
		}
		if err := CheckDuplicateKeys(root, nil); err != nil {
			return nil, fmt.Errorf("failed to parse config file at %s: %w", path, err)
		}
		return root, nil
	}
	return nil, nil
}

func yamlLocation(err error) string {
	if le, ok := errors.AsType[*yaml.LoadError](err); ok && le.Mark.Line > 0 {
		return fmt.Sprintf(" at line %d, column %d", le.Mark.Line, le.Mark.Column)
	}
	return ""
}

// CheckDuplicateKeys rejects duplicate YAML mapping keys recursively.
func CheckDuplicateKeys(node *yaml.Node, path []string) error {
	if node == nil {
		return nil
	}
	switch node.Kind {
	case yaml.MappingNode:
		seen := make(map[string]struct{}, len(node.Content)/2)
		for i := 0; i+1 < len(node.Content); i += 2 {
			k, v := node.Content[i], node.Content[i+1]
			if k.Kind != yaml.ScalarNode {
				return &ValidationError{Path: path, Reason: "keys must be strings"}
			}
			keyID := k.Tag + ":" + k.Value
			if _, dup := seen[keyID]; dup {
				return &ValidationError{Path: appendPath(path, k.Value), Reason: "duplicate YAML key"}
			}
			seen[keyID] = struct{}{}
			if err := CheckDuplicateKeys(v, appendPath(path, k.Value)); err != nil {
				return err
			}
		}
	case yaml.SequenceNode:
		for i, item := range node.Content {
			if err := CheckDuplicateKeys(item, appendPath(path, strconv.Itoa(i))); err != nil {
				return err
			}
		}
	case yaml.DocumentNode:
		for _, item := range node.Content {
			if err := CheckDuplicateKeys(item, path); err != nil {
				return err
			}
		}
	case yaml.AliasNode:
		return CheckDuplicateKeys(node.Alias, path)
	}
	return nil
}

// ParseNode strictly validates a decoded YAML mapping node into a Config.
func ParseNode(root *yaml.Node) (Config, error) {
	cfg := Default()
	fields, err := expectMapping(root, []string{"schema_version", "auth", "pull", "trust", "privacy"}, nil)
	if err != nil {
		return cfg, err
	}
	if v, ok := fields["schema_version"]; ok {
		if v.Kind != yaml.ScalarNode || v.Tag != "!!int" {
			return cfg, &ValidationError{Path: []string{"schema_version"}, Reason: "must be 3"}
		}
		n, err := strconv.Atoi(v.Value)
		if err != nil || n != 3 {
			return cfg, &ValidationError{Path: []string{"schema_version"}, Reason: "must be 3"}
		}
		cfg.SchemaVersion = 3
	}
	if v, ok := fields["auth"]; ok {
		auth, err := parseAuth(v, []string{"auth"})
		if err != nil {
			return cfg, err
		}
		cfg.Auth = auth
	}
	if v, ok := fields["pull"]; ok {
		pull, err := parsePull(v, []string{"pull"})
		if err != nil {
			return cfg, err
		}
		cfg.Pull = pull
	}
	if v, ok := fields["trust"]; ok {
		trust, err := parseTrust(v, []string{"trust"})
		if err != nil {
			return cfg, err
		}
		cfg.Trust = trust
	}
	if v, ok := fields["privacy"]; ok {
		priv, err := parsePrivacy(v, []string{"privacy"})
		if err != nil {
			return cfg, err
		}
		cfg.Privacy = priv
	}
	return cfg, nil
}

func parseAuth(node *yaml.Node, p []string) (AuthConfig, error) {
	auth := Default().Auth
	fields, err := expectMapping(node, []string{"login", "workspace"}, p)
	if err != nil {
		return auth, err
	}
	if v, ok := fields["login"]; ok {
		items, err := expectList(v, appendPath(p, "login"), func(item *yaml.Node, ip []string) (string, error) {
			s, err := expectStr(item, ip, false, nil, 0)
			if err != nil {
				return "", err
			}
			if !slices.Contains(LoginProviders, s) {
				return "", &ValidationError{Path: ip, Reason: "must be one of " + strings.Join(LoginProviders, ", ")}
			}
			return s, nil
		})
		if err != nil {
			return auth, err
		}
		if len(items) == 0 {
			return auth, &ValidationError{Path: appendPath(p, "login"), Reason: "must contain at least one provider"}
		}
		auth.Login = items
	}
	if v, ok := fields["workspace"]; ok {
		ws, err := parseWorkspace(v, appendPath(p, "workspace"))
		if err != nil {
			return auth, err
		}
		auth.Workspace = ws
	}
	return auth, nil
}

func parseWorkspace(node *yaml.Node, p []string) (WorkspaceConfig, error) {
	ws := WorkspaceConfig{ExtraScopes: []string{}}
	fields, err := expectMapping(node, []string{"extra_scopes"}, p)
	if err != nil {
		return ws, err
	}
	if v, ok := fields["extra_scopes"]; ok {
		scopes, err := expectList(v, appendPath(p, "extra_scopes"), func(item *yaml.Node, ip []string) (string, error) {
			return expectStr(item, ip, true, ScopeRe, 0)
		})
		if err != nil {
			return ws, err
		}
		ws.ExtraScopes = scopes
	}
	for _, s := range ws.ExtraScopes {
		exp := ExpandGoogleScope(s)
		if !IsValidGoogleScope(exp) {
			return ws, &ValidationError{Path: appendPath(p, "extra_scopes"), Reason: "contains an invalid Google OAuth scope"}
		}
		if _, forbidden := policy.WorkspaceForbiddenScopes[strings.ToLower(exp)]; forbidden {
			return ws, &ValidationError{
				Path:   appendPath(p, "extra_scopes"),
				Reason: "contains a forbidden high-risk scope (https://mail.google.com/, gmail.settings.sharing, or cloud-platform)",
			}
		}
	}
	if total := len(ws.Scopes()); total > WorkspaceScopeLimit {
		return ws, &ValidationError{
			Path:   appendPath(p, "extra_scopes"),
			Reason: fmt.Sprintf("workspace scopes cannot exceed %d entries (%d)", WorkspaceScopeLimit, total),
		}
	}
	return ws, nil
}

func parsePull(node *yaml.Node, p []string) (PullConfig, error) {
	pull := Default().Pull
	fields, err := expectMapping(node, []string{"directories"}, p)
	if err != nil {
		return pull, err
	}
	if v, ok := fields["directories"]; ok {
		dirs, err := expectList(v, appendPath(p, "directories"), func(item *yaml.Node, ip []string) (string, error) {
			return expectStr(item, ip, false, WorkspacePathRe, 0)
		})
		if err != nil {
			return pull, err
		}
		pull.Directories = dirs
	}
	return pull, nil
}

func parseTrust(node *yaml.Node, p []string) (TrustConfig, error) {
	trust := Default().Trust
	fields, err := expectMapping(node, []string{"github_owners", "agy_projects"}, p)
	if err != nil {
		return trust, err
	}
	if v, ok := fields["github_owners"]; ok {
		owners, err := expectList(v, appendPath(p, "github_owners"), func(item *yaml.Node, ip []string) (string, error) {
			return expectStr(item, ip, false, GitHubOwnerRe, 39)
		})
		if err != nil {
			return trust, err
		}
		trust.GitHubOwners = owners
	}
	if v, ok := fields["agy_projects"]; ok {
		projects, err := expectList(v, appendPath(p, "agy_projects"), func(item *yaml.Node, ip []string) (string, error) {
			return expectStr(item, ip, false, PathPatternRe, 0)
		})
		if err != nil {
			return trust, err
		}
		trust.AgyProjects = projects
	}
	return trust, nil
}

func parsePrivacy(node *yaml.Node, p []string) (PrivacyConfig, error) {
	priv := Default().Privacy
	fields, err := expectMapping(node, []string{"allowed_tokens"}, p)
	if err != nil {
		return priv, err
	}
	if v, ok := fields["allowed_tokens"]; ok {
		tokens, err := expectList(v, appendPath(p, "allowed_tokens"), func(item *yaml.Node, ip []string) (string, error) {
			return expectStr(item, ip, false, nil, 0)
		})
		if err != nil {
			return priv, err
		}
		priv.AllowedTokens = tokens
	}
	return priv, nil
}

func expectMapping(node *yaml.Node, allowed, p []string) (map[string]*yaml.Node, error) {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil, &ValidationError{Path: p, Reason: "must be a mapping"}
	}
	out := make(map[string]*yaml.Node, len(node.Content)/2)
	for i := 0; i+1 < len(node.Content); i += 2 {
		k, v := node.Content[i], node.Content[i+1]
		if k.Kind != yaml.ScalarNode || k.Tag != "!!str" {
			return nil, &ValidationError{Path: p, Reason: "keys must be strings"}
		}
		if !slices.Contains(allowed, k.Value) {
			return nil, &ValidationError{Path: appendPath(p, k.Value), Reason: "unknown setting"}
		}
		out[k.Value] = v
	}
	return out, nil
}

func expectStr(node *yaml.Node, p []string, nonEmpty bool, pattern interface{ MatchString(string) bool }, maxLen int) (string, error) {
	if node == nil || node.Kind != yaml.ScalarNode || node.Tag != "!!str" {
		return "", &ValidationError{Path: p, Reason: "must be a string"}
	}
	if nonEmpty && node.Value == "" {
		return "", &ValidationError{Path: p, Reason: "must not be empty"}
	}
	if maxLen > 0 && len(node.Value) > maxLen {
		return "", &ValidationError{Path: p, Reason: fmt.Sprintf("must be at most %d characters", maxLen)}
	}
	if pattern != nil && !pattern.MatchString(node.Value) {
		return "", &ValidationError{Path: p, Reason: "does not match required format"}
	}
	return node.Value, nil
}

func expectList(node *yaml.Node, p []string, parse func(*yaml.Node, []string) (string, error)) ([]string, error) {
	if node == nil || node.Kind != yaml.SequenceNode {
		return nil, &ValidationError{Path: p, Reason: "must be a list"}
	}
	out := make([]string, len(node.Content))
	for i, item := range node.Content {
		v, err := parse(item, appendPath(p, strconv.Itoa(i)))
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

func appendPath(base []string, part string) []string {
	out := make([]string, len(base)+1)
	copy(out, base)
	out[len(base)] = part
	return out
}
