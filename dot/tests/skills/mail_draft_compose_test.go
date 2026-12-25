package skills_test

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestComposeNewThreadAndSignature(t *testing.T) {
	t.Parallel()
	body := `<p>Bonjour Alice,</p><p><strong>We can enable the new rule on Monday.</strong></p><ul><li><strong>Scope:</strong> production API gateway (<a href="https://example.com/pr/42">PR #42</a>).</li></ul>`
	bodyFile := writeFile(t, t.TempDir(), "body.html", body)
	res, calls := runDraftEmail(t, map[string]any{}, bodyFile, "--to", "Alice Martin <alice@example.com>", "--cc", "team@fmind.ai", "--subject", "Action required: API gateway rule")
	if res.ExitCode != 0 {
		t.Fatalf("compose failed: %+v", res)
	}
	msg, parts := lastUploadedMIME(t, calls)
	if !strings.Contains(msg.Header.Get("From"), "github@fmind.dev") ||
		msg.Header.Get("To") != "Alice Martin <alice@example.com>" ||
		msg.Header.Get("Cc") != "team@fmind.ai" ||
		msg.Header.Get("Subject") != "Action required: API gateway rule" {
		t.Fatalf("unexpected headers: %+v", msg.Header)
	}
	if len(parts) != 2 || parts[0].contentType != "text/plain" || parts[1].contentType != "text/html" {
		t.Fatalf("unexpected parts: %+v", parts)
	}
	plain := strings.ReplaceAll(parts[0].body, "\r\n", "\n")
	if !strings.Contains(plain, "Bonjour Alice,") || !strings.Contains(plain, "https://example.com/pr/42") || !strings.Contains(plain, "-- \nMédéric HURIER (Fmind)") {
		t.Fatalf("unexpected plain body:\n%s", plain)
	}
	if !strings.HasPrefix(parts[1].body, `<div dir="ltr">`) || !strings.Contains(parts[1].body, `class="gmail_signature"`) || !strings.Contains(parts[1].body, sampleSigHTML) {
		t.Fatalf("unexpected html body:\n%s", parts[1].body)
	}
}

func TestComposeReplyPreservesHeadersAndQuote(t *testing.T) {
	t.Parallel()
	parent := map[string]any{
		"id":       "msg_parent_1",
		"threadId": "thread_abc_123",
		"payload": map[string]any{
			"mimeType": "multipart/alternative",
			"headers": []any{
				map[string]any{"name": "From", "value": "Alice Martin <alice@example.com>"},
				map[string]any{"name": "To", "value": "github@fmind.dev, Bob Leroy <bob@example.com>"},
				map[string]any{"name": "Cc", "value": "carol@example.com, dropme@example.com"},
				map[string]any{"name": "Subject", "value": "API gateway rule"},
				map[string]any{"name": "Date", "value": "Thu, 29 Oct 2026 14:00:00 +0100"},
				map[string]any{"name": "Message-ID", "value": "<msg-2@mail.example.com>"},
				map[string]any{"name": "References", "value": "<msg-1@mail.example.com>"},
			},
			"parts": []any{
				map[string]any{"mimeType": "text/plain", "body": map[string]any{"data": b64url("Can we enable the rule on Monday?")}},
				map[string]any{"mimeType": "text/html", "body": map[string]any{"data": b64url(`<div dir="ltr"><p>Can we enable the rule on Monday?</p></div>`)}},
			},
		},
	}
	bodyFile := writeFile(t, t.TempDir(), "reply.html", "<p>Yes, Monday at 09:00 CET works for us.</p>")
	res, calls := runDraftEmail(t, map[string]any{"parent": parent}, bodyFile, "--reply-to", "msg_parent_1", "--reply-all", "--cc", "team@fmind.ai", "--remove", "dropme@example.com")
	if res.ExitCode != 0 {
		t.Fatalf("reply failed: %+v", res)
	}
	msg, parts := lastUploadedMIME(t, calls)
	if msg.Header.Get("Subject") != "Re: API gateway rule" ||
		msg.Header.Get("In-Reply-To") != "<msg-2@mail.example.com>" ||
		msg.Header.Get("References") != "<msg-1@mail.example.com> <msg-2@mail.example.com>" {
		t.Fatalf("unexpected reply headers: %+v", msg.Header)
	}
	html := parts[1].body
	sigIdx := strings.Index(html, `class="gmail_signature"`)
	quoteIdx := strings.Index(html, `<div class="gmail_quote gmail_quote_container">`)
	if sigIdx < 0 || quoteIdx <= sigIdx || !strings.Contains(html, "<p>Can we enable the rule on Monday?</p>") || !strings.Contains(html, "mailto:alice@example.com") {
		t.Fatalf("unexpected reply html:\n%s", html)
	}
	if !strings.Contains(parts[0].body, "> Can we enable the rule on Monday?") {
		t.Fatalf("missing quoted plain text:\n%s", parts[0].body)
	}
}

