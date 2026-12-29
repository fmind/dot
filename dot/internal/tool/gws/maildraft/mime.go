package maildraft

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/quotedprintable"
	"net/mail"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/tool/gws"
)

const (
	// MaxAttachmentsBytes is Gmail's 25 MiB cap across base64-encoded attachments.
	MaxAttachmentsBytes = 25 * 1024 * 1024
	// MaxBodyBytes is the hard limit on input HTML body size.
	MaxBodyBytes = 5 * 1024 * 1024

	forbiddenAddrChars = `<>"\,; `
	quoteSpecialChars  = `,;<>@"():\.[]`
)

type addrPair struct {
	name string
	addr string
}

func isValidEmailAddr(addr string) bool {
	local, domain, sep := strings.Cut(addr, "@")
	if !sep || local == "" || domain == "" || strings.Contains(domain, "@") {
		return false
	}
	for _, r := range addr {
		if unicode.IsSpace(r) || r < 32 || r == 127 || strings.ContainsRune(forbiddenAddrChars, r) {
			return false
		}
	}
	return true
}

func parseAddrValuesStrict(values []string, flag string) ([]addrPair, error) {
	var out []addrPair
	for _, raw := range values {
		list, err := mail.ParseAddressList(raw)
		if err != nil || len(list) == 0 {
			return nil, fmt.Errorf("%s must contain valid email address(es)", flag)
		}
		for _, a := range list {
			addr := strings.TrimSpace(a.Address)
			if hasControlRune(a.Name) || !isValidEmailAddr(addr) {
				return nil, fmt.Errorf("%s must contain valid email address(es)", flag)
			}
			out = append(out, addrPair{name: strings.TrimSpace(a.Name), addr: addr})
		}
	}
	return out, nil
}

func parseAddrValuesLenient(values []string) []addrPair {
	var out []addrPair
	for _, raw := range values {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		list, err := mail.ParseAddressList(raw)
		if err != nil {
			continue
		}
		for _, a := range list {
			addr := strings.TrimSpace(a.Address)
			if !isValidEmailAddr(addr) {
				continue
			}
			out = append(out, addrPair{name: stripControlRunes(strings.TrimSpace(a.Name)), addr: addr})
		}
	}
	return out
}

func hasControlRune(s string) bool {
	for _, r := range s {
		if r < 32 || r == 127 {
			return true
		}
	}
	return false
}

