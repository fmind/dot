package privacy

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/fsx"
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

func isAllowedEmailDomain(domain string) bool {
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
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, privacyErr(dir, fmt.Sprintf("fix permissions (%v)", err))
	}
	return entries, nil
}

func readRegularText(p string) (string, bool, error) {
	info, err := os.Stat(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if _, lerr := os.Lstat(p); lerr == nil {
				return "", false, privacyErr(p, "broken symlink")
			}
			return "", false, nil
		}
		return "", false, privacyErr(p, fmt.Sprintf("fix or remove the file (%v)", err))
	}
	if !info.Mode().IsRegular() {
		return "", false, nil
	}
	data, err := os.ReadFile(p) //nolint:gosec // G304: reads local user config file for privacy token extraction.
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", false, nil
		}
		return "", false, privacyErr(p, fmt.Sprintf("fix or remove the file (%v)", err))
	}
	return string(data), true, nil
}

func collectDotConfigs(home, configPath string, allowEnvFallback bool) ([]config.Config, error) {
	cfgDir := filepath.Join(home, ".config")
	defaultCfg := filepath.Join(cfgDir, "dot.yaml")
	type entry struct {
		path string
		req  bool
	}
	list := []entry{{path: defaultCfg, req: false}}
	profiles, err := config.DiscoverProfilePaths(home)
	if err != nil {
		return nil, privacyErr(cfgDir, fmt.Sprintf("fix permissions (%v)", err))
	}
	for _, p := range profiles {
		list = append(list, entry{path: p, req: true})
	}
	explicit := configPath
	realHome, _ := os.UserHomeDir()
	if explicit == "" && allowEnvFallback && fsx.EvalReal(home) == fsx.EvalReal(realHome) {
		explicit = os.Getenv("DOT_CONFIG_PATH")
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
	var out []config.Config
	for _, p := range order {
		arg := p
		if !reqByPath[p] && p == defaultCfg {
			arg = ""
		}
		res, err := config.LoadInHome(arg, home)
		if err != nil {
			return nil, fmt.Errorf("%s: cannot load local privacy tokens; %w", p, err)
		}
		if res.Exists {
			out = append(out, res.Config)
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
		if !isAllowedEmailDomain(hit.domain) {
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
	if host == "" || isAllowedEmailDomain(host) {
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

func extractDotTokens(configs []config.Config, add func(string)) {
	for _, cfg := range configs {
		for _, s := range cfg.Pull.Directories {
			addPathTokens(s, add)
		}
		for _, s := range cfg.Trust.GitHubOwners {
			add(s)
		}
		for _, s := range cfg.Trust.AgyProjects {
			addPathTokens(s, add)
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
		gcloudBase = config.EnvPath("CLOUDSDK_CONFIG", gcloudBase, home)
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
	return loadWorkstationTokens(home, includeHostname, configPath, true)
}

func loadWorkstationTokens(home string, includeHostname bool, configPath string, allowEnvFallback bool) ([]string, error) {
	configs, err := collectDotConfigs(home, configPath, allowEnvFallback)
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
	sameHome := fsx.EvalReal(home) == fsx.EvalReal(realHome)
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

func allowedWorkstationTokens(configs []config.Config) map[string]struct{} {
	safe := maps.Clone(safeHostTokens)
	for _, cfg := range configs {
		for _, tok := range cfg.Privacy.AllowedTokens {
			safe[strings.ToLower(strings.TrimSpace(tok))] = struct{}{}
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
	return slices.SortedFunc(maps.Keys(seen), func(a, b string) int {
		if len(a) != len(b) {
			return len(b) - len(a)
		}
		return strings.Compare(a, b)
	})
}
