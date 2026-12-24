package skills_test

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

const (
	googleDocMIME = "application/vnd.google-apps.document"
)

type fakeGWSCall struct {
	Args      []string `json:"args"`
	HasUpload bool     `json:"has_upload"`
	EnvMode   int      `json:"env_mode"`
}

func runDriveUpload(tb testing.TB, pyHandler string, args ...string) (testkit.Result, []fakeGWSCall) {
	tb.Helper()
	tmp := tb.TempDir()
	py := testkit.RequireNativeBinary(tb, "python3")
	logPath := filepath.Join(tmp, "gws.jsonl")
	script := fmt.Sprintf(`#!%s
import json, os, sys
from pathlib import Path
args = sys.argv[1:]
cwd = Path.cwd()
has_upload = any(p.name.startswith("upload.") for p in cwd.iterdir())
env_file = cwd / ".env"
env_mode = (env_file.stat().st_mode & 0o777) if env_file.is_file() else 0
with Path(%q).open("a") as f:
    f.write(json.dumps({"args": args, "has_upload": has_upload, "env_mode": env_mode}) + "\n")
%s
`, py, logPath, pyHandler)
	testkit.WriteExecutable(tb, filepath.Join(tmp, "gws"), script, 0o755)
	env := testkit.BaseEnv(tb, tmp, "PATH="+tmp+string(os.PathListSeparator)+filepath.Dir(py)+string(os.PathListSeparator)+"/usr/bin:/bin")
	cmdArgs := append([]string{"tool", "gws", "drive-upload"}, args...)
	res := testkit.Run(tb, testkit.RunOpts{Env: env}, testkit.DotBinary(tb), cmdArgs...)
	var calls []fakeGWSCall
	if data, err := os.ReadFile(logPath); err == nil {
		for _, line := range splitLines(string(data)) {
			if line == "" {
				continue
			}
			var c fakeGWSCall
			if err := json.Unmarshal([]byte(line), &c); err != nil {
				tb.Fatal(err)
			}
			calls = append(calls, c)
		}
	}
	return res, calls
}

func md5Hex(data []byte) string {
	sum := md5.Sum(data)
	return hex.EncodeToString(sum[:])
}

func TestDriveUploadDryRunAndValidation(t *testing.T) {
	t.Parallel()
	report := writeFile(t, t.TempDir(), "report.html", "<h1>Hello</h1>\n")
	res, calls := runDriveUpload(t, "sys.exit(99)", report, "--drive-folder", "folder_12345678", "--target-mime", googleDocMIME, "--dry-run", "--json")
	if res.ExitCode != 0 || len(calls) != 0 {
		t.Fatalf("dry-run failed: res=%+v calls=%v", res, calls)
	}
	var plan map[string]any
	if err := json.Unmarshal([]byte(res.Stdout), &plan); err != nil {
		t.Fatal(err)
	}
	okFlag, _ := plan["ok"].(bool)
	dryFlag, _ := plan["dry_run"].(bool)
	if !okFlag || !dryFlag || plan["remote_name"] != "report" || plan["upload_content_type"] != "text/html" || plan["target_mime"] != googleDocMIME {
		t.Fatalf("unexpected plan: %v", plan)
	}
	bad, _ := runDriveUpload(t, "sys.exit(99)", report, "--drive-folder", "bad/id", "--dry-run")
	if bad.ExitCode != 2 || !strings.Contains(bad.Stderr, "invalid --drive-folder") {
		t.Fatalf("bad folder unexpected: %+v", bad)
	}
}

