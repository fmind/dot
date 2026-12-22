package skills_test

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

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

func TestDraftMailCLILiveWorkflowCreateAndUpdate(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	bodyFile := writeFile(t, tmp, "body.html", "<p>Bonjour,</p><p><strong>Update ready.</strong></p>")
	attFile := writeFile(t, tmp, "report.txt", "attachment content\n")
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
	res, calls := runDraftEmail(t, scen, bodyFile, "--to", "alice@example.com", "--cc", "team@fmind.ai", "--subject", "Weekly status", "--attach", attFile)
	if res.ExitCode != 0 {
		t.Fatalf("create failed: %+v", res)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(res.Stdout), &out); err != nil {
		t.Fatal(err)
	}
	hasSig, _ := out["hasSignature"].(bool)
	if out["draftId"] != "r-draft-101" || !hasSig {
		t.Fatalf("unexpected output: %v", out)
	}
	ctxs := make([]string, 0, len(calls))
	for _, c := range calls {
		ctxs = append(ctxs, mailCallContext(c.Args))
	}
	if !slices.Equal(ctxs, []string{"sendAs.list", "sendAs.get", "drafts.create", "drafts.get"}) {
		t.Fatalf("call order = %v", ctxs)
	}

	updRes, updCalls := runDraftEmail(t, scen, bodyFile, "--draft-id", "r-draft-101", "--from", "github@fmind.dev", "--to", "alice@example.com", "--subject", "Weekly status (revised)")
	if updRes.ExitCode != 0 {
		t.Fatalf("update failed: %+v", updRes)
	}
	updCtxs := make([]string, 0, len(updCalls))
	for _, c := range updCalls {
		updCtxs = append(updCtxs, mailCallContext(c.Args))
	}
	if !slices.Equal(updCtxs, []string{"sendAs.get", "drafts.update", "drafts.get"}) {
		t.Fatalf("update call order = %v", updCtxs)
	}
}

func TestDraftMailCLISinglePrivateStagingDir(t *testing.T) {
	t.Parallel()
	bodyFile := writeFile(t, t.TempDir(), "body.html", "<p>Yes, Monday works.</p>")
	res, calls := runDraftEmail(t, map[string]any{"parent": sampleParentMessage()}, bodyFile, "--reply-to", "msg_parent_1")
	if res.ExitCode != 0 {
		t.Fatalf("reply failed: %+v", res)
	}
	cwds := make(map[string]bool)
	ctxs := make([]string, 0, len(calls))
	for _, c := range calls {
		cwds[c.Cwd] = true
		ctxs = append(ctxs, mailCallContext(c.Args))
	}
	if !slices.Equal(ctxs, []string{"sendAs.list", "sendAs.get", "messages.get", "drafts.create", "drafts.get"}) || len(cwds) != 1 {
		t.Fatalf("expected 1 staging dir and 5 calls: cwds=%v ctxs=%v", cwds, ctxs)
	}
	for dir := range cwds {
		if _, err := os.Stat(dir); err == nil {
			t.Fatalf("staging dir not cleaned up: %s", dir)
		}
	}
}

func TestDraftMailCLIReadbackFailureAndNoDraftID(t *testing.T) {
	t.Parallel()
	bodyFile := writeFile(t, t.TempDir(), "body.html", "<p>PRIVATE-BODY</p>")
	rbRes, rbCalls := runDraftEmail(t, map[string]any{"readback_error": "drafts.get failed: HTTP request failed"}, bodyFile, "--to", "alice@example.com", "--subject", "Status")
	if rbRes.ExitCode != 1 || rbRes.Stdout != "" || !strings.Contains(rbRes.Stderr, "draft r-draft-202 was saved") || !strings.Contains(rbRes.Stderr, "rerun with --draft-id r-draft-202") || strings.Contains(rbRes.Stderr, "PRIVATE-BODY") {
		t.Fatalf("readback failure unexpected: %+v", rbRes)
	}
	createCount := 0
	for _, c := range rbCalls {
		if mailCallContext(c.Args) == "drafts.create" {
			createCount++
		}
	}
	if createCount != 1 {
		t.Fatalf("expected 1 drafts.create, got %d", createCount)
	}

	noIDRes, noIDCalls := runDraftEmail(t, map[string]any{"draft": map[string]any{}}, bodyFile, "--to", "alice@example.com", "--subject", "Status")
	if noIDRes.ExitCode != 1 || !strings.Contains(noIDRes.Stderr, "returned no draft id") || !strings.Contains(noIDRes.Stderr, "gws gmail users drafts list") || strings.Contains(noIDRes.Stderr, "PRIVATE-BODY") {
		t.Fatalf("missing draft id unexpected: %+v", noIDRes)
	}
	for _, c := range noIDCalls {
		if mailCallContext(c.Args) == "drafts.get" {
			t.Fatal("drafts.get must not run when create returned no id")
		}
	}
}

