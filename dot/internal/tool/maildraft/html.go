// Package maildraft validates, composes, and creates or updates rich HTML Gmail drafts via isolated gws.
package maildraft

import (
	"encoding/base64"
	"errors"
	"fmt"
	stdhtml "html"
	"mime"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

var (
	controlCharRE = regexp.MustCompile(`[\x00-\x1f\x7f]`)
	htmlTagRE     = regexp.MustCompile(`(?i)<\s*(?:p|div|br|hr|mark|ul|ol|li|table|thead|tbody|tr|td|th|blockquote|strong|b|em|i|u|a|code|pre|span|h[1-6])\b`)
	scriptStyleRE = regexp.MustCompile(`(?i)<\s*(?:script|style)\b`)
	preBlockRE    = regexp.MustCompile(`(?is)<pre\b[^>]*>.*?</pre>`)
	codeBlockRE   = regexp.MustCompile(`(?is)<code\b[^>]*>.*?</code>`)
	bodyInnerRE   = regexp.MustCompile(`(?is)<body\b[^>]*>(.*)</body>`)
	divTokenRE    = regexp.MustCompile(`(?i)<(/?)div\b[^>]*>`)
	openDirLTRRE  = regexp.MustCompile(`(?i)\A<div\s+dir=["']ltr["']\s*>`)
	blockTagRE    = regexp.MustCompile(`(?i)</?(?:address|article|aside|blockquote|br|dd|div|dl|dt|fieldset|figcaption|figure|footer|form|h[1-6]|header|hr|li|main|nav|ol|p|pre|section|table|tbody|td|tfoot|th|thead|tr|ul)\b[^>]*>`)
	multiNLRE     = regexp.MustCompile(`\n{3,}`)
	anyTagRE      = regexp.MustCompile(`<[^>]+>`)

	markdownPatterns = []struct {
		re  *regexp.Regexp
		msg string
	}{
		{regexp.MustCompile(`(?m)^\s{0,3}#{1,6}\s+\S`), "raw Markdown heading found in HTML body; use <p><strong>...</strong></p>"},
		{regexp.MustCompile(`\*\*[^*\n]+\*\*`), "raw Markdown **bold** found in HTML body; use <strong>...</strong>"},
		{regexp.MustCompile(`\[[^\]\n]+\]\(https?://[^)\s]+\)`), `raw Markdown [text](url) link found in HTML body; use <a href="...">...</a>`},
		{regexp.MustCompile("(?m)^\\s*`{3,}"), "raw Markdown code fence (```) found in HTML body; use <pre><code>...</code></pre>"},
		{regexp.MustCompile("`[^`\\n]+`"), "raw Markdown `inline code` found in HTML body; use plain prose or <code>...</code>"},
		{regexp.MustCompile(`(?m)^\s*\|?[^\n|]+\|[^\n]*\n\s*\|?\s*:?-{3,}:?\s*(?:\|\s*:?-{3,}:?\s*)+\|?\s*$`), "raw Markdown table found in HTML body; use <table><tr><th>...</th></tr>...</table>"},
	}

	safeQuoteTags = map[string]bool{
		"a": true, "b": true, "blockquote": true, "br": true, "code": true,
		"div": true, "em": true, "h1": true, "h2": true, "h3": true, "h4": true,
		"h5": true, "h6": true, "hr": true, "i": true, "li": true, "mark": true,
		"ol": true, "p": true, "pre": true, "span": true, "strong": true,
		"table": true, "tbody": true, "td": true, "th": true, "thead": true,
		"tr": true, "u": true, "ul": true,
	}
	voidQuoteTags   = map[string]bool{"br": true, "hr": true}
	dropContentTags = map[string]bool{"script": true, "style": true, "title": true, "iframe": true, "object": true, "noscript": true, "template": true}
	textSkipTags    = map[string]bool{"script": true, "style": true, "title": true}
	safeDirValues   = map[string]bool{"ltr": true, "rtl": true, "auto": true}
	blockStartTags  = map[string]bool{"p": true, "div": true, "tr": true, "blockquote": true, "pre": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true}
	blockEndPara    = map[string]bool{"p": true, "blockquote": true, "pre": true, "ul": true, "ol": true, "table": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true}
)

// UnwrapOuterDirLTR removes a single outer <div dir="ltr">...</div> wrapper if balanced.
func UnwrapOuterDirLTR(fragment string) string {
	stripped := strings.TrimSpace(fragment)
	openLoc := openDirLTRRE.FindStringIndex(stripped)
	if openLoc == nil || !strings.HasSuffix(strings.ToLower(stripped), "</div>") {
		return stripped
	}
	tokens := divTokenRE.FindAllStringSubmatchIndex(stripped, -1)
	if len(tokens) == 0 {
		return stripped
	}
	depth := 0
	for idx, tok := range tokens {
		if stripped[tok[2]:tok[3]] == "/" {
			depth--
		} else {
			depth++
		}
		if depth == 0 && idx < len(tokens)-1 {
			return stripped
		}
	}
	if depth == 0 {
		return strings.TrimSpace(stripped[openLoc[1]:tokens[len(tokens)-1][0]])
	}
	return stripped
}

type hrefAnchor struct {
	href  string
	start int
}

func popSkipStack(stack *[]string, tag string) {
	for i, v := range slices.Backward(*stack) {
		if v == tag {
			*stack = (*stack)[:i]
			return
		}
	}
}

func attrValue(attrs []html.Attribute, name string) string {
	for _, a := range attrs {
		if strings.EqualFold(a.Key, name) {
			return a.Val
		}
	}
	return ""
}

func handleTextStartTag(tag string, attrs []html.Attribute, isSelfClosing bool, out *strings.Builder, hrefs *[]hrefAnchor, skip *[]string) {
	if textSkipTags[tag] && !isSelfClosing {
		*skip = append(*skip, tag)
		return
	}
	if len(*skip) > 0 {
		return
	}
	switch {
	case tag == "br":
		out.WriteByte('\n')
	case tag == "hr":
		out.WriteString("\n---\n\n")
	case tag == "li":
		out.WriteString("\n- ")
	case blockStartTags[tag]:
		if s := out.String(); s != "" && !strings.HasSuffix(s, "\n") {
			out.WriteByte('\n')
		}
	case tag == "a" && !isSelfClosing:
		*hrefs = append(*hrefs, hrefAnchor{href: attrValue(attrs, "href"), start: out.Len()})
	}
}

func handleTextEndTag(tag string, out *strings.Builder, hrefs *[]hrefAnchor, skip *[]string) {
	if len(*skip) > 0 {
		if slices.Contains(*skip, tag) {
			popSkipStack(skip, tag)
		}
		return
	}
	switch {
	case blockEndPara[tag]:
		out.WriteString("\n\n")
	case tag == "div" || tag == "tr":
		out.WriteByte('\n')
	case tag == "td" || tag == "th":
		out.WriteByte('\t')
	case tag == "a" && len(*hrefs) > 0:
		anchor := (*hrefs)[len(*hrefs)-1]
		*hrefs = (*hrefs)[:len(*hrefs)-1]
		href := strings.TrimSpace(anchor.href)
		low := strings.ToLower(href)
		if href != "" && (strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://")) {
			if !strings.Contains(out.String()[anchor.start:], href) {
				out.WriteString(" (" + href + ")")
			}
		}
	}
}

// HTMLToText converts an HTML fragment into readable plain text while preserving HTTP links.
func HTMLToText(fragment string) string {
	var out strings.Builder
	var hrefs []hrefAnchor
	var skip []string
	z := html.NewTokenizer(strings.NewReader(fragment))
	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			return normalizePlainText(out.String())
		case html.StartTagToken:
			tok := z.Token()
			handleTextStartTag(strings.ToLower(tok.Data), tok.Attr, false, &out, &hrefs, &skip)
		case html.SelfClosingTagToken:
			tok := z.Token()
			handleTextStartTag(strings.ToLower(tok.Data), tok.Attr, true, &out, &hrefs, &skip)
		case html.EndTagToken:
			handleTextEndTag(strings.ToLower(z.Token().Data), &out, &hrefs, &skip)
		case html.TextToken:
			if len(skip) == 0 {
				out.WriteString(z.Token().Data)
			}
		case html.CommentToken, html.DoctypeToken:
		}
	}
}

