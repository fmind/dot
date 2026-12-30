package privacy

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/yamlx"
)

var (
	domainLabelRe   = regexp.MustCompile(`^[a-z0-9-]+(?:\.[a-z0-9-]+)*$`)
	gcloudKVRe      = regexp.MustCompile(`(?m)^\s*(?:project|quota_project)\s*=\s*(.+?)\s*$`)
	gcloudAcctRe    = regexp.MustCompile(`(?m)^\s*(?:account|impersonate_service_account)\s*=\s*(.+?)\s*$`)
	dbSectionRe     = regexp.MustCompile(`(?m)^\s*\[([^\]]+)\]\s*$`)
	dbHostRe        = regexp.MustCompile(`(?im)^\s*host\s*=\s*(.+?)\s*$`)
	awsSectionRe    = regexp.MustCompile(`(?m)^\s*\[(?:profile|sso-session)\s+([^\]]+)\]\s*$`)
	awsSSOURLRe     = regexp.MustCompile(`(?im)^\s*sso_start_url\s*=\s*(.+?)\s*$`)
	awsAccountRe    = regexp.MustCompile(`(?im)^\s*sso_account_id\s*=\s*([0-9]{12})\s*$`)
	sshHostRe       = regexp.MustCompile(`(?im)^\s*Host\s+(.+?)\s*$`)
	sshHostNameRe   = regexp.MustCompile(`(?im)^\s*HostName\s+(.+?)\s*$`)
	gitUserRe       = regexp.MustCompile(`(?m)^\s*user\s*=\s*(.+?)\s*$`)
	wildcardSplitRe = regexp.MustCompile(`[*?\[]`)

	builtinAllowedEmailDoms = map[string]struct{}{
		"example.com": {}, "example.edu": {}, "example.iam": {}, "example.iam.gserviceaccount.com": {},
		"example.net": {}, "example.org": {},
		"github.com": {}, "system.gserviceaccount.com": {}, "users.noreply.github.com": {},
	}
	builtinAllowedEmailSuffixes = []string{
		".example.com", ".example.org", ".example.net", ".example.edu",
		".example", ".test", ".invalid", ".localhost",
	}
	safeHostTokens = map[string]struct{}{
		"accounts": {}, "admin": {}, "apps": {}, "aws": {}, "azure": {}, "azuredatabricks": {},
		"blog": {}, "chezmoi": {}, "client": {}, "clients": {}, "cloud": {}, "code": {},
		"codespace": {}, "colima": {}, "core": {}, "courses": {}, "customers": {}, "darwin": {},
		"data": {}, "databricks": {}, "debian": {}, "default": {}, "demo": {}, "desktop": {},
		"developer": {}, "docker-desktop": {}, "docs": {}, "documents": {}, "downloads": {},
		"droid": {}, "example": {}, "fmind": {}, "gcp": {}, "github": {}, "gitlab": {}, "gmail": {},
		"google": {}, "googleapis": {}, "gserviceaccount": {}, "home": {}, "hurier": {}, "infra": {},
		"internal": {}, "invalid": {}, "kind": {}, "linux": {}, "local": {}, "localdomain": {},
		"localhost": {}, "macbook": {}, "macos": {}, "main": {}, "mederic": {}, "minikube": {},
		"orbstack": {}, "personal": {}, "private": {}, "prod": {}, "production": {}, "projects": {},
		"public": {}, "repos": {}, "root": {}, "runner": {}, "services": {}, "share": {}, "site": {},
		"staging": {}, "test": {}, "tests": {}, "tools": {}, "ubuntu": {}, "user": {}, "users": {},
		"vscode": {}, "work": {}, "workspace": {}, "workspaces": {}, "workstation": {},
	}
	skipGitFiles = map[string]struct{}{
		"allowed_signers": {}, "colors.gitconfig": {}, "personal.gitconfig": {}, "theme.gitconfig": {},
	}
)

type domainPolicy struct {
	exact    map[string]struct{}
	suffixes []string
	iamHeads []string
	hint     string
}