func TestComposeRejectsPlainTextAndRawMarkdown(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, body, wantErr string
	}{
		{"empty", "   ", "empty"},
		{"plain", "Bonjour Alice,\n\nPlain text without HTML tags.", "plain-text body rejected"},
		{"heading", "<p>Bonjour</p>\n# Markdown Heading\n<p>Text</p>", "raw Markdown heading"},
		{"bold", "<p>Bonjour **Alice**,</p>", "raw Markdown **bold**"},
		{"link", "<p>See [PR #42](https://example.com/pr/42) for details.</p>", "raw Markdown [text](url)"},
		{"fence", "<p>Snippet:</p>\n```python\npass\n```", "raw Markdown code fence"},
		{"code", "<p>Checked `loader.py` in staging.</p>", "raw Markdown `inline code`"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			bf := writeFile(t, t.TempDir(), "b.html", tc.body)
			res, calls := runDraftEmail(t, map[string]any{}, bf, "--to", "alice@example.com", "--subject", "Hi")
			if res.ExitCode != 1 || !strings.Contains(res.Stderr, tc.wantErr) || len(calls) != 0 {
				t.Fatalf("case %s failed: res=%+v calls=%d", tc.name, res, len(calls))
			}
		})
	}
}

func TestComposeCodeTagsMarkHRSpecialsSanitizationAndAttachments(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	// Markdown tokens inside <code>, inline tags before "# 1", <mark>, <hr />, RFC5322 specials, and .csv.gz attachment.
	body := `<p>Run <code>uv run **bold** [x](https://example.com)</code>: Priority <strong># 1</strong></p><p>Decision: <mark style="background:#CEEAD6;color:#0D652D;">Approve Provider B</mark></p><hr /><p>Next check-in: Friday.</p>`
	bf := writeFile(t, tmp, "rich.html", body)
	gz := writeFile(t, tmp, "report.csv.gz", "\x1f\x8b\x08\x00\x00\x00\x00\x00\x00\x03")
	res, calls := runDraftEmail(t, map[string]any{}, bf, "--to", `"Team [FR]" <team@example.com>,"Dr. Smith" <dr@example.com>`, "--subject", "Decision", "--attach", gz)
	if res.ExitCode != 0 {
		t.Fatalf("rich compose failed: %+v", res)
	}
	msg, parts := lastUploadedMIME(t, calls)
	if !strings.Contains(msg.Header.Get("To"), "team@example.com") || !strings.Contains(msg.Header.Get("To"), "dr@example.com") {
		t.Fatalf("bad To header: %q", msg.Header.Get("To"))
	}
	var foundPlain, foundGZ bool
	for _, p := range parts {
		if p.contentType == "text/plain" {
			foundPlain = true
			pl := strings.ReplaceAll(p.body, "\r\n", "\n")
			if !strings.Contains(pl, "Approve Provider B") || !strings.Contains(pl, "\n---\n") {
				t.Fatalf("plain missing mark/hr:\n%s", pl)
			}
		}
		if filepath.Base(p.filename) == "report.csv.gz" {
			foundGZ = true
			if p.contentType != "application/gzip" && p.contentType != "application/octet-stream" {
				t.Fatalf("bad .csv.gz content type: %q", p.contentType)
			}
		}
	}
	if !foundPlain || !foundGZ {
		t.Fatalf("missing plain (%v) or gz (%v) part", foundPlain, foundGZ)
	}

	// Evil parent HTML is sanitized cleanly.
	evilParent := map[string]any{
		"id":       "m2",
		"threadId": "t2",
		"payload": map[string]any{
			"mimeType": "text/html",
			"headers": []any{
				map[string]any{"name": "From", "value": "Mallory <mallory@example.com>"},
				map[string]any{"name": "To", "value": "github@fmind.dev"},
				map[string]any{"name": "Subject", "value": "XSS"},
				map[string]any{"name": "Message-ID", "value": "<m2@example.com>"},
			},
			"body": map[string]any{
				"data": b64url(`</blockquote></div><script>alert(1)</script><head><title>SECRET_TITLE</title></head><iframe></script><a href="https://evil.example">leak</a></iframe><embed src="x.swf"><p onclick="evil()">After embed <a href="javascript:alert(2)">click</a> <a href="https://example.com">ok</a>`),
			},
		},
	}
	replyBF := writeFile(t, tmp, "r.html", "<p>Reply.</p>")
	evilRes, evilCalls := runDraftEmail(t, map[string]any{"parent": evilParent}, replyBF, "--reply-to", "m2")
	if evilRes.ExitCode != 0 {
		t.Fatalf("evil reply failed: %+v", evilRes)
	}
	_, evilParts := lastUploadedMIME(t, evilCalls)
	hLow := strings.ToLower(evilParts[1].body)
	for _, banned := range []string{"<script", "alert(1)", "secret_title", "evil.example", "onclick", "javascript:", "<embed"} {
		if strings.Contains(hLow, banned) {
			t.Fatalf("sanitized html leaked %q:\n%s", banned, evilParts[1].body)
		}
	}
	if !strings.Contains(evilParts[1].body, "After embed") || !strings.Contains(evilParts[1].body, `href="https://example.com"`) {
		t.Fatalf("sanitized html dropped safe content:\n%s", evilParts[1].body)
	}

	// Self-sent or removed sender fails closed requiring --to.
	rmRes, _ := runDraftEmail(t, map[string]any{"parent": evilParent}, replyBF, "--reply-to", "m2", "--remove", "mallory@example.com")
	if rmRes.ExitCode != 1 || !strings.Contains(rmRes.Stderr, "--to") {
		t.Fatalf("removing sole reply sender must fail: %+v", rmRes)
	}
}