func stripControlRunes(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 32 && r != 127 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func isPrintableASCII(s string) bool {
	for i := range len(s) {
		if s[i] < 32 || s[i] > 126 {
			return false
		}
	}
	return true
}

func encodeHeaderValue(val string) string {
	if isPrintableASCII(val) {
		return val
	}
	return mime.QEncoding.Encode("utf-8", val)
}

func formatRecipient(name, addr string) string {
	clean := strings.Join(strings.Fields(name), " ")
	if clean == "" {
		return addr
	}
	if !isPrintableASCII(clean) {
		return mime.QEncoding.Encode("utf-8", clean) + " <" + addr + ">"
	}
	if strings.ContainsAny(clean, quoteSpecialChars) {
		escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(clean)
		return `"` + escaped + `" <` + addr + ">"
	}
	return clean + " <" + addr + ">"
}

func dedupePairs(candidates []addrPair, exclude map[string]bool) []addrPair {
	seen := make(map[string]bool, len(exclude)+len(candidates))
	for k := range exclude {
		seen[k] = true
	}
	var out []addrPair
	for _, p := range candidates {
		key := strings.ToLower(p.addr)
		if !seen[key] {
			seen[key] = true
			out = append(out, p)
		}
	}
	return out
}

func formatPairs(pairs []addrPair) []string {
	out := make([]string, 0, len(pairs))
	for _, p := range pairs {
		out = append(out, formatRecipient(p.name, p.addr))
	}
	return out
}

func toLowerSet(pairs []addrPair) map[string]bool {
	m := make(map[string]bool, len(pairs))
	for _, p := range pairs {
		m[strings.ToLower(p.addr)] = true
	}
	return m
}

func unionSets(a, b map[string]bool) map[string]bool {
	m := make(map[string]bool, len(a)+len(b))
	for k := range a {
		m[k] = true
	}
	for k := range b {
		m[k] = true
	}
	return m
}

func resolveReplyRecipients(sendAsEmail string, toFlagPairs, ccFlagPairs []addrPair, removed map[string]bool, replyCtx *ReplyContext, replyAll bool) (toPairs, ccPairs []addrPair, err error) {
	excluded := unionSets(map[string]bool{strings.ToLower(sendAsEmail): true}, removed)
	replyPairs := parseAddrValuesLenient([]string{replyCtx.ReplyTo})
	origTo := parseAddrValuesLenient([]string{replyCtx.To})
	replyRemoved := hasOverlap(replyPairs, removed) || hasOverlap(origTo, removed)

	toPairs = dedupePairs(slices.Concat(replyPairs, toFlagPairs), excluded)
	if len(toPairs) == 0 {
		toPairs = dedupePairs(slices.Concat(origTo, toFlagPairs), excluded)
	}
	if len(toPairs) == 0 && !replyRemoved {
		all := slices.Concat(replyPairs, origTo, toFlagPairs)
		toPairs = dedupePairs(all, removed)
	}
	if len(toPairs) == 0 {
		return nil, nil, errors.New("no To recipient remains after exclusions; pass --to")
	}
	var ccCands []addrPair
	if replyAll {
		ccCands = parseAddrValuesLenient([]string{replyCtx.To, replyCtx.Cc})
	}
	ccCands = append(ccCands, ccFlagPairs...)
	return toPairs, dedupePairs(ccCands, unionSets(excluded, toLowerSet(toPairs))), nil
}

// ResolveRecipients computes deduplicated To, Cc, and Bcc header lists for new threads and replies.
func ResolveRecipients(sendAsEmail string, toFlags, ccFlags, bccFlags, removeFlags []string, replyCtx *ReplyContext, replyAll bool) (toList, ccList, bccList []string, err error) {
	removed := toLowerSet(parseAddrValuesLenient(removeFlags))
	toFlagPairs := parseAddrValuesLenient(toFlags)
	ccFlagPairs := parseAddrValuesLenient(ccFlags)
	bccFlagPairs := parseAddrValuesLenient(bccFlags)

	var toPairs, ccPairs []addrPair
	if replyCtx != nil {
		toPairs, ccPairs, err = resolveReplyRecipients(sendAsEmail, toFlagPairs, ccFlagPairs, removed, replyCtx, replyAll)
		if err != nil {
			return nil, nil, nil, err
		}
	} else {
		toPairs = dedupePairs(toFlagPairs, removed)
		if len(toPairs) == 0 {
			return nil, nil, nil, errors.New("--to is required when creating a new thread")
		}
		ccPairs = dedupePairs(ccFlagPairs, unionSets(removed, toLowerSet(toPairs)))
	}
	bccPairs := dedupePairs(bccFlagPairs, unionSets(removed, unionSets(toLowerSet(toPairs), toLowerSet(ccPairs))))
	return formatPairs(toPairs), formatPairs(ccPairs), formatPairs(bccPairs), nil
}

func hasOverlap(pairs []addrPair, set map[string]bool) bool {
	for _, p := range pairs {
		if set[strings.ToLower(p.addr)] {
			return true
		}
	}
	return false
}

type attachmentData struct {
	name      string
	mediaType string
	data      []byte
}

func validateAttachment(path string) (string, os.FileInfo, error) {
	resolved, err := fsx.RejectSymlinkChain(path, "attachment")
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil, fmt.Errorf("attachment not found: %s", path)
		}
		return "", nil, err
	}
	if gws.HasControlChar(filepath.Base(path)) {
		return "", nil, fmt.Errorf("attachment filename must not contain control characters: %s", filepath.Base(path))
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.Mode().IsRegular() {
		return "", nil, fmt.Errorf("attachment not found: %s", path)
	}
	return resolved, info, nil
}

func wrappedBase64Len(rawBytes int64) int64 {
	b64 := ((rawBytes + 2) / 3) * 4
	if b64 == 0 {
		return 0
	}
	lines := (b64 + 75) / 76
	return b64 + lines*2
}

