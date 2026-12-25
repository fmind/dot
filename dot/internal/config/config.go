// Package config loads, validates, and reports dot.yaml settings and built-in defaults.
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
	"golang.org/x/sys/unix"
)

const (
	maxYAMLDepth   = 64
	maxYAMLNodes   = 10000
	maxConfigBytes = 1024 * 1024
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

// ReviewConfig holds default settings for `dot review`.
type ReviewConfig struct {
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
		Privacy: PrivacyConfig{AllowedTokens: slices.Clone(c.Privacy.AllowedTokens)},
		Review:  c.Review,
	}
}

// LoadResult reports the resolved path, whether a file existed, explicit overrides, and the effective Config.
type LoadResult struct {
	Path      string
	Exists    bool
	Overrides map[string]bool
	Config    Config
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
		Privacy: PrivacyConfig{AllowedTokens: []string{}},
		Review: ReviewConfig{
			Model:   DefaultReviewModel,
			Effort:  DefaultReviewEffort,
			Timeout: DefaultReviewTimeout,
		},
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
	info, err := os.Stat(resolved)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, checkNotExistConfig(resolved, implicit, err)
		}
		return nil, false, fmt.Errorf("failed to read config file at %s: %w", resolved, err)
	}
	if !info.Mode().IsRegular() {
		return nil, false, fmt.Errorf("failed to read config file at %s: not a regular file", resolved)
	}
	fd, err := unix.Open(resolved, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, false, fmt.Errorf("failed to read config file at %s: %w", resolved, err)
	}
	f := os.NewFile(uintptr(fd), resolved)
	defer func() { _ = f.Close() }()
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return nil, false, fmt.Errorf("failed to read config file at %s: %w", resolved, err)
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG {
		return nil, false, fmt.Errorf("failed to read config file at %s: not a regular file", resolved)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxConfigBytes+1))
	if err != nil {
		return nil, false, fmt.Errorf("failed to read config file at %s: %w", resolved, err)
	}
	if len(data) > maxConfigBytes {
		return nil, false, fmt.Errorf("failed to read config file at %s: exceeds maximum config size (1 MiB)", resolved)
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
	node, ok, err := DecodeSingleYAMLDocument(data, resolved)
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

var noAliasPlugin = func() *aliasdata.Plugin {
	p, err := aliasdata.New(aliasdata.WithDisable(true))
	if err != nil {
		panic(err)
	}
	return p
}()

// DecodeSingleYAMLDocument parses exactly one YAML document with parse-time depth/alias limits
// and post-parse duplicate-key, scalar-key, and total node-count enforcement.
func DecodeSingleYAMLDocument(data []byte, path string) (*yaml.Node, bool, error) {
	loader, err := yaml.NewLoader(
		bytes.NewReader(data),
		yaml.WithPlugin(loaderlimits.New(loaderlimits.DepthValue(maxYAMLDepth))),
		yaml.WithPlugin(noAliasPlugin),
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
		if err := validateYAMLTree(root); err != nil {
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

// validateYAMLTree rejects non-string or duplicate mapping keys and excessive node counts recursively.
func validateYAMLTree(node *yaml.Node) error {
	nodes := 0
	return checkYAMLNode(node, nil, &nodes)
}

func checkYAMLMapping(node *yaml.Node, path []string, nodes *int) error {
	seen := make(map[string]struct{}, len(node.Content)/2)
	for i := 0; i+1 < len(node.Content); i += 2 {
		k, v := node.Content[i], node.Content[i+1]
		if k.Kind != yaml.ScalarNode || k.Tag != "!!str" {
			return &ValidationError{Path: path, Reason: "keys must be strings"}
		}
		if _, dup := seen[k.Value]; dup {
			return &ValidationError{Path: appendPath(path, k.Value), Reason: "duplicate YAML key"}
		}
		seen[k.Value] = struct{}{}
		if err := checkYAMLNode(v, appendPath(path, k.Value), nodes); err != nil {
			return err
		}
	}
	return nil
}

func checkYAMLNode(node *yaml.Node, path []string, nodes *int) error {
	if node == nil {
		return nil
	}
	*nodes++
	if *nodes > maxYAMLNodes {
		return &ValidationError{Path: path, Reason: fmt.Sprintf("exceeds maximum YAML node count (%d)", maxYAMLNodes)}
	}
	switch node.Kind {
	case yaml.MappingNode:
		return checkYAMLMapping(node, path, nodes)
	case yaml.SequenceNode:
		for i, item := range node.Content {
			if err := checkYAMLNode(item, appendPath(path, strconv.Itoa(i)), nodes); err != nil {
				return err
			}
		}
	case yaml.DocumentNode:
		for _, item := range node.Content {
			if err := checkYAMLNode(item, path, nodes); err != nil {
				return err
			}
		}
	default:
		// Scalar and stream leaf nodes have no mapping keys to check.
	}
	return nil
}

func isYAMLNull(v *yaml.Node) bool {
	return v.Kind == yaml.ScalarNode && v.Tag == "!!null"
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

func decodeStrictString(v *yaml.Node, path []string) (string, error) {
	if v.Kind != yaml.ScalarNode || v.Tag != "!!str" {
		return "", &ValidationError{Path: path, Reason: "must be a string"}
	}
	return v.Value, nil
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
		if len(path) == 0 && k.Value == "schema_version" {
			if err := parseSchemaVersion(v, childPath); err != nil {
				return err
			}
			continue
		}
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

func parseSchemaVersion(v *yaml.Node, childPath []string) error {
	// Deprecated no-op during transition; tolerate 3 and fail closed on other values.
	if isYAMLNull(v) {
		return &ValidationError{Path: childPath, Reason: "must be an integer"}
	}
	n, err := decodeStrictInt(v, childPath)
	if err != nil {
		return err
	}
	if n != 3 {
		return &ValidationError{Path: childPath, Reason: "must be 3 (schema_version is deprecated and may be omitted)"}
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
		"pull":    {nested: map[string]fieldSpec{"directories": {list: &cfg.Pull.Directories}}},
		"trust":   {nested: map[string]fieldSpec{"github_owners": {list: &cfg.Trust.GitHubOwners}, "agy_projects": {list: &cfg.Trust.AgyProjects}}},
		"privacy": {nested: map[string]fieldSpec{"allowed_tokens": {list: &cfg.Privacy.AllowedTokens}}},
		"review": {nested: map[string]fieldSpec{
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

func validatePatternList(items, path []string, pattern interface{ MatchString(s string) bool }, maxLen int) error {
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

func validateAllowedTokens(tokens []string) error {
	seen := make(map[string]struct{}, len(tokens))
	for i, tok := range tokens {
		ip := []string{"privacy", "allowed_tokens", strconv.Itoa(i)}
		if tok == "" || tok != strings.TrimSpace(tok) {
			return &ValidationError{Path: ip, Reason: "must be non-empty without surrounding whitespace"}
		}
		for _, r := range tok {
			if r < 0x20 || r == 0x7f {
				return &ValidationError{Path: ip, Reason: "must not contain control characters"}
			}
		}
		key := strings.ToLower(tok)
		if _, dup := seen[key]; dup {
			return &ValidationError{Path: ip, Reason: "duplicate token"}
		}
		seen[key] = struct{}{}
	}
	return nil
}

func validateReviewConfig(cfg *ReviewConfig, overrides map[string]bool) error {
	if !IsValidReviewModel(cfg.Model) {
		return &ValidationError{Path: []string{"review", "model"}, Reason: "must be a non-empty model name without leading '-' or control characters"}
	}
	hasSuffix := HasModelEffortSuffix(cfg.Model)
	if hasSuffix && overrides["review.effort"] {
		return &ValidationError{Path: []string{"review", "effort"}, Reason: "cannot be set when review.model has an effort suffix"}
	}
	if hasSuffix && overrides["review.model"] && !overrides["review.effort"] {
		cfg.Effort = ""
	}
	if cfg.Effort != "" && !IsValidReviewEffort(cfg.Effort) {
		return &ValidationError{Path: []string{"review", "effort"}, Reason: "must be one of none, low, medium, high, xhigh, max"}
	}
	if cfg.Effort == "" && !hasSuffix {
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
	if err := validateAllowedTokens(cfg.Privacy.AllowedTokens); err != nil {
		return err
	}
	return validateReviewConfig(&cfg.Review, overrides)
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