func defaultDomainPolicy() domainPolicy {
	return newDomainPolicy(config.Default().Privacy.AllowedEmailDomains)
}

func newDomainPolicy(configured []string) domainPolicy {
	exact := maps.Clone(builtinAllowedEmailDoms)
	suffixes := slices.Clone(builtinAllowedEmailSuffixes)
	iamHeadSet := make(map[string]struct{})
	cleanConfigured := make([]string, 0, len(configured))
	for _, raw := range configured {
		low := strings.Trim(strings.ToLower(strings.TrimSpace(raw)), ".")
		if low == "" || !domainLabelRe.MatchString(low) {
			continue
		}
		if _, dup := exact[low]; !dup {
			exact[low] = struct{}{}
			suffixes = append(suffixes, "."+low)
		}
		if !slices.Contains(cleanConfigured, low) {
			cleanConfigured = append(cleanConfigured, low)
		}
		if head, _, ok := strings.Cut(low, "."); ok && len(head) >= 3 {
			exact[head+".iam"] = struct{}{}
			exact[head+".iam.gserviceaccount.com"] = struct{}{}
			iamHeadSet[head+"-"] = struct{}{}
		}
	}
	iamHeads := slices.Sorted(maps.Keys(iamHeadSet))
	hint := "use RFC 2606 domains (@example.com, @example.test) or configure privacy.allowed_email_domains"
	if len(cleanConfigured) > 0 {
		hint = fmt.Sprintf("use %s, or RFC 2606 domains (@example.com, @example.test)", strings.Join(cleanConfigured, ", "))
	}
	return domainPolicy{exact: exact, suffixes: suffixes, iamHeads: iamHeads, hint: hint}
}

func (p domainPolicy) isAllowed(domain string) bool {
	pol := p
	if len(pol.exact) == 0 {
		pol = defaultDomainPolicy()
	}
	low := strings.Trim(strings.ToLower(domain), ".")
	if !domainLabelRe.MatchString(low) {
		return false
	}
	if _, ok := pol.exact[low]; ok {
		return true
	}
	if strings.HasSuffix(low, ".iam.gserviceaccount.com") || strings.HasSuffix(low, ".iam") {
		for _, head := range pol.iamHeads {
			if strings.HasPrefix(low, head) {
				return true
			}
		}
	}
	dotted := "." + low
	for _, suf := range pol.suffixes {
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
	const maxTokenConfigBytes = 4 << 20
	data, err := fsx.ReadRegularFollowingSafe(p, "config file", maxTokenConfigBytes)
	if err == nil {
		return string(data), true, nil
	}
	switch {
	case errors.Is(err, fsx.ErrTooLarge):
		return "", false, privacyErr(p, "file exceeds 4 MiB limit")
	case errors.Is(err, os.ErrNotExist):
		if _, lerr := os.Lstat(p); lerr == nil {
			return "", false, privacyErr(p, "broken symlink")
		}
		return "", false, nil
	case errors.Is(err, fsx.ErrNotRegular):
		return "", false, nil
	default:
		return "", false, privacyErr(p, fmt.Sprintf("fix or remove the file (%v)", err))
	}
}

func configDirs(home string, sameHome bool, getenv func(string) string) []string {
	primary := filepath.Join(home, ".config")
	dirs := []string{primary}
	if sameHome {
		if xdg := strings.TrimSpace(getenv("XDG_CONFIG_HOME")); xdg != "" && filepath.IsAbs(xdg) {
			cleaned := filepath.Clean(xdg)
			if fsx.EvalReal(cleaned) != fsx.EvalReal(primary) {
				dirs = append(dirs, cleaned)
			}
		}
	}
	return dirs
}

func collectDotConfigs(home, configPath string, allowEnvFallback, sameHome bool, getenv func(string) string) ([]config.LoadResult, error) {
	cfgDir := filepath.Join(home, ".config")
	defaultCfg := filepath.Join(cfgDir, "dot.yaml")
	type entry struct {
		path string
		req  bool
	}
	list := []entry{{path: defaultCfg, req: false}}
	cfgEntries, err := listDirSorted(cfgDir)
	if err != nil {
		return nil, err
	}
	for _, e := range cfgEntries {
		name := e.Name()
		if strings.HasPrefix(name, "dot.") && strings.HasSuffix(name, ".yaml") && len(name) > len("dot..yaml") {
			list = append(list, entry{path: filepath.Join(cfgDir, name), req: true})
		}
	}
	for _, dir := range configDirs(home, sameHome, getenv)[1:] {
		entries, err := listDirSorted(dir)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			name := e.Name()
			if name == "dot.yaml" || (strings.HasPrefix(name, "dot.") && strings.HasSuffix(name, ".yaml") && len(name) > len("dot..yaml")) {
				list = append(list, entry{path: filepath.Join(dir, name), req: true})
			}
		}
	}
	explicit := configPath
	if explicit == "" && allowEnvFallback && sameHome {
		explicit = getenv("DOT_CONFIG_PATH")
	}
	if explicit != "" {
		list = append(list, entry{path: fsx.ExpandPath(explicit, home), req: true})
	}
	reqByPath := make(map[string]bool)
	var order []string
	for _, e := range list {
		if _, seen := reqByPath[e.path]; !seen {
			order = append(order, e.path)
		}
		reqByPath[e.path] = reqByPath[e.path] || e.req
	}
	var out []config.LoadResult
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
			out = append(out, res)
		}
	}
	return out, nil
}

