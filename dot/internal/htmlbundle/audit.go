package htmlbundle

import (
	"fmt"
	stdhtml "html"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

const (
	maxSrcdocDepth      = 8
	maxSrcdocExpansions = 64
)

var (
	assetAttrs = map[string][]string{
		"a":              {"ping"},
		"area":           {"ping"},
		"audio":          {"src"},
		"base":           {"href"},
		"body":           {"background"},
		"button":         {"formaction"},
		"cursor":         {"href", "xlink:href"},
		"embed":          {"src"},
		"feimage":        {"href", "xlink:href"},
		"filter":         {"href", "xlink:href"},
		"font-face-uri":  {"href", "xlink:href"},
		"form":           {"action"},
		"iframe":         {"src"},
		"image":          {"href", "xlink:href"},
		"img":            {"src", "srcset"},
		"input":          {"src", "formaction"},
		"lineargradient": {"href", "xlink:href"},
		"link":           {"href", "imagesrcset"},
		"mpath":          {"href", "xlink:href"},
		"object":         {"data"},
		"pattern":        {"href", "xlink:href"},
		"radialgradient": {"href", "xlink:href"},
		"script":         {"src", "href", "xlink:href"},
		"source":         {"src", "srcset"},
		"table":          {"background"},
		"tbody":          {"background"},
		"td":             {"background"},
		"textpath":       {"href", "xlink:href"},
		"tfoot":          {"background"},
		"th":             {"background"},
		"thead":          {"background"},
		"tr":             {"background"},
		"track":          {"src"},
		"use":            {"href", "xlink:href"},
		"video":          {"src", "poster"},
	}

	svgPresentationAttrs = map[string]bool{
		"background":       true,
		"background-image": true,
		"clip-path":        true,
		"color-profile":    true,
		"content":          true,
		"cursor":           true,
		"fill":             true,
		"filter":           true,
		"marker":           true,
		"marker-end":       true,
		"marker-mid":       true,
		"marker-start":     true,
		"mask":             true,
		"mask-image":       true,
		"offset-path":      true,
		"shape-outside":    true,
		"stroke":           true,
	}

	smilURLTargetAttrs = map[string]bool{
		"action":      true,
		"background":  true,
		"data":        true,
		"formaction":  true,
		"href":        true,
		"imagesrcset": true,
		"ping":        true,
		"poster":      true,
		"src":         true,
		"srcdoc":      true,
		"srcset":      true,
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

func isASCIIWhitespace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\f' || b == '\r'
}

// splitSrcsetURLs extracts candidate URLs per WHATWG HTML5 srcset parsing without breaking on commas inside (...) descriptors.
func splitSrcsetURLs(raw string) []string {
	var urls []string
	i, n := 0, len(raw)
	for i < n {
		for i < n && (isASCIIWhitespace(raw[i]) || raw[i] == ',') {
			i++
		}
		if i >= n {
			break
		}
		start := i
		for i < n && !isASCIIWhitespace(raw[i]) {
			i++
		}
		token := raw[start:i]
		trailingComma := strings.HasSuffix(token, ",")
		emitSrcsetToken(strings.TrimRight(token, ","), &urls)
		if trailingComma {
			continue
		}
		i = skipSrcsetDescriptor(raw, i)
	}
	return urls
}

func skipSrcsetDescriptor(raw string, start int) int {
	inParens := false
	for i := start; i < len(raw); i++ {
		switch raw[i] {
		case '(':
			inParens = true
		case ')':
			inParens = false
		case ',':
			if !inParens {
				return i + 1
			}
		}
	}
	return len(raw)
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
	seen         map[string]struct{}
	seenSrcdoc   map[string]struct{}
	seenStyle    map[string]struct{}
	srcdocCount  *int
	doctypeCount int
	depth        int
	inStyle      bool
	styleChunks  strings.Builder
}

func newAuditState(depth int, srcdocCount *int) *auditState {
	if srcdocCount == nil {
		srcdocCount = new(int)
	}
	return &auditState{
		seen:        make(map[string]struct{}),
		seenSrcdoc:  make(map[string]struct{}),
		seenStyle:   make(map[string]struct{}),
		srcdocCount: srcdocCount,
		depth:       depth,
	}
}

func isSMILURLTarget(attrName string) bool {
	t := strings.ToLower(strings.TrimSpace(attrName))
	return smilURLTargetAttrs[t] || strings.HasSuffix(t, ":href")
}

func (a *auditState) auditSMILURLTargets(lowerTag, key, val string, targetAttrs []string) {
	parts := []string{val}
	if key == "values" {
		parts = strings.Split(val, ";")
	}
	for _, part := range parts {
		raw := strings.TrimSpace(part)
		if raw == "" {
			continue
		}
		for _, target := range targetAttrs {
			for _, u := range assetCandidates(target, raw) {
				if !isFragmentOrEmpty(u) {
					a.addFinding(fmt.Sprintf("<%s %s>: non-inlined SMIL target (%s)", lowerTag, key, u))
				}
			}
		}
	}
}

func (a *auditState) auditSMILTag(lowerTag string, attrs []html.Attribute) {
	if lowerTag != "set" && lowerTag != "animate" {
		return
	}
	var targetAttrs []string
	for _, attr := range attrs {
		if attrKey(attr) == "attributename" && isSMILURLTarget(attr.Val) {
			targetAttrs = append(targetAttrs, strings.ToLower(strings.TrimSpace(attr.Val)))
		}
	}
	for _, attr := range attrs {
		key := attrKey(attr)
		if key != "from" && key != "to" && key != "by" && key != "values" {
			continue
		}
		if strings.TrimSpace(attr.Val) == "" {
			continue
		}
		auditCSSText(attr.Val, "<"+lowerTag+" "+key+">", a.seen, &a.findings)
		if len(targetAttrs) > 0 {
			a.auditSMILURLTargets(lowerTag, key, attr.Val, targetAttrs)
		}
	}
}

func (a *auditState) addFinding(msg string) {
	if _, exists := a.seen[msg]; exists {
		return
	}
	a.seen[msg] = struct{}{}
	a.findings = append(a.findings, msg)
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
			a.addFinding(fmt.Sprintf("<meta refresh>: non-inlined redirect (%s)", target))
		}
	}
}

