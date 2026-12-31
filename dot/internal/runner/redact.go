package runner

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	ansiRe          = regexp.MustCompile(`\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b\[[0-?]*[\x20-\x2f]*[\x40-\x7e]`)
	pemRe           = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----[\s\S]*`)
	bearerRe        = regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]+`)
	credentialURLRe = regexp.MustCompile(`(?i)\b([a-z][a-z0-9+.-]*://)[^/\s?#]+@`)
	prefixedTokenRe = regexp.MustCompile(
		`(^|[^A-Za-z0-9])(?:(?:gh[opsur]_|github_pat_|glpat-|sk-|xai-|pypi-|hf_|npm_)[A-Za-z0-9_+/=-]{20,}` +
			`|AIza[A-Za-z0-9_+/=-]{35,}|ya29\.[A-Za-z0-9._-]{20,}|(?:AKIA|ASIA)[0-9A-Z]{16}\b)`,
	)
)

// RedactText masks credential URLs, Bearer/Basic tokens, prefixed tokens, and private key blocks in diagnostics.
func RedactText(text string) string {
	if text == "" {
		return ""
	}
	s := text
	if strings.Contains(s, "-----BEGIN ") {
		s = pemRe.ReplaceAllString(s, "<redacted>")
	}
	if strings.Contains(s, "://") && strings.IndexByte(s, '@') >= 0 {
		s = credentialURLRe.ReplaceAllString(s, "${1}<redacted>@")
	}
	if strings.IndexByte(s, ' ') >= 0 || strings.IndexByte(s, '\t') >= 0 {
		s = bearerRe.ReplaceAllString(s, "${1} <redacted>")
	}
	return prefixedTokenRe.ReplaceAllString(s, "${1}<redacted>")
}

func stripANSIAndControls(text string) string {
	stripped := ansiRe.ReplaceAllString(text, "")
	var clean strings.Builder
	clean.Grow(len(stripped))
	for _, r := range stripped {
		if unicode.IsPrint(r) {
			clean.WriteRune(r)
		}
	}
	return clean.String()
}

// DiagnosticLine returns the first non-empty line stripped of control chars, redacted, and clamped to limit runes.
func DiagnosticLine(text string, limit int) string {
	if limit <= 0 {
		limit = 160
	}
	first := ""
	for line := range strings.SplitSeq(text, "\n") {
		if s := strings.TrimSpace(stripANSIAndControls(line)); s != "" {
			first = s
			break
		}
	}
	redacted := RedactText(first)
	if utf8.RuneCountInString(redacted) <= limit {
		return redacted
	}
	runes := []rune(redacted)
	return strings.TrimRightFunc(string(runes[:limit-1]), unicode.IsSpace) + "…"
}
