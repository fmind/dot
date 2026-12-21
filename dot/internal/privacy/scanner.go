package privacy

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	emailHint = "use fmind.dev, fmind.ai, or RFC 2606 domains (@example.com, @example.test)"
	sshHint   = "may name a machine or account; use an approved email such as git-signing@fmind.dev"
	hostHint  = "from untracked host config; remove it, or list an already-public name under privacy.allowed_tokens in ~/.config/dot.yaml"
)

var sshKeyCommentRe = regexp.MustCompile(`(?:ssh-(?:ed25519|rsa|dss)|ecdsa-sha2-nistp\d+|sk-(?:ssh-ed25519|ecdsa-sha2-nistp256)@openssh\.com)[ \t]+AAAA[A-Za-z0-9+/]*=*[ \t]+([^\s"'\\]+)`)

type emailHit struct {
	full   string
	domain string
}

func isEmailLocalChar(b byte) bool {
	return isASCIIAlphaNum(b) || b == '.' || b == '_' || b == '%' || b == '+' || b == '-'
}

func isEmailLeftBad(b byte) bool {
	return isEmailLocalChar(b) || b == '\\'
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isASCIIDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func isASCIIAlphaNum(b byte) bool {
	return isASCIIAlpha(b) || isASCIIDigit(b)
}

func isDomainChar(b byte) bool {
	return isASCIIAlphaNum(b) || b == '-'
}

// findEmails performs a linear RE2-free scan matching Python's EMAIL_PATTERN boundary rules.
func findEmails(text string) []emailHit {
	var hits []emailHit
	for at := range len(text) {
		if text[at] != '@' {
			continue
		}
		if hit, ok := matchEmailAt(text, at); ok {
			hits = append(hits, hit)
		}
	}
	return hits
}

func isEscapedWhitespace(text string, idx int) bool {
	return idx >= 2 && text[idx-2] == '\\' && (text[idx-1] == 'n' || text[idx-1] == 'r' || text[idx-1] == 't')
}

func matchEmailAt(text string, at int) (emailHit, bool) {
	n := len(text)
	// Walk backward for local-part, stopping right after escaped \n, \r, or \t.
	l := at
	for l > 0 && isEmailLocalChar(text[l-1]) {
		if isEscapedWhitespace(text, l) {
			break
		}
		l--
	}
	if l == at {
		return emailHit{}, false
	}
	// Left boundary check: allow escaped \n, \r, \t immediately before local part.
	if l > 0 && isEmailLeftBad(text[l-1]) && !isEscapedWhitespace(text, l) {
		return emailHit{}, false
	}
	// Walk forward for domain labels ending in .[A-Za-z]{2,}, then backtrack across trailing punctuation.
	r := at + 1
	if r >= n || !isDomainChar(text[r]) {
		return emailHit{}, false
	}
	for r < n && (isDomainChar(text[r]) || text[r] == '.') {
		r++
	}
	for end := r; end > at+1; end-- {
		if end < n && (isASCIIAlphaNum(text[end]) || text[end] == '_') {
			continue
		}
		dom := text[at+1 : end]
		if validEmailDomainShape(dom) {
			return emailHit{full: text[l:end], domain: dom}, true
		}
	}
	return emailHit{}, false
}

func validEmailDomainShape(dom string) bool {
	if dom == "" || strings.HasPrefix(dom, ".") || strings.HasSuffix(dom, ".") {
		return false
	}
	labels := strings.Split(dom, ".")
	if len(labels) < 2 {
		return false
	}
	for _, label := range labels {
		if label == "" {
			return false
		}
		for i := range len(label) {
			if !isDomainChar(label[i]) {
				return false
			}
		}
	}
	tld := labels[len(labels)-1]
	if len(tld) < 2 {
		return false
	}
	for i := range len(tld) {
		if !isASCIIAlpha(tld[i]) {
			return false
		}
	}
	return true
}

// foldWithOffsets lowercases text while tracking each folded byte's source rune span in text.
func foldWithOffsets(text string) (folded string, starts, ends []int) {
	var b strings.Builder
	b.Grow(len(text))
	starts = make([]int, 0, len(text))
	ends = make([]int, 0, len(text))
	for idx, r := range text {
		rEnd := idx + len(string(r))
		low := strings.ToLower(string(r))
		for range len(low) {
			starts = append(starts, idx)
			ends = append(ends, rEnd)
		}
		b.WriteString(low)
	}
	return b.String(), starts, ends
}

// findTokens performs a linear case-insensitive boundary match for tokens (sorted longest first).
func findTokens(text string, tokens []string) []string {
	if len(tokens) == 0 || text == "" {
		return nil
	}
	low, starts, ends := foldWithOffsets(text)
	seen := make(map[string]struct{})
	var found []string
	// Index matched spans to avoid emitting shorter substrings of an already-matched span.
	for i := 0; i < len(low); {
		if i > 0 && isASCIIAlphaNum(low[i-1]) {
			i++
			continue
		}
		matched := ""
		for _, tok := range tokens {
			if i+len(tok) > len(low) {
				continue
			}
			if !strings.HasPrefix(low[i:], tok) {
				continue
			}
			if i+len(tok) < len(low) && isASCIIAlphaNum(low[i+len(tok)]) {
				continue
			}
			matched = tok
			break
		}
		if matched != "" {
			orig := text[starts[i]:ends[i+len(matched)-1]]
			if _, ok := seen[orig]; !ok {
				seen[orig] = struct{}{}
				found = append(found, orig)
			}
			i += len(matched)
			continue
		}
		i++
	}
	return found
}

// ScanPathLabel scans a file path or symlink target for unapproved email domains and local tokens.
func ScanPathLabel(rel, label string, tokens []string, kind string) []string {
	var findings []string
	for _, hit := range findEmails(label) {
		if !IsAllowedEmailDomain(hit.domain) {
			findings = append(findings, fmt.Sprintf("%s: unapproved email domain %q in %s %q; %s", rel, hit.domain, kind, label, emailHint))
		}
	}
	for _, tok := range findTokens(label, tokens) {
		findings = append(findings, fmt.Sprintf("%s: %s contains local workstation identifier %q %s", rel, kind, tok, hostHint))
	}
	return findings
}

// ScanText scans text content for unapproved emails, SSH key comments, and local identifiers.
func ScanText(rel, text string, tokens []string) []string {
	var findings []string
	for _, hit := range findEmails(text) {
		if !IsAllowedEmailDomain(hit.domain) {
			findings = append(findings, fmt.Sprintf("%s: unapproved email domain %q in %q; %s", rel, hit.domain, hit.full, emailHint))
		}
	}
	for _, m := range sshKeyCommentRe.FindAllStringSubmatch(text, -1) {
		comment := m[1]
		at := strings.LastIndexByte(comment, '@')
		if at <= 0 || !IsAllowedEmailDomain(comment[at+1:]) {
			findings = append(findings, fmt.Sprintf("%s: SSH key comment %q %s", rel, comment, sshHint))
		}
	}
	for _, tok := range findTokens(text, tokens) {
		findings = append(findings, fmt.Sprintf("%s: contains local workstation identifier %q %s", rel, tok, hostHint))
	}
	return findings
}

// ScanBlobBytes skips binary blobs (NUL in first 8 KiB or invalid UTF-8) and scans UTF-8 bytes.
func ScanBlobBytes(rel string, raw []byte, tokens []string) []string {
	head := raw
	if len(head) > 8192 {
		head = head[:8192]
	}
	if bytes.IndexByte(head, 0) >= 0 {
		return nil
	}
	if !utf8.Valid(raw) {
		return nil
	}
	return ScanText(rel, string(raw), tokens)
}
