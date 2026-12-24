package htmlbundle

import (
	"errors"
	"fmt"
	stdhtml "html"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

const maxSrcdocDepth = 8

var (
	assetAttrs = map[string][]string{
		"a":       {"ping"},
		"area":    {"ping"},
		"audio":   {"src"},
		"base":    {"href"},
		"body":    {"background"},
		"button":  {"formaction"},
		"embed":   {"src"},
		"feimage": {"href", "xlink:href"},
		"form":    {"action"},
		"iframe":  {"src"},
		"image":   {"href", "xlink:href"},
		"img":     {"src", "srcset"},
		"input":   {"src", "formaction"},
		"link":    {"href", "imagesrcset"},
		"object":  {"data"},
		"script":  {"src", "href", "xlink:href"},
		"source":  {"src", "srcset"},
		"table":   {"background"},
		"tbody":   {"background"},
		"td":      {"background"},
		"tfoot":   {"background"},
		"th":      {"background"},
		"thead":   {"background"},
		"tr":      {"background"},
		"track":   {"src"},
		"use":     {"href", "xlink:href"},
		"video":   {"src", "poster"},
	}

	noDataAttrs = map[string]map[string]bool{
		"base":   {"href": true},
		"button": {"formaction": true},
		"embed":  {"src": true},
		"form":   {"action": true},
		"iframe": {"src": true},
		"input":  {"formaction": true},
		"object": {"data": true},
		"script": {"src": true, "href": true, "xlink:href": true},
	}

	iconRelTokens = map[string]bool{
		"icon":             true,
		"shortcut":         true,
		"apple-touch-icon": true,
		"mask-icon":        true,
	}

	metaRefreshTimeoutRE   = regexp.MustCompile(`^\d+(?:\.\d*)?`)
	metaRefreshURLPrefixRE = regexp.MustCompile(`(?i)^url\s*=\s*`)
)

func isFragmentOrEmpty(value string) bool {
	cleaned := strings.TrimSpace(value)
	return cleaned == "" || strings.HasPrefix(cleaned, "#")
}

func isInlineAssetURL(value string) bool {
	cleaned := strings.TrimSpace(value)
	if cleaned == "" || strings.HasPrefix(cleaned, "#") {
		return true
	}
	return strings.HasPrefix(strings.ToLower(cleaned), "data:")
}

func attrKey(attr html.Attribute) string {
	key := strings.ToLower(attr.Key)
	if attr.Namespace != "" {
		return strings.ToLower(attr.Namespace) + ":" + key
	}
	return key
}

func isAllowedLinkData(url string, attrs []html.Attribute) bool {
	var hasRel bool
	var hasToken bool
	for _, attr := range attrs {
		if attrKey(attr) != "rel" {
			continue
		}
		hasRel = true
		for tok := range strings.FieldsSeq(attr.Val) {
			hasToken = true
			if !iconRelTokens[strings.ToLower(tok)] {
				return false
			}
		}
	}
	if !hasRel || !hasToken {
		return false
	}
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(url)), "data:image/")
}

func isAllowedAssetURL(lowerTag, key, url string, attrs []html.Attribute) bool {
	cleaned := strings.TrimSpace(url)
	if cleaned == "" {
		return true
	}
	if key == "ping" {
		return false
	}
	if strings.HasPrefix(cleaned, "#") {
		return true
	}
	if !strings.HasPrefix(strings.ToLower(cleaned), "data:") || noDataAttrs[lowerTag][key] {
		return false
	}
	if lowerTag == "link" && (key == "href" || key == "imagesrcset") {
		return isAllowedLinkData(cleaned, attrs)
	}
	return true
}

func emitSrcsetToken(token string, urls *[]string) {
	if token == "" {
		return
	}
	if !strings.HasPrefix(strings.ToLower(token), "data:") && strings.Contains(token, ",") {
		for part := range strings.SplitSeq(token, ",") {
			if part != "" {
				*urls = append(*urls, part)
			}
		}
		return
	}
	*urls = append(*urls, token)
}

func splitSrcsetURLs(raw string) []string {
	var urls []string
	i, n := 0, len(raw)
	for i < n {
		for i < n && (unicode.IsSpace(rune(raw[i])) || raw[i] == ',') {
			i++
		}
		if i >= n {
			break
		}
		start := i
		for i < n && !unicode.IsSpace(rune(raw[i])) {
			i++
		}
		token := raw[start:i]
		trailingComma := strings.HasSuffix(token, ",")
		emitSrcsetToken(strings.TrimRight(token, ","), &urls)
		if !trailingComma {
			for i < n && raw[i] != ',' {
				i++
			}
			if i < n && raw[i] == ',' {
				i++
			}
		}
	}
	return urls
}

func assetCandidates(key, raw string) []string {
	switch key {
	case "ping":
		return strings.Fields(raw)
	case "srcset", "imagesrcset":
		return splitSrcsetURLs(raw)
	default:
		return []string{raw}
	}
}

func extractMetaRefreshTarget(content string) string {
	stripped := strings.TrimSpace(content)
	if stripped == "" {
		return ""
	}
	loc := metaRefreshTimeoutRE.FindStringIndex(stripped)
	if loc == nil {
		return stripped
	}
	rest := strings.TrimLeftFunc(stripped[loc[1]:], unicode.IsSpace)
	if rest == "" {
		return ""
	}
	if rest[0] == ';' || rest[0] == ',' {
		rest = strings.TrimLeftFunc(rest[1:], unicode.IsSpace)
	}
	rest = metaRefreshURLPrefixRE.ReplaceAllString(rest, "")
	if rest != "" && (rest[0] == '\'' || rest[0] == '"') {
		q := rest[0]
		rest = rest[1:]
		if endQ := strings.IndexByte(rest, q); endQ >= 0 {
			rest = rest[:endQ]
		}
	}
	return strings.TrimSpace(rest)
}

