package privacy

import (
	"errors"
	"fmt"
	"maps"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/fsx"
)

var (
	domainLabelRe = regexp.MustCompile(`^[a-z0-9-]+(?:\.[a-z0-9-]+)*$`)

	builtinAllowedEmailDoms = map[string]struct{}{
		"example.com": {}, "example.edu": {}, "example.iam": {}, "example.iam.gserviceaccount.com": {},
		"example.net": {}, "example.org": {},
		"github.com": {}, "system.gserviceaccount.com": {}, "users.noreply.github.com": {},
	}
	builtinAllowedEmailSuffixes = []string{
		".example", ".example.com", ".example.edu", ".example.net",
		".example.org", ".invalid", ".localhost", ".test",
	}
	genericHostTokens = map[string]struct{}{
		"darwin": {}, "debian": {}, "desktop": {}, "linux": {}, "local": {},
		"localdomain": {}, "localhost": {}, "macbook": {}, "macos": {},
		"runner": {}, "ubuntu": {}, "workstation": {},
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

func extractGitEmailTokens(home string, domains domainPolicy, add func(string)) error {
	gitDir := filepath.Join(home, ".config", "git")
	var gitPaths []string
	entries, err := os.ReadDir(gitDir)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return privacyErr(gitDir, fmt.Sprintf("fix permissions (%v)", err))
		}
	} else {
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "config.") {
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
		if ok {
			addEmailDomainTokens(text, domains, add)
		}
	}
	return nil
}

func loadWorkstationPolicy(home string, includeHostname bool, cfg config.Config) ([]string, domainPolicy, error) {
	domains := newDomainPolicy(cfg.Privacy.AllowedEmailDomains)
	safe := maps.Clone(genericHostTokens)
	for _, tok := range cfg.Privacy.AllowedTokens {
		safe[strings.ToLower(strings.TrimSpace(tok))] = struct{}{}
	}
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
	if err := extractGitEmailTokens(home, domains, add); err != nil {
		return nil, domainPolicy{}, err
	}
	if includeHostname {
		if host, err := os.Hostname(); err == nil {
			addDomainLabels(host, add)
		}
	}
	for _, tok := range cfg.Privacy.DenyTokens {
		if cleaned := strings.ToLower(strings.TrimSpace(tok)); cleaned != "" {
			seen[cleaned] = struct{}{}
		}
	}
	return slices.SortedFunc(maps.Keys(seen), compareTokenDesc), domains, nil
}
