// Package htmlbundle bundles and validates self-contained offline HTML deliverables.
package htmlbundle

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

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

var cssNormLines = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\f", "\n")

func decodeCSSCodePoint(hexDigits string) rune {
	cp, err := strconv.ParseUint(hexDigits, 16, 32)
	if err != nil || cp < 1 || cp > 0x10FFFF || (cp >= 0xD800 && cp <= 0xDFFF) {
		return '\ufffd'
	}
	return rune(cp)
}

func unescapeCSS(cssText string) string {
	if !strings.ContainsRune(cssText, '\\') {
		return cssText
	}
	lex := newCSSLexer(cssText)
	var out strings.Builder
	out.Grow(len(lex.src))
	for lex.pos < len(lex.src) {
		if lex.src[lex.pos] != '\\' {
			out.WriteByte(lex.src[lex.pos])
			lex.pos++
			continue
		}
		if lex.pos+1 < len(lex.src) && lex.src[lex.pos+1] == '\n' {
			lex.pos += 2
			continue
		}
		out.WriteRune(lex.consumeEscapeRune())
	}
	return out.String()
}

func unquoteCSSString(raw string) string {
	if raw == "" {
		return ""
	}
	if raw[0] == '\'' || raw[0] == '"' {
		quote := raw[0]
		body := raw[1:]
		if len(body) > 0 && body[len(body)-1] == quote && !hasOddTrailingBackslashes(body[:len(body)-1]) {
			body = body[:len(body)-1]
		}
		return unescapeCSS(body)
	}
	return unescapeCSS(raw)
}

func hasOddTrailingBackslashes(s string) bool {
	count := 0
	for i := len(s) - 1; i >= 0 && s[i] == '\\'; i-- {
		count++
	}
	return count%2 == 1
}

func extractURLTarget(raw string) string {
	_, inner, ok := strings.Cut(raw, "(")
	if !ok {
		return ""
	}
	if len(inner) > 0 && inner[len(inner)-1] == ')' && !hasOddTrailingBackslashes(inner[:len(inner)-1]) {
		inner = inner[:len(inner)-1]
	}
	trimmed := strings.TrimSpace(inner)
	if trimmed == "" {
		return ""
	}
	if trimmed[0] == '\'' || trimmed[0] == '"' {
		return strings.TrimSpace(unquoteCSSString(trimmed))
	}
	return strings.TrimSpace(unescapeCSS(trimmed))
}

// StripCSSComments removes CSS block comments per CSS Syntax Level 3 string, escape, and url() rules.
func StripCSSComments(cssText string) string {
	s := newCSSLexer(cssText)
	var out strings.Builder
	out.Grow(len(s.src))
	for {
		tt, raw := s.next()
		if tt == cssEOF {
			return out.String()
		}
		if tt == cssComment {
			out.WriteByte(' ')
			continue
		}
		out.WriteString(raw)
	}
}

func addUniqueFinding(item string, seen map[string]struct{}, findings *[]string) {
	if _, exists := seen[item]; !exists {
		seen[item] = struct{}{}
		*findings = append(*findings, item)
	}
}

func readFunctionURLTarget(s *cssLexer) string {
	depth := 1
	var buf strings.Builder
	var quoted string
	var hasQuoted bool
	for depth > 0 {
		tt, raw := s.next()
		switch tt {
		case cssEOF:
			if hasQuoted {
				return quoted
			}
			return strings.TrimSpace(unescapeCSS(buf.String()))
		case cssComment:
			continue
		case cssFunction, cssLParen:
			depth++
			buf.WriteString(raw)
		case cssRParen:
			depth--
			if depth > 0 {
				buf.WriteString(raw)
			}
		case cssString, cssBadString:
			if depth == 1 && !hasQuoted && strings.TrimSpace(buf.String()) == "" {
				quoted = strings.TrimSpace(unquoteCSSString(raw))
				hasQuoted = true
				continue
			}
			buf.WriteString(raw)
		default:
			buf.WriteString(raw)
		}
	}
	if hasQuoted {
		return quoted
	}
	return strings.TrimSpace(unescapeCSS(buf.String()))
}

func isSelfConsumedCSSFunc(name string) bool {
	return name == "url(" || name == "image-set(" || name == "-webkit-image-set("
}

func scanImportTarget(s *cssLexer, location string, seen map[string]struct{}, findings *[]string) (target string, allowFragment bool) {
	for {
		tt, raw := s.next()
		switch tt {
		case cssEOF:
			return "", true
		case cssWhitespace, cssComment:
			continue
		case cssString, cssBadString:
			return strings.TrimSpace(unquoteCSSString(raw)), true
		case cssURL, cssBadURL:
			return extractURLTarget(raw), true
		case cssFunction:
			name := strings.ToLower(unescapeCSS(raw))
			if name == "url(" {
				return readFunctionURLTarget(s), true
			}
			if name == "image-set(" || name == "-webkit-image-set(" {
				auditImageSet(s, location, seen, findings)
				return "", true
			}
			return scanMalformedImport(s, tt, raw, location, seen, findings), false
		default:
			return scanMalformedImport(s, tt, raw, location, seen, findings), false
		}
	}
}

