// Package config loads, validates, and reports dot.yaml settings and built-in defaults.
package config

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/yamlx"
)

const maxConfigBytes = 1024 * 1024

var (
	workspacePathRe = regexp.MustCompile(`^(?:~|(?:~/|/)\S(?:[^\r\n]*\S)?)$`)
	gitHubOwnerRe   = regexp.MustCompile(`^[A-Za-z0-9](?:-?[A-Za-z0-9])*$`)
	emailDomainRe   = regexp.MustCompile(`^[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+$`)
)

// PullConfig holds repository workspace discovery directories.
type PullConfig struct {
	Directories []string `json:"directories"`
}

// TrustConfig holds allowlisted GitHub owners for `dot trust all`.
type TrustConfig struct {
	GitHubOwners []string `json:"github_owners"`
}

// PrivacyConfig holds allowlisted, explicitly denied, and approved email domains for privacy checks.
type PrivacyConfig struct {
	AllowedTokens       []string `json:"allowed_tokens"`
	DenyTokens          []string `json:"deny_tokens"`
	AllowedEmailDomains []string `json:"allowed_email_domains"`
}

// Config is the validated top-level dot.yaml configuration.
type Config struct {
	Pull    PullConfig    `json:"pull"`
	Trust   TrustConfig   `json:"trust"`
	Privacy PrivacyConfig `json:"privacy"`
}

// Clone returns a copy of c with independent slice backing arrays.
func (c Config) Clone() Config {
	return Config{
		Pull:  PullConfig{Directories: slices.Clone(c.Pull.Directories)},
		Trust: TrustConfig{GitHubOwners: slices.Clone(c.Trust.GitHubOwners)},
		Privacy: PrivacyConfig{
			AllowedTokens:       slices.Clone(c.Privacy.AllowedTokens),
			DenyTokens:          slices.Clone(c.Privacy.DenyTokens),
			AllowedEmailDomains: slices.Clone(c.Privacy.AllowedEmailDomains),
		},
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
		Pull:  PullConfig{Directories: []string{"~/fmind"}},
		Trust: TrustConfig{GitHubOwners: []string{"fmind"}},
		Privacy: PrivacyConfig{
			AllowedTokens:       []string{},
			DenyTokens:          []string{},
			AllowedEmailDomains: []string{"fmind.dev", "fmind.ai"},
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

func readConfigFile(resolved string, implicit bool) ([]byte, bool, error) {
	data, err := fsx.ReadRegularFollowingSafe(resolved, "config file", maxConfigBytes)
	if err != nil {
		if errors.Is(err, fsx.ErrTooLarge) {
			return nil, false, fmt.Errorf("failed to read config file at %s: exceeds maximum config size (1 MiB)", resolved)
		}
		if errors.Is(err, os.ErrNotExist) {
			if _, lerr := os.Lstat(resolved); lerr == nil {
				return nil, false, fmt.Errorf("failed to read config file at %s: broken symlink", resolved)
			}
			if implicit {
				return nil, false, nil
			}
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

type fieldSpec struct {
	list   *[]string
	nested map[string]fieldSpec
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
		if item.Kind != yaml.ScalarNode || item.Tag != "!!str" {
			return nil, &ValidationError{Path: appendPath(path, strconv.Itoa(i)), Reason: "must be a string"}
		}
		out[i] = item.Value
	}
	return out, nil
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
		if v.Kind == yaml.ScalarNode && v.Tag == "!!null" {
			continue
		}
		if spec.nested != nil {
			if err := applySchema(v, childPath, spec.nested, overrides); err != nil {
				return err
			}
			continue
		}
		items, err := decodeStrictStringList(v, childPath)
		if err != nil {
			return err
		}
		*spec.list = items
		overrides[strings.Join(childPath, ".")] = true
	}
	return nil
}

func parseConfigNode(node *yaml.Node) (Config, map[string]bool, error) {
	cfg := Default()
	overrides := make(map[string]bool)
	schema := map[string]fieldSpec{
		"pull":  {nested: map[string]fieldSpec{"directories": {list: &cfg.Pull.Directories}}},
		"trust": {nested: map[string]fieldSpec{"github_owners": {list: &cfg.Trust.GitHubOwners}}},
		"privacy": {nested: map[string]fieldSpec{
			"allowed_tokens":        {list: &cfg.Privacy.AllowedTokens},
			"deny_tokens":           {list: &cfg.Privacy.DenyTokens},
			"allowed_email_domains": {list: &cfg.Privacy.AllowedEmailDomains},
		}},
	}
	if err := applySchema(node, nil, schema, overrides); err != nil {
		return cfg, nil, err
	}
	if err := validateConfig(&cfg); err != nil {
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

func validateConfig(cfg *Config) error {
	if err := validatePatternList(cfg.Pull.Directories, []string{"pull", "directories"}, workspacePathRe, 0); err != nil {
		return err
	}
	if err := validatePatternList(cfg.Trust.GitHubOwners, []string{"trust", "github_owners"}, gitHubOwnerRe, 39); err != nil {
		return err
	}
	if err := validatePrivacyTokens("allowed_tokens", cfg.Privacy.AllowedTokens, 1); err != nil {
		return err
	}
	if err := validatePrivacyTokens("deny_tokens", cfg.Privacy.DenyTokens, 2); err != nil {
		return err
	}
	return validateEmailDomains(cfg.Privacy.AllowedEmailDomains)
}

// WriteReport renders effective configuration settings as deterministic JSON or plain text.
func WriteReport(res LoadResult, w io.Writer, home string, colorMode report.ColorMode, asJSON bool) error {
	source := "defaults"
	if res.Exists {
		source = "file"
	}
	if asJSON {
		return report.WriteJSON(w, struct {
			Path   string `json:"path"`
			Source string `json:"source"`
			Config Config `json:"config"`
		}{
			Path:   res.Path,
			Source: source,
			Config: res.Config,
		})
	}
	fmtList := func(items []string) string {
		if len(items) == 0 {
			return "(none)"
		}
		return strings.Join(items, ", ")
	}
	origin := func(key string) string {
		if res.Overrides[key] {
			return "file"
		}
		return "default"
	}
	rows := [][]string{
		{"pull.directories", fmtList(res.Config.Pull.Directories), origin("pull.directories")},
		{"trust.github_owners", fmtList(res.Config.Trust.GitHubOwners), origin("trust.github_owners")},
		{"privacy.allowed_tokens", fmtList(res.Config.Privacy.AllowedTokens), origin("privacy.allowed_tokens")},
		{"privacy.deny_tokens", fmtList(res.Config.Privacy.DenyTokens), origin("privacy.deny_tokens")},
		{"privacy.allowed_email_domains", fmtList(res.Config.Privacy.AllowedEmailDomains), origin("privacy.allowed_email_domains")},
	}
	display := report.DisplayPathInHome(res.Path, home)
	if _, err := fmt.Fprintf(w, "Config: %s (%s)\n", display, source); err != nil {
		return err
	}
	return report.WriteTable(w, []string{"SETTING", "VALUE", "ORIGIN"}, rows, report.TableOptions{
		ColorMode: colorMode,
		CellStyle: func(_, c int, _ string) string {
			if c == 0 {
				return "bold"
			}
			if c == 2 {
				return "dim"
			}
			return ""
		},
	})
}
