package maildraft_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"net/mail"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"golang.org/x/net/html"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
	"github.com/fmind/dot/dot/internal/tool/maildraft"
)

func TestHTMLValidationTextAndSanitizer(t *testing.T) {
	t.Parallel()
	if got := maildraft.UnwrapOuterDirLTR(`<div dir="ltr"><p>Hi</p></div>`); got != "<p>Hi</p>" {
		t.Fatalf("UnwrapOuterDirLTR = %q", got)
	}
	if got := maildraft.UnwrapOuterDirLTR(`<div dir="ltr">a</div><div>b</div>`); !strings.Contains(got, "<div>b</div>") {
		t.Fatalf("UnwrapOuterDirLTR should keep sibling divs: %q", got)
	}
	if _, err := maildraft.ValidateHTMLFragment("<body><p>Hello</p></body>"); err != nil {
		t.Fatalf("valid body rejected: %v", err)
	}
	for _, bad := range []string{"", "plain text", "<script>x</script>", "<p>**bold**</p>", "<p>[a](https://x.com)</p>", "<p>`code`</p>"} {
		if _, err := maildraft.ValidateHTMLFragment(bad); err == nil {
			t.Fatalf("expected error for %q", bad)
		}
	}
	text := maildraft.HTMLToText(`<p>Hi <a href="https://example.com">docs</a></p><hr /><ul><li>one</li></ul><script>secret</script>`)
	if !strings.Contains(text, "docs (https://example.com)") || !strings.Contains(text, "\n---\n") || strings.Contains(text, "secret") {
		t.Fatalf("HTMLToText unexpected: %q", text)
	}
	clean := maildraft.SanitizeQuotedHTML(`<script>alert(1)</script><p onclick="bad()">ok <a href="javascript:alert(2)">no</a> <a href="https://example.com">yes</a></p>`)
	for _, banned := range []string{"<script", "alert(", "onclick", "javascript:"} {
		if strings.Contains(strings.ToLower(clean), banned) {
			t.Fatalf("SanitizeQuotedHTML leaked %q in %q", banned, clean)
		}
	}
	if !strings.Contains(clean, `href="https://example.com"`) {
		t.Fatalf("SanitizeQuotedHTML dropped safe href: %q", clean)
	}
}

func TestComposeAndDryRunUnit(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	bodyPath := filepath.Join(tmp, "body.html")
	if err := os.WriteFile(bodyPath, []byte("<p>Bonjour</p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	parent := map[string]any{
		"threadId": "th-1",
		"payload": map[string]any{
			"mimeType": "text/html",
			"headers": []any{
				map[string]any{"name": "From", "value": "Alice <alice@example.com>"},
				map[string]any{"name": "To", "value": "me@example.com"},
				map[string]any{"name": "Subject", "value": "Hello"},
				map[string]any{"name": "Message-ID", "value": "<m1@example.com>"},
			},
			"body": map[string]any{"data": base64.RawURLEncoding.EncodeToString([]byte("<p>Prev</p>"))},
		},
	}
	built, err := maildraft.ComposeDraftPayload(maildraft.ComposeInput{
		BodyHTML:  "<p>Reply text.</p>",
		SendAs:    map[string]any{"sendAsEmail": "me@example.com", "displayName": "Médéric", "signature": "<b>Sig</b>"},
		ParentMsg: parent,
		Subject:   "Résumé",
	})
	if err != nil {
		t.Fatalf("ComposeDraftPayload failed: %v", err)
	}
	if !strings.Contains(string(built.RawBytes), "=?utf-8?q?") || !built.Summary.HasQuote || !built.Summary.HasSignature {
		t.Fatalf("unexpected MIME/summary: %+v\n%s", built.Summary, string(built.RawBytes))
	}

	attPath := filepath.Join(tmp, "data.bin.gz")
	if err := os.WriteFile(attPath, []byte("\x1f\x8b\x08\x00\x00\x00\x00\x00\x00\x03"), 0o600); err != nil {
		t.Fatal(err)
	}
	withBcc, err := maildraft.ComposeDraftPayload(maildraft.ComposeInput{
		BodyHTML:    "<p>Bonjour.</p>",
		SendAs:      map[string]any{"sendAsEmail": "me@example.com", "displayName": "Médéric"},
		To:          []string{"alice@example.com"},
		Cc:          []string{"bob@example.com"},
		Bcc:         []string{"hidden@example.com"},
		Subject:     "Résumé",
		Attachments: []string{attPath},
	})
	if err != nil {
		t.Fatalf("ComposeDraftPayload with Bcc+attachment failed: %v", err)
	}
	if !utf8.Valid(withBcc.RawBytes) {
		t.Fatalf("expected valid UTF-8 MIME bytes for binary attachment")
	}
	parsedMsg, err := mail.ReadMessage(bytes.NewReader(withBcc.RawBytes))
	if err != nil {
		t.Fatalf("ReadMessage failed: %v\nraw:\n%s", err, string(withBcc.RawBytes))
	}
	if got := parsedMsg.Header.Get("Bcc"); got != "hidden@example.com" {
		t.Fatalf("Bcc header = %q, want %q", got, "hidden@example.com")
	}
	if ct := parsedMsg.Header.Get("Content-Type"); !strings.HasPrefix(ct, "multipart/mixed") {
		t.Fatalf("Content-Type = %q, want multipart/mixed", ct)
	}

	fr := &testkit.FakeRunner{
		WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "gws" },
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			joined := strings.Join(args, " ")
			if strings.Contains(joined, "sendAs list") {
				return runner.CommandResult{Stdout: `{"sendAs":[{"sendAsEmail":"me@example.com","isDefault":true}]}`}, nil
			}
			return runner.CommandResult{Stdout: `{"sendAsEmail":"me@example.com","displayName":"Me"}`}, nil
		},
	}
	var out, errBuf bytes.Buffer
	st := app.New("", true, strings.NewReader(""), &out, &errBuf)
	st.Runner = fr
	if err := maildraft.Run(t.Context(), st, maildraft.Options{
		Input:      bodyPath,
		To:         []string{"alice@example.com"},
		Subject:    "Dry run",
		HasSubject: true,
		DryRun:     true,
	}); err != nil {
		t.Fatalf("dry run failed: %v", err)
	}
	if !strings.Contains(out.String(), `"dry_run":true`) || !strings.Contains(out.String(), `"operation":"users.drafts.create"`) {
		t.Fatalf("unexpected dry run output: %s", out.String())
	}
}