func TestDraftMailCLIRejectsInvalidInputsBeforeGWS(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	plain := writeFile(t, tmp, "plain.txt", "Plain body without HTML.")
	html := writeFile(t, tmp, "ok.html", "<p>Hi</p>")
	symHTML := filepath.Join(tmp, "sym.html")
	_ = os.Symlink(html, symHTML)
	realAtt := writeFile(t, tmp, "att.txt", "data\n")
	symAtt := filepath.Join(tmp, "sym_att.txt")
	_ = os.Symlink(realAtt, symAtt)

	cases := []struct {
		args    []string
		wantErr string
	}{
		{[]string{plain, "--to", "alice@example.com", "--subject", "Hi"}, "Plain-text body rejected"},
		{[]string{symHTML, "--to", "alice@example.com", "--subject", "Hi"}, "symlink"},
		{[]string{html, "--to", "alice@example.com"}, "--subject is required"},
		{[]string{html, "--subject", "Hi"}, "--to is required"},
		{[]string{html, "--to", "alice@example.com", "--subject", "Hi", "--attach", filepath.Join(tmp, "none.pdf")}, "Attachment not found"},
		{[]string{html, "--to", "alice@example.com", "--subject", "Hi", "--attach", symAtt}, "symlink"},
		{[]string{html, "--to", "alice@example.com", "--subject", "Hi", "--draft-id", "   "}, "--draft-id"},
		{[]string{html, "--to", "alice@example.com", "--subject", "Hi", "--draft-id", "bad?id=1"}, "--draft-id"},
		{[]string{html, "--to", "alice@example.com", "--subject", "Hi", "--draft-id", "../x"}, "--draft-id"},
		{[]string{html, "--reply-to", "   "}, "--reply-to"},
		{[]string{html, "--reply-to", "msg#frag"}, "--reply-to"},
		{[]string{html, "--to", "alice@example.com", "--subject", "Hi", "--from", "   "}, "--from"},
		{[]string{html, "--to", "not-an-email", "--subject", "Hi"}, "valid email address"},
		{[]string{html, "--to", "alice@example.com", "--cc", "Bob <>", "--subject", "Hi"}, "valid email address"},
		{[]string{html, "--to", "a@b@c", "--subject", "Hi"}, "valid email address"},
		{[]string{html, "--to", "alice@example.com", "--from", "@", "--subject", "Hi"}, "valid email address"},
	}
	for _, tc := range cases {
		res, calls := runDraftEmail(t, map[string]any{}, tc.args...)
		if res.ExitCode != 1 || !strings.Contains(res.Stderr, tc.wantErr) || len(calls) != 0 {
			t.Fatalf("args %v: exit=%d err=%q calls=%d want=%q", tc.args, res.ExitCode, res.Stderr, len(calls), tc.wantErr)
		}
	}
}

func TestDraftMailCLIDraftsCreateNeverRetriesTransientErrors(t *testing.T) {
	t.Parallel()
	bodyFile := writeFile(t, t.TempDir(), "body.html", "<p>Hi</p>")
	res, calls := runDraftEmail(t, map[string]any{"fail_create": true}, bodyFile, "--to", "alice@example.com", "--subject", "Hi")
	if res.ExitCode != 1 || !strings.Contains(res.Stderr, "HTTP request failed") {
		t.Fatalf("expected create error: %+v", res)
	}
	creates := 0
	for _, c := range calls {
		if mailCallContext(c.Args) == "drafts.create" {
			creates++
		}
	}
	if creates != 1 {
		t.Fatalf("drafts.create must never retry, got %d attempts", creates)
	}
}