func loadAttachments(paths []string) ([]attachmentData, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	limitMsg := fmt.Sprintf("encoded attachments exceed Gmail's %d MiB total limit", MaxAttachmentsBytes/(1024*1024))
	out := make([]attachmentData, 0, len(paths))
	var encodedTotal int64
	for _, p := range paths {
		resolved, info, err := validateAttachment(p)
		if err != nil {
			return nil, err
		}
		if encodedTotal+wrappedBase64Len(info.Size()) > MaxAttachmentsBytes {
			return nil, errors.New(limitMsg)
		}
		f, err := fsx.OpenRegularNoFollow(resolved, "attachment")
		if err != nil {
			return nil, err
		}
		remaining := MaxAttachmentsBytes - encodedTotal
		rawLimit := (remaining/4)*3 + 4
		data, rerr := io.ReadAll(io.LimitReader(f, rawLimit+1))
		_ = f.Close()
		if rerr != nil {
			return nil, rerr
		}
		encodedTotal += wrappedBase64Len(int64(len(data)))
		if encodedTotal > MaxAttachmentsBytes {
			return nil, errors.New(limitMsg)
		}
		out = append(out, attachmentData{
			name:      filepath.Base(p),
			mediaType: gws.GuessMIME(filepath.Base(p)),
			data:      data,
		})
	}
	return out, nil
}

func newBoundary() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return "dot_" + hex.EncodeToString(raw[:]), nil
}

func writeWrappedBase64(b *bytes.Buffer, data []byte) {
	enc := base64.StdEncoding.EncodeToString(data)
	for i := 0; i < len(enc); i += 76 {
		end := min(i+76, len(enc))
		b.WriteString(enc[i:end])
		b.WriteString("\r\n")
	}
}

func normalizeCRLF(s string) string {
	norm := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(s)
	return strings.ReplaceAll(norm, "\n", "\r\n")
}

// DraftSummary describes the composed draft metadata returned in JSON output.
type DraftSummary struct {
	From         string   `json:"from"`
	To           []string `json:"to"`
	Cc           []string `json:"cc"`
	Bcc          []string `json:"bcc"`
	Subject      string   `json:"subject"`
	ThreadID     *string  `json:"threadId"`
	InReplyTo    *string  `json:"inReplyTo"`
	References   *string  `json:"references"`
	MIMEType     string   `json:"mimeType"`
	HasSignature bool     `json:"hasSignature"`
	HasQuote     bool     `json:"hasQuote"`
	Attachments  []string `json:"attachments"`
}

// ComposedDraft holds the serialized RFC 5322 message, metadata, and JSON summary.
type ComposedDraft struct {
	ThreadID  string
	RawBytes  []byte
	RawLength int
	Summary   DraftSummary
}

// SendAsProfile holds the Gmail sendAs profile fields used to compose drafts.
type SendAsProfile struct {
	SendAsEmail string `json:"sendAsEmail"`
	DisplayName string `json:"displayName"`
	Signature   string `json:"signature"`
	IsDefault   bool   `json:"isDefault"`
}

// GmailHeader represents one RFC 5322 header in a Gmail API message payload.
type GmailHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// GmailBody holds the base64url-encoded body payload of a Gmail MIME part.
type GmailBody struct {
	Data string `json:"data"`
}

// GmailPayload represents one Gmail API message MIME tree node.
type GmailPayload struct {
	MIMEType string         `json:"mimeType"`
	Filename string         `json:"filename"`
	Headers  []GmailHeader  `json:"headers"`
	Body     *GmailBody     `json:"body"`
	Parts    []GmailPayload `json:"parts"`
}

// GmailMessage holds the fields of a Gmail API message resource used by maildraft.
type GmailMessage struct {
	ID       string        `json:"id"`
	ThreadID string        `json:"threadId"`
	Snippet  string        `json:"snippet"`
	Payload  *GmailPayload `json:"payload"`
}

// ComposeInput holds parameters for ComposeDraftPayload.
type ComposeInput struct {
	BodyHTML         string
	BodyPrevalidated bool
	SendAs           SendAsProfile
	To               []string
	Cc               []string
	Bcc              []string
	Remove           []string
	Subject          string
	ParentMsg        *GmailMessage
	ReplyAll         bool
	Attachments      []string
}

