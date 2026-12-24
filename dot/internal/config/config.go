package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"
	"go.yaml.in/yaml/v4/plugin/aliasdata"
	"go.yaml.in/yaml/v4/plugin/loaderlimits"
)

const (
	maxYAMLDepth = 64
	maxYAMLNodes = 10000
)

var loginProviders = []string{"gcp", "github", "workspace"}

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
	seen := make(map[string]struct{}, len(WorkspaceScopes)+len(w.ExtraScopes))
	out := make([]string, 0, len(WorkspaceScopes)+len(w.ExtraScopes))
	add := func(s string) {
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	for _, s := range WorkspaceScopes {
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
	if value != "~" && !strings.HasPrefix(value, "~/") {
		return value
	}
	if home == "" {
		h, err := os.UserHomeDir()
		if err != nil || h == "" {
			return value
		}
		home = h
	}
	if value == "~" {
		return home
	}
	return filepath.Join(home, strings.TrimLeft(value[2:], "/"))
}

// EnvPath resolves an environment path override, expanding ~ against home.
func EnvPath(name, fallback, home string) string {
	if raw := os.Getenv(name); raw != "" {
		return ExpandPath(raw, home)
	}
	return fallback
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
	return ExpandPath(arg, home), false, nil
}

// LoadInHome reads, strictly parses, and validates dot.yaml scoped to home.
func LoadInHome(arg, home string) (LoadResult, error) {
	resolved, implicit, err := filePathInHome(arg, home)
	if err != nil {
		return LoadResult{}, err
	}
	data, err := os.ReadFile(resolved) //nolint:gosec // G304: reads user/CLI-specified dot.yaml config path.
	if err != nil {
		if errors.Is(err, os.ErrNotExist) && implicit {
			return LoadResult{Path: resolved, Exists: false, Config: Default()}, nil
		}
		if errors.Is(err, os.ErrNotExist) {
			return LoadResult{}, errors.New("failed to read config file at " + resolved)
		}
		return LoadResult{}, fmt.Errorf("failed to read config file at %s: %w", resolved, err)
	}
	node, ok, err := DecodeSingleYAMLDocument(data, resolved)
	if err != nil {
		return LoadResult{}, err
	}
	if !ok {
		return LoadResult{Path: resolved, Exists: true, Config: Default()}, nil
	}
	cfg, err := parseConfigNode(node)
	if err != nil {
		return LoadResult{}, fmt.Errorf("invalid config file at %s (validation error): %w; fix %s", resolved, err, resolved)
	}
	return LoadResult{Path: resolved, Exists: true, Config: cfg}, nil
}

// DecodeSingleYAMLDocument parses exactly one YAML document with parse-time depth/alias limits
// and post-parse duplicate-key, scalar-key, and total node-count enforcement.
func DecodeSingleYAMLDocument(data []byte, path string) (*yaml.Node, bool, error) {
	aliasPlugin, err := aliasdata.New(aliasdata.WithDisable(true))
	if err != nil {
		return nil, false, fmt.Errorf("failed to parse config file at %s: %w", path, err)
	}
	loader, err := yaml.NewLoader(
		bytes.NewReader(data),
		yaml.WithPlugin(loaderlimits.New(loaderlimits.DepthValue(maxYAMLDepth))),
		yaml.WithPlugin(aliasPlugin),
	)
	if err != nil {
		return nil, false, fmt.Errorf("failed to parse config file at %s: %w", path, err)
	}
	var doc yaml.Node
	if err := loader.Load(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, false, nil
		}
		return nil, false, formatYAMLLoadError(path, err)
	}
	var extra yaml.Node
	if err := loader.Load(&extra); err == nil {
		return nil, false, fmt.Errorf("config file at %s must contain exactly one YAML document", path)
	} else if !errors.Is(err, io.EOF) {
		return nil, false, formatYAMLLoadError(path, err)
	}
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		root := doc.Content[0]
		if root.Kind == yaml.ScalarNode && root.Tag == "!!null" {
			return nil, false, nil
		}
		if err := CheckDuplicateKeys(root, nil); err != nil {
			return nil, false, fmt.Errorf("failed to parse config file at %s: %w", path, err)
		}
		return root, true, nil
	}
	return nil, false, nil
}

func formatYAMLLoadError(path string, err error) error {
	msg := err.Error()
	if strings.Contains(msg, "exceeded max depth") {
		return fmt.Errorf("failed to parse config file at %s: exceeds maximum YAML nesting depth (%d)", path, maxYAMLDepth)
	}
	if strings.Contains(msg, "aliases are disabled") {
		return fmt.Errorf("failed to parse config file at %s: YAML aliases are not supported", path)
	}
	return fmt.Errorf("failed to parse config file at %s: invalid YAML%s", path, yamlLocation(err))
}

