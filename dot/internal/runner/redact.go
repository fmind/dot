package runner

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	ansiRe          = regexp.MustCompile(`\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b\[[0-?]*[\x20-\x2f]*[\x40-\x7e]`)
	pemBlockRe      = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----[\s\S]*?-----END [A-Z0-9 ]*PRIVATE KEY-----`)
	pemTruncRe      = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----[^"]*`)
	jsonKVSecretRe  = regexp.MustCompile(`(?i)("(?:(?:[a-z0-9]+_)*(?:access_token|refresh_token|id_token|token|client_secret|secret|password|passwd|passphrase|api_key|apikey|x-api-key|x-goog-api-key|private_key|authorization|proxy[-_]authorization|cookie|set-cookie))"\s*:\s*")((?:\\.|[^"\\\r\n])*)(")`)
	headerSecretRe  = regexp.MustCompile(`(?im)(^|[^A-Za-z0-9_"'])((?:[a-z0-9]+_)*(?:authorization|proxy[-_]authorization|cookie|set-cookie|x-api-key|x-goog-api-key|x-auth-token))(\s*:\s*)([^\r\n]+)`)
	bearerRe        = regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]+`)
	credentialURLRe = regexp.MustCompile(`(?i)\b([a-z][a-z0-9+.-]*://)[^/\s?#]+@`)
	tokenKVRe       = regexp.MustCompile(`(?i)(^|[^A-Za-z0-9])((?:[a-z0-9]+_)*(?:access_token|refresh_token|id_token|token|client_secret|secret|password|passwd|passphrase|api_key|apikey|x-api-key|x-goog-api-key|private_key|authorization|proxy[-_]authorization|cookie|set-cookie))((?:\\*["'])?\s*[:=]\s*(?:\\*["'])?)(?:\\+[^"'\\\s]|[^\s"',;&}\\])*[^\s"',;&}\\:]`)
	queryKeyRe      = regexp.MustCompile(`(?i)([?&])(key=)([^\s"'&#]+)`)
	prefixedTokenRe = regexp.MustCompile(
		`(^|[^A-Za-z0-9])(?:(?:gh[opsur]_|github_pat_|glpat-|sk-|xai-|pypi-|hf_|npm_)[A-Za-z0-9_+/=-]{20,}` +
			`|xox[abprs]-[A-Za-z0-9_+/=-]{10,}|AIza[A-Za-z0-9_+/=-]{35,}|ya29\.[A-Za-z0-9._-]{20,}` +
			`|(?:AKIA|ASIA)[0-9A-Z]{16}\b` +
			`|eyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]+` +
			`|1//0[A-Za-z0-9_+/=-]{20,})`,
	)
	hex40Re      = regexp.MustCompile(`^[0-9a-f]{40}$`)
	hex64Re      = regexp.MustCompile(`^[0-9a-f]{64}$`)
	uuidRe       = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	upperSnakeRe = regexp.MustCompile(`^[A-Z][A-Z0-9]*_[A-Z0-9_]*$`)
	tokenSpanRe  = regexp.MustCompile(`[A-Za-z0-9_+/=-]{20,}`)
	pathSegRe    = regexp.MustCompile(`(?:^|[ \t'"(=])((?:[a-zA-Z][a-zA-Z0-9+.-]*://|[~/])[^\s'"]*)`)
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
	return len(seg) >= minLen &&
		!hex40Re.MatchString(seg) &&
		!hex64Re.MatchString(seg) &&
		!uuidRe.MatchString(seg) &&
		!upperSnakeRe.MatchString(seg) &&
		hasClasses(seg, needUpperLower)
}