func writeQuotedPrintable(b *bytes.Buffer, content string) {
	qw := quotedprintable.NewWriter(b)
	_, _ = io.WriteString(qw, content)
	_ = qw.Close()
}

func buildAlternativePart(boundary, plainBody, htmlBody string) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "--%s\r\n", boundary)
	b.WriteString("Content-Type: text/plain; charset=\"utf-8\"\r\n")
	b.WriteString("Content-Transfer-Encoding: quoted-printable\r\n\r\n")
	writeQuotedPrintable(&b, normalizeCRLF(plainBody))
	b.WriteString("\r\n")
	fmt.Fprintf(&b, "--%s\r\n", boundary)
	b.WriteString("Content-Type: text/html; charset=\"utf-8\"\r\n")
	b.WriteString("Content-Transfer-Encoding: quoted-printable\r\n\r\n")
	writeQuotedPrintable(&b, normalizeCRLF(htmlBody))
	b.WriteString("\r\n")
	fmt.Fprintf(&b, "--%s--\r\n", boundary)
	return b.Bytes()
}

func optStringPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

type threadFields struct {
	replyCtx    *ReplyContext
	threadID    string
	inReplyTo   string
	references  string
	subject     string
	quoteHTML   string
	quoteText   string
	sendAsEmail string
	fromHeader  string
}

func resolveThreadFields(in ComposeInput) (threadFields, error) {
	sendAsEmail := strings.TrimSpace(in.SendAs.SendAsEmail)
	if sendAsEmail == "" || !isValidEmailAddr(sendAsEmail) {
		return threadFields{}, errors.New("sendAs profile is missing a valid sendAsEmail")
	}
	tf := threadFields{
		sendAsEmail: sendAsEmail,
		fromHeader:  formatRecipient(strings.TrimSpace(in.SendAs.DisplayName), sendAsEmail),
	}
	if in.ParentMsg != nil {
		rc, err := ExtractReplyContext(in.ParentMsg)
		if err != nil {
			return threadFields{}, err
		}
		tf.replyCtx = &rc
		tf.threadID = rc.ThreadID
		tf.inReplyTo = rc.MessageID
		tf.references = rc.References
		tf.subject = strings.TrimSpace(in.Subject)
		if tf.subject == "" {
			tf.subject = rc.Subject
		}
		tf.quoteHTML, tf.quoteText = BuildQuoteBlocks(rc)
	} else {
		tf.subject = strings.TrimSpace(in.Subject)
		if tf.subject == "" {
			return threadFields{}, errors.New("--subject is required when creating a new thread")
		}
	}
	if controlCharRE.MatchString(tf.subject) {
		return threadFields{}, errors.New("--subject must not contain control characters")
	}
	return tf, nil
}

