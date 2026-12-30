package privacy

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

const (
	sshHint  = "may name a machine or account; use an approved email such as git-signing@fmind.dev"
	hostHint = "from untracked host config; remove it, or list an already-public name under privacy.allowed_tokens in ~/.config/dot.yaml"
)

var (
	emailRe         = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`)
	sshKeyCommentRe = regexp.MustCompile(`(?:ssh-(?:ed25519|rsa|dss)|ecdsa-sha2-nistp\d+|sk-(?:ssh-ed25519|ecdsa-sha2-nistp256)@openssh\.com)[ \t]+AAAA[A-Za-z0-9+/]*=*[ \t]+([^\s"'\\]+)`)
)

type emailHit struct {
	full   string
	domain string
}

func isASCIIAlphaNum(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

func isEmailLocalChar(b byte) bool {
	return isASCIIAlphaNum(b) || b == '.' || b == '_' || b == '%' || b == '+' || b == '-'
}

func hasOddBackslashes(text string, end int) bool {
	count := 0
	for i := end - 1; i >= 0 && text[i] == '\\'; i-- {
		count++
	}
	return count%2 == 1
}

func isEscapedWhitespace(text string, idx int) bool {
	if idx >= 2 && (text[idx-1] == 'n' || text[idx-1] == 'r' || text[idx-1] == 't') && hasOddBackslashes(text, idx-1) {
		return true
	}
	if strings.HasSuffix(text[:idx], `\x20`) && hasOddBackslashes(text, idx-3) {
		return true
	}
	return strings.HasSuffix(text[:idx], `\u0020`) && hasOddBackslashes(text, idx-5)
}

func isBlockedEmailPrefix(text string, start int) bool {
	if start == 0 || isEscapedWhitespace(text, start) {
		return false
	}
	prev := text[start-1]
	if isEmailLocalChar(prev) {
		return true
	}
	return prev == '\\' && hasOddBackslashes(text, start)
}

func findEmails(text string) []emailHit {
	if strings.IndexByte(text, '@') < 0 {
		return nil
	}
	var hits []emailHit
	for _, loc := range emailRe.FindAllStringIndex(text, -1) {
		start, end := loc[0], loc[1]
		// Trim past escaped whitespace prefixes like "mail\\nalice@example.com" or "\\x20alice@example.com".
		for i := start; i < end; i++ {
			if text[i] == '@' {
				break
			}
			if isEscapedWhitespace(text, i+1) {
				start = i + 1
			}
		}
		if isBlockedEmailPrefix(text, start) {
			continue
		}
		if end < len(text) && (isASCIIAlphaNum(text[end]) || text[end] == '_') {
			continue
		}
		full := text[start:end]
		local, dom, ok := strings.Cut(full, "@")
		if ok && local != "" && dom != "" {
			hits = append(hits, emailHit{full: full, domain: dom})
		}
	}
	return hits
}

type tokenMatcher struct {
	anyRe   *regexp.Regexp
	res     []*regexp.Regexp
	domains domainPolicy
}

func compareTokenDesc(a, b string) int {
	return cmp.Or(cmp.Compare(len(b), len(a)), cmp.Compare(a, b))
}

func compileTokens(tokens []string) tokenMatcher {
	return compileTokensWithDomains(tokens, defaultDomainPolicy())
}

func compileTokensWithDomains(tokens []string, domains domainPolicy) tokenMatcher {
	if len(tokens) == 0 {
		return tokenMatcher{domains: domains}
	}
	sorted := slices.Clone(tokens)
	slices.SortFunc(sorted, compareTokenDesc)
	sorted = slices.Compact(sorted)
	res := make([]*regexp.Regexp, 0, len(sorted))
	quoted := make([]string, 0, len(sorted))
	for _, tok := range sorted {
		if tok != "" {
			q := regexp.QuoteMeta(tok)
			quoted = append(quoted, q)
			res = append(res, regexp.MustCompile(`(?i)`+q))
		}
	}
	if len(res) == 0 {
		return tokenMatcher{domains: domains}
	}
	return tokenMatcher{
		anyRe:   regexp.MustCompile(`(?i)(?:^|[^A-Za-z0-9])(?:` + strings.Join(quoted, "|") + `)(?:$|[^A-Za-z0-9])`),
		res:     res,
		domains: domains,
	}
}

func isSpanCovered(covered [][2]int, start, end int) bool {
	for _, c := range covered {
		if start >= c[0] && end <= c[1] {
			return true
		}
	}
	return false
}

func (m tokenMatcher) find(text string) []string {
	if len(m.res) == 0 || text == "" || !m.anyRe.MatchString(text) {
		return nil
	}
	seen := make(map[string]struct{})
	var covered [][2]int
	var found []string
	for _, re := range m.res {
		for _, loc := range re.FindAllStringIndex(text, -1) {
			start, end := loc[0], loc[1]
			if start > 0 && isASCIIAlphaNum(text[start-1]) {
				continue
			}
			if end < len(text) && isASCIIAlphaNum(text[end]) {
				continue
			}
			if isSpanCovered(covered, start, end) {
				continue
			}
			covered = append(covered, [2]int{start, end})
			orig := text[start:end]
			if _, ok := seen[orig]; !ok {
				seen[orig] = struct{}{}
				found = append(found, orig)
			}
		}
	}
	return found
}

func scanPathLabel(rel, label string, matcher tokenMatcher, kind string) []string {
	var findings []string
	for _, hit := range findEmails(label) {
		if !matcher.domains.isAllowed(hit.domain) {
			findings = append(findings, fmt.Sprintf("%s: unapproved email domain %q in %s %q; %s", rel, hit.domain, kind, label, matcher.domains.hint))
		}
	}
	for _, tok := range matcher.find(label) {
		findings = append(findings, fmt.Sprintf("%s: %s contains local workstation identifier %q %s", rel, kind, tok, hostHint))
	}
	return findings
}

func scanTextWith(rel, text string, matcher tokenMatcher) []string {
	var findings []string
	for _, hit := range findEmails(text) {
		if !matcher.domains.isAllowed(hit.domain) {
			findings = append(findings, fmt.Sprintf("%s: unapproved email domain %q in %q; %s", rel, hit.domain, hit.full, matcher.domains.hint))
		}
	}
	if strings.Contains(text, "AAAA") {
		for _, m := range sshKeyCommentRe.FindAllStringSubmatch(text, -1) {
			comment := m[1]
			local, dom, ok := strings.CutLast(comment, "@")
			if !ok || local == "" || !matcher.domains.isAllowed(dom) {
				findings = append(findings, fmt.Sprintf("%s: SSH key comment %q %s", rel, comment, sshHint))
			}
		}
	}
	for _, tok := range matcher.find(text) {
		findings = append(findings, fmt.Sprintf("%s: contains local workstation identifier %q %s", rel, tok, hostHint))
	}
	return findings
}

func scanBlobString(rel, raw string, matcher tokenMatcher) []string {
	head := raw
	if len(head) > 8192 {
		head = head[:8192]
	}
	if strings.IndexByte(head, 0) >= 0 {
		return nil
	}
	return scanTextWith(rel, strings.ToValidUTF8(raw, "\uFFFD"), matcher)
}
