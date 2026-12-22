package runner

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	ansiRe          = regexp.MustCompile(`\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b\[[0-?]*[\x20-\x2f]*[\x40-\x7e]`)
	credentialURLRe = regexp.MustCompile(`(?i)\b([a-z][a-z0-9+.-]*://)[^/\s?#]+@`)
	prefixedTokenRe = regexp.MustCompile(
		`(?:\b(?:gh[opsur]_|github_pat_|glpat-|sk-|xai-|pypi-|hf_|npm_)[A-Za-z0-9_+/=-]{20,}` +
			`|\bxox[abprs]-[A-Za-z0-9_+/=-]{10,}|\bAIza[A-Za-z0-9_+/=-]{35,}|\bya29\.[A-Za-z0-9._-]{20,}` +
			`|\b(?:AKIA|ASIA)[0-9A-Z]{16}\b` +
			`|\beyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]+` +
			`|(?:\A|[^A-Za-z0-9])1//0[A-Za-z0-9_+/=-]{20,})`,
	)
	hex40Re      = regexp.MustCompile(`^[0-9a-f]{40}$`)
	upperSnakeRe = regexp.MustCompile(`^[A-Z][A-Z0-9]*_[A-Z0-9_]*$`)
	tokenSpanRe  = regexp.MustCompile(`[A-Za-z0-9_+/=-]{20,}`)
	pathSegRe    = regexp.MustCompile(`(?:^|[ \t'"(=])([~/][^\s'"]*)`)
)

func hasClasses(s string, needUpperLower bool) bool {
	var upper, lower, digit, sym bool
	for i := range len(s) {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z':
			upper = true
		case c >= 'a' && c <= 'z':
			lower = true
		case c >= '0' && c <= '9':
			digit = true
		case c == '+' || c == '=' || c == '/':
			sym = true
		}
	}
	if needUpperLower {
		return upper && lower && (digit || sym)
	}
	return (upper || lower) && (digit || sym)
}

func isSecretSegment(seg string, minLen int, needUpperLower bool) bool {
	return len(seg) >= minLen && !hex40Re.MatchString(seg) && !upperSnakeRe.MatchString(seg) && hasClasses(seg, needUpperLower)
}

func redactPrefixed(s string) string {
	return prefixedTokenRe.ReplaceAllStringFunc(s, func(m string) string {
		if idx := strings.Index(m, "1//0"); idx > 0 {
			return m[:idx] + "<redacted>"
		}
		return "<redacted>"
	})
}

var commonPathPrefixRe = regexp.MustCompile(`^(?:/(?:home|Users|usr|var|tmp|etc|opt|private|proc|sys|dev|run|bin|lib)/|~/)`)

func redactPathLike(p string) string {
	p = redactPrefixed(p)
	trimmed := strings.TrimRight(p, ":.,;)")
	suffix := p[len(trimmed):]
	bare := strings.TrimLeft(trimmed, "/")
	if !commonPathPrefixRe.MatchString(trimmed) && isSecretSegment(bare, 32, true) && !strings.Contains(bare, ".") {
		return "<redacted>" + suffix
	}
	parts := strings.Split(p, "/")
	for i, part := range parts {
		t := strings.TrimRight(part, ":.,;)")
		if isSecretSegment(t, 20, true) {
			parts[i] = "<redacted>" + part[len(t):]
		}
	}
	return strings.Join(parts, "/")
}

func redactOpaque(s string) string {
	s = redactPrefixed(s)
	return tokenSpanRe.ReplaceAllStringFunc(s, func(seg string) string {
		if isSecretSegment(seg, 32, false) {
			return "<redacted>"
		}
		return seg
	})
}

func redact(text string) string {
	var out strings.Builder
	pos := 0
	for _, m := range pathSegRe.FindAllStringSubmatchIndex(text, -1) {
		pStart, pEnd := m[2], m[3]
		if pStart < pos {
			continue
		}
		out.WriteString(redactOpaque(text[pos:pStart]))
		out.WriteString(redactPathLike(text[pStart:pEnd]))
		pos = pEnd
	}
	out.WriteString(redactOpaque(text[pos:]))
	return out.String()
}

// DiagnosticLine returns the first non-empty line stripped of control chars, redacted, and clamped to limit runes.
func DiagnosticLine(text string, limit int) string {
	if limit <= 0 {
		limit = 160
	}
	first := ""
	for line := range strings.SplitSeq(text, "\n") {
		if s := strings.TrimSpace(line); s != "" {
			first = s
			break
		}
	}
	stripped := ansiRe.ReplaceAllString(first, "")
	var clean strings.Builder
	for _, r := range stripped {
		if unicode.IsPrint(r) {
			clean.WriteRune(r)
		}
	}
	redacted := redact(credentialURLRe.ReplaceAllString(clean.String(), "${1}<redacted>@"))
	if utf8.RuneCountInString(redacted) <= limit {
		return redacted
	}
	runes := []rune(redacted)
	return strings.TrimRightFunc(string(runes[:limit-1]), unicode.IsSpace) + "…"
}