func normalizePlainText(raw string) string {
	lines := strings.Split(raw, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t\r")
	}
	collapsed := strings.Join(lines, "\n")
	return strings.TrimSpace(multiNLRE.ReplaceAllString(collapsed, "\n\n"))
}

func isASCIIDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func safeQuoteAttrs(tag string, attrs []html.Attribute) string {
	var b strings.Builder
	for _, attr := range attrs {
		name := strings.ToLower(attr.Key)
		val := strings.TrimSpace(attr.Val)
		low := strings.ToLower(val)
		switch {
		case name == "dir" && safeDirValues[low]:
			b.WriteString(` dir="` + low + `"`)
		case tag == "a" && name == "href" &&
			(strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "mailto:")) &&
			!controlCharRE.MatchString(val):
			b.WriteString(` href="` + stdhtml.EscapeString(val) + `"`)
		case (tag == "td" || tag == "th") && (name == "colspan" || name == "rowspan") && isASCIIDigits(val):
			b.WriteString(" " + name + `="` + val + `"`)
		}
	}
	return b.String()
}

type quoteSanitizer struct {
	out  strings.Builder
	open []string
	drop []string
}

func (s *quoteSanitizer) start(tag string, attrs []html.Attribute) {
	if dropContentTags[tag] {
		s.drop = append(s.drop, tag)
		return
	}
	if len(s.drop) > 0 || !safeQuoteTags[tag] {
		return
	}
	s.out.WriteString("<" + tag + safeQuoteAttrs(tag, attrs) + ">")
	if !voidQuoteTags[tag] {
		s.open = append(s.open, tag)
	}
}