func resolveDomainPolicy(results []config.LoadResult) domainPolicy {
	var configured []string
	overridden := false
	for _, res := range results {
		if res.Overrides["privacy.allowed_email_domains"] {
			overridden = true
			configured = append(configured, res.Config.Privacy.AllowedEmailDomains...)
		}
	}
	if !overridden {
		return defaultDomainPolicy()
	}
	return newDomainPolicy(configured)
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

func addDomainLabels(host string, add func(string)) {
	if net.ParseIP(host) != nil {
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

func addEmailDomainTokens(text string, domains domainPolicy, add func(string)) {
	for _, hit := range findEmails(text) {
		if !domains.isAllowed(hit.domain) {
			add(hit.full)
			add(hit.domain)
			addDomainLabels(hit.domain, add)
		}
	}
}

func addHostTokens(rawURL string, domains domainPolicy, add func(string), source string) error {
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
	if host == "" || net.ParseIP(host) != nil || domains.isAllowed(host) {
		return nil
	}
	addDomainLabels(host, add)
	return nil
}

func extractDotTokens(results []config.LoadResult, add func(string)) {
	for _, res := range results {
		cfg := res.Config
		for _, s := range cfg.Pull.Directories {
			addPathTokens(s, add)
		}
		for _, s := range cfg.Trust.GitHubOwners {
			add(s)
		}
	}
}

func extractEnvTokens(domains domainPolicy, getenv func(string) string, add func(string)) {
	for _, key := range []string{
		"ANTIGRAVITY_CLOUD_PROJECT", "GOOGLE_CLOUD_PROJECT", "CLOUDSDK_CORE_PROJECT",
		"GWS_PROJECT", "GOOGLE_CLOUD_QUOTA_PROJECT", "CLOUDSDK_BILLING_QUOTA_PROJECT",
	} {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			add(v)
		}
	}
	if db := strings.TrimSpace(getenv("DATABRICKS_HOST")); db != "" {
		_ = addHostTokens(db, domains, add, "")
	}
}

func extractAgyTokens(home string, add func(string)) error {
	p := filepath.Join(home, ".gemini", "antigravity-cli", "settings.json")
	text, ok, err := readRegularText(p)
	if err != nil || !ok {
		return err
	}
	var data struct {
		GCP struct {
			Project string `json:"project"`
		} `json:"gcp"`
	}
	if err := json.Unmarshal([]byte(text), &data); err != nil {
		return privacyErr(p, fmt.Sprintf("fix or remove the file (%v)", err))
	}
	if data.GCP.Project != "" {
		add(data.GCP.Project)
	}
	return nil
}

func extractCloudTokens(home string, sameHome bool, domains domainPolicy, getenv func(string) string, add func(string)) error {
	gcloudBase := filepath.Join(home, ".config", "gcloud")
	if sameHome {
		if v := strings.TrimSpace(getenv("CLOUDSDK_CONFIG")); v != "" {
			gcloudBase = fsx.ExpandPath(v, home)
		}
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
			addEmailDomainTokens(m[1], domains, add)
		}
	}
	dbPath := filepath.Join(home, ".databrickscfg")
	dbText, ok, err := readRegularText(dbPath)
	if err != nil {
		return err
	}
	if ok {
		for _, m := range dbSectionRe.FindAllStringSubmatch(dbText, -1) {
			add(strings.TrimSpace(m[1]))
		}
		for _, m := range dbHostRe.FindAllStringSubmatch(dbText, -1) {
			if err := addHostTokens(m[1], domains, add, dbPath); err != nil {
				return err
			}
		}
	}
	if err := extractAWSTokens(home, sameHome, domains, getenv, add); err != nil {
		return err
	}
	if err := extractKubeTokens(home, sameHome, domains, getenv, add); err != nil {
		return err
	}
	return extractSSHTokens(home, domains, add)
}

func extractAWSTokens(home string, sameHome bool, domains domainPolicy, getenv func(string) string, add func(string)) error {
	awsPath := filepath.Join(home, ".aws", "config")
	if sameHome {
		if v := strings.TrimSpace(getenv("AWS_CONFIG_FILE")); v != "" {
			awsPath = fsx.ExpandPath(v, home)
		}
	}
	text, ok, err := readRegularText(awsPath)
	if err != nil || !ok {
		return err
	}
	for _, m := range awsSectionRe.FindAllStringSubmatch(text, -1) {
		add(strings.TrimSpace(m[1]))
	}
	for _, m := range awsSSOURLRe.FindAllStringSubmatch(text, -1) {
		if err := addHostTokens(m[1], domains, add, awsPath); err != nil {
			return err
		}
	}
	for _, m := range awsAccountRe.FindAllStringSubmatch(text, -1) {
		add(strings.TrimSpace(m[1]))
	}
	return nil
}

func extractKubeTokens(home string, sameHome bool, domains domainPolicy, getenv func(string) string, add func(string)) error {
	paths := []string{filepath.Join(home, ".kube", "config")}
	if sameHome {
		if v := strings.TrimSpace(getenv("KUBECONFIG")); v != "" {
			paths = nil
			for p := range strings.SplitSeq(v, string(os.PathListSeparator)) {
				if trimmed := strings.TrimSpace(p); trimmed != "" {
					paths = append(paths, fsx.ExpandPath(trimmed, home))
				}
			}
		}
	}
	for _, p := range paths {
		text, ok, err := readRegularText(p)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		root, exists, err := yamlx.DecodeSingleDocument([]byte(text), p)
		if err != nil {
			return privacyErr(p, fmt.Sprintf("fix or remove the file (%v)", err))
		}
		if !exists || root.Kind != yaml.MappingNode {
			continue
		}
		if err := extractKubeYAMLNode(root, domains, add, p); err != nil {
			return err
		}
	}
	return nil
}

func yamlMapLookup(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

func extractKubeYAMLNode(root *yaml.Node, domains domainPolicy, add func(string), p string) error {
	if clusters := yamlMapLookup(root, "clusters"); clusters != nil && clusters.Kind == yaml.SequenceNode {
		for _, item := range clusters.Content {
			if n := yamlMapLookup(item, "name"); n != nil && n.Kind == yaml.ScalarNode {
				add(n.Value)
			}
			if cl := yamlMapLookup(item, "cluster"); cl != nil {
				if srv := yamlMapLookup(cl, "server"); srv != nil && srv.Kind == yaml.ScalarNode && srv.Value != "" {
					if err := addHostTokens(srv.Value, domains, add, p); err != nil {
						return err
					}
				}
			}
		}
	}
	if contexts := yamlMapLookup(root, "contexts"); contexts != nil && contexts.Kind == yaml.SequenceNode {
		for _, item := range contexts.Content {
			if n := yamlMapLookup(item, "name"); n != nil && n.Kind == yaml.ScalarNode {
				add(n.Value)
			}
		}
	}
	return nil
}

func extractSSHTokens(home string, domains domainPolicy, add func(string)) error {
	p := filepath.Join(home, ".ssh", "config")
	text, ok, err := readRegularText(p)
	if err != nil || !ok {
		return err
	}
	for _, m := range sshHostRe.FindAllStringSubmatch(text, -1) {
		for tok := range strings.FieldsSeq(m[1]) {
			if strings.HasPrefix(tok, "#") {
				break
			}
			if strings.ContainsAny(tok, "*?!=") || net.ParseIP(tok) != nil || domains.isAllowed(tok) {
				continue
			}
			add(tok)
		}
	}
	for _, m := range sshHostNameRe.FindAllStringSubmatch(text, -1) {
		host := strings.TrimSpace(m[1])
		if host == "" || strings.Contains(host, "%") {
			continue
		}
		_ = addHostTokens(host, domains, add, "")
	}
	return nil
}

func extractGitAndConfigTokens(home string, sameHome bool, domains domainPolicy, getenv func(string) string, add func(string)) error {
	var gitPaths []string
	for _, cfgDir := range configDirs(home, sameHome, getenv) {
		cfgEntries, err := listDirSorted(cfgDir)
		if err != nil {
			return err
		}
		for _, e := range cfgEntries {
			name := e.Name()
			if after, ok := strings.CutPrefix(name, "gws-"); ok {
				add(after)
			} else if rest, ok := strings.CutPrefix(name, "dot."); ok {
				if profile, ok := strings.CutSuffix(rest, ".yaml"); ok && profile != "" {
					add(profile)
				}
			}
		}
		gitDir := filepath.Join(cfgDir, "git")
		gitEntries, err := listDirSorted(gitDir)
		if err != nil {
			return err
		}
		for _, e := range gitEntries {
			if _, skip := skipGitFiles[e.Name()]; !skip {
				gitPaths = append(gitPaths, filepath.Join(gitDir, e.Name()))
			}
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
		addEmailDomainTokens(text, domains, add)
		for _, m := range gitUserRe.FindAllStringSubmatch(text, -1) {
			add(strings.Trim(strings.TrimSpace(m[1]), `"'`))
		}
	}
	return nil
}

func loadWorkstationPolicy(home string, includeHostname bool, configPath string, allowEnvFallback bool, getenv func(string) string) ([]string, domainPolicy, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	sameHome := fsx.IsRealHome(home)
	results, err := collectDotConfigs(home, configPath, allowEnvFallback, sameHome, getenv)
	if err != nil {
		return nil, domainPolicy{}, err
	}
	domains := resolveDomainPolicy(results)
	safe := allowedWorkstationTokens(results)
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
	extractDotTokens(results, add)
	if sameHome {
		extractEnvTokens(domains, getenv, add)
	}
	if err := extractAgyTokens(home, add); err != nil {
		return nil, domainPolicy{}, err
	}
	if err := extractCloudTokens(home, sameHome, domains, getenv, add); err != nil {
		return nil, domainPolicy{}, err
	}
	if err := extractGitAndConfigTokens(home, sameHome, domains, getenv, add); err != nil {
		return nil, domainPolicy{}, err
	}
	if includeHostname {
		extractHostnameTokens(add)
	}
	for _, res := range results {
		for _, tok := range res.Config.Privacy.DenyTokens {
			if cleaned := strings.ToLower(strings.TrimSpace(tok)); cleaned != "" {
				seen[cleaned] = struct{}{}
			}
		}
	}
	return sortTokensByLengthDesc(seen), domains, nil
}

func allowedWorkstationTokens(results []config.LoadResult) map[string]struct{} {
	safe := maps.Clone(safeHostTokens)
	for _, res := range results {
		for _, tok := range res.Config.Privacy.AllowedTokens {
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
	addDomainLabels(host, add)
}

func sortTokensByLengthDesc(seen map[string]struct{}) []string {
	return slices.SortedFunc(maps.Keys(seen), compareTokenDesc)
}
