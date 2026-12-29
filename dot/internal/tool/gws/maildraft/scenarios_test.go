package maildraft_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
	"github.com/fmind/dot/dot/internal/tool/gws/maildraft"
)

const sampleSigHTML = `<div dir="ltr"><b>Médéric HURIER (Fmind)</b><br>AI Architect - Fmind</div>`

func b64url(s string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(s))
}

type fakeMailCall struct {
	args    []string
	cwd     string
	rawMIME []byte
}

type parsedPart struct {
	contentType string
	filename    string
	body        string
}

func runDraftScenario(tb testing.TB, scen map[string]any, opts maildraft.Options) (string, []fakeMailCall, error) {
	tb.Helper()
	var calls []fakeMailCall
	mustJSON := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			tb.Fatal(err)
		}
		return string(b)
	}
	var out bytes.Buffer
	st := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	st.Runner = &testkit.FakeRunner{
		WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "gws" },
		RunFn: func(args []string, ro runner.RunOptions) (runner.CommandResult, error) {
			var rawMIME []byte
			for i := range len(args) - 1 {
				if args[i] == "--upload" {
					data, err := os.ReadFile(filepath.Join(ro.Dir, args[i+1]))
					if err == nil {
						rawMIME = data
					}
				}
			}
			calls = append(calls, fakeMailCall{args: append([]string(nil), args...), cwd: ro.Dir, rawMIME: rawMIME})
			ctx := mailCallContext(args)
			switch ctx {
			case "sendAs.list":
				return runner.CommandResult{Stdout: `{"sendAs":[{"sendAsEmail":"github@fmind.dev","isDefault":true}]}`}, nil
			case "sendAs.get":
				if v, ok := scen["sendAs"]; ok {
					return runner.CommandResult{Stdout: mustJSON(v)}, nil
				}
				return runner.CommandResult{Stdout: mustJSON(map[string]any{
					"sendAsEmail": "github@fmind.dev",
					"displayName": "Médéric HURIER (Fmind)",
					"isDefault":   true,
					"signature":   sampleSigHTML,
				})}, nil
			case "messages.get":
				return runner.CommandResult{Stdout: mustJSON(scen["parent"])}, nil
			case "drafts.create", "drafts.update":
				if fail, _ := scen["fail_create"].(bool); fail {
					return runner.CommandResult{ReturnCode: 1, Stderr: "HTTP request failed: reset\n"}, nil
				}
				if v, ok := scen["draft"]; ok {
					return runner.CommandResult{Stdout: mustJSON(v)}, nil
				}
				return runner.CommandResult{Stdout: `{"id":"r-draft-202"}`}, nil
			case "drafts.get":
				if msg, ok := scen["readback_error"].(string); ok && msg != "" {
					return runner.CommandResult{ReturnCode: 1, Stderr: msg + "\n"}, nil
				}
				if v, ok := scen["readback"]; ok {
					return runner.CommandResult{Stdout: mustJSON(v)}, nil
				}
				return runner.CommandResult{Stdout: `{"id":"r-draft-202","message":{"id":"msg-202","threadId":"thread_abc_123"}}`}, nil
			default:
				return runner.CommandResult{ReturnCode: 2, Stderr: "unexpected gws args: " + strings.Join(args, " ")}, nil
			}
		},
	}
	err := maildraft.Run(tb.Context(), st, opts)
	return out.String(), calls, err
}

func mailCallContext(args []string) string {
	for i := range len(args) - 1 {
		if args[i] == "sendAs" || args[i] == "messages" || args[i] == "drafts" {
			return args[i] + "." + args[i+1]
		}
	}
	return strings.Join(args, " ")
}

func lastUploadedMIME(tb testing.TB, calls []fakeMailCall) (*mail.Message, []parsedPart) {
	tb.Helper()
	for _, c := range slices.Backward(calls) {
		if len(c.rawMIME) > 0 {
			return parseUploadedMIME(tb, c.rawMIME)
		}
	}
	tb.Fatalf("no uploaded MIME payload found in %d calls", len(calls))
	return nil, nil
}

