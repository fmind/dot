package maildraft_test

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/net/html"

	dotcli "github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/maildraft"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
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
	st := dotcli.New("", true, strings.NewReader(""), &out, &errBuf)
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