func TestDriveUploadCreateUpdateAndVerifyWithFakeGWS(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	pdfBytes := []byte("%PDF-1.7\nhello\n")
	pdf := writeFile(t, tmp, "deck.pdf", string(pdfBytes))
	digest := md5Hex(pdfBytes)

	createHandler := fmt.Sprintf(`
if args[:3] == ["drive", "files", "list"]:
    print(json.dumps({"files": []}))
elif args[:3] == ["drive", "files", "create"]:
    print(json.dumps({"id": "file_12345678"}))
elif args[:3] == ["drive", "files", "get"]:
    print(json.dumps({
        "id": "file_12345678", "name": "deck.pdf", "mimeType": "application/pdf",
        "webViewLink": "https://drive.google.com/file/d/file_12345678/view",
        "trashed": False, "md5Checksum": %q, "size": str(%d),
    }))
else:
    sys.exit(2)
`, digest, len(pdfBytes))
	res, calls := runDriveUpload(t, createHandler, pdf, "--drive-folder", "folder_12345678", "--json")
	if res.ExitCode != 0 || len(calls) != 3 {
		t.Fatalf("create failed: res=%+v calls=%+v", res, calls)
	}
	for _, c := range calls {
		if !c.HasUpload || c.EnvMode != 0o600 {
			t.Fatalf("expected staged upload and 0600 .env in call %+v", c)
		}
	}
	if !strings.Contains(res.Stdout, `"action": "created"`) && !strings.Contains(res.Stdout, `"action":"created"`) {
		t.Fatalf("unexpected stdout: %s", res.Stdout)
	}

	// --file-id without --name preserves remote filename and omits --json metadata patch.
	updateHandler := fmt.Sprintf(`
if args[:3] == ["drive", "files", "update"]:
    assert "--json" not in args, args
    print(json.dumps({"id": "existing_12345678"}))
elif args[:3] == ["drive", "files", "get"]:
    print(json.dumps({
        "id": "existing_12345678", "name": "Original Remote Title.pdf", "mimeType": "application/pdf",
        "trashed": False, "md5Checksum": %q, "size": str(%d),
    }))
else:
    sys.exit(2)
`, digest, len(pdfBytes))
	updRes, _ := runDriveUpload(t, updateHandler, pdf, "--file-id", "existing_12345678", "--json")
	if updRes.ExitCode != 0 || !strings.Contains(updRes.Stdout, "Original Remote Title.pdf") {
		t.Fatalf("update failed: %+v", updRes)
	}

	// Protect copy mismatch fails closed.
	protectHandler := fmt.Sprintf(`
if args[:3] == ["drive", "files", "list"]:
    print(json.dumps({"files": []}))
elif args[:3] == ["drive", "files", "create"]:
    print(json.dumps({"id": "file_12345678"}))
elif args[:3] == ["drive", "files", "get"]:
    print(json.dumps({
        "id": "file_12345678", "name": "deck.pdf", "mimeType": "application/pdf",
        "trashed": False, "md5Checksum": %q, "size": str(%d),
        "copyRequiresWriterPermission": False,
    }))
`, digest, len(pdfBytes))
	protRes, _ := runDriveUpload(t, protectHandler, pdf, "--drive-folder", "folder_12345678", "--protect-copy")
	if protRes.ExitCode != 1 || !strings.Contains(protRes.Stderr, "copyRequiresWriterPermission") {
		t.Fatalf("protect-copy should fail: %+v", protRes)
	}
}

