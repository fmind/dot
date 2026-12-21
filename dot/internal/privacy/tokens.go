package privacy

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/fmind/dot/dot/internal/config"
)

var (
	domainLabelRe    = regexp.MustCompile(`^[a-z0-9-]+(?:\.[a-z0-9-]+)*$`)
	gcloudKVRe       = regexp.MustCompile(`(?m)^\s*(?:project|quota_project)\s*=\s*(.+?)\s*$`)
	gcloudAcctRe     = regexp.MustCompile(`(?m)^\s*(?:account|impersonate_service_account)\s*=\s*(.+?)\s*$`)
	dbSectionRe      = regexp.MustCompile(`(?m)^\s*\[([^\]]+)\]\s*$`)
	dbHostRe         = regexp.MustCompile(`(?im)^\s*host\s*=\s*(.+?)\s*$`)
	gitUserRe        = regexp.MustCompile(`(?m)^\s*user\s*=\s*(.+?)\s*$`)
	wildcardSplitRe  = regexp.MustCompile(`[*?\[]`)
	allowedEmailDoms = map[string]struct{}{
		"example.com": {}, "example.edu": {}, "example.iam.gserviceaccount.com": {},
		"example.net": {}, "example.org": {}, "fmind.ai": {}, "fmind.dev": {},
		"github.com": {}, "users.noreply.github.com": {},
	}
	allowedEmailSuffixes = []string{
		".fmind.dev", ".fmind.ai", ".example.com", ".example.org",
		".example.net", ".example.edu", ".example", ".test", ".invalid", ".localhost",
	}
	safeHostTokens = map[string]struct{}{
		"accounts": {}, "admin": {}, "apps": {}, "aws": {}, "azure": {}, "azuredatabricks": {},
		"blog": {}, "chezmoi": {}, "client": {}, "clients": {}, "cloud": {}, "code": {},
		"codespace": {}, "core": {}, "courses": {}, "customers": {}, "darwin": {}, "data": {},
		"databricks": {}, "debian": {}, "default": {}, "demo": {}, "desktop": {}, "developer": {},
		"docs": {}, "documents": {}, "downloads": {}, "droid": {}, "example": {}, "fmind": {},
		"gcp": {}, "github": {}, "gmail": {}, "google": {}, "googleapis": {}, "gserviceaccount": {},
		"home": {}, "hurier": {}, "infra": {}, "internal": {}, "invalid": {}, "linux": {},
		"local": {}, "localdomain": {}, "localhost": {}, "macbook": {}, "macos": {}, "main": {},
		"mederic": {}, "personal": {}, "private": {}, "prod": {}, "production": {}, "projects": {},
		"public": {}, "repos": {}, "root": {}, "runner": {}, "services": {}, "share": {},
		"site": {}, "staging": {}, "test": {}, "tests": {}, "tools": {}, "ubuntu": {},
		"user": {}, "users": {}, "vscode": {}, "work": {}, "workspace": {}, "workspaces": {},
		"workstation": {},
	}
	skipGitFiles = map[string]struct{}{
		"allowed_signers": {}, "colors.gitconfig": {}, "personal.gitconfig": {}, "theme.gitconfig": {},
	}
)

// IsAllowedEmailDomain reports whether domain matches the approved public allowlist.
func IsAllowedEmailDomain(domain string) bool {
	low := strings.Trim(strings.ToLower(domain), ".")
	if !domainLabelRe.MatchString(low) {
		return false
	}
	if _, ok := allowedEmailDoms[low]; ok {
		return true
	}
	dotted := "." + low
	for _, suf := range allowedEmailSuffixes {
		if strings.HasSuffix(dotted, suf) {
			return true
		}
	}
	return false
}

func privacyErr(target, why string) error {
	return fmt.Errorf("%s: cannot load local privacy tokens; %s", target, why)
}

func listDirSorted(dir string) ([]os.DirEntry, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, privacyErr(dir, fmt.Sprintf("fix permissions (%v)", err))
	}
	return entries, nil
}

