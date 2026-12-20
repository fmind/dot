package runner

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	credentialURLRe = regexp.MustCompile(`(?i)\b([a-z][a-z0-9+.-]*://)[^/\s@]+@`)
	prefixedTokenRe = regexp.MustCompile(
		`(?:\b(?:gh[opsur]_|github_pat_|glpat-|sk-|xai-|pypi-|hf_|npm_)[A-Za-z0-9_+/=-]{20,}` +
			`|\bxox[abprs]-[A-Za-z0-9_+/=-]{10,}|\bAIza[A-Za-z0-9_+/=-]{35,}|\bya29\.[A-Za-z0-9._-]{20,}` +
			`|\b(?:AKIA|ASIA)[0-9A-Z]{16}\b` +
			`|\beyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]+)`,
	)
	refreshTokenRe = regexp.MustCompile(`1//0[A-Za-z0-9_+/=-]{20,}`)
	pathRe         = regexp.MustCompile(`[~/][^\s'"]*`)
)

func isAlphaNum(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

func isTokenChar(b byte) bool {
	return isAlphaNum(b) || b == '_' || b == '+' || b == '/' || b == '=' || b == '-'
}

func isHex40(s string) bool {
	if len(s) != 40 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func isUpperSnake(s string) bool {
	if len(s) == 0 || s[0] < 'A' || s[0] > 'Z' {
		return false
	}
	hasUnderscore := false
	for i := 1; i < len(s); i++ {
		c := s[i]
		if c == '_' {
			hasUnderscore = true
			continue
		}
		if (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
			return false
		}
	}
	return hasUnderscore
}

func isOpaqueToken(s string) bool {
	if len(s) < 32 || isHex40(s) || isUpperSnake(s) {
		return false
	}
	hasAlpha, hasDigitOrSym := false, false
	for i := range len(s) {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			hasAlpha = true
		} else if (c >= '0' && c <= '9') || c == '+' || c == '/' || c == '=' {
			hasDigitOrSym = true
		}
	}
	return hasAlpha && hasDigitOrSym
}

func redactRefreshTokens(s string) string {
	var out strings.Builder
	pos := 0
	for {
		idx := refreshTokenRe.FindStringIndex(s[pos:])
		if idx == nil {
			out.WriteString(s[pos:])
			break
		}
		start, end := pos+idx[0], pos+idx[1]
		if start > 0 && isAlphaNum(s[start-1]) {
			out.WriteString(s[pos:end])
		} else {
			out.WriteString(s[pos:start])
			out.WriteString("<redacted>")
		}
		pos = end
	}
	return out.String()
}

func redactOpaqueTokens(s string) string {
	s = prefixedTokenRe.ReplaceAllString(s, "<redacted>")
	s = redactRefreshTokens(s)
	var out strings.Builder
	i := 0
	for i < len(s) {
		if !isTokenChar(s[i]) {
			out.WriteByte(s[i])
			i++
			continue
		}
		j := i
		for j < len(s) && isTokenChar(s[j]) {
			j++
		}
		seg := s[i:j]
		if isOpaqueToken(seg) {
			out.WriteString("<redacted>")
		} else {
			out.WriteString(seg)
		}
		i = j
	}
	return out.String()
}

func isPathTokenSegment(seg string) bool {
	if len(seg) < 20 {
		return false
	}
	hasUpper, hasLower, hasDigit := false, false, false
	for i := range len(seg) {
		c := seg[i]
		switch {
		case c >= 'A' && c <= 'Z':
			hasUpper = true
		case c >= 'a' && c <= 'z':
			hasLower = true
		case c >= '0' && c <= '9':
			hasDigit = true
		case c == '_' || c == '+' || c == '=' || c == '-':
		default:
			return false
		}
	}
	return hasUpper && hasLower && hasDigit
}

func redactPath(p string) string {
	p = prefixedTokenRe.ReplaceAllString(p, "<redacted>")
	p = redactRefreshTokens(p)
	parts := strings.Split(p, "/")
	for i, part := range parts {
		trimmed := strings.TrimRight(part, ":.,;)")
		suffix := part[len(trimmed):]
		if isPathTokenSegment(trimmed) {
			parts[i] = "<redacted>" + suffix
		}
	}
	return strings.Join(parts, "/")
}

func isPathStartBoundary(prev byte) bool {
	return prev == ' ' || prev == '\t' || prev == '\'' || prev == '"' || prev == '(' || prev == '='
}

func redact(text string) string {
	var out strings.Builder
	pos := 0
	for _, loc := range pathRe.FindAllStringIndex(text, -1) {
		start, end := loc[0], loc[1]
		if start > 0 && !isPathStartBoundary(text[start-1]) {
			continue
		}
		if start < pos {
			continue
		}
		out.WriteString(redactOpaqueTokens(text[pos:start]))
		out.WriteString(redactPath(text[start:end]))
		pos = end
	}
	out.WriteString(redactOpaqueTokens(text[pos:]))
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
	var clean strings.Builder
	for _, r := range first {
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