func yamlLocation(err error) string {
	if le, ok := errors.AsType[*yaml.LoadError](err); ok && le.Mark.Line > 0 {
		return fmt.Sprintf(" at line %d, column %d", le.Mark.Line, le.Mark.Column)
	}
	return ""
}

// CheckDuplicateKeys rejects duplicate YAML mapping keys, aliases, excessive nesting depth, and excessive node counts recursively.
func CheckDuplicateKeys(node *yaml.Node, path []string) error {
	nodes := 0
	return checkYAMLNode(node, path, 1, &nodes)
}

func checkYAMLMapping(node *yaml.Node, path []string, depth int, nodes *int) error {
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
		if err := checkYAMLNode(v, appendPath(path, k.Value), depth+1, nodes); err != nil {
			return err
		}
	}
	return nil
}

func checkYAMLNode(node *yaml.Node, path []string, depth int, nodes *int) error {
	if node == nil {
		return nil
	}
	if depth > maxYAMLDepth {
		return &ValidationError{Path: path, Reason: fmt.Sprintf("exceeds maximum YAML nesting depth (%d)", maxYAMLDepth)}
	}
	*nodes++
	if *nodes > maxYAMLNodes {
		return &ValidationError{Path: path, Reason: fmt.Sprintf("exceeds maximum YAML node count (%d)", maxYAMLNodes)}
	}
	switch node.Kind {
	case yaml.MappingNode:
		return checkYAMLMapping(node, path, depth, nodes)
	case yaml.SequenceNode:
		for i, item := range node.Content {
			if err := checkYAMLNode(item, appendPath(path, strconv.Itoa(i)), depth+1, nodes); err != nil {
				return err
			}
		}
	case yaml.DocumentNode:
		for _, item := range node.Content {
			if err := checkYAMLNode(item, path, depth+1, nodes); err != nil {
				return err
			}
		}
	case yaml.AliasNode:
		return &ValidationError{Path: path, Reason: "YAML aliases are not supported"}
	default:
		// Scalar and stream leaf nodes have no mapping keys to check.
	}
	return nil
}

func isYAMLNull(v *yaml.Node) bool {
	return v.Kind == yaml.ScalarNode && v.Tag == "!!null"
}

func forEachMappingEntry(node *yaml.Node, path []string, fn func(k, v *yaml.Node, childPath []string) error) error {
	if node.Kind != yaml.MappingNode {
		return &ValidationError{Path: path, Reason: "must be a mapping"}
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		k, v := node.Content[i], node.Content[i+1]
		if err := fn(k, v, appendPath(path, k.Value)); err != nil {
			return err
		}
	}
	return nil
}

func decodeStrictInt(v *yaml.Node, path []string) (int, error) {
	if v.Kind != yaml.ScalarNode || v.Tag != "!!int" {
		return 0, &ValidationError{Path: path, Reason: "must be an integer"}
	}
	n, err := strconv.Atoi(v.Value)
	if err != nil {
		return 0, &ValidationError{Path: path, Reason: "must be an integer"}
	}
	return n, nil
}

func decodeStrictStringList(v *yaml.Node, path []string) ([]string, error) {
	if v.Kind != yaml.SequenceNode {
		return nil, &ValidationError{Path: path, Reason: "must be a list"}
	}
	out := make([]string, len(v.Content))
	for i, item := range v.Content {
		if item.Kind != yaml.ScalarNode || item.Tag != "!!str" {
			return nil, &ValidationError{Path: appendPath(path, strconv.Itoa(i)), Reason: "must be a string"}
		}
		out[i] = item.Value
	}
	return out, nil
}

func parseAuthNode(node *yaml.Node, path []string, dst *AuthConfig) error {
	return forEachMappingEntry(node, path, func(k, v *yaml.Node, childPath []string) error {
		switch k.Value {
		case "login":
			if isYAMLNull(v) {
				return nil
			}
			items, err := decodeStrictStringList(v, childPath)
			if err != nil {
				return err
			}
			dst.Login = items
		case "workspace":
			if isYAMLNull(v) {
				return nil
			}
			return forEachMappingEntry(v, childPath, func(wk, wv *yaml.Node, wPath []string) error {
				if wk.Value != "extra_scopes" {
					return &ValidationError{Path: wPath, Reason: "unknown setting"}
				}
				if isYAMLNull(wv) {
					return nil
				}
				items, err := decodeStrictStringList(wv, wPath)
				if err != nil {
					return err
				}
				dst.Workspace.ExtraScopes = items
				return nil
			})
		default:
			return &ValidationError{Path: childPath, Reason: "unknown setting"}
		}
		return nil
	})
}