func TestSanitizeQuotedHTMLTablesSelfClosingAndReplyEdgeCases(t *testing.T) {
	t.Parallel()

	t.Run("tables_digits_and_control_char_href", func(t *testing.T) {
		t.Parallel()
		got := maildraft.SanitizeQuotedHTML(`<table><tr><th colspan="2" rowspan="10">H</th><td dir="rtl" colspan="3">D</td><td colspan="" rowspan="2px" dir="bogus">X</td></tr></table><a href="https://example.com/a` + "\x07" + `">bad</a>`)
		for _, want := range []string{`colspan="2"`, `rowspan="10"`, `dir="rtl"`, `colspan="3"`} {
			if !strings.Contains(got, want) {
				t.Fatalf("missing %s in %q", want, got)
			}
		}
		for _, banned := range []string{`colspan=""`, `rowspan="2px"`, `dir="bogus"`, `href="`} {
			if strings.Contains(got, banned) {
				t.Fatalf("leaked %s in %q", banned, got)
			}
		}
	})

	t.Run("self_closing_tags", func(t *testing.T) {
		t.Parallel()
		voidGot := maildraft.SanitizeQuotedHTML(`<p>a<br />b<hr /></p>`)
		if !strings.Contains(voidGot, "<br>") || !strings.Contains(voidGot, "<hr>") || strings.Contains(voidGot, "</br>") || strings.Contains(voidGot, "</hr>") {
			t.Fatalf("unexpected void self-closing output: %q", voidGot)
		}
		nonVoidGot := maildraft.SanitizeQuotedHTML(`<p /><td colspan="2" /><img src="https://attacker.example/x.png" /><script><br /></script><p>ok</p>`)
		for _, want := range []string{"<p></p>", `<td colspan="2"></td>`, "<p>ok</p>"} {
			if !strings.Contains(nonVoidGot, want) {
				t.Fatalf("missing %q in %q", want, nonVoidGot)
			}
		}
		for _, banned := range []string{"<img", "attacker.example", "<script", "<br>"} {
			if strings.Contains(nonVoidGot, banned) {
				t.Fatalf("leaked %q in %q", banned, nonVoidGot)
			}
		}
	})

	t.Run("extract_reply_context_and_quote_blocks", func(t *testing.T) {
		t.Parallel()
		if _, err := maildraft.ExtractReplyContext(map[string]any{"payload": map[string]any{}}); err == nil {
			t.Fatal("expected error for missing threadId")
		}
		if _, err := maildraft.ExtractReplyContext(map[string]any{
			"threadId": "th-2",
			"payload": map[string]any{
				"headers": []any{map[string]any{"name": "From", "value": "alice@example.com"}},
			},
		}); err == nil {
			t.Fatal("expected error for missing Message-ID")
		}
		ctxBare, err := maildraft.ExtractReplyContext(map[string]any{
			"threadId": "th-3",
			"snippet":  "Line one\n\nLine two",
			"payload": map[string]any{
				"headers": []any{
					map[string]any{"name": "From", "value": "alice@example.com"},
					map[string]any{"name": "Message-ID", "value": "<m2@example.com>"},
				},
			},
		})
		if err != nil {
			t.Fatalf("ExtractReplyContext snippet fallback failed: %v", err)
		}
		qHTML, qText := maildraft.BuildQuoteBlocks(ctxBare)
		if !strings.Contains(qHTML, `href="mailto:alice@example.com"`) || !strings.Contains(qText, "\n>\n") {
			t.Fatalf("unexpected quote blocks: html=%q text=%q", qHTML, qText)
		}
		qEmpty, _ := maildraft.BuildQuoteBlocks(maildraft.ReplyContext{
			QuotedHTML: "<p>Hi</p>",
			QuotedText: "Hi\n\nBye",
		})
		if !strings.Contains(qEmpty, "sender wrote:") {
			t.Fatalf("expected sender fallback in %q", qEmpty)
		}
	})

	t.Run("run_stdin_and_validation_edges", func(t *testing.T) {
		t.Parallel()
		fr := &testkit.FakeRunner{
			WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "gws" },
			RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
				if strings.Contains(strings.Join(args, " "), "sendAs list") {
					return runner.CommandResult{Stdout: `{"sendAs":[{"sendAsEmail":"me@example.com","isDefault":true}]}`}, nil
				}
				return runner.CommandResult{Stdout: `{"sendAsEmail":"me@example.com","displayName":"Me"}`}, nil
			},
		}
		var out, errBuf bytes.Buffer
		st := app.New("", true, strings.NewReader("<p>From stdin.</p>"), &out, &errBuf)
		st.Runner = fr
		if err := maildraft.Run(t.Context(), st, maildraft.Options{
			Input:      "-",
			To:         []string{"alice@example.com"},
			Subject:    "Stdin draft",
			HasSubject: true,
			DryRun:     true,
		}); err != nil {
			t.Fatalf("stdin dry run failed: %v", err)
		}
		if !strings.Contains(out.String(), `"dry_run":true`) {
			t.Fatalf("expected dry_run output, got %s", out.String())
		}

		stBadUTF8 := app.New("", true, strings.NewReader("\xff\xfe<p>bad</p>"), &bytes.Buffer{}, &bytes.Buffer{})
		stBadUTF8.Runner = fr
		if err := maildraft.Run(t.Context(), stBadUTF8, maildraft.Options{
			Input:      "-",
			To:         []string{"alice@example.com"},
			Subject:    "Bad UTF-8",
			HasSubject: true,
			DryRun:     true,
		}); err == nil || !strings.Contains(err.Error(), "UTF-8") {
			t.Fatalf("expected invalid UTF-8 error, got %v", err)
		}

		stCtrl := app.New("", true, strings.NewReader("<p>Ok</p>"), &bytes.Buffer{}, &bytes.Buffer{})
		stCtrl.Runner = fr
		err := maildraft.Run(t.Context(), stCtrl, maildraft.Options{
			Input:      "-",
			To:         []string{"alice@example.com"},
			Subject:    "Bad\nSubject",
			HasSubject: true,
			DryRun:     true,
		})
		if _, ok := errors.AsType[*errs.UsageError](err); !ok {
			t.Fatalf("expected UsageError for control char in subject, got %T (%v)", err, err)
		}
	})
}

