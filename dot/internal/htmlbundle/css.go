// Package htmlbundle bundles and validates self-contained offline HTML deliverables.
package htmlbundle

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/tdewolff/parse/v2"
	"github.com/tdewolff/parse/v2/css"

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
	cssEscapeRE  = regexp.MustCompile(`\\(?:\r\n|[\r\n\f]|([0-9a-fA-F]{1,6})(?:\r\n|[ \t\r\n\f])?|([^\r\n\f0-9a-fA-F]))`)
	cssNormLines = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\f", "\n")
)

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

func consumeUnquotedURLTail(src string, start int) int {
	idx := start
	for idx < len(src) {
		ch := src[idx]
		if ch == '\\' && idx+1 < len(src) {
			idx += 2
			continue
		}
		if ch == ')' {
			return idx + 1
		}
		idx++
	}
	return idx
}

type cssStream struct {
	src string
	pos int
	lex *css.Lexer
}

func newCSSStream(raw string) *cssStream {
	norm := cssNormLines.Replace(raw)
	return &cssStream{src: norm, lex: css.NewLexer(parse.NewInputString(norm))}
}

func (s *cssStream) next() (tt css.TokenType, raw string) {
	tt, data := s.lex.Next()
	if tt == css.ErrorToken {
		return tt, ""
	}
	tokStart := s.pos
	raw = string(data)
	s.pos = min(s.pos+len(raw), len(s.src))
	// parse/v2/css misclassifies escaped forms (e.g. u\72 l( as FunctionToken and \\url( as URLToken)
	// because consumeIdentlike strips backslashes literally instead of decoding CSS escapes.
	if tt == css.FunctionToken && strings.ToLower(unescapeCSS(raw)) == "url(" {
		peek := s.pos
		for peek < len(s.src) && isASCIIWhitespace(s.src[peek]) {
			peek++
		}
		if peek < len(s.src) && s.src[peek] != '\'' && s.src[peek] != '"' {
			end := consumeUnquotedURLTail(s.src, peek)
			s.pos = end
			s.lex = css.NewLexer(parse.NewInputString(s.src[end:]))
			return css.URLToken, s.src[tokStart:end]
		}
	}
	if tt == css.URLToken || tt == css.BadURLToken {
		if prefix, _, ok := strings.Cut(raw, "("); ok && strings.ToLower(unescapeCSS(prefix)) != "url" {
			end := tokStart + len(prefix) + 1
			s.pos = end
			s.lex = css.NewLexer(parse.NewInputString(s.src[end:]))
			return css.FunctionToken, s.src[tokStart:end]
		}
	}
	return tt, raw
}

// StripCSSComments removes CSS block comments per CSS Syntax Level 3 string, escape, and url() rules.
func StripCSSComments(cssText string) string {
	s := newCSSStream(cssText)
	var out strings.Builder
	out.Grow(len(s.src))
	for {
		tt, raw := s.next()
		if tt == css.ErrorToken {
			return out.String()
		}
		if tt == css.CommentToken {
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

func readFunctionURLTarget(s *cssStream) string {
	depth := 1
	var buf strings.Builder
	var quoted string
	var hasQuoted bool
	for depth > 0 {
		tt, raw := s.next()
		switch tt {
		case css.ErrorToken:
			if hasQuoted {
				return quoted
			}
			return strings.TrimSpace(unescapeCSS(buf.String()))
		case css.CommentToken:
			continue
		case css.FunctionToken, css.LeftParenthesisToken:
			depth++
			buf.WriteString(raw)
		case css.RightParenthesisToken:
			depth--
			if depth > 0 {
				buf.WriteString(raw)
			}
		case css.StringToken, css.BadStringToken:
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

func scanImportTarget(s *cssStream) string {
	for {
		tt, raw := s.next()
		switch tt {
		case css.ErrorToken:
			return ""
		case css.WhitespaceToken, css.CommentToken:
			continue
		case css.StringToken, css.BadStringToken:
			return strings.TrimSpace(unquoteCSSString(raw))
		case css.URLToken, css.BadURLToken:
			return extractURLTarget(raw)
		case css.FunctionToken:
			if strings.ToLower(unescapeCSS(raw)) == "url(" {
				return readFunctionURLTarget(s)
			}
			return scanMalformedImport(s, raw)
		default:
			return scanMalformedImport(s, raw)
		}
	}
}

func scanMalformedImport(s *cssStream, first string) string {
	if first == ";" || first == "}" {
		return ""
	}
	var buf strings.Builder
	buf.WriteString(first)
	for {
		tt, raw := s.next()
		if tt == css.ErrorToken || tt == css.SemicolonToken || tt == css.RightBraceToken {
			break
		}
		if tt == css.CommentToken {
			continue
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

func auditImageSet(s *cssStream, location string, seen map[string]struct{}, findings *[]string) {
	stack := []string{"image-set("}
	for len(stack) > 0 {
		tt, raw := s.next()
		switch tt {
		case css.ErrorToken:
			return
		case css.CommentToken, css.WhitespaceToken:
			continue
		case css.FunctionToken:
			name := strings.ToLower(unescapeCSS(raw))
			if name == "url(" {
				if target := readFunctionURLTarget(s); target != "" && !isInlineAssetURL(target) {
					addUniqueFinding(location+": disallowed CSS url() asset ("+target+")", seen, findings)
				}
				continue
			}
			stack = append(stack, name)
		case css.LeftParenthesisToken:
			stack = append(stack, "(")
		case css.RightParenthesisToken:
			stack = stack[:len(stack)-1]
		case css.URLToken, css.BadURLToken:
			if target := extractURLTarget(raw); target != "" && !isInlineAssetURL(target) {
				addUniqueFinding(location+": disallowed CSS url() asset ("+target+")", seen, findings)
			}
		case css.StringToken, css.BadStringToken:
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

func auditCSSText(cssText, location string, seen map[string]struct{}, findings *[]string) {
	s := newCSSStream(cssText)
	for {
		tt, raw := s.next()
		switch tt {
		case css.ErrorToken:
			return
		case css.AtKeywordToken:
			if strings.ToLower(unescapeCSS(raw)) == "@import" {
				if target := scanImportTarget(s); target != "" && !isFragmentOrEmpty(target) {
					addUniqueFinding(location+": disallowed CSS @import ("+target+")", seen, findings)
				}
			}
		case css.URLToken, css.BadURLToken:
			if target := extractURLTarget(raw); target != "" && !isInlineAssetURL(target) {
				addUniqueFinding(location+": disallowed CSS url() asset ("+target+")", seen, findings)
			}
		case css.FunctionToken:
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