func parseUploadedMIME(tb testing.TB, rawBytes []byte) (*mail.Message, []parsedPart) {
	tb.Helper()
	msg, err := mail.ReadMessage(bytes.NewReader(rawBytes))
	if err != nil {
		tb.Fatalf("parse RFC5322 message: %v\nraw:\n%s", err, string(rawBytes))
	}
	var parts []parsedPart
	var walk func(ct string, r io.Reader)
	walk = func(ct string, r io.Reader) {
		mediaType, params, err := mime.ParseMediaType(ct)
		if err != nil {
			tb.Fatalf("parse Content-Type %q: %v", ct, err)
		}
		if strings.HasPrefix(mediaType, "multipart/") {
			mr := multipart.NewReader(r, params["boundary"])
			for {
				p, err := mr.NextPart()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					tb.Fatalf("read multipart part: %v", err)
				}
				subCT := p.Header.Get("Content-Type")
				if strings.HasPrefix(subCT, "multipart/") {
					walk(subCT, p)
					continue
				}
				var bodyReader io.Reader = p
				if strings.EqualFold(p.Header.Get("Content-Transfer-Encoding"), "quoted-printable") {
					bodyReader = quotedprintable.NewReader(p)
				}
				data, err := io.ReadAll(bodyReader)
				if err != nil {
					tb.Fatal(err)
				}
				mt, _, _ := mime.ParseMediaType(subCT)
				parts = append(parts, parsedPart{
					contentType: mt,
					filename:    p.FileName(),
					body:        string(data),
				})
			}
		}
	}
	walk(msg.Header.Get("Content-Type"), msg.Body)
	return msg, parts
}

func sampleParentMessage() map[string]any {
	return map[string]any{
		"id":       "msg_parent_1",
		"threadId": "thread_abc_123",
		"payload": map[string]any{
			"mimeType": "text/plain",
			"headers": []any{
				map[string]any{"name": "From", "value": "Alice Martin <alice@example.com>"},
				map[string]any{"name": "To", "value": "github@fmind.dev"},
				map[string]any{"name": "Subject", "value": "API gateway rule"},
				map[string]any{"name": "Message-ID", "value": "<msg-2@mail.example.com>"},
			},
			"body": map[string]any{"data": b64url("Can we enable the rule on Monday?")},
		},
	}
}

func writeMailFile(tb testing.TB, dir, name, content string) string {
	tb.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		tb.Fatal(err)
	}
	return p
}

func TestDraftMailLiveWorkflowCreateUpdateAndStaging(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	bodyFile := writeMailFile(t, tmp, "body.html", "<p>Bonjour,</p><p><strong>Update ready.</strong></p>")
	attFile := writeMailFile(t, tmp, "report.txt", "attachment content\n")
	scen := map[string]any{
		"draft": map[string]any{"id": "r-draft-101"},
		"readback": map[string]any{
			"id": "r-draft-101",
			"message": map[string]any{
				"id":       "msg-101",
				"threadId": "thread-101",
				"payload": map[string]any{
					"mimeType": "multipart/mixed",
					"parts": []any{
						map[string]any{"mimeType": "multipart/alternative"},
						map[string]any{"mimeType": "text/plain", "filename": "report.txt"},
					},
				},
			},
		},
	}
	stdout, calls, err := runDraftScenario(t, scen, maildraft.Options{
		Input:      bodyFile,
		To:         []string{"alice@example.com"},
		Cc:         []string{"team@fmind.ai"},
		Subject:    "Weekly status",
		HasSubject: true,
		Attach:     []string{attFile},
	})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	var out struct {
		DraftID      string `json:"draftId"`
		HasSignature bool   `json:"hasSignature"`
	}
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatal(err)
	}
	if out.DraftID != "r-draft-101" || !out.HasSignature {
		t.Fatalf("unexpected output: %+v", out)
	}
	ctxs := make([]string, 0, len(calls))
	for _, c := range calls {
		ctxs = append(ctxs, mailCallContext(c.args))
	}
	if diff := cmp.Diff([]string{"sendAs.list", "sendAs.get", "drafts.create", "drafts.get"}, ctxs); diff != "" {
		t.Fatalf("call order mismatch (-want +got):\n%s", diff)
	}

	_, updCalls, updErr := runDraftScenario(t, scen, maildraft.Options{
		Input:      bodyFile,
		DraftID:    "r-draft-101",
		HasDraftID: true,
		From:       "github@fmind.dev",
		HasFrom:    true,
		To:         []string{"alice@example.com"},
		Subject:    "Weekly status (revised)",
		HasSubject: true,
	})
	if updErr != nil {
		t.Fatalf("update failed: %v", updErr)
	}
	updCtxs := make([]string, 0, len(updCalls))
	for _, c := range updCalls {
		updCtxs = append(updCtxs, mailCallContext(c.args))
	}
	if diff := cmp.Diff([]string{"sendAs.get", "drafts.update", "drafts.get"}, updCtxs); diff != "" {
		t.Fatalf("update call order mismatch (-want +got):\n%s", diff)
	}

	replyBody := writeMailFile(t, tmp, "reply.html", "<p>Yes, Monday works.</p>")
	_, replyCalls, replyErr := runDraftScenario(t, map[string]any{"parent": sampleParentMessage()}, maildraft.Options{
		Input:      replyBody,
		ReplyTo:    "msg_parent_1",
		HasReplyTo: true,
	})
	if replyErr != nil {
		t.Fatalf("reply failed: %v", replyErr)
	}
	cwds := make(map[string]bool)
	replyCtxs := make([]string, 0, len(replyCalls))
	for _, c := range replyCalls {
		cwds[c.cwd] = true
		replyCtxs = append(replyCtxs, mailCallContext(c.args))
	}
	if len(cwds) != 1 {
		t.Fatalf("expected 1 staging dir, got %v", cwds)
	}
	if diff := cmp.Diff([]string{"sendAs.list", "sendAs.get", "messages.get", "drafts.create", "drafts.get"}, replyCtxs); diff != "" {
		t.Fatalf("reply call order mismatch (-want +got):\n%s", diff)
	}
	for dir := range cwds {
		if _, statErr := os.Stat(dir); statErr == nil {
			t.Fatalf("staging dir not cleaned up: %s", dir)
		}
	}
}