func (s *quoteSanitizer) selfClosing(tag string, attrs []html.Attribute) {
	if len(s.drop) > 0 || !safeQuoteTags[tag] {
		return
	}
	s.out.WriteString("<" + tag + safeQuoteAttrs(tag, attrs) + ">")
	if !voidQuoteTags[tag] {
		s.out.WriteString("</" + tag + ">")
	}
}

func (s *quoteSanitizer) end(tag string) {
	if len(s.drop) > 0 {
		if slices.Contains(s.drop, tag) {
			popSkipStack(&s.drop, tag)
		}
		return
	}
	if !slices.Contains(s.open, tag) {
		return
	}
	for len(s.open) > 0 {
		popped := s.open[len(s.open)-1]
		s.open = s.open[:len(s.open)-1]
		s.out.WriteString("</" + popped + ">")
		if popped == tag {
			return
		}
	}
}

func (s *quoteSanitizer) finish() string {
	for _, tag := range slices.Backward(s.open) {
		s.out.WriteString("</" + tag + ">")
	}
	return s.out.String()
}

// SanitizeQuotedHTML applies an allowlist sanitizer and balances tags for quoted reply history.
func SanitizeQuotedHTML(fragment string) string {
	var s quoteSanitizer
	z := html.NewTokenizer(strings.NewReader(fragment))
	for {
		switch z.Next() {
		case html.ErrorToken:
			return s.finish()
		case html.StartTagToken:
			tok := z.Token()
			s.start(strings.ToLower(tok.Data), tok.Attr)
		case html.SelfClosingTagToken:
			tok := z.Token()
			s.selfClosing(strings.ToLower(tok.Data), tok.Attr)
		case html.EndTagToken:
			s.end(strings.ToLower(z.Token().Data))
		case html.TextToken:
			if len(s.drop) == 0 {
				s.out.WriteString(stdhtml.EscapeString(z.Token().Data))
			}
		case html.CommentToken, html.DoctypeToken:
		}
	}
}

var forbiddenDraftTags = map[string]bool{
	"script": true, "style": true, "iframe": true, "object": true,
	"embed": true, "svg": true, "math": true, "form": true,
	"meta": true, "link": true, "base": true,
	"noscript": true, "template": true,
}

var draftSingleURLAttrs = map[string]bool{
	"href": true, "src": true, "formaction": true, "action": true,
	"poster": true, "background": true, "xlink:href": true,
}

func isAllowedDraftURL(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" || strings.HasPrefix(s, "#") {
		return true
	}
	lower := strings.ToLower(s)
	for _, p := range []string{"https://", "http://", "mailto:"} {
		if strings.HasPrefix(lower, p) {
			return true
		}
	}
	return false
}