func FuzzSanitizeQuotedHTML(f *testing.F) {
	f.Add(`<p onclick="x">Hi <a href="javascript:alert(1)">a</a></p>`)
	f.Add(`<script>alert(1)</script><iframe srcdoc="x"></iframe><p>ok</p>`)
	f.Add(`</blockquote></div><title>secret</title><a href="https://example.com">ok</a>`)
	f.Fuzz(func(t *testing.T, input string) {
		got := maildraft.SanitizeQuotedHTML(input)
		z := html.NewTokenizer(strings.NewReader(got))
		for {
			tt := z.Next()
			switch tt {
			case html.ErrorToken:
				return
			case html.StartTagToken, html.SelfClosingTagToken:
				tok := z.Token()
				if strings.EqualFold(tok.Data, "script") {
					t.Fatalf("emitted <script> tag in %q for input %q", got, input)
				}
				for _, attr := range tok.Attr {
					k := strings.ToLower(attr.Key)
					v := strings.ToLower(strings.TrimSpace(attr.Val))
					if strings.HasPrefix(k, "on") {
						t.Fatalf("emitted event handler %s in %q for input %q", k, got, input)
					}
					if k == "href" && !strings.HasPrefix(v, "http://") && !strings.HasPrefix(v, "https://") && !strings.HasPrefix(v, "mailto:") {
						t.Fatalf("emitted unsafe href %q in %q for input %q", attr.Val, got, input)
					}
				}
			case html.EndTagToken, html.TextToken, html.CommentToken, html.DoctypeToken:
			}
		}
	})
}