func TestDriveUploadSafetyRejectionsAndErrors(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	html := writeFile(t, tmp, "memo.html", "<h1>Memo</h1>\n")
	pdfBytes := []byte("%PDF-1.7\nhello\n")
	pdf := writeFile(t, tmp, "deck.pdf", string(pdfBytes))
	digest := md5Hex(pdfBytes)
	empty := writeFile(t, tmp, "empty.pdf", "")

	symPDF := filepath.Join(tmp, "sym.pdf")
	if err := os.Symlink(pdf, symPDF); err != nil {
		t.Fatal(err)
	}
	symDir := filepath.Join(tmp, "sym_dir")
	if err := os.Symlink(tmp, symDir); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name     string
		handler  string
		args     []string
		wantErr  string
		wantExit int
	}{
		{"gdoc-file-id-target", "sys.exit(99)", []string{html, "--file-id", "existing_12345678", "--target-mime", googleDocMIME}, "documents.batchUpdate", 1},
		{"gdoc-existing-mime", fmt.Sprintf(`print(json.dumps({"id": "gdoc_12345678", "mimeType": %q, "trashed": False}))`, googleDocMIME), []string{html, "--file-id", "gdoc_12345678"}, "documents.batchUpdate", 1},
		{"trashed-target", `print(json.dumps({"id": "trash_12345678", "mimeType": "text/markdown", "trashed": True}))`, []string{html, "--file-id", "trash_12345678"}, "trashed", 1},
		{"mime-mismatch", `print(json.dumps({"id": "pdf_12345678", "mimeType": "application/pdf", "trashed": False}))`, []string{html, "--file-id", "pdf_12345678", "--target-mime", "text/markdown"}, "expected 'text/markdown'", 1},
		{"missing-mime", `print(json.dumps({"id": "nomime_1234", "trashed": False}))`, []string{html, "--file-id", "nomime_1234"}, "missing mimeType", 1},
		{"google-native", `print(json.dumps({"id": "slides_1234", "mimeType": "application/vnd.google-apps.presentation", "trashed": False}))`, []string{html, "--file-id", "slides_1234"}, "Google-native", 1},
		{"folder-gdoc-conflict", `print(json.dumps({"files": [{"id": "gdoc_12345678", "name": "memo"}]}))`, []string{html, "--drive-folder", "folder_12345678", "--target-mime", googleDocMIME}, "documents.batchUpdate", 1},
		{"duplicate-files", `print(json.dumps({"files": [{"id": "a_12345678", "name": "deck.pdf"}, {"id": "b_12345678", "name": "deck.pdf"}]}))`, []string{pdf, "--drive-folder", "folder_12345678"}, "multiple Drive files", 1},
		{"empty-file", "sys.exit(99)", []string{empty, "--drive-folder", "folder_12345678"}, "non-empty", 1},
		{"invalid-content-type", "sys.exit(99)", []string{pdf, "--drive-folder", "folder_12345678", "--content-type", "not a mime", "--dry-run"}, "invalid --content-type", 2},
		{"incomplete-search", `print(json.dumps({"files": [], "incompleteSearch": True}))`, []string{pdf, "--drive-folder", "folder_12345678"}, "incomplete", 1},
		{"pagination-cycle", `print(json.dumps({"files": [], "nextPageToken": "loop"}))`, []string{pdf, "--drive-folder", "folder_12345678"}, "pagination", 1},
		{"empty-file-id", `print(json.dumps({"files": [{"id": "", "name": "deck.pdf"}]}))`, []string{pdf, "--drive-folder", "folder_12345678"}, "missing a valid file id", 1},
		{"empty-folder-flag", "sys.exit(99)", []string{pdf, "--drive-folder", "", "--file-id", "file_12345678"}, "--drive-folder", 2},
		{"empty-content-type-flag", "sys.exit(99)", []string{pdf, "--drive-folder", "folder_12345678", "--content-type", ""}, "--content-type", 2},
		{"empty-target-mime-flag", "sys.exit(99)", []string{pdf, "--drive-folder", "folder_12345678", "--target-mime", ""}, "--target-mime", 2},
		{"symlink-file", "sys.exit(99)", []string{symPDF, "--drive-folder", "folder_12345678"}, "symlink", 1},
		{"symlink-dir", "sys.exit(99)", []string{filepath.Join(symDir, "deck.pdf"), "--drive-folder", "folder_12345678"}, "symlink", 1},
		{"missing-source-json", "sys.exit(99)", []string{filepath.Join(tmp, "missing.pdf"), "--drive-folder", "folder_12345678", "--json"}, `"error_code"`, 1},
		{"pretty-error-stdout", `print(json.dumps({"error": {"code": 403, "message": "Quota exceeded"}}, indent=2)); sys.stderr.write("  \n"); sys.exit(1)`, []string{pdf, "--drive-folder", "folder_12345678"}, "Quota exceeded", 1},
		{"exit0-api-error", `print(json.dumps({"error": {"code": 403, "message": "Forbidden"}}))`, []string{pdf, "--drive-folder", "folder_12345678"}, "Google API error", 1},
		{"missing-md5", fmt.Sprintf(`
if args[:3] == ["drive", "files", "list"]: print(json.dumps({"files": []}))
elif args[:3] == ["drive", "files", "create"]: print(json.dumps({"id": "file_12345678"}))
else: print(json.dumps({"id": "file_12345678", "name": "deck.pdf", "mimeType": "application/pdf", "trashed": False, "size": str(%d)}))
`, len(pdfBytes)), []string{pdf, "--drive-folder", "folder_12345678"}, "MD5 missing or mismatch", 1},
		{"bad-md5", fmt.Sprintf(`
if args[:3] == ["drive", "files", "list"]: print(json.dumps({"files": []}))
elif args[:3] == ["drive", "files", "create"]: print(json.dumps({"id": "file_12345678"}))
else: print(json.dumps({"id": "file_12345678", "name": "deck.pdf", "mimeType": "application/pdf", "trashed": False, "md5Checksum": "0"*32, "size": str(%d)}))
`, len(pdfBytes)), []string{pdf, "--drive-folder", "folder_12345678"}, "MD5 missing or mismatch", 1},
		{"non-numeric-size", fmt.Sprintf(`
if args[:3] == ["drive", "files", "list"]: print(json.dumps({"files": []}))
elif args[:3] == ["drive", "files", "create"]: print(json.dumps({"id": "file_12345678"}))
else: print(json.dumps({"id": "file_12345678", "name": "deck.pdf", "mimeType": "application/pdf", "trashed": False, "md5Checksum": %q, "size": "not-a-number"}))
`, digest), []string{pdf, "--drive-folder", "folder_12345678"}, "size missing or mismatch", 1},
		{"cross-mime-no-flag", `print(json.dumps({"id": "file_12345678", "mimeType": "text/plain", "trashed": False}))`, []string{pdf, "--file-id", "file_12345678"}, "expected 'application/pdf'", 1},
		{"redact-token", `sys.stderr.write("Authorization: Bearer ya29.secret_tok token=xyz999\n"); sys.exit(1)`, []string{pdf, "--drive-folder", "folder_12345678"}, "failed", 1},
		{"redact-exit0-api-error", `print(json.dumps({"error": {"message": "Bearer ya29.exit0_secret token=abc123"}}))`, []string{pdf, "--drive-folder", "folder_12345678"}, "Google API error", 1},
		{"redact-exit0-bad-stdout", `print("Authorization: Bearer ya29.bad_stdout token=zzz888")`, []string{pdf, "--drive-folder", "folder_12345678"}, "expected valid JSON", 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			res, _ := runDriveUpload(t, tc.handler, tc.args...)
			if res.ExitCode != tc.wantExit || !strings.Contains(res.Stderr, tc.wantErr) {
				t.Fatalf("%s: expected exit %d with %q, got %+v", tc.name, tc.wantExit, tc.wantErr, res)
			}
			for _, secret := range []string{"ya29.secret_tok", "xyz999", "ya29.exit0_secret", "abc123", "ya29.bad_stdout", "zzz888"} {
				if strings.Contains(res.Stderr, secret) {
					t.Fatalf("token %q leaked in stderr: %q", secret, res.Stderr)
				}
			}
		})
	}
}