func TestDraftMailReadbackFailureNoIDAndRetryPolicy(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	bodyFile := writeMailFile(t, tmp, "body.html", "<p>PRIVATE-BODY</p>")
	_, rbCalls, rbErr := runDraftScenario(t, map[string]any{"readback_error": "drafts.get failed: HTTP request failed"}, maildraft.Options{
		Input:      bodyFile,
		To:         []string{"alice@example.com"},
		Subject:    "Status",
		HasSubject: true,
	})
	if rbErr == nil || !strings.Contains(rbErr.Error(), "draft r-draft-202 was saved") || !strings.Contains(rbErr.Error(), "rerun with --draft-id r-draft-202") || strings.Contains(rbErr.Error(), "PRIVATE-BODY") {
		t.Fatalf("readback failure unexpected: %v", rbErr)
	}
	creates := 0
	for _, c := range rbCalls {
		if mailCallContext(c.args) == "drafts.create" {
			creates++
		}
	}
	if creates != 1 {
		t.Fatalf("expected 1 drafts.create, got %d", creates)
	}

	_, noIDCalls, noIDErr := runDraftScenario(t, map[string]any{"draft": map[string]any{}}, maildraft.Options{
		Input:      bodyFile,
		To:         []string{"alice@example.com"},
		Subject:    "Status",
		HasSubject: true,
	})
	if noIDErr == nil || !strings.Contains(noIDErr.Error(), "returned no draft id") || !strings.Contains(noIDErr.Error(), "gws gmail users drafts list") || strings.Contains(noIDErr.Error(), "PRIVATE-BODY") {
		t.Fatalf("missing draft id unexpected: %v", noIDErr)
	}
	for _, c := range noIDCalls {
		if mailCallContext(c.args) == "drafts.get" {
			t.Fatal("drafts.get must not run when create returned no id")
		}
	}

	_, failCalls, failCreateErr := runDraftScenario(t, map[string]any{"fail_create": true}, maildraft.Options{
		Input:      bodyFile,
		To:         []string{"alice@example.com"},
		Subject:    "Hi",
		HasSubject: true,
	})
	if failCreateErr == nil || !strings.Contains(failCreateErr.Error(), "HTTP request failed") {
		t.Fatalf("expected create error: %v", failCreateErr)
	}
	failCreates := 0
	for _, c := range failCalls {
		if mailCallContext(c.args) == "drafts.create" {
			failCreates++
		}
	}
	if failCreates != 1 {
		t.Fatalf("drafts.create must never retry, got %d attempts", failCreates)
	}

	synctest.Test(t, func(t *testing.T) {
		attempts := 0
		var retryOut bytes.Buffer
		st := app.New("", true, strings.NewReader(""), &retryOut, &bytes.Buffer{})
		st.Runner = &testkit.FakeRunner{
			WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "gws" },
			RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
				switch mailCallContext(args) {
				case "sendAs.list":
					attempts++
					if attempts == 1 {
						return runner.CommandResult{
							ReturnCode: 1,
							Stdout:     `{"error":{"message":"HTTP request failed"}}`,
							Stderr:     "Using keyring backend: file\n",
						}, nil
					}
					return runner.CommandResult{Stdout: `{"sendAs":[{"sendAsEmail":"github@fmind.dev","isDefault":true}]}`}, nil
				case "sendAs.get":
					return runner.CommandResult{Stdout: `{"sendAsEmail":"github@fmind.dev","displayName":"Fmind","isDefault":true}`}, nil
				case "drafts.create":
					return runner.CommandResult{Stdout: `{"id":"r-draft-retry"}`}, nil
				case "drafts.get":
					return runner.CommandResult{Stdout: `{"id":"r-draft-retry","message":{"id":"msg-retry","threadId":"th-retry"}}`}, nil
				default:
					return runner.CommandResult{ReturnCode: 2}, nil
				}
			},
		}
		if err := maildraft.Run(t.Context(), st, maildraft.Options{
			Input:      bodyFile,
			To:         []string{"alice@example.com"},
			Subject:    "Retry",
			HasSubject: true,
		}); err != nil || attempts != 2 || !strings.Contains(retryOut.String(), "r-draft-retry") {
			t.Fatalf("retry failed: attempts=%d out=%s err=%v", attempts, retryOut.String(), err)
		}
	})
}

