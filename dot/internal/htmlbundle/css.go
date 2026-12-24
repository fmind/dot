// Package htmlbundle bundles and validates self-contained offline HTML deliverables.
package htmlbundle

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/fmind/dot/dot/internal/fsx"
)

const (
	// DefaultMaxBytes is the default upper bound for offline HTML output and audit checks.
	DefaultMaxBytes = 5_000_000
	// MaxCheckReadBytes is the hard read limit when checking an existing HTML file on disk.
	MaxCheckReadBytes = 50 * 1024 * 1024

	// FmindFavicon is the inline SVG data URI favicon for Fmind-branded deliverables.
	FmindFavicon = "data:image/svg+xml," +
		"%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 32 32'%3E" +
		"%3Crect width='32' height='32' rx='8' fill='%23174ea6'/%3E" +
		"%3Ctext x='16' y='21' text-anchor='middle' fill='%23ffffff' " +
		"font-family='sans-serif' font-size='15' font-weight='700'%3EF%3C/text%3E" +
		"%3C/svg%3E"

	// NeutralFavicon is the inline SVG data URI favicon for neutral or client-branded deliverables.
	NeutralFavicon = "data:image/svg+xml," +
		"%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 32 32'%3E" +
		"%3Crect width='32' height='32' rx='8' fill='%231f2937'/%3E" +
		"%3Ccircle cx='16' cy='16' r='5' fill='%23ffffff'/%3E" +
		"%3C/svg%3E"

	// NeutralTheme is the built-in standalone Tailwind + daisyUI theme CSS block.
	NeutralTheme = `@theme {
  --color-canvas: #ffffff;
  --color-panel: #f3f4f6;
  --color-border: #9ca3af;
  --color-muted: #4b5563;
  --color-foreground: #111827;
  --color-primary: #1f2937;
  --color-focus: #374151;
  --color-selection: #e5e7eb;
  --color-error: #991b1b;
  --color-warning: #92400e;
  --color-success: #166534;
  --color-type: #4b5563;
  --color-information: #155e75;
}
@plugin "daisyui/theme" {
  name: "neutral";
  default: true;
  prefersdark: false;
  color-scheme: light;
  --color-base-100: #ffffff;
  --color-base-200: #f3f4f6;
  --color-base-300: #9ca3af;
  --color-base-content: #111827;
  --color-primary: #1f2937;
  --color-primary-content: #ffffff;
  --color-secondary: #4b5563;
  --color-secondary-content: #ffffff;
  --color-accent: #1f2937;
  --color-accent-content: #ffffff;
  --color-neutral: #111827;
  --color-neutral-content: #ffffff;
  --color-info: #155e75;
  --color-info-content: #ffffff;
  --color-success: #166534;
  --color-success-content: #ffffff;
  --color-warning: #92400e;
  --color-warning-content: #ffffff;
  --color-error: #991b1b;
  --color-error-content: #ffffff;
}
`

	// BaseRulesFmind defines base typography rules for Fmind-branded documents.
	BaseRulesFmind = `
body {
  font-family: "Google Sans", system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
}
code, pre, .font-mono {
  font-family: "Google Sans Code", ui-monospace, SFMono-Regular, Menlo, monospace;
}
`

	// BaseRulesNeutral defines base typography rules for neutral and custom documents.
	BaseRulesNeutral = `
body {
  font-family: system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
}
code, pre, .font-mono {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
}
`

	// CommonCSSRules defines reduced-motion and Vega binding CSS rules appended to compiled bundles.
	CommonCSSRules = `
@media (prefers-reduced-motion: reduce) {
  *, *::before, *::after {
    transition-duration: 0.01ms !important;
    animation-duration: 0.01ms !important;
  }
}
.vega-bindings {
  margin-top: 12px;
  font-size: 13px;
  color: var(--color-muted, #595d62);
}
.vega-bindings select {
  margin-left: 8px;
  padding: 4px 10px;
  border: 1px solid var(--color-muted, #595d62);
  border-radius: 8px;
  background: var(--color-canvas, #ffffff);
  color: var(--color-foreground, #202124);
}
`
)

var (
	cssURLStartRE      = regexp.MustCompile(`(?i)\burl\(`)
	cssImageSetStartRE = regexp.MustCompile(`(?i)(?:-webkit-)?image-set\(`)
	cssImportKeywordRE = regexp.MustCompile(`(?i)@import`)
	cssEscapeRE        = regexp.MustCompile(`\\(?:\r\n|[\r\n\f]|([0-9a-fA-F]{1,6})(?:\r\n|[ \t\r\n\f])?|([^\r\n\f0-9a-fA-F]))`)
)