func formatIntCommas(n int) string {
	s := strconv.Itoa(n)
	if len(s) <= 3 {
		return s
	}
	var out strings.Builder
	rem := len(s) % 3
	if rem > 0 {
		out.WriteString(s[:rem])
		if len(s) > rem {
			out.WriteByte(',')
		}
	}
	for i := rem; i < len(s); i += 3 {
		if i > rem {
			out.WriteByte(',')
		}
		out.WriteString(s[i : i+3])
	}
	return out.String()
}

type auditState struct {
	findings     []string
	seenCSS      map[string]struct{}
	doctypeCount int
	depth        int
	inStyle      bool
	styleChunks  strings.Builder
}

func (a *auditState) auditNavigationTag(lowerTag string, attrs []html.Attribute) {
	if lowerTag != "meta" {
		return
	}
	hasRefresh := false
	for _, attr := range attrs {
		if attrKey(attr) == "http-equiv" && strings.EqualFold(strings.TrimSpace(attr.Val), "refresh") {
			hasRefresh = true
			break
		}
	}
	if !hasRefresh {
		return
	}
	for _, attr := range attrs {
		if attrKey(attr) != "content" {
			continue
		}
		target := extractMetaRefreshTarget(attr.Val)
		if target != "" && !isFragmentOrEmpty(target) {
			a.findings = append(a.findings, fmt.Sprintf("<meta refresh>: non-inlined redirect (%s)", target))
		}
	}
}

func (a *auditState) auditSrcdoc(value string) {
	if a.depth >= maxSrcdocDepth {
		a.findings = append(a.findings, "<iframe srcdoc>: exceeds max nesting depth")
		return
	}
	nested := &auditState{seenCSS: make(map[string]struct{}), depth: a.depth + 1}
	nested.scan(value)
	for _, item := range nested.findings {
		a.findings = append(a.findings, "<iframe srcdoc>: "+item)
	}
}

func (a *auditState) handleStartTag(lowerTag string, attrs []html.Attribute, isSelfClosing bool) {
	if lowerTag == "style" && !isSelfClosing {
		a.inStyle = true
		a.styleChunks.Reset()
	}
	allowedAttrs := assetAttrs[lowerTag]
	a.auditNavigationTag(lowerTag, attrs)
	for _, attr := range attrs {
		key := attrKey(attr)
		value := attr.Val
		if key == "style" && value != "" {
			auditCSSText(value, "<"+lowerTag+" style>", a.seenCSS, &a.findings)
		}
		if lowerTag == "iframe" && key == "srcdoc" && strings.TrimSpace(value) != "" {
			a.auditSrcdoc(value)
		}
		if slices.Contains(allowedAttrs, key) {
			raw := strings.TrimSpace(value)
			if raw == "" {
				continue
			}
			for _, u := range assetCandidates(key, raw) {
				if !isAllowedAssetURL(lowerTag, key, u, attrs) {
					a.findings = append(a.findings, fmt.Sprintf("<%s %s>: non-inlined asset (%s)", lowerTag, key, u))
				}
			}
		}
	}
}

func (a *auditState) flushStyle() {
	rawCSS := a.styleChunks.String()
	auditCSSText(rawCSS, "<style>", a.seenCSS, &a.findings)
	// Foreign-content <style> inside <svg>/<math> decodes HTML character references in browsers.
	decodedCSS := stdhtml.UnescapeString(rawCSS)
	if decodedCSS != rawCSS {
		auditCSSText(decodedCSS, "<style>", a.seenCSS, &a.findings)
	}
	a.inStyle = false
	a.styleChunks.Reset()
}

func (a *auditState) scan(htmlText string) {
	z := html.NewTokenizer(strings.NewReader(htmlText))
	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			if a.inStyle {
				a.flushStyle()
			}
			if errors.Is(z.Err(), io.EOF) {
				return
			}
			return
		case html.DoctypeToken:
			fields := strings.Fields(strings.ToLower(z.Token().Data))
			if len(fields) > 0 && fields[0] == "html" {
				a.doctypeCount++
			}
		case html.StartTagToken:
			tok := z.Token()
			a.handleStartTag(strings.ToLower(tok.Data), tok.Attr, false)
		case html.SelfClosingTagToken:
			tok := z.Token()
			a.handleStartTag(strings.ToLower(tok.Data), tok.Attr, true)
		case html.EndTagToken:
			if a.inStyle && strings.EqualFold(z.Token().Data, "style") {
				a.flushStyle()
			}
		case html.TextToken:
			if a.inStyle {
				a.styleChunks.WriteString(z.Token().Data)
			}
		case html.CommentToken:
			// Comments never count as doctype declarations or executable markup.
		}
	}
}

// AuditHTML returns offline self-containment and document hygiene violations for an HTML document.
func AuditHTML(htmlText string, maxBytes int) []string {
	var findings []string
	state := &auditState{seenCSS: make(map[string]struct{})}
	state.scan(htmlText)
	switch state.doctypeCount {
	case 0:
		findings = append(findings, "document: missing <!doctype html> declaration")
	case 1:
	default:
		findings = append(findings, fmt.Sprintf("document: found %d <!doctype html> declarations (expected 1)", state.doctypeCount))
	}
	findings = append(findings, state.findings...)
	if byteSize := len(htmlText); maxBytes > 0 && byteSize > maxBytes {
		findings = append(findings, fmt.Sprintf("document: size %s bytes exceeds --max-bytes %s", formatIntCommas(byteSize), formatIntCommas(maxBytes)))
	}
	return findings
}