func validateDraftAttr(attr html.Attribute) error {
	key := strings.ToLower(attr.Key)
	if attr.Namespace != "" {
		key = strings.ToLower(attr.Namespace) + ":" + key
	}
	if strings.HasPrefix(key, "on") {
		return fmt.Errorf("disallowed event handler attribute %q in HTML body", attr.Key)
	}
	if draftSingleURLAttrs[key] && !isAllowedDraftURL(attr.Val) {
		return fmt.Errorf("disallowed URL scheme in %s attribute", attr.Key)
	}
	if key == "ping" {
		for u := range strings.FieldsSeq(attr.Val) {
			if !isAllowedDraftURL(u) {
				return fmt.Errorf("disallowed URL scheme in %s attribute", attr.Key)
			}
		}
	}
	if key == "srcset" {
		for cand := range strings.SplitSeq(attr.Val, ",") {
			fields := strings.Fields(cand)
			if len(fields) == 0 || !isAllowedDraftURL(fields[0]) {
				return fmt.Errorf("disallowed URL scheme in %s attribute", attr.Key)
			}
		}
	}
	return nil
}

func validateDraftHTMLSafety(fragment string) error {
	doc, err := html.ParseWithOptions(
		strings.NewReader("<html><body>"+fragment+"</body></html>"),
		html.ParseOptionEnableScripting(false),
	)
	if err != nil {
		return fmt.Errorf("invalid HTML fragment: %w", err)
	}
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		tag := strings.ToLower(n.Data)
		if forbiddenDraftTags[tag] {
			return fmt.Errorf("unsupported <%s> tag found in HTML body", tag)
		}
		for _, attr := range n.Attr {
			if err := validateDraftAttr(attr); err != nil {
				return err
			}
		}
	}
	return nil
}

// ValidateHTMLFragment checks that the authored email body is rich HTML without raw Markdown syntax.
func ValidateHTMLFragment(fragment string) (string, error) {
	cleaned := strings.TrimSpace(fragment)
	if cleaned == "" {
		return "", errors.New("email HTML body is empty; supply a non-empty UTF-8 HTML fragment")
	}
	if m := bodyInnerRE.FindStringSubmatch(cleaned); len(m) == 2 {
		cleaned = strings.TrimSpace(m[1])
	}
	if scriptStyleRE.MatchString(cleaned) {
		return "", errors.New("unsupported <script> or <style> tag found in HTML body; use inline styles only")
	}
	if err := validateDraftHTMLSafety(cleaned); err != nil {
		return "", err
	}
	if !htmlTagRE.MatchString(cleaned) {
		return "", errors.New(`plain-text body rejected: write an HTML fragment (<p>, <ul><li>, <strong>, <a href="...">)`)
	}
	stripped := codeBlockRE.ReplaceAllString(preBlockRE.ReplaceAllString(cleaned, ""), "")
	textOnly := anyTagRE.ReplaceAllString(blockTagRE.ReplaceAllString(stripped, "\n"), "")
	for _, pat := range markdownPatterns {
		if pat.re.MatchString(textOnly) {
			return "", errors.New(pat.msg)
		}
	}
	return cleaned, nil
}

// DecodeB64URLBytes decodes a padded or unpadded URL-safe base64 string into bytes.
func DecodeB64URLBytes(data string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(strings.TrimRight(data, "="))
}

func headersMap(payload map[string]any) map[string]string { //allow:dynamic-map walks dynamic Gmail API MIME part trees
	out := make(map[string]string)
	items, _ := payload["headers"].([]any)
	for _, raw := range items {
		item, ok := raw.(map[string]any) //allow:dynamic-map walks dynamic Gmail API MIME part trees
		if !ok {
			continue
		}
		name := strings.TrimSpace(asString(item["name"]))
		value := strings.TrimSpace(asString(item["value"]))
		if name == "" {
			continue
		}
		low := strings.ToLower(name)
		if _, exists := out[low]; !exists {
			out[low] = value
		}
	}
	return out
}

// windows1252Table maps bytes 0x80-0x9F to their Unicode code points per WHATWG Encoding.
var windows1252Table = [32]rune{
	0x20AC, 0x0081, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x008D, 0x017D, 0x008F,
	0x0090, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x009D, 0x017E, 0x0178,
}

func decodeSingleByte(data []byte, win1252 bool) string {
	var b strings.Builder
	b.Grow(len(data))
	for _, c := range data {
		if win1252 && c >= 0x80 && c <= 0x9F {
			b.WriteRune(windows1252Table[c-0x80])
			continue
		}
		b.WriteRune(rune(c))
	}
	return b.String()
}