func readRegularText(p string) (string, bool, error) {
	info, err := os.Stat(p)
	if err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, privacyErr(p, fmt.Sprintf("fix or remove the file (%v)", err))
	}
	if !info.Mode().IsRegular() {
		return "", false, nil
	}
	// #nosec G304 -- reading local workstation config files for privacy token extraction.
	data, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, privacyErr(p, fmt.Sprintf("fix or remove the file (%v)", err))
	}
	return string(data), true, nil
}

func loadDotYAMLMapping(p string, required bool) (map[string]any, error) {
	// #nosec G304 -- reading local dot.yaml / dot.*.yaml for privacy token extraction.
	data, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) && !required {
			return nil, nil
		}
		if os.IsNotExist(err) {
			return nil, privacyErr(p, "file not found")
		}
		return nil, privacyErr(p, fmt.Sprintf("fix or remove the file (%v)", err))
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, nil
	}
	var doc any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		loc := "invalid YAML"
		if le, ok := errors.AsType[*yaml.LoadError](err); ok && le.Mark.Line > 0 {
			loc = fmt.Sprintf("line %d, column %d", le.Mark.Line, le.Mark.Column)
		}
		return nil, privacyErr(p, "fix or remove the file ("+loc+")")
	}
	if doc == nil {
		return nil, nil
	}
	m, ok := doc.(map[string]any)
	if !ok {
		return nil, privacyErr(p, "expected a YAML mapping")
	}
	return m, nil
}

func collectDotConfigs(home, configPath string) ([]map[string]any, error) {
	cfgDir := filepath.Join(home, ".config")
	type entry struct {
		path string
		req  bool
	}
	list := []entry{{path: filepath.Join(cfgDir, "dot.yaml"), req: false}}
	dirEntries, err := listDirSorted(cfgDir)
	if err != nil {
		return nil, err
	}
	for _, de := range dirEntries {
		name := de.Name()
		if strings.HasPrefix(name, "dot.") && strings.HasSuffix(name, ".yaml") && name != "dot.yaml" {
			list = append(list, entry{path: filepath.Join(cfgDir, name), req: false})
		}
	}
	explicit := configPath
	realHome, _ := os.UserHomeDir()
	if explicit == "" && evalReal(home) == evalReal(realHome) {
		explicit = strings.TrimSpace(os.Getenv("DOT_CONFIG_PATH"))
	}
	if explicit != "" {
		list = append(list, entry{path: config.ExpandPath(explicit, home), req: true})
	}
	reqByPath := make(map[string]bool)
	var order []string
	for _, e := range list {
		if _, seen := reqByPath[e.path]; !seen {
			order = append(order, e.path)
		}
		reqByPath[e.path] = reqByPath[e.path] || e.req
	}
	var out []map[string]any
	for _, p := range order {
		m, err := loadDotYAMLMapping(p, reqByPath[p])
		if err != nil {
			return nil, err
		}
		if m != nil {
			out = append(out, m)
		}
	}
	return out, nil
}

func addPathTokens(val string, add func(string)) {
	trimmed := strings.TrimRight(val, "/")
	for part := range strings.SplitSeq(filepath.ToSlash(trimmed), "/") {
		if part == "" || part == "~" || strings.HasPrefix(part, ".") {
			continue
		}
		if strings.ContainsAny(part, "*?[") {
			prefix := strings.Trim(wildcardSplitRe.Split(part, 2)[0], "-_.")
			if prefix != "" {
				add(prefix)
			}
		} else {
			add(part)
		}
	}
}

func addEmailDomainTokens(text string, add func(string)) {
	for _, hit := range findEmails(text) {
		if !IsAllowedEmailDomain(hit.domain) {
			add(hit.full)
			add(hit.domain)
			labels := strings.Split(hit.domain, ".")
			for _, label := range labels[:max(0, len(labels)-1)] {
				add(label)
			}
		}
	}
}

