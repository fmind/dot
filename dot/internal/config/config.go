// Package config loads, validates, and reports dot.yaml settings and built-in defaults.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"
	"go.yaml.in/yaml/v4/plugin/aliasdata"
	"go.yaml.in/yaml/v4/plugin/loaderlimits"

	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
)

const (
	maxConfigBytes = 1024 * 1024
	maxYAMLDepth   = 64
)

var (
	workspacePathRe = regexp.MustCompile(`^(?:~|(?:~/|/)\S(?:[^\r\n]*\S)?)$`)
	gitHubOwnerRe   = regexp.MustCompile(`^[A-Za-z0-9](?:-?[A-Za-z0-9])*$`)
	emailDomainRe   = regexp.MustCompile(`^[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+$`)

	noAliasPlugin = func() *aliasdata.Plugin {
		p, err := aliasdata.New(aliasdata.WithDisable(true))
		if err != nil {
			panic(err)
		}
		return p
	}()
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

// Default returns built-in dot configuration defaults.
func Default() Config {
	return Config{
		Pull:  PullConfig{Directories: []string{"~/fmind"}},
		Trust: TrustConfig{GitHubOwners: []string{"fmind"}},
		Privacy: PrivacyConfig{
			AllowedTokens:       []string{},
			DenyTokens:          []string{},
			AllowedEmailDomains: []string{"fmind.ai", "fmind.dev"},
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

type rawConfig struct {
	Pull *struct {
		Directories *[]string `yaml:"directories"`
	} `yaml:"pull"`
	Trust *struct {
		GitHubOwners *[]string `yaml:"github_owners"`
	} `yaml:"trust"`
	Privacy *struct {
		AllowedTokens       *[]string `yaml:"allowed_tokens"`
		DenyTokens          *[]string `yaml:"deny_tokens"`
		AllowedEmailDomains *[]string `yaml:"allowed_email_domains"`
	} `yaml:"privacy"`
}

func decodeRawConfig(data []byte, resolved string) (rawConfig, bool, error) {
	var raw rawConfig
	if len(bytes.TrimSpace(data)) == 0 {
		return raw, false, nil
	}
	err := yaml.Load(
		data,
		&raw,
		yaml.WithKnownFields(),
		yaml.WithPlugin(loaderlimits.New(loaderlimits.DepthValue(maxYAMLDepth))),
		yaml.WithPlugin(noAliasPlugin),
	)
	if err != nil {
		if errors.Is(err, io.EOF) {
			return raw, false, nil
		}
		return raw, false, fmt.Errorf("invalid config file at %s (validation error): %w; fix %s", resolved, err, resolved)
	}
	return raw, true, nil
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
	raw, ok, err := decodeRawConfig(data, resolved)
	if err != nil {
		return LoadResult{}, err
	}
	if !ok {
		return LoadResult{Path: resolved, Exists: true, Config: Default()}, nil
	}
	cfg := Default()
	apply := func(src, dst *[]string) {
		if src != nil {
			*dst = *src
		}
	}
	if raw.Pull != nil {
		apply(raw.Pull.Directories, &cfg.Pull.Directories)
	}
	if raw.Trust != nil {
		apply(raw.Trust.GitHubOwners, &cfg.Trust.GitHubOwners)
	}
	if raw.Privacy != nil {
		apply(raw.Privacy.AllowedTokens, &cfg.Privacy.AllowedTokens)
		apply(raw.Privacy.DenyTokens, &cfg.Privacy.DenyTokens)
		apply(raw.Privacy.AllowedEmailDomains, &cfg.Privacy.AllowedEmailDomains)
	}
	if err := validateConfig(&cfg); err != nil {
		return LoadResult{}, fmt.Errorf("invalid config file at %s (validation error): %w; fix %s", resolved, err, resolved)
	}
	return LoadResult{Path: resolved, Exists: true, Config: cfg}, nil
}

func validatePatternList(items, path []string, pattern *regexp.Regexp, maxLen int) error {
	for i, s := range items {
		ip := append(slices.Clone(path), strconv.Itoa(i))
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
func WriteReport(res LoadResult, w io.Writer, home string, noColor, asJSON bool) error {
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
	rows := [][]string{
		{"pull.directories", fmtList(res.Config.Pull.Directories)},
		{"trust.github_owners", fmtList(res.Config.Trust.GitHubOwners)},
		{"privacy.allowed_tokens", fmtList(res.Config.Privacy.AllowedTokens)},
		{"privacy.deny_tokens", fmtList(res.Config.Privacy.DenyTokens)},
		{"privacy.allowed_email_domains", fmtList(res.Config.Privacy.AllowedEmailDomains)},
	}
	display := report.DisplayPathInHome(res.Path, home)
	if _, err := fmt.Fprintf(w, "Config: %s (%s)\n", display, source); err != nil {
		return err
	}
	return report.WriteTable(w, []string{"SETTING", "VALUE"}, rows, report.TableOptions{
		NoColor: noColor,
		CellStyle: func(_, c int, _ string) string {
			if c == 0 {
				return "bold"
			}
			return ""
		},
	})
}