func decodeMIMEBody(part map[string]any) (string, bool) { //allow:dynamic-map walks dynamic Gmail API MIME part trees
	body, ok := part["body"].(map[string]any) //allow:dynamic-map walks dynamic Gmail API MIME part trees
	if !ok {
		return "", false
	}
	data := asString(body["data"])
	if data == "" {
		return "", false
	}
	decoded, err := DecodeB64URLBytes(data)
	if err != nil {
		return "", false
	}
	if utf8.Valid(decoded) {
		return string(decoded), true
	}
	charset := ""
	if ct := headersMap(part)["content-type"]; ct != "" {
		if _, params, perr := mime.ParseMediaType(ct); perr == nil {
			charset = strings.ToLower(strings.TrimSpace(params["charset"]))
		}
	}
	switch charset {
	case "windows-1252", "cp1252":
		return decodeSingleByte(decoded, true), true
	case "iso-8859-1", "latin1", "latin-1", "iso_8859-1":
		return decodeSingleByte(decoded, false), true
	default:
		return strings.ToValidUTF8(string(decoded), "\uFFFD"), true
	}
}

func findMIMEPart(part map[string]any, targetMIME string) (string, bool) { //allow:dynamic-map walks dynamic Gmail API MIME part trees
	if asString(part["filename"]) != "" {
		return "", false
	}
	if strings.HasPrefix(strings.ToLower(headersMap(part)["content-disposition"]), "attachment") {
		return "", false
	}
	if strings.EqualFold(asString(part["mimeType"]), targetMIME) {
		if text, ok := decodeMIMEBody(part); ok {
			return text, true
		}
	}
	children, _ := part["parts"].([]any)
	for _, raw := range children {
		child, ok := raw.(map[string]any) //allow:dynamic-map walks dynamic Gmail API MIME part trees
		if !ok {
			continue
		}
		if found, hit := findMIMEPart(child, targetMIME); hit {
			return found, true
		}
	}
	return "", false
}

// ExtractAttachmentNames recursively collects non-empty MIME attachment filenames from a Gmail payload.
func ExtractAttachmentNames(part map[string]any) []string { //allow:dynamic-map walks dynamic Gmail API MIME part trees
	names := []string{}
	if fn := strings.TrimSpace(asString(part["filename"])); fn != "" {
		names = append(names, fn)
	}
	children, _ := part["parts"].([]any)
	for _, raw := range children {
		if child, ok := raw.(map[string]any); ok { //allow:dynamic-map walks dynamic Gmail API MIME part trees
			names = append(names, ExtractAttachmentNames(child)...)
		}
	}
	return names
}

// CollectPartMIMETypes recursively collects child MIME types from a Gmail payload.
func CollectPartMIMETypes(part map[string]any) []string { //allow:dynamic-map walks dynamic Gmail API MIME part trees
	mimes := []string{}
	children, _ := part["parts"].([]any)
	for _, raw := range children {
		child, ok := raw.(map[string]any) //allow:dynamic-map walks dynamic Gmail API MIME part trees
		if !ok {
			continue
		}
		if mt := asString(child["mimeType"]); mt != "" {
			mimes = append(mimes, mt)
		}
		if _, has := child["parts"]; has {
			mimes = append(mimes, CollectPartMIMETypes(child)...)
		}
	}
	return mimes
}

// ReplyContext holds threading headers, participants, and sanitized quote markup from a parent message.
type ReplyContext struct {
	ThreadID   string
	MessageID  string
	References string
	Subject    string
	From       string
	ReplyTo    string
	To         string
	Cc         string
	Date       string
	QuotedHTML string
	QuotedText string
}