func addHostTokens(rawURL string, add func(string), source string) error {
	cleaned := strings.Trim(strings.TrimSpace(rawURL), `"'`)
	if cleaned == "" {
		return nil
	}
	parseTarget := cleaned
	if !strings.Contains(cleaned, "://") {
		parseTarget = "https://" + cleaned
	}
	u, err := url.Parse(parseTarget)
	if err != nil {
		if source != "" {
			return privacyErr(source, "invalid host URL")
		}
		return nil
	}
	host := strings.Trim(strings.ToLower(u.Hostname()), ".")
	if host == "" || IsAllowedEmailDomain(host) {
		return nil
	}
	var labels []string
	for label := range strings.SplitSeq(host, ".") {
		if label != "" {
			labels = append(labels, label)
		}
	}
	if len(labels) > 1 {
		labels = labels[:len(labels)-1]
	}
	for _, label := range labels {
		add(label)
	}
	return nil
}

func extractDotTokens(configs []map[string]any, add func(string)) {
	pairs := [][2]string{{"pull", "directories"}, {"trust", "github_owners"}, {"trust", "agy_projects"}}
	for _, cfg := range configs {
		for _, pair := range pairs {
			sec, ok := cfg[pair[0]].(map[string]any)
			if !ok {
				continue
			}
			vals, ok := sec[pair[1]].([]any)
			if !ok {
				continue
			}
			for _, raw := range vals {
				s, ok := raw.(string)
				if !ok {
					continue
				}
				if pair[1] == "github_owners" {
					add(s)
				} else {
					addPathTokens(s, add)
				}
			}
		}
	}
}

func extractEnvTokens(add func(string)) {
	for _, key := range []string{
		"ANTIGRAVITY_CLOUD_PROJECT", "GOOGLE_CLOUD_PROJECT", "CLOUDSDK_CORE_PROJECT",
		"GWS_PROJECT", "GOOGLE_CLOUD_QUOTA_PROJECT", "CLOUDSDK_BILLING_QUOTA_PROJECT",
	} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			add(v)
		}
	}
	if db := strings.TrimSpace(os.Getenv("DATABRICKS_HOST")); db != "" {
		_ = addHostTokens(db, add, "")
	}
}

func extractAgyTokens(home string, add func(string)) error {
	p := filepath.Join(home, ".gemini", "antigravity-cli", "settings.json")
	text, ok, err := readRegularText(p)
	if err != nil || !ok {
		return err
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(text), &data); err != nil {
		return privacyErr(p, fmt.Sprintf("fix or remove the file (%v)", err))
	}
	if gcp, ok := data["gcp"].(map[string]any); ok {
		if proj, ok := gcp["project"].(string); ok {
			add(proj)
		}
	}
	return nil
}

func extractCloudTokens(home string, sameHome bool, add func(string)) error {
	gcloudBase := filepath.Join(home, ".config", "gcloud")
	if sameHome {
		gcloudBase = config.EnvPath("CLOUDSDK_CONFIG", gcloudBase)
	}
	entries, err := listDirSorted(filepath.Join(gcloudBase, "configurations"))
	if err != nil {
		return err
	}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, "config_") {
			continue
		}
		add(strings.TrimPrefix(name, "config_"))
		text, ok, err := readRegularText(filepath.Join(gcloudBase, "configurations", name))
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		for _, m := range gcloudKVRe.FindAllStringSubmatch(text, -1) {
			add(strings.Trim(strings.TrimSpace(m[1]), `"'`))
		}
		for _, m := range gcloudAcctRe.FindAllStringSubmatch(text, -1) {
			addEmailDomainTokens(m[1], add)
		}
	}
	dbPath := filepath.Join(home, ".databrickscfg")
	dbText, ok, err := readRegularText(dbPath)
	if err != nil || !ok {
		return err
	}
	for _, m := range dbSectionRe.FindAllStringSubmatch(dbText, -1) {
		add(strings.TrimSpace(m[1]))
	}
	for _, m := range dbHostRe.FindAllStringSubmatch(dbText, -1) {
		if err := addHostTokens(m[1], add, dbPath); err != nil {
			return err
		}
	}
	return nil
}

