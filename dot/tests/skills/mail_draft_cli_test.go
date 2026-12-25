package skills_test

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/testkit"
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
	if diff := cmp.Diff([]string{"sendAs.list", "sendAs.get", "drafts.create", "drafts.get"}, ctxs); diff != "" {
		t.Fatalf("call order mismatch (-want +got):\n%s", diff)
	}

	updRes, updCalls := runDraftEmail(t, scen, bodyFile, "--draft-id", "r-draft-101", "--from", "github@fmind.dev", "--to", "alice@example.com", "--subject", "Weekly status (revised)")
	if updRes.ExitCode != 0 {
		t.Fatalf("update failed: %+v", updRes)
	}
	updCtxs := make([]string, 0, len(updCalls))
	for _, c := range updCalls {
		updCtxs = append(updCtxs, mailCallContext(c.Args))
	}
	if diff := cmp.Diff([]string{"sendAs.get", "drafts.update", "drafts.get"}, updCtxs); diff != "" {
		t.Fatalf("update call order mismatch (-want +got):\n%s", diff)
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
	if len(cwds) != 1 {
		t.Fatalf("expected 1 staging dir, got %v", cwds)
	}
	if diff := cmp.Diff([]string{"sendAs.list", "sendAs.get", "messages.get", "drafts.create", "drafts.get"}, ctxs); diff != "" {
		t.Fatalf("call order mismatch (-want +got):\n%s", diff)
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
		args     []string
		wantErr  string
		wantExit int
	}{
		{[]string{plain, "--to", "alice@example.com", "--subject", "Hi"}, "plain-text body rejected", 1},
		{[]string{symHTML, "--to", "alice@example.com", "--subject", "Hi"}, "symlink", 1},
		{[]string{html, "--to", "alice@example.com"}, "--subject is required", 2},
		{[]string{html, "--subject", "Hi"}, "--to is required", 2},
		{[]string{html, "--to", "alice@example.com", "--subject", "Hi", "--attach", filepath.Join(tmp, "none.pdf")}, "attachment not found", 1},
		{[]string{html, "--to", "alice@example.com", "--subject", "Hi", "--attach", symAtt}, "symlink", 1},
		{[]string{html, "--to", "alice@example.com", "--subject", "Hi", "--draft-id", "   "}, "--draft-id", 2},
		{[]string{html, "--to", "alice@example.com", "--subject", "Hi", "--draft-id", "bad?id=1"}, "--draft-id", 2},
		{[]string{html, "--to", "alice@example.com", "--subject", "Hi", "--draft-id", "../x"}, "--draft-id", 2},
		{[]string{html, "--reply-to", "   "}, "--reply-to", 2},
		{[]string{html, "--reply-to", "msg#frag"}, "--reply-to", 2},
		{[]string{html, "--to", "alice@example.com", "--subject", "Hi", "--from", "   "}, "--from", 2},
		{[]string{html, "--to", "not-an-email", "--subject", "Hi"}, "valid email address", 2},
		{[]string{html, "--to", "alice@example.com", "--cc", "Bob <>", "--subject", "Hi"}, "valid email address", 2},
		{[]string{html, "--to", "a@b@c", "--subject", "Hi"}, "valid email address", 2},
		{[]string{html, "--to", "alice@example.com", "--from", "@", "--subject", "Hi"}, "valid email address", 2},
	}
	for _, tc := range cases {
		res, calls := runDraftEmail(t, map[string]any{}, tc.args...)
		if res.ExitCode != tc.wantExit || !strings.Contains(res.Stderr, tc.wantErr) || len(calls) != 0 {
			t.Fatalf("args %v: exit=%d err=%q calls=%d want=%q (exit %d)", tc.args, res.ExitCode, res.Stderr, len(calls), tc.wantErr, tc.wantExit)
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

func TestDraftMailCLIRetriesTransientStdoutJSONWithStderrBanner(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	py := testkit.RequireNativeBinary(t, "python3")
	bodyFile := writeFile(t, tmp, "body.html", "<p>Retry test.</p>")
	countPath := filepath.Join(tmp, "attempts.txt")
	fakeGWS := fmt.Sprintf(`#!%s
import json, sys
from pathlib import Path
args = sys.argv[1:]
if "sendAs" in args and "list" in args:
    cnt_file = Path(%q)
    n = int(cnt_file.read_text()) if cnt_file.exists() else 0
    cnt_file.write_text(str(n + 1))
    if n == 0:
        sys.stderr.write("Using keyring backend: file\n")
        sys.stdout.write(json.dumps({"error": {"message": "HTTP request failed"}}) + "\n")
        sys.exit(1)
    print(json.dumps({"sendAs": [{"sendAsEmail": "github@fmind.dev", "isDefault": True}]}))
elif "sendAs" in args and "get" in args:
    print(json.dumps({"sendAsEmail": "github@fmind.dev", "displayName": "Fmind", "isDefault": True, "signature": %q}))
elif "drafts" in args and "create" in args:
    print(json.dumps({"id": "r-draft-retry"}))
elif "drafts" in args and "get" in args:
    print(json.dumps({"id": "r-draft-retry", "message": {"id": "msg-retry", "threadId": "th-retry"}}))
else:
    sys.exit(2)
`, py, countPath, sampleSigHTML)
	testkit.WriteExecutable(t, filepath.Join(tmp, "gws"), fakeGWS, 0o755)
	env := testkit.BaseEnv(t, tmp, "PATH="+tmp+string(os.PathListSeparator)+filepath.Dir(py)+string(os.PathListSeparator)+"/usr/bin:/bin")
	res := testkit.Run(t, testkit.RunOpts{Env: env}, testkit.DotBinary(t), "tool", "mail", "draft", bodyFile, "--to", "alice@example.com", "--subject", "Retry")
	if res.ExitCode != 0 || !strings.Contains(res.Stdout, "r-draft-retry") {
		t.Fatalf("expected transient retry to succeed: %+v", res)
	}
	if b, err := os.ReadFile(countPath); err != nil || strings.TrimSpace(string(b)) != "2" {
		t.Fatalf("expected 2 sendAs.list attempts, got %q (err=%v)", string(b), err)
	}
}