func scanMalformedImport(s *cssLexer, firstType cssTokenType, first, location string, seen map[string]struct{}, findings *[]string) string {
	if first == ";" || first == "}" || first == "{" || first == ")" {
		return ""
	}
	parenDepth := 0
	if firstType == cssFunction || firstType == cssLParen {
		parenDepth = 1
	}
	var buf strings.Builder
	buf.WriteString(first)
	for {
		tt, raw := s.next()
		if tt == cssEOF || tt == cssSemicolon || tt == cssRBrace || raw == "{" {
			break
		}
		if tt == cssComment {
			continue
		}
		if tt == cssRParen && parenDepth == 0 {
			break
		}
		switch tt {
		case cssAtKeyword:
			// Push back so auditCSSText's flat loop processes nested/adjacent @import without recursion.
			s.unread(tt, raw)
			return strings.TrimSpace(unescapeCSS(buf.String()))
		case cssFunction:
			if isSelfConsumedCSSFunc(strings.ToLower(unescapeCSS(raw))) {
				auditCSSToken(s, tt, raw, location, seen, findings)
			} else {
				parenDepth++
			}
		case cssLParen:
			parenDepth++
		case cssRParen:
			parenDepth--
		case cssURL, cssBadURL:
			auditCSSToken(s, tt, raw, location, seen, findings)
		default:
		}
		if strings.ContainsRune(raw, '\n') {
			head, _, _ := strings.Cut(raw, "\n")
			buf.WriteString(head)
			break
		}
		buf.WriteString(raw)
	}
	return strings.TrimSpace(unescapeCSS(buf.String()))
}

func auditImageSet(s *cssLexer, location string, seen map[string]struct{}, findings *[]string) {
	stack := []string{"image-set("}
	for len(stack) > 0 {
		tt, raw := s.next()
		switch tt {
		case cssEOF:
			return
		case cssComment, cssWhitespace:
			continue
		case cssFunction:
			name := strings.ToLower(unescapeCSS(raw))
			if name == "url(" {
				if target := readFunctionURLTarget(s); target != "" && !isInlineAssetURL(target) {
					addUniqueFinding(location+": disallowed CSS url() asset ("+target+")", seen, findings)
				}
				continue
			}
			stack = append(stack, name)
		case cssLParen:
			stack = append(stack, "(")
		case cssRParen:
			stack = stack[:len(stack)-1]
		case cssURL, cssBadURL:
			if target := extractURLTarget(raw); target != "" && !isInlineAssetURL(target) {
				addUniqueFinding(location+": disallowed CSS url() asset ("+target+")", seen, findings)
			}
		case cssString, cssBadString:
			if stack[len(stack)-1] == "type(" {
				continue
			}
			if target := strings.TrimSpace(unquoteCSSString(raw)); target != "" && !isInlineAssetURL(target) {
				addUniqueFinding(location+": disallowed CSS image-set() asset ("+target+")", seen, findings)
			}
		default:
		}
	}
}

func auditCSSToken(s *cssLexer, tt cssTokenType, raw, location string, seen map[string]struct{}, findings *[]string) {
	switch tt {
	case cssAtKeyword:
		if strings.ToLower(unescapeCSS(raw)) == "@import" {
			target, allowFragment := scanImportTarget(s, location, seen, findings)
			if target != "" && (!allowFragment || !isFragmentOrEmpty(target)) {
				addUniqueFinding(location+": disallowed CSS @import ("+target+")", seen, findings)
			}
		}
	case cssURL, cssBadURL:
		if target := extractURLTarget(raw); target != "" && !isInlineAssetURL(target) {
			addUniqueFinding(location+": disallowed CSS url() asset ("+target+")", seen, findings)
		}
	case cssFunction:
		name := strings.ToLower(unescapeCSS(raw))
		switch name {
		case "url(":
			if target := readFunctionURLTarget(s); target != "" && !isInlineAssetURL(target) {
				addUniqueFinding(location+": disallowed CSS url() asset ("+target+")", seen, findings)
			}
		case "image-set(", "-webkit-image-set(":
			auditImageSet(s, location, seen, findings)
		}
	default:
	}
}

func auditCSSText(cssText, location string, seen map[string]struct{}, findings *[]string) {
	s := newCSSLexer(cssText)
	for {
		tt, raw := s.next()
		if tt == cssEOF {
			return
		}
		auditCSSToken(s, tt, raw, location, seen, findings)
	}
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