// ComposeDraftPayload constructs an RFC 5322 multipart/alternative (or multipart/mixed) message and summary.
func ComposeDraftPayload(in ComposeInput) (ComposedDraft, error) {
	validated := in.BodyHTML
	if !in.BodyPrevalidated {
		var err error
		validated, err = ValidateHTMLFragment(in.BodyHTML)
		if err != nil {
			return ComposedDraft{}, err
		}
	}
	coreHTML := UnwrapOuterDirLTR(validated)
	coreText := HTMLToText(coreHTML)
	tf, err := resolveThreadFields(in)
	if err != nil {
		return ComposedDraft{}, err
	}
	sigHTML := strings.TrimSpace(in.SendAs.Signature)
	sigBlockHTML, sigBlockText := "", ""
	if sigHTML != "" {
		sigBlockHTML = `<br clear="all"><div><br></div><div dir="ltr" class="gmail_signature" data-smartmail="gmail_signature">` + sigHTML + `</div>`
		if sigText := HTMLToText(sigHTML); sigText != "" {
			sigBlockText = "\n\n-- \n" + sigText
		}
	}
	toList, ccList, bccList, err := ResolveRecipients(tf.sendAsEmail, in.To, in.Cc, in.Bcc, in.Remove, tf.replyCtx, in.ReplyAll)
	if err != nil {
		return ComposedDraft{}, err
	}
	atts, err := loadAttachments(in.Attachments)
	if err != nil {
		return ComposedDraft{}, err
	}
	altBoundary, err := newBoundary()
	if err != nil {
		return ComposedDraft{}, err
	}
	var msg bytes.Buffer
	writeHeaders(&msg, tf, toList, ccList, bccList)
	plainBody := coreText + sigBlockText + tf.quoteText + "\n"
	htmlBody := `<div dir="ltr">` + coreHTML + sigBlockHTML + `</div>` + tf.quoteHTML
	mimeType := "multipart/alternative"
	if len(atts) == 0 {
		fmt.Fprintf(&msg, "Content-Type: multipart/alternative; boundary=%q\r\n\r\n", altBoundary)
		msg.Write(buildAlternativePart(altBoundary, plainBody, htmlBody))
	} else {
		mimeType = "multipart/mixed"
		mixedBoundary, berr := newBoundary()
		if berr != nil {
			return ComposedDraft{}, berr
		}
		fmt.Fprintf(&msg, "Content-Type: multipart/mixed; boundary=%q\r\n\r\n", mixedBoundary)
		fmt.Fprintf(&msg, "--%s\r\n", mixedBoundary)
		fmt.Fprintf(&msg, "Content-Type: multipart/alternative; boundary=%q\r\n\r\n", altBoundary)
		msg.Write(buildAlternativePart(altBoundary, plainBody, htmlBody))
		msg.WriteString("\r\n")
		for _, att := range atts {
			ct := mime.FormatMediaType(att.mediaType, map[string]string{"name": att.name})
			cd := mime.FormatMediaType("attachment", map[string]string{"filename": att.name})
			if ct == "" || cd == "" {
				return ComposedDraft{}, fmt.Errorf("invalid attachment MIME header for %q", att.name)
			}
			fmt.Fprintf(&msg, "--%s\r\n", mixedBoundary)
			fmt.Fprintf(&msg, "Content-Type: %s\r\n", ct)
			msg.WriteString("Content-Transfer-Encoding: base64\r\n")
			fmt.Fprintf(&msg, "Content-Disposition: %s\r\n\r\n", cd)
			writeWrappedBase64(&msg, att.data)
		}
		fmt.Fprintf(&msg, "--%s--\r\n", mixedBoundary)
	}
	attNames := make([]string, 0, len(atts))
	for _, a := range atts {
		attNames = append(attNames, a.name)
	}
	rawBytes := msg.Bytes()
	if !utf8.Valid(rawBytes) {
		return ComposedDraft{}, errors.New("composed MIME message is not valid UTF-8")
	}
	return ComposedDraft{
		ThreadID:  tf.threadID,
		RawBytes:  rawBytes,
		RawLength: (len(rawBytes)*4 + 2) / 3,
		Summary: DraftSummary{
			From:         tf.fromHeader,
			To:           toList,
			Cc:           ccList,
			Bcc:          bccList,
			Subject:      tf.subject,
			ThreadID:     optStringPtr(tf.threadID),
			InReplyTo:    optStringPtr(tf.inReplyTo),
			References:   optStringPtr(tf.references),
			MIMEType:     mimeType,
			HasSignature: sigHTML != "",
			HasQuote:     tf.quoteHTML != "",
			Attachments:  attNames,
		},
	}, nil
}

func writeHeaders(msg *bytes.Buffer, tf threadFields, toList, ccList, bccList []string) {
	msg.WriteString("MIME-Version: 1.0\r\n")
	fmt.Fprintf(msg, "From: %s\r\n", tf.fromHeader)
	fmt.Fprintf(msg, "To: %s\r\n", strings.Join(toList, ", "))
	fmt.Fprintf(msg, "Subject: %s\r\n", encodeHeaderValue(tf.subject))
	if len(ccList) > 0 {
		fmt.Fprintf(msg, "Cc: %s\r\n", strings.Join(ccList, ", "))
	}
	if len(bccList) > 0 {
		fmt.Fprintf(msg, "Bcc: %s\r\n", strings.Join(bccList, ", "))
	}
	if tf.inReplyTo != "" {
		fmt.Fprintf(msg, "In-Reply-To: %s\r\n", tf.inReplyTo)
	}
	if tf.references != "" {
		fmt.Fprintf(msg, "References: %s\r\n", tf.references)
	}
}