func TestDraftMailRejectsInvalidInputsBeforeGWS(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	plain := writeMailFile(t, tmp, "plain.txt", "Plain body without HTML.")
	htmlFile := writeMailFile(t, tmp, "ok.html", "<p>Hi</p>")
	symHTML := filepath.Join(tmp, "sym.html")
	_ = os.Symlink(htmlFile, symHTML)
	realAtt := writeMailFile(t, tmp, "att.txt", "data\n")
	symAtt := filepath.Join(tmp, "sym_att.txt")
	_ = os.Symlink(realAtt, symAtt)

	cases := []struct {
		name      string
		opts      maildraft.Options
		wantErr   string
		wantUsage bool
	}{
		{"plain", maildraft.Options{Input: plain, To: []string{"alice@example.com"}, Subject: "Hi", HasSubject: true}, "plain-text body rejected", false},
		{"sym-html", maildraft.Options{Input: symHTML, To: []string{"alice@example.com"}, Subject: "Hi", HasSubject: true}, "symlink", false},
		{"missing-subject", maildraft.Options{Input: htmlFile, To: []string{"alice@example.com"}}, "--subject is required", true},
		{"missing-to", maildraft.Options{Input: htmlFile, Subject: "Hi", HasSubject: true}, "--to is required", true},
		{"missing-att", maildraft.Options{Input: htmlFile, To: []string{"alice@example.com"}, Subject: "Hi", HasSubject: true, Attach: []string{filepath.Join(tmp, "none.pdf")}}, "attachment not found", false},
		{"sym-att", maildraft.Options{Input: htmlFile, To: []string{"alice@example.com"}, Subject: "Hi", HasSubject: true, Attach: []string{symAtt}}, "symlink", false},
		{"blank-draft-id", maildraft.Options{Input: htmlFile, To: []string{"alice@example.com"}, Subject: "Hi", HasSubject: true, DraftID: "   ", HasDraftID: true}, "--draft-id", true},
		{"query-draft-id", maildraft.Options{Input: htmlFile, To: []string{"alice@example.com"}, Subject: "Hi", HasSubject: true, DraftID: "bad?id=1", HasDraftID: true}, "--draft-id", true},
		{"dotdot-draft-id", maildraft.Options{Input: htmlFile, To: []string{"alice@example.com"}, Subject: "Hi", HasSubject: true, DraftID: "../x", HasDraftID: true}, "--draft-id", true},
		{"blank-reply-to", maildraft.Options{Input: htmlFile, ReplyTo: "   ", HasReplyTo: true}, "--reply-to", true},
		{"frag-reply-to", maildraft.Options{Input: htmlFile, ReplyTo: "msg#frag", HasReplyTo: true}, "--reply-to", true},
		{"blank-from", maildraft.Options{Input: htmlFile, To: []string{"alice@example.com"}, Subject: "Hi", HasSubject: true, From: "   ", HasFrom: true}, "--from", true},
		{"bad-to", maildraft.Options{Input: htmlFile, To: []string{"not-an-email"}, Subject: "Hi", HasSubject: true}, "valid email address", true},
		{"bad-cc", maildraft.Options{Input: htmlFile, To: []string{"alice@example.com"}, Cc: []string{"Bob <>"}, Subject: "Hi", HasSubject: true}, "valid email address", true},
		{"double-at", maildraft.Options{Input: htmlFile, To: []string{"a@b@c"}, Subject: "Hi", HasSubject: true}, "valid email address", true},
		{"bare-at-from", maildraft.Options{Input: htmlFile, To: []string{"alice@example.com"}, From: "@", HasFrom: true, Subject: "Hi", HasSubject: true}, "valid email address", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, calls, err := runDraftScenario(t, map[string]any{}, tc.opts)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) || len(calls) != 0 {
				t.Fatalf("err=%v calls=%d want=%q", err, len(calls), tc.wantErr)
			}
			if _, isUsage := errors.AsType[*errs.UsageError](err); isUsage != tc.wantUsage {
				t.Fatalf("isUsage=%v want %v (err=%v)", isUsage, tc.wantUsage, err)
			}
		})
	}
}