func TestValidateHTMLFragmentAndReferencesControlChars(t *testing.T) {
	t.Parallel()
	for _, bad := range []string{
		`<p>hi</p><iframe srcdoc="x"></iframe>`,
		`<p onclick="alert(1)">hi</p>`,
		`<p><a href="javascript:alert(1)">click</a></p>`,
		`<p><img src="data:image/svg+xml,x"></p>`,
		`<p>hi</p><noscript><iframe src="https://attacker.example/x"></iframe></noscript>`,
		`<p>hi</p><template><script>alert(1)</script></template>`,
		`<p><button formaction="javascript:alert(1)">Go</button></p>`,
		`<p><img srcset="javascript:alert(1) 1x"></p>`,
		`<p><a ping="javascript:alert(1)" href="https://example.com">Go</a></p>`,
	} {
		if _, err := maildraft.ValidateHTMLFragment(bad); err == nil {
			t.Fatalf("expected unsafe HTML rejected: %s", bad)
		}
	}
	if _, err := maildraft.ValidateHTMLFragment(`<p><a href="https://example.com">Site</a> <a href="mailto:alice@example.com">Mail</a></p>`); err != nil {
		t.Fatalf("valid draft links rejected: %v", err)
	}
	if _, err := maildraft.ExtractReplyContext(map[string]any{
		"threadId": "t1",
		"payload": map[string]any{
			"headers": []any{
				map[string]any{"name": "Message-ID", "value": "<a@example.com>"},
				map[string]any{"name": "References", "value": "<ok@example.com> \x1bbad"},
			},
		},
	}); err == nil {
		t.Fatal("expected control character in References rejected")
	}
}

func TestExtractReplyContextDecodesLegacyCharsets(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name        string
		contentType string
		raw         []byte
		wantSub     string
	}{
		{"windows_1252", "text/plain; charset=windows-1252", []byte{'c', 'a', 'f', 0xe9, ' ', 0x80}, "café €"},
		{"iso_8859_1", "text/plain; charset=iso-8859-1", []byte{'c', 'a', 'f', 0xe9}, "café"},
		{"unknown_charset", "text/plain; charset=x-unknown", []byte{'a', 0xff, 'b'}, "a\uFFFDb"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx, err := maildraft.ExtractReplyContext(map[string]any{
				"threadId": "t-charset",
				"payload": map[string]any{
					"mimeType": "text/plain",
					"headers": []any{
						map[string]any{"name": "From", "value": "alice@example.com"},
						map[string]any{"name": "Message-ID", "value": "<c@example.com>"},
						map[string]any{"name": "Content-Type", "value": tc.contentType},
					},
					"body": map[string]any{"data": base64.RawURLEncoding.EncodeToString(tc.raw)},
				},
			})
			if err != nil {
				t.Fatalf("ExtractReplyContext failed: %v", err)
			}
			if !utf8.ValidString(ctx.QuotedText) || !strings.Contains(ctx.QuotedText, tc.wantSub) {
				t.Fatalf("QuotedText = %q, want valid UTF-8 containing %q", ctx.QuotedText, tc.wantSub)
			}
		})
	}
}

func TestComposeDraftRejectsControlCharAttachmentName(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	badPath := filepath.Join(dir, "evil\r\nname.txt")
	if err := os.WriteFile(badPath, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := maildraft.ComposeDraftPayload(maildraft.ComposeInput{
		BodyHTML:    "<p>Hi</p>",
		Subject:     "Test",
		SendAs:      map[string]any{"sendAsEmail": "me@example.com"},
		To:          []string{"alice@example.com"},
		Attachments: []string{badPath},
	})
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "control") {
		t.Fatalf("expected control-char attachment filename error, got %v", err)
	}
}