// ExtractReplyContext extracts threading headers and sanitized quoted content from a parent Gmail message.
func ExtractReplyContext(parentMsg map[string]any) (ReplyContext, error) { //allow:dynamic-map walks dynamic Gmail API MIME part trees
	threadID := strings.TrimSpace(asString(parentMsg["threadId"]))
	payload, ok := parentMsg["payload"].(map[string]any) //allow:dynamic-map walks dynamic Gmail API MIME part trees
	if threadID == "" || !ok {
		return ReplyContext{}, errors.New("parent message is missing threadId or payload; fetch with format=full")
	}
	headers := headersMap(payload)
	messageID := strings.Join(strings.Fields(headers["message-id"]), " ")
	if messageID == "" || controlCharRE.MatchString(messageID) {
		return ReplyContext{}, errors.New("parent message is missing a valid Message-ID header")
	}
	existingRefs := strings.Join(strings.Fields(headers["references"]), " ")
	if controlCharRE.MatchString(existingRefs) {
		return ReplyContext{}, errors.New("parent message contains control characters in References header")
	}
	references := existingRefs
	if !containsWord(existingRefs, messageID) {
		references = strings.TrimSpace(existingRefs + " " + messageID)
	}
	rawSubject := strings.Join(strings.Fields(headers["subject"]), " ")
	subject := rawSubject
	if rawSubject != "" && !strings.HasPrefix(strings.ToLower(rawSubject), "re:") {
		subject = "Re: " + rawSubject
	}

	parentHTML, hasHTML := findMIMEPart(payload, "text/html")
	parentText, hasText := findMIMEPart(payload, "text/plain")
	switch {
	case hasHTML:
		if m := bodyInnerRE.FindStringSubmatch(parentHTML); len(m) == 2 {
			parentHTML = strings.TrimSpace(m[1])
		} else {
			parentHTML = strings.TrimSpace(parentHTML)
		}
		if !hasText {
			parentText = HTMLToText(parentHTML)
		}
		parentHTML = SanitizeQuotedHTML(parentHTML)
	case hasText:
		parentText = strings.TrimSpace(parentText)
		norm := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(parentText)
		parentHTML = `<div dir="ltr">` + strings.ReplaceAll(stdhtml.EscapeString(norm), "\n", "<br>") + `</div>`
	default:
		parentText = strings.TrimSpace(asString(parentMsg["snippet"]))
		parentHTML = `<div dir="ltr">` + stdhtml.EscapeString(parentText) + `</div>`
	}

	from := headers["from"]
	replyTo := headers["reply-to"]
	if replyTo == "" {
		replyTo = from
	}
	return ReplyContext{
		ThreadID:   threadID,
		MessageID:  messageID,
		References: references,
		Subject:    subject,
		From:       from,
		ReplyTo:    replyTo,
		To:         headers["to"],
		Cc:         headers["cc"],
		Date:       headers["date"],
		QuotedHTML: parentHTML,
		QuotedText: parentText,
	}, nil
}

func containsWord(text, target string) bool {
	for w := range strings.FieldsSeq(text) {
		if w == target {
			return true
		}
	}
	return false
}

// BuildQuoteBlocks renders Gmail-style HTML and plain-text reply quote blocks.
func BuildQuoteBlocks(ctx ReplyContext) (quoteHTML, quoteText string) {
	var senderHTML string
	if parsed, err := mail.ParseAddress(ctx.From); err == nil {
		switch {
		case parsed.Name != "" && parsed.Address != "":
			senderHTML = stdhtml.EscapeString(parsed.Name) + ` &lt;<a href="mailto:` + stdhtml.EscapeString(parsed.Address) + `">` + stdhtml.EscapeString(parsed.Address) + `</a>&gt;`
		case parsed.Address != "":
			senderHTML = `<a href="mailto:` + stdhtml.EscapeString(parsed.Address) + `">` + stdhtml.EscapeString(parsed.Address) + `</a>`
		}
	}
	if senderHTML == "" {
		sender := ctx.From
		if sender == "" {
			sender = "sender"
		}
		senderHTML = stdhtml.EscapeString(sender)
	}
	when := ""
	if ctx.Date != "" {
		when = "On " + ctx.Date + ", "
	}
	whenHTML := ""
	if ctx.Date != "" {
		whenHTML = "On " + stdhtml.EscapeString(ctx.Date) + ", "
	}
	quoteHTML = `<br><div class="gmail_quote gmail_quote_container">` +
		`<div dir="ltr" class="gmail_attr">` + whenHTML + senderHTML + ` wrote:<br></div>` +
		`<blockquote class="gmail_quote" style="margin:0px 0px 0px 0.8ex;border-left:1px solid rgb(204,204,204);padding-left:1ex">` +
		ctx.QuotedHTML + `</blockquote></div>`

	lines := strings.Split(ctx.QuotedText, "\n")
	for i, line := range lines {
		if line != "" {
			lines[i] = "> " + line
		} else {
			lines[i] = ">"
		}
	}
	quoteText = "\n\n" + when + ctx.From + " wrote:\n" + strings.Join(lines, "\n")
	return quoteHTML, quoteText
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}