func (a *auditState) auditSrcdoc(value string) {
	if _, exists := a.seenSrcdoc[value]; exists {
		return
	}
	a.seenSrcdoc[value] = struct{}{}
	if a.depth >= maxSrcdocDepth {
		a.addFinding("<iframe srcdoc>: exceeds max nesting depth")
		return
	}
	if *a.srcdocCount >= maxSrcdocExpansions {
		a.addFinding("<iframe srcdoc>: exceeds max nested iframe count")
		return
	}
	*a.srcdocCount++
	nested := newAuditState(a.depth+1, a.srcdocCount)
	nested.audit(value)
	for _, item := range nested.findings {
		a.addFinding("<iframe srcdoc>: " + item)
	}
}

func (a *auditState) auditElementAttrs(lowerTag string, attrs []html.Attribute) {
	allowedAttrs := assetAttrs[lowerTag]
	a.auditNavigationTag(lowerTag, attrs)
	a.auditSMILTag(lowerTag, attrs)
	for _, attr := range attrs {
		key := attrKey(attr)
		value := attr.Val
		if (key == "style" || svgPresentationAttrs[key]) && value != "" {
			auditCSSText(value, "<"+lowerTag+" "+key+">", a.seen, &a.findings)
		}
		if lowerTag == "iframe" && key == "srcdoc" && strings.TrimSpace(value) != "" {
			a.auditSrcdoc(value)
		}
		if !slices.Contains(allowedAttrs, key) {
			continue
		}
		raw := strings.TrimSpace(value)
		if raw == "" {
			continue
		}
		for _, u := range assetCandidates(key, raw) {
			if !isAllowedAssetURL(lowerTag, key, u, attrs) {
				a.addFinding(fmt.Sprintf("<%s %s>: non-inlined asset (%s)", lowerTag, key, u))
			}
		}
	}
}

func (a *auditState) auditStyleText(rawCSS string) {
	if _, exists := a.seenStyle[rawCSS]; exists {
		return
	}
	a.seenStyle[rawCSS] = struct{}{}
	auditCSSText(rawCSS, "<style>", a.seen, &a.findings)
	// Foreign-content <style> inside <svg>/<math> decodes HTML character references in browsers.
	decodedCSS := stdhtml.UnescapeString(rawCSS)
	if decodedCSS != rawCSS {
		auditCSSText(decodedCSS, "<style>", a.seen, &a.findings)
	}
}

func (a *auditState) flushStyle() {
	a.auditStyleText(a.styleChunks.String())
	a.inStyle = false
	a.styleChunks.Reset()
}

func (a *auditState) scanTokens(htmlText string) {
	z := html.NewTokenizer(strings.NewReader(htmlText))
	for {
		switch z.Next() {
		case html.ErrorToken:
			if a.inStyle {
				a.flushStyle()
			}
			return
		case html.DoctypeToken:
			fields := strings.Fields(strings.ToLower(z.Token().Data))
			if len(fields) > 0 && fields[0] == "html" {
				a.doctypeCount++
			}
		case html.StartTagToken:
			tok := z.Token()
			lowerTag := strings.ToLower(tok.Data)
			if lowerTag == "style" {
				a.inStyle = true
				a.styleChunks.Reset()
			}
			a.auditElementAttrs(lowerTag, tok.Attr)
		case html.SelfClosingTagToken:
			tok := z.Token()
			a.auditElementAttrs(strings.ToLower(tok.Data), tok.Attr)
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

func collectNodeText(n *html.Node, b *strings.Builder) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		} else {
			collectNodeText(c, b)
		}
	}
}

func (a *auditState) walkDOM(n *html.Node) {
	if n.Type == html.ElementNode {
		lowerTag := strings.ToLower(n.Data)
		a.auditElementAttrs(lowerTag, n.Attr)
		if lowerTag == "style" {
			var b strings.Builder
			collectNodeText(n, &b)
			a.auditStyleText(b.String())
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		a.walkDOM(c)
	}
}

func (a *auditState) scanDOM(htmlText string, scripting bool) {
	doc, err := html.ParseWithOptions(strings.NewReader(htmlText), html.ParseOptionEnableScripting(scripting))
	if err != nil {
		a.addFinding("document: HTML5 parser failed: " + err.Error())
		return
	}
	a.walkDOM(doc)
}

func (a *auditState) audit(htmlText string) {
	// Token pass retains exact doctype counts, duplicate attributes, and unclosed <style> text.
	a.scanTokens(htmlText)
	// Dual HTML5 tree-builder passes close tokenizer differentials for <style/>, <svg><style|title>, and <noscript>.
	a.scanDOM(htmlText, false)
	a.scanDOM(htmlText, true)
}

// AuditHTML returns offline self-containment and document hygiene violations for an HTML document.
func AuditHTML(htmlText string, maxBytes int) []string {
	var findings []string
	state := newAuditState(0, new(int))
	state.audit(htmlText)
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