func redactPrefixed(s string) string {
	return prefixedTokenRe.ReplaceAllString(s, "${1}<redacted>")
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
		if isSecretSegment(t, 20, true) || isSecretSegment(t, 32, false) {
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

// RedactText masks PEM private keys, credential headers, bearer/basic tokens, URL credentials,
// key-value secrets, prefixed tokens, and opaque high-entropy segments.
func RedactText(text string) string {
	if text == "" {
		return ""
	}
	s := text
	if strings.Contains(s, "-----BEGIN ") {
		s = pemBlockRe.ReplaceAllString(s, "<redacted>")
		s = pemTruncRe.ReplaceAllString(s, "<redacted>")
	}
	hasColon := strings.IndexByte(s, ':') >= 0
	if hasColon {
		if strings.IndexByte(s, '"') >= 0 {
			s = jsonKVSecretRe.ReplaceAllString(s, "${1}<redacted>${3}")
		}
		s = headerSecretRe.ReplaceAllString(s, "${1}${2}${3}<redacted>")
	}
	if strings.IndexByte(s, ' ') >= 0 || strings.IndexByte(s, '\t') >= 0 {
		s = bearerRe.ReplaceAllString(s, "${1} <redacted>")
	}
	if strings.Contains(s, "://") && strings.IndexByte(s, '@') >= 0 {
		s = credentialURLRe.ReplaceAllString(s, "${1}<redacted>@")
	}
	if hasColon || strings.IndexByte(s, '=') >= 0 {
		s = tokenKVRe.ReplaceAllString(s, "${1}${2}${3}<redacted>")
		if strings.IndexByte(s, '=') >= 0 {
			s = queryKeyRe.ReplaceAllString(s, "${1}${2}<redacted>")
		}
	}
	return redact(s)
}

func isPrintableASCII(text string, keepNewline bool) bool {
	for i := range len(text) {
		b := text[i]
		if b >= 0x7F {
			return false
		}
		if b < 0x20 && (!keepNewline || (b != '\n' && b != '\t')) {
			return false
		}
	}
	return true
}

func stripANSIAndControls(text string, keepNewline bool) string {
	if isPrintableASCII(text, keepNewline) {
		return text
	}
	stripped := ansiRe.ReplaceAllString(text, "")
	var clean strings.Builder
	clean.Grow(len(stripped))
	for _, r := range stripped {
		if unicode.IsPrint(r) || (keepNewline && (r == '\n' || r == '\t')) {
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
		cleaned := stripANSIAndControls(line, false)
		if s := strings.TrimSpace(cleaned); s != "" {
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

// DiagnosticTail redacts text line-by-line, strips ANSI/controls, collapses whitespace, and keeps the trailing limit runes.
func DiagnosticTail(text string, limit int) string {
	if limit <= 0 {
		limit = 300
	}
	// Redact before collapsing newlines so line-scoped header patterns never swallow subsequent error lines.
	redacted := RedactText(stripANSIAndControls(text, true))
	collapsed := strings.Join(strings.Fields(redacted), " ")
	if utf8.RuneCountInString(collapsed) <= limit {
		return collapsed
	}
	runes := []rune(collapsed)
	return "…" + strings.TrimLeftFunc(string(runes[len(runes)-(limit-1):]), unicode.IsSpace)
}

func truncateFirstDiagnosticLine(line string, contentBudget int) string {
	const ellipsis = "…"
	cut := contentBudget
	suffix := ""
	if contentBudget >= len(ellipsis) {
		cut = contentBudget - len(ellipsis)
		suffix = ellipsis
	}
	for cut > 0 && !utf8.RuneStart(line[cut]) {
		cut--
	}
	return line[:cut] + suffix
}

// DiagnosticBlock redacts text, strips ANSI/control chars, trims outer blank lines, and caps output to maxLines and maxBytes.
func DiagnosticBlock(text string, maxLines, maxBytes int) string {
	if maxLines <= 0 {
		maxLines = 40
	}
	if maxBytes <= 0 {
		maxBytes = 4000
	}
	cleaned := stripANSIAndControls(strings.ReplaceAll(text, "\r\n", "\n"), true)
	redacted := strings.Trim(RedactText(cleaned), "\n")
	if strings.TrimSpace(redacted) == "" {
		return ""
	}
	lines := strings.Split(redacted, "\n")
	if len(lines) <= maxLines && len(redacted) <= maxBytes {
		return redacted
	}
	var kept []string
	usedBytes := 0
	truncated := 0
	// Reserve budget for the truncation marker so the joined block never exceeds maxBytes.
	maxSuffixBytes := len("\n... (truncated " + strconv.Itoa(len(lines)) + " more lines)")
	contentBudget := maxBytes
	if len(lines) > 1 && maxBytes > maxSuffixBytes {
		contentBudget = maxBytes - maxSuffixBytes
	}
	for i, line := range lines {
		if len(kept) >= maxLines {
			truncated = len(lines) - i
			break
		}
		lineBytes := len(line)
		if len(kept) > 0 {
			lineBytes++
		}
		if len(kept) > 0 && usedBytes+lineBytes > contentBudget {
			truncated = len(lines) - i
			break
		}
		if len(kept) == 0 && len(line) > contentBudget {
			trunc := truncateFirstDiagnosticLine(line, contentBudget)
			kept = append(kept, trunc)
			usedBytes = len(trunc)
			truncated = len(lines) - 1
			break
		}
		kept = append(kept, line)
		usedBytes += lineBytes
	}
	if truncated > 0 {
		marker := "... (truncated " + strconv.Itoa(truncated) + " more lines)"
		if usedBytes+1+len(marker) <= maxBytes {
			kept = append(kept, marker)
		}
	}
	return strings.Join(kept, "\n")
}

// ShellQuote formats arg safely for POSIX shell display using single quotes when needed.
func ShellQuote(arg string) string {
	if arg == "" {
		return "''"
	}
	safe := true
	for i := range len(arg) {
		c := arg[i]
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && !strings.ContainsRune("_@%+=:,./-", rune(c)) {
			safe = false
			break
		}
	}
	if safe {
		return arg
	}
	return "'" + strings.ReplaceAll(arg, "'", `'"'"'`) + "'"
}