func parseSingleListSection(node *yaml.Node, path []string, key string, dst *[]string) error {
	return forEachMappingEntry(node, path, func(k, v *yaml.Node, childPath []string) error {
		if k.Value != key {
			return &ValidationError{Path: childPath, Reason: "unknown setting"}
		}
		if isYAMLNull(v) {
			return nil
		}
		items, err := decodeStrictStringList(v, childPath)
		if err != nil {
			return err
		}
		*dst = items
		return nil
	})
}

func parseTrustNode(node *yaml.Node, path []string, dst *TrustConfig) error {
	return forEachMappingEntry(node, path, func(k, v *yaml.Node, childPath []string) error {
		switch k.Value {
		case "github_owners":
			if isYAMLNull(v) {
				return nil
			}
			items, err := decodeStrictStringList(v, childPath)
			if err != nil {
				return err
			}
			dst.GitHubOwners = items
		case "agy_projects":
			if isYAMLNull(v) {
				return nil
			}
			items, err := decodeStrictStringList(v, childPath)
			if err != nil {
				return err
			}
			dst.AgyProjects = items
		default:
			return &ValidationError{Path: childPath, Reason: "unknown setting"}
		}
		return nil
	})
}

func parseConfigNode(node *yaml.Node) (Config, error) {
	cfg := Default()
	err := forEachMappingEntry(node, nil, func(k, v *yaml.Node, childPath []string) error {
		switch k.Value {
		case "schema_version":
			if isYAMLNull(v) {
				return nil
			}
			n, err := decodeStrictInt(v, childPath)
			if err != nil {
				return err
			}
			cfg.SchemaVersion = n
		case "auth":
			if isYAMLNull(v) {
				return nil
			}
			return parseAuthNode(v, childPath, &cfg.Auth)
		case "pull":
			if isYAMLNull(v) {
				return nil
			}
			return parseSingleListSection(v, childPath, "directories", &cfg.Pull.Directories)
		case "trust":
			if isYAMLNull(v) {
				return nil
			}
			return parseTrustNode(v, childPath, &cfg.Trust)
		case "privacy":
			if isYAMLNull(v) {
				return nil
			}
			return parseSingleListSection(v, childPath, "allowed_tokens", &cfg.Privacy.AllowedTokens)
		default:
			return &ValidationError{Path: childPath, Reason: "unknown setting"}
		}
		return nil
	})
	if err != nil {
		return cfg, err
	}
	return cfg, validateConfig(cfg)
}

func validatePatternList(items, path []string, pattern interface{ MatchString(string) bool }, maxLen int) error {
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

func validateConfig(cfg Config) error {
	if cfg.SchemaVersion != 3 {
		return &ValidationError{Path: []string{"schema_version"}, Reason: "must be 3"}
	}
	if len(cfg.Auth.Login) == 0 {
		return &ValidationError{Path: []string{"auth", "login"}, Reason: "must contain at least one provider"}
	}
	for i, p := range cfg.Auth.Login {
		if !slices.Contains(loginProviders, p) {
			return &ValidationError{Path: []string{"auth", "login", strconv.Itoa(i)}, Reason: "must be one of " + strings.Join(loginProviders, ", ")}
		}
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
	return validatePatternList(cfg.Trust.AgyProjects, []string{"trust", "agy_projects"}, pathPatternRe, 0)
}

func validateWorkspaceScopes(ws WorkspaceConfig) error {
	p := []string{"auth", "workspace", "extra_scopes"}
	for i, s := range ws.ExtraScopes {
		if s == "" {
			return &ValidationError{Path: appendPath(p, strconv.Itoa(i)), Reason: "must not be empty"}
		}
		if !ScopeRe.MatchString(s) {
			return &ValidationError{Path: appendPath(p, strconv.Itoa(i)), Reason: "does not match required format"}
		}
		exp := ExpandGoogleScope(s)
		if !IsValidGoogleScope(exp) {
			return &ValidationError{Path: p, Reason: "contains an invalid Google OAuth scope"}
		}
		if _, forbidden := WorkspaceForbiddenScopes[strings.ToLower(exp)]; forbidden {
			names := slices.Sorted(maps.Keys(WorkspaceForbiddenScopes))
			return &ValidationError{
				Path:   p,
				Reason: "contains a forbidden high-risk scope (" + strings.Join(names, ", ") + ")",
			}
		}
	}
	if total := len(ws.Scopes()); total > WorkspaceScopeLimit {
		return &ValidationError{
			Path:   p,
			Reason: fmt.Sprintf("workspace scopes cannot exceed %d entries (%d)", WorkspaceScopeLimit, total),
		}
	}
	return nil
}

func appendPath(base []string, part string) []string {
	out := make([]string, len(base)+1)
	copy(out, base)
	out[len(base)] = part
	return out
}