func TestComposeMIMEWorkflowsAndSanitization(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()

	// New thread with signature.
	bf := writeMailFile(t, tmp, "new.html", `<p>Bonjour Alice,</p><p><strong>We can enable the new rule on Monday.</strong></p><ul><li><strong>Scope:</strong> production API gateway (<a href="https://example.com/pr/42">PR #42</a>).</li></ul>`)
	_, calls, err := runDraftScenario(t, map[string]any{}, maildraft.Options{
		Input:      bf,
		To:         []string{"Alice Martin <alice@example.com>"},
		Cc:         []string{"team@fmind.ai"},
		Subject:    "Action required: API gateway rule",
		HasSubject: true,
	})
	if err != nil {
		t.Fatalf("compose failed: %v", err)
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

	// Reply-all preserves headers and quote below signature.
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
	replyBF := writeMailFile(t, tmp, "reply2.html", "<p>Yes, Monday at 09:00 CET works for us.</p>")
	_, replyCalls, err := runDraftScenario(t, map[string]any{"parent": parent}, maildraft.Options{
		Input:      replyBF,
		ReplyTo:    "msg_parent_1",
		HasReplyTo: true,
		ReplyAll:   true,
		Cc:         []string{"team@fmind.ai"},
		Remove:     []string{"dropme@example.com"},
	})
	if err != nil {
		t.Fatalf("reply failed: %v", err)
	}
	rMsg, rParts := lastUploadedMIME(t, replyCalls)
	if rMsg.Header.Get("Subject") != "Re: API gateway rule" ||
		rMsg.Header.Get("In-Reply-To") != "<msg-2@mail.example.com>" ||
		rMsg.Header.Get("References") != "<msg-1@mail.example.com> <msg-2@mail.example.com>" {
		t.Fatalf("unexpected reply headers: %+v", rMsg.Header)
	}
	sigIdx := strings.Index(rParts[1].body, `class="gmail_signature"`)
	quoteIdx := strings.Index(rParts[1].body, `<div class="gmail_quote gmail_quote_container">`)
	if sigIdx < 0 || quoteIdx <= sigIdx || !strings.Contains(rParts[1].body, "<p>Can we enable the rule on Monday?</p>") || !strings.Contains(rParts[1].body, "mailto:alice@example.com") {
		t.Fatalf("unexpected reply html:\n%s", rParts[1].body)
	}
	if !strings.Contains(rParts[0].body, "> Can we enable the rule on Monday?") {
		t.Fatalf("missing quoted plain text:\n%s", rParts[0].body)
	}

	// Code tags, <mark>, <hr />, RFC5322 specials, .csv.gz attachment, and evil parent sanitization.
	richBF := writeMailFile(t, tmp, "rich.html", `<p>Run <code>uv run **bold** [x](https://example.com)</code>: Priority <strong># 1</strong></p><p>Decision: <mark style="background:#CEEAD6;color:#0D652D;">Approve Provider B</mark></p><hr /><p>Next check-in: Friday.</p>`)
	gz := writeMailFile(t, tmp, "report.csv.gz", "\x1f\x8b\x08\x00\x00\x00\x00\x00\x00\x03")
	_, richCalls, err := runDraftScenario(t, map[string]any{}, maildraft.Options{
		Input:      richBF,
		To:         []string{`"Team [FR]" <team@example.com>,"Dr. Smith" <dr@example.com>`},
		Subject:    "Decision",
		HasSubject: true,
		Attach:     []string{gz},
	})
	if err != nil {
		t.Fatalf("rich compose failed: %v", err)
	}
	richMsg, richParts := lastUploadedMIME(t, richCalls)
	if !strings.Contains(richMsg.Header.Get("To"), "team@example.com") || !strings.Contains(richMsg.Header.Get("To"), "dr@example.com") {
		t.Fatalf("bad To header: %q", richMsg.Header.Get("To"))
	}
	var foundPlain, foundGZ bool
	for _, p := range richParts {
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
	rBF := writeMailFile(t, tmp, "r.html", "<p>Reply.</p>")
	_, evilCalls, err := runDraftScenario(t, map[string]any{"parent": evilParent}, maildraft.Options{
		Input:      rBF,
		ReplyTo:    "m2",
		HasReplyTo: true,
	})
	if err != nil {
		t.Fatalf("evil reply failed: %v", err)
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

	_, _, rmErr := runDraftScenario(t, map[string]any{"parent": evilParent}, maildraft.Options{
		Input:      rBF,
		ReplyTo:    "m2",
		HasReplyTo: true,
		Remove:     []string{"mallory@example.com"},
	})
	if rmErr == nil || !strings.Contains(rmErr.Error(), "--to") {
		t.Fatalf("removing sole reply sender must fail: %v", rmErr)
	}

	// Raw Markdown rejections.
	for _, tc := range []struct {
		name, body, wantErr string
	}{
		{"empty", "   ", "empty"},
		{"plain", "Bonjour Alice,\n\nPlain text without HTML tags.", "plain-text body rejected"},
		{"heading", "<p>Bonjour</p>\n# Markdown Heading\n<p>Text</p>", "raw Markdown heading"},
		{"bold", "<p>Bonjour **Alice**,</p>", "raw Markdown **bold**"},
		{"link", "<p>See [PR #42](https://example.com/pr/42) for details.</p>", "raw Markdown [text](url)"},
		{"fence", "<p>Snippet:</p>\n```python\npass\n```", "raw Markdown code fence"},
		{"code", "<p>Checked `loader.py` in staging.</p>", "raw Markdown `inline code`"},
	} {
		t.Run("reject_"+tc.name, func(t *testing.T) {
			t.Parallel()
			f := writeMailFile(t, t.TempDir(), "b.html", tc.body)
			_, calls, err := runDraftScenario(t, map[string]any{}, maildraft.Options{
				Input:      f,
				To:         []string{"alice@example.com"},
				Subject:    "Hi",
				HasSubject: true,
			})
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) || len(calls) != 0 {
				t.Fatalf("case %s failed: err=%v calls=%d", tc.name, err, len(calls))
			}
		})
	}
}

func TestComposeMIMELineLengthLimitQuotedPrintable(t *testing.T) {
	t.Parallel()
	longBody := "<p>" + strings.Repeat("bonjour ", 180) + "fin</p>"
	built, err := maildraft.ComposeDraftPayload(maildraft.ComposeInput{
		BodyHTML: longBody,
		SendAs:   maildraft.SendAsProfile{SendAsEmail: "me@example.com", DisplayName: "Me"},
		To:       []string{"alice@example.com"},
		Subject:  "Long line",
	})
	if err != nil {
		t.Fatalf("ComposeDraftPayload failed: %v", err)
	}
	for i, line := range strings.Split(string(built.RawBytes), "\r\n") {
		if len(line) > 998 {
			t.Fatalf("RFC 5322 line %d exceeds 998 octets: len=%d", i+1, len(line))
		}
	}
	_, parts := parseUploadedMIME(t, built.RawBytes)
	if len(parts) != 2 || !strings.Contains(parts[1].body, "fin</p>") {
		t.Fatalf("decoded quoted-printable parts unexpected: %+v", parts)
	}
}