func readCSSString(text string, start int) (value string, next int) {
	quote := text[start]
	idx := start + 1
	var out strings.Builder
	for idx < len(text) {
		ch := text[idx]
		if ch == '\\' && idx+1 < len(text) {
			r, size := utf8.DecodeRuneInString(text[idx+1:])
			out.WriteRune(r)
			idx += 1 + size
			continue
		}
		if ch == quote {
			return out.String(), idx + 1
		}
		r, size := utf8.DecodeRuneInString(text[idx:])
		out.WriteRune(r)
		idx += size
	}
	return out.String(), idx
}

func consumeCSSBalanced(text string, start int) (body string, next int) {
	depth := 1
	idx := start
	var quote byte
	escaped := false
	for idx < len(text) && depth > 0 {
		ch := text[idx]
		switch {
		case escaped:
			escaped = false
		case ch == '\\':
			escaped = true
		case quote != 0:
			if ch == quote {
				quote = 0
			}
		case ch == '\'' || ch == '"':
			quote = ch
		case ch == '(':
			depth++
		case ch == ')':
			depth--
			if depth == 0 {
				return text[start:idx], idx + 1
			}
		}
		idx++
	}
	return text[start:], idx
}

func iterImageSetBodies(cssText string) []string {
	matches := cssImageSetStartRE.FindAllStringSubmatchIndex(cssText, -1)
	bodies := make([]string, 0, len(matches))
	for _, m := range matches {
		body, _ := consumeCSSBalanced(cssText, m[1])
		bodies = append(bodies, body)
	}
	return bodies
}

func iterCSSURLTargets(cssText string) []string {
	matches := cssURLStartRE.FindAllStringSubmatchIndex(cssText, -1)
	targets := make([]string, 0, len(matches))
	for _, m := range matches {
		raw, _ := consumeCSSBalanced(cssText, m[1])
		stripped := strings.TrimSpace(raw)
		if stripped == "" {
			continue
		}
		target := stripped
		if stripped[0] == '\'' || stripped[0] == '"' {
			target, _ = readCSSString(stripped, 0)
		}
		if t := strings.TrimSpace(target); t != "" {
			targets = append(targets, t)
		}
	}
	return targets
}

func isASCIIAlphaOrIdent(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_' || r == '-'
}

func isASCIIAlnumOrIdent(r rune) bool {
	return isASCIIAlphaOrIdent(r) || (r >= '0' && r <= '9')
}

func iterImageSetStringURLs(body string) []string {
	var urls []string
	idx, n := 0, len(body)
	for idx < n {
		ch := body[idx]
		if ch == '\'' || ch == '"' {
			val, next := readCSSString(body, idx)
			urls = append(urls, val)
			idx = next
			continue
		}
		r, size := utf8.DecodeRuneInString(body[idx:])
		if unicode.IsLetter(r) || r == '_' || r == '-' {
			start := idx
			idx += size
			for idx < n {
				nr, nsize := utf8.DecodeRuneInString(body[idx:])
				if unicode.IsLetter(nr) || unicode.IsDigit(nr) || nr == '_' || nr == '-' {
					idx += nsize
					continue
				}
				break
			}
			if idx < n && body[idx] == '(' {
				name := strings.ToLower(body[start:idx])
				inner, next := consumeCSSBalanced(body, idx+1)
				if name != "type" && name != "url" {
					urls = append(urls, iterImageSetStringURLs(inner)...)
				}
				idx = next
			}
			continue
		}
		idx += size
	}
	return urls
}

func decodeCSSCodePoint(hexDigits string) rune {
	cp, err := strconv.ParseUint(hexDigits, 16, 32)
	if err != nil || cp < 1 || cp > 0x10FFFF || (cp >= 0xD800 && cp <= 0xDFFF) {
		return '\ufffd'
	}
	return rune(cp)
}

func unescapeCSS(cssText string) string {
	idxs := cssEscapeRE.FindAllStringSubmatchIndex(cssText, -1)
	if len(idxs) == 0 {
		return cssText
	}
	var out strings.Builder
	out.Grow(len(cssText))
	last := 0
	for _, m := range idxs {
		out.WriteString(cssText[last:m[0]])
		switch {
		case m[2] >= 0:
			out.WriteRune(decodeCSSCodePoint(cssText[m[2]:m[3]]))
		case m[4] >= 0:
			out.WriteString(cssText[m[4]:m[5]])
		}
		last = m[1]
	}
	out.WriteString(cssText[last:])
	return out.String()
}

func isCSSIdentByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '-'
}

func iterCSSImportTargets(cssText string) []string {
	var targets []string
	for _, loc := range cssImportKeywordRE.FindAllStringIndex(cssText, -1) {
		idx := loc[1]
		if idx < len(cssText) && isCSSIdentByte(cssText[idx]) {
			continue
		}
		for idx < len(cssText) && isASCIIWhitespace(cssText[idx]) {
			idx++
		}
		if idx >= len(cssText) {
			continue
		}
		var target string
		switch {
		case cssText[idx] == '\'' || cssText[idx] == '"':
			target, _ = readCSSString(cssText, idx)
		case idx+4 <= len(cssText) && strings.EqualFold(cssText[idx:idx+4], "url("):
			inner, _ := consumeCSSBalanced(cssText, idx+4)
			trimmed := strings.TrimSpace(inner)
			if trimmed != "" && (trimmed[0] == '\'' || trimmed[0] == '"') {
				target, _ = readCSSString(trimmed, 0)
			} else {
				target = trimmed
			}
		default:
			end := idx
			for end < len(cssText) && cssText[end] != ';' && cssText[end] != '}' && cssText[end] != '\n' && cssText[end] != '\r' && cssText[end] != '\f' {
				end++
			}
			target = cssText[idx:end]
		}
		if t := strings.TrimSpace(target); t != "" {
			targets = append(targets, t)
		}
	}
	return targets
}

func scanCSSForAssets(cssText, location string) []string {
	var found []string
	for _, target := range iterCSSImportTargets(cssText) {
		if !isFragmentOrEmpty(target) {
			found = append(found, location+": disallowed CSS @import ("+target+")")
		}
	}
	for _, target := range iterCSSURLTargets(cssText) {
		if target != "" && !isInlineAssetURL(target) {
			found = append(found, location+": disallowed CSS url() asset ("+target+")")
		}
	}
	for _, rawBody := range iterImageSetBodies(cssText) {
		for _, target := range iterImageSetStringURLs(rawBody) {
			t := strings.TrimSpace(target)
			if t != "" && !isInlineAssetURL(t) {
				found = append(found, location+": disallowed CSS image-set() asset ("+t+")")
			}
		}
	}
	return found
}

func auditCSSText(cssText, location string, seen map[string]struct{}, findings *[]string) {
	// Use two spaces so a preceding CSS hex escape consumes at most one space and preserves token boundaries.
	cleaned := stripCSSComments(cssText, "  ")
	decoded := unescapeCSS(cleaned)
	candidates := scanCSSForAssets(cleaned, location)
	if decoded != cleaned {
		candidates = append(candidates, scanCSSForAssets(decoded, location)...)
	}
	for _, item := range candidates {
		if _, exists := seen[item]; !exists {
			seen[item] = struct{}{}
			*findings = append(*findings, item)
		}
	}
}