func TestDriveUploadRetriesTransientStdoutErrorWithStderrWarning(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	pdfBytes := []byte("%PDF-1.7\nretry\n")
	pdf := writeFile(t, tmp, "retry.pdf", string(pdfBytes))
	digest := md5Hex(pdfBytes)
	statePath := filepath.Join(tmp, "attempt.count")
	handler := fmt.Sprintf(`
state = Path(%q)
count = int(state.read_text()) if state.exists() else 0
count += 1
state.write_text(str(count))
if args[:3] == ["drive", "files", "list"]:
    if count == 1:
        sys.stderr.write("warning: retrying connection\n")
        print(json.dumps({"error": {"message": "HTTP request failed"}}))
        sys.exit(1)
    print(json.dumps({"files": []}))
elif args[:3] == ["drive", "files", "create"]:
    print(json.dumps({"id": "file_12345678"}))
elif args[:3] == ["drive", "files", "get"]:
    print(json.dumps({
        "id": "file_12345678", "name": "retry.pdf", "mimeType": "application/pdf",
        "trashed": False, "md5Checksum": %q, "size": str(%d),
    }))
else:
    sys.exit(2)
`, statePath, digest, len(pdfBytes))
	res, calls := runDriveUpload(t, handler, pdf, "--drive-folder", "folder_12345678", "--json")
	if res.ExitCode != 0 || len(calls) != 4 {
		t.Fatalf("expected transient retry to succeed in 4 calls, got res=%+v calls=%+v", res, calls)
	}
}