func extractGitAndConfigTokens(home string, add func(string)) error {
	cfgEntries, err := listDirSorted(filepath.Join(home, ".config"))
	if err != nil {
		return err
	}
	for _, e := range cfgEntries {
		name := e.Name()
		if after, ok := strings.CutPrefix(name, "gws-"); ok {
			add(after)
		} else if strings.HasPrefix(name, "dot.") && strings.HasSuffix(name, ".yaml") && name != "dot.yaml" {
			add(strings.TrimSuffix(strings.TrimPrefix(name, "dot."), ".yaml"))
		}
	}
	var gitPaths []string
	gitEntries, err := listDirSorted(filepath.Join(home, ".config", "git"))
	if err != nil {
		return err
	}
	for _, e := range gitEntries {
		if _, skip := skipGitFiles[e.Name()]; !skip {
			gitPaths = append(gitPaths, filepath.Join(home, ".config", "git", e.Name()))
		}
	}
	gitPaths = append(gitPaths, filepath.Join(home, ".gitconfig"))
	for _, p := range gitPaths {
		text, ok, err := readRegularText(p)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		base := filepath.Base(p)
		if after, ok := strings.CutPrefix(base, "config."); ok {
			add(after)
		}
		addEmailDomainTokens(text, add)
		for _, m := range gitUserRe.FindAllStringSubmatch(text, -1) {
			add(strings.Trim(strings.TrimSpace(m[1]), `"'`))
		}
	}
	return nil
}

// WorkstationTokens extracts non-public local workstation identifiers from untracked config files.
func WorkstationTokens(home string, includeHostname bool, configPath string) ([]string, error) {
	configs, err := collectDotConfigs(home, configPath)
	if err != nil {
		return nil, err
	}
	safe := allowedWorkstationTokens(configs)
	seen := make(map[string]struct{})
	add := func(cand string) {
		cleaned := strings.ToLower(strings.TrimSpace(cand))
		if len(cleaned) < 4 {
			return
		}
		if _, skip := safe[cleaned]; skip {
			return
		}
		seen[cleaned] = struct{}{}
	}
	add(filepath.Base(home))
	extractDotTokens(configs, add)
	realHome, _ := os.UserHomeDir()
	sameHome := evalReal(home) == evalReal(realHome)
	if sameHome {
		extractEnvTokens(add)
	}
	if err := extractAgyTokens(home, add); err != nil {
		return nil, err
	}
	if err := extractCloudTokens(home, sameHome, add); err != nil {
		return nil, err
	}
	if err := extractGitAndConfigTokens(home, add); err != nil {
		return nil, err
	}
	if includeHostname {
		extractHostnameTokens(add)
	}
	return sortTokensByLengthDesc(seen), nil
}

func allowedWorkstationTokens(configs []map[string]any) map[string]struct{} {
	safe := make(map[string]struct{}, len(safeHostTokens))
	for k := range safeHostTokens {
		safe[k] = struct{}{}
	}
	for _, cfg := range configs {
		priv, ok := cfg["privacy"].(map[string]any)
		if !ok {
			continue
		}
		al, ok := priv["allowed_tokens"].([]any)
		if !ok {
			continue
		}
		for _, raw := range al {
			if s, ok := raw.(string); ok {
				safe[strings.ToLower(strings.TrimSpace(s))] = struct{}{}
			}
		}
	}
	return safe
}

func extractHostnameTokens(add func(string)) {
	host, err := os.Hostname()
	if err != nil {
		return
	}
	var labels []string
	for label := range strings.SplitSeq(host, ".") {
		if label != "" {
			labels = append(labels, label)
		}
	}
	if len(labels) > 1 {
		labels = labels[:len(labels)-1]
	}
	for _, label := range labels {
		add(label)
	}
}

func sortTokensByLengthDesc(seen map[string]struct{}) []string {
	out := make([]string, 0, len(seen))
	for tok := range seen {
		out = append(out, tok)
	}
	slices.SortFunc(out, func(a, b string) int {
		if len(a) != len(b) {
			return len(b) - len(a)
		}
		return strings.Compare(a, b)
	})
	return out
}