func isHexDigit(r rune) bool {
	return (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')
}

func copyCSSStringRunes(runes []rune, start int, out *strings.Builder) int {
	quote := runes[start]
	out.WriteRune(quote)
	idx, n := start+1, len(runes)
	for idx < n {
		cur := runes[idx]
		out.WriteRune(cur)
		if cur == '\\' && idx+1 < n {
			idx++
			out.WriteRune(runes[idx])
		} else if cur == quote || cur == '\n' {
			return idx + 1
		}
		idx++
	}
	return idx
}

func isCSSIdentStart(runes []rune, idx int) bool {
	r := runes[idx]
	if isASCIIAlphaOrIdent(r) || unicode.IsLetter(r) || r >= 0x80 {
		return true
	}
	return r == '\\' && idx+1 < len(runes) && runes[idx+1] != '\n'
}

func readCSSIdentLower(runes []rune, start int) (ident string, next int) {
	n := len(runes)
	idx := start
	var decoded strings.Builder
	for idx < n {
		r := runes[idx]
		if r == '\\' && idx+1 < n && runes[idx+1] != '\n' {
			idx++
			hexStart := idx
			for idx < n && idx-hexStart < 6 && isHexDigit(runes[idx]) {
				idx++
			}
			if idx > hexStart {
				decoded.WriteRune(decodeCSSCodePoint(string(runes[hexStart:idx])))
				if idx < n && (runes[idx] == ' ' || runes[idx] == '\t' || runes[idx] == '\n') {
					idx++
				}
			} else {
				decoded.WriteRune(runes[idx])
				idx++
			}
			continue
		}
		if isASCIIAlnumOrIdent(r) || unicode.IsLetter(r) || unicode.IsDigit(r) || r >= 0x80 {
			decoded.WriteRune(r)
			idx++
			continue
		}
		break
	}
	return strings.ToLower(decoded.String()), idx
}

func consumeCSSNumber(runes []rune, start int) int {
	n := len(runes)
	idx := start
	for idx < n && runes[idx] >= '0' && runes[idx] <= '9' {
		idx++
	}
	if idx+1 < n && runes[idx] == '.' && runes[idx+1] >= '0' && runes[idx+1] <= '9' {
		idx++
		for idx < n && runes[idx] >= '0' && runes[idx] <= '9' {
			idx++
		}
	}
	if idx < n && (runes[idx] == 'e' || runes[idx] == 'E') {
		exp := idx + 1
		if exp < n && (runes[exp] == '+' || runes[exp] == '-') {
			exp++
		}
		if exp < n && runes[exp] >= '0' && runes[exp] <= '9' {
			idx = exp
			for idx < n && runes[idx] >= '0' && runes[idx] <= '9' {
				idx++
			}
		}
	}
	if idx < n && isCSSIdentStart(runes, idx) {
		_, idx = readCSSIdentLower(runes, idx)
	}
	return idx
}

func copyUnquotedURL(runes []rune, start, prefixEnd int, out *strings.Builder) int {
	n := len(runes)
	out.WriteString(string(runes[start:prefixEnd]))
	idx := prefixEnd
	for idx < n && (runes[idx] == ' ' || runes[idx] == '\t' || runes[idx] == '\n') {
		out.WriteRune(runes[idx])
		idx++
	}
	if idx >= n || runes[idx] == '\'' || runes[idx] == '"' {
		return idx
	}
	for idx < n {
		cur := runes[idx]
		out.WriteRune(cur)
		if cur == '\\' && idx+1 < n {
			idx++
			out.WriteRune(runes[idx])
		} else if cur == ')' {
			return idx + 1
		}
		idx++
	}
	return idx
}

// StripCSSComments removes CSS block comments per CSS Syntax Level 3 string, escape, and url() rules.
func StripCSSComments(cssText string) string {
	return stripCSSComments(cssText, " ")
}

func stripCSSComments(cssText, replacement string) string {
	norm := strings.NewReplacer("\r\n", "\n", "\r", "\n", "\f", "\n").Replace(cssText)
	runes := []rune(norm)
	var out strings.Builder
	out.Grow(len(norm))
	idx, n := 0, len(runes)
	for idx < n {
		r := runes[idx]
		switch {
		case r == '\'' || r == '"':
			idx = copyCSSStringRunes(runes, idx, &out)
		case (r >= '0' && r <= '9') || (r == '.' && idx+1 < n && runes[idx+1] >= '0' && runes[idx+1] <= '9'):
			end := consumeCSSNumber(runes, idx)
			out.WriteString(string(runes[idx:end]))
			idx = end
		case isCSSIdentStart(runes, idx):
			ident, end := readCSSIdentLower(runes, idx)
			if ident == "url" && end < n && runes[end] == '(' {
				idx = copyUnquotedURL(runes, idx, end+1, &out)
			} else {
				out.WriteString(string(runes[idx:end]))
				idx = end
			}
		case r == '\\' && idx+1 < n:
			out.WriteRune(r)
			out.WriteRune(runes[idx+1])
			idx += 2
		case r == '/' && idx+1 < n && runes[idx+1] == '*':
			out.WriteString(replacement)
			idx = skipBlockComment(runes, idx+2)
		default:
			out.WriteRune(r)
			idx++
		}
	}
	return out.String()
}

func skipBlockComment(runes []rune, start int) int {
	for i := start; i+1 < len(runes); i++ {
		if runes[i] == '*' && runes[i+1] == '/' {
			return i + 2
		}
	}
	return len(runes)
}

func discoverFmindThemeFiles() (tailwindPath, daisyPath string, ok bool) {
	home, err := fsx.ResolveHome("")
	if err != nil {
		return "", "", false
	}
	base := filepath.Join(home, ".agents", "themes")
	tw := filepath.Join(base, "tailwind", "fmind.css")
	daisy := filepath.Join(base, "daisyui", "fmind.css")
	twInfo, twErr := os.Stat(tw)
	dInfo, dErr := os.Stat(daisy)
	if twErr != nil || !twInfo.Mode().IsRegular() || dErr != nil || !dInfo.Mode().IsRegular() {
		return "", "", false
	}
	return tw, daisy, true
}
