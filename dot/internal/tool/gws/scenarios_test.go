package gws_test

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
	"github.com/fmind/dot/dot/internal/tool/gws"
)

const googleDocMIME = "application/vnd.google-apps.document"

func md5Hex(data []byte) string {
	sum := md5.Sum(data)
	return hex.EncodeToString(sum[:])
}

func TestDriveUploadDryRunAndValidation(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	report := filepath.Join(tmp, "report.html")
	if err := os.WriteFile(report, []byte("<h1>Hello</h1>\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	st := app.New(tmp, true, strings.NewReader(""), &out, &errBuf)
	st.Runner = &testkit.FakeRunner{
		WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "gws" },
		RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
			t.Fatal("dry-run must not invoke gws")
			return runner.CommandResult{}, nil
		},
	}
	if err := gws.RunDriveUpload(t.Context(), st, gws.DriveUploadOptions{
		Source:         report,
		DriveFolder:    "folder_12345678",
		HasDriveFolder: true,
		TargetMIME:     googleDocMIME,
		HasTargetMIME:  true,
		DryRun:         true,
		AsJSON:         true,
	}); err != nil {
		t.Fatalf("dry-run failed: %v", err)
	}
	var plan map[string]any
	if err := json.Unmarshal(out.Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	okFlag, _ := plan["ok"].(bool)
	dryFlag, _ := plan["dry_run"].(bool)
	if !okFlag || !dryFlag || plan["remote_name"] != "report" || plan["upload_content_type"] != "text/html" || plan["target_mime"] != googleDocMIME {
		t.Fatalf("unexpected plan: %v", plan)
	}
	err := gws.RunDriveUpload(t.Context(), st, gws.DriveUploadOptions{
		Source:         report,
		DriveFolder:    "bad/id",
		HasDriveFolder: true,
		DryRun:         true,
	})
	if _, ok := errors.AsType[*errs.UsageError](err); !ok || !strings.Contains(err.Error(), "invalid --drive-folder") {
		t.Fatalf("bad folder unexpected: %v", err)
	}
}

func TestDriveUploadCreateUpdateAndVerify(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	pdfBytes := []byte("%PDF-1.7\nhello\n")
	pdf := filepath.Join(tmp, "deck.pdf")
	if err := os.WriteFile(pdf, pdfBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	digest := md5Hex(pdfBytes)

	checkSession := func(t *testing.T, opts runner.RunOptions) {
		t.Helper()
		entries, err := os.ReadDir(opts.Dir)
		if err != nil {
			t.Fatalf("read session dir %s: %v", opts.Dir, err)
		}
		hasUpload := false
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "upload.") {
				hasUpload = true
			}
		}
		info, err := os.Stat(filepath.Join(opts.Dir, ".env"))
		if !hasUpload || err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("expected staged upload and 0600 .env in %s (hasUpload=%v info=%v err=%v)", opts.Dir, hasUpload, info, err)
		}
	}

	var out bytes.Buffer
	calls := 0
	st := app.New(tmp, true, strings.NewReader(""), &out, &bytes.Buffer{})
	st.Runner = &testkit.FakeRunner{
		WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "gws" },
		RunFn: func(args []string, opts runner.RunOptions) (runner.CommandResult, error) {
			calls++
			checkSession(t, opts)
			switch args[3] {
			case "list":
				return runner.CommandResult{Stdout: `{"files":[]}`}, nil
			case "create":
				return runner.CommandResult{Stdout: `{"id":"file_12345678"}`}, nil
			case "get":
				b, merr := json.Marshal(map[string]any{
					"id": "file_12345678", "name": "deck.pdf", "mimeType": "application/pdf",
					"webViewLink": "https://drive.google.com/file/d/file_12345678/view",
					"trashed":     false, "md5Checksum": digest, "size": len(pdfBytes),
				})
				if merr != nil {
					t.Fatal(merr)
				}
				return runner.CommandResult{Stdout: string(b)}, nil
			default:
				t.Fatalf("unexpected gws args: %v", args)
				return runner.CommandResult{}, nil
			}
		},
	}
	if err := gws.RunDriveUpload(t.Context(), st, gws.DriveUploadOptions{
		Source:         pdf,
		DriveFolder:    "folder_12345678",
		HasDriveFolder: true,
		AsJSON:         true,
	}); err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if calls != 3 || !strings.Contains(out.String(), `"action":"created"`) {
		t.Fatalf("create calls=%d stdout=%s", calls, out.String())
	}

	// --file-id without --name preserves remote filename and omits --json metadata patch.
	out.Reset()
	st.Runner = &testkit.FakeRunner{
		WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "gws" },
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			switch args[3] {
			case "update":
				for _, a := range args {
					if a == "--json" {
						t.Fatalf("update without --name must omit --json metadata patch: %v", args)
					}
				}
				return runner.CommandResult{Stdout: `{"id":"existing_12345678"}`}, nil
			case "get":
				b, merr := json.Marshal(map[string]any{
					"id": "existing_12345678", "name": "Original Remote Title.pdf", "mimeType": "application/pdf",
					"trashed": false, "md5Checksum": digest, "size": len(pdfBytes),
				})
				if merr != nil {
					t.Fatal(merr)
				}
				return runner.CommandResult{Stdout: string(b)}, nil
			default:
				t.Fatalf("unexpected gws args: %v", args)
				return runner.CommandResult{}, nil
			}
		},
	}
	if err := gws.RunDriveUpload(t.Context(), st, gws.DriveUploadOptions{
		Source:    pdf,
		FileID:    "existing_12345678",
		HasFileID: true,
		AsJSON:    true,
	}); err != nil {
		t.Fatalf("update failed: %v", err)
	}
	if !strings.Contains(out.String(), "Original Remote Title.pdf") {
		t.Fatalf("update stdout = %s", out.String())
	}

	// Protect copy mismatch fails closed.
	st.Runner = &testkit.FakeRunner{
		WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "gws" },
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			switch args[3] {
			case "list":
				return runner.CommandResult{Stdout: `{"files":[]}`}, nil
			case "create":
				return runner.CommandResult{Stdout: `{"id":"file_12345678"}`}, nil
			default:
				b, merr := json.Marshal(map[string]any{
					"id": "file_12345678", "name": "deck.pdf", "mimeType": "application/pdf",
					"trashed": false, "md5Checksum": digest, "size": len(pdfBytes),
					"copyRequiresWriterPermission": false,
				})
				if merr != nil {
					t.Fatal(merr)
				}
				return runner.CommandResult{Stdout: string(b)}, nil
			}
		},
	}
	if err := gws.RunDriveUpload(t.Context(), st, gws.DriveUploadOptions{
		Source:         pdf,
		DriveFolder:    "folder_12345678",
		HasDriveFolder: true,
		ProtectCopy:    true,
	}); err == nil || !strings.Contains(err.Error(), "copyRequiresWriterPermission") || !strings.Contains(err.Error(), "file_12345678") || !strings.Contains(err.Error(), "created") {
		t.Fatalf("protect-copy should fail with committed ID/action, got %v", err)
	}

	// Read-back failure preserves committed file ID and action.
	st.Runner = &testkit.FakeRunner{
		WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "gws" },
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			switch args[3] {
			case "list":
				return runner.CommandResult{Stdout: `{"files":[]}`}, nil
			case "create":
				return runner.CommandResult{Stdout: `{"id":"committed_1234"}`}, nil
			case "get":
				return runner.CommandResult{ReturnCode: 1, Stderr: "backend unavailable"}, nil
			default:
				t.Fatalf("unexpected gws args: %v", args)
				return runner.CommandResult{}, nil
			}
		},
	}
	if err := gws.RunDriveUpload(t.Context(), st, gws.DriveUploadOptions{
		Source:         pdf,
		DriveFolder:    "folder_12345678",
		HasDriveFolder: true,
	}); err == nil || !strings.Contains(err.Error(), "committed_1234") || !strings.Contains(err.Error(), "created") {
		t.Fatalf("read-back failure lost committed ID/action: %v", err)
	}
}

func TestDriveUploadSafetyRejectionsAndErrors(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	htmlFile := filepath.Join(tmp, "memo.html")
	if err := os.WriteFile(htmlFile, []byte("<h1>Memo</h1>\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pdfBytes := []byte("%PDF-1.7\nhello\n")
	pdf := filepath.Join(tmp, "deck.pdf")
	if err := os.WriteFile(pdf, pdfBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	digest := md5Hex(pdfBytes)
	empty := filepath.Join(tmp, "empty.pdf")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	symPDF := filepath.Join(tmp, "sym.pdf")
	if err := os.Symlink(pdf, symPDF); err != nil {
		t.Fatal(err)
	}
	symDir := filepath.Join(tmp, "sym_dir")
	if err := os.Symlink(tmp, symDir); err != nil {
		t.Fatal(err)
	}

	mustRes := func(v any) runner.CommandResult {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return runner.CommandResult{Stdout: string(b)}
	}

	cases := []struct {
		name      string
		opts      gws.DriveUploadOptions
		runFn     func([]string, runner.RunOptions) (runner.CommandResult, error)
		wantErr   string
		wantUsage bool
	}{
		{
			name:    "gdoc-file-id-target",
			opts:    gws.DriveUploadOptions{Source: htmlFile, FileID: "existing_12345678", HasFileID: true, TargetMIME: googleDocMIME, HasTargetMIME: true},
			wantErr: "documents.batchUpdate",
		},
		{
			name: "gdoc-existing-mime",
			opts: gws.DriveUploadOptions{Source: htmlFile, FileID: "gdoc_12345678", HasFileID: true},
			runFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
				return mustRes(map[string]any{"id": "gdoc_12345678", "mimeType": googleDocMIME, "trashed": false}), nil
			},
			wantErr: "documents.batchUpdate",
		},
		{
			name: "trashed-target",
			opts: gws.DriveUploadOptions{Source: htmlFile, FileID: "trash_12345678", HasFileID: true},
			runFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
				return mustRes(map[string]any{"id": "trash_12345678", "mimeType": "text/markdown", "trashed": true}), nil
			},
			wantErr: "trashed",
		},
		{
			name: "mime-mismatch",
			opts: gws.DriveUploadOptions{Source: htmlFile, FileID: "pdf_12345678", HasFileID: true, TargetMIME: "text/markdown", HasTargetMIME: true},
			runFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
				return mustRes(map[string]any{"id": "pdf_12345678", "mimeType": "application/pdf", "trashed": false}), nil
			},
			wantErr: "expected 'text/markdown'",
		},
		{
			name: "missing-mime",
			opts: gws.DriveUploadOptions{Source: htmlFile, FileID: "nomime_1234", HasFileID: true},
			runFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
				return mustRes(map[string]any{"id": "nomime_1234", "trashed": false}), nil
			},
			wantErr: "missing mimeType",
		},
		{
			name: "google-native",
			opts: gws.DriveUploadOptions{Source: htmlFile, FileID: "slides_1234", HasFileID: true},
			runFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
				return mustRes(map[string]any{"id": "slides_1234", "mimeType": "application/vnd.google-apps.presentation", "trashed": false}), nil
			},
			wantErr: "Google-native",
		},
		{
			name: "folder-gdoc-conflict",
			opts: gws.DriveUploadOptions{Source: htmlFile, DriveFolder: "folder_12345678", HasDriveFolder: true, TargetMIME: googleDocMIME, HasTargetMIME: true},
			runFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
				return mustRes(map[string]any{"files": []any{map[string]any{"id": "gdoc_12345678", "name": "memo"}}}), nil
			},
			wantErr: "documents.batchUpdate",
		},
		{
			name: "duplicate-files",
			opts: gws.DriveUploadOptions{Source: pdf, DriveFolder: "folder_12345678", HasDriveFolder: true},
			runFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
				return mustRes(map[string]any{"files": []any{map[string]any{"id": "a_12345678", "name": "deck.pdf"}, map[string]any{"id": "b_12345678", "name": "deck.pdf"}}}), nil
			},
			wantErr: "multiple Drive files",
		},
		{
			name:    "empty-file",
			opts:    gws.DriveUploadOptions{Source: empty, DriveFolder: "folder_12345678", HasDriveFolder: true},
			wantErr: "non-empty",
		},
		{
			name:      "invalid-content-type",
			opts:      gws.DriveUploadOptions{Source: pdf, DriveFolder: "folder_12345678", HasDriveFolder: true, ContentType: "not a mime", HasContentType: true, DryRun: true},
			wantErr:   "invalid --content-type",
			wantUsage: true,
		},
		{
			name: "incomplete-search",
			opts: gws.DriveUploadOptions{Source: pdf, DriveFolder: "folder_12345678", HasDriveFolder: true},
			runFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
				return mustRes(map[string]any{"files": []any{}, "incompleteSearch": true}), nil
			},
			wantErr: "incomplete",
		},
		{
			name: "pagination-cycle",
			opts: gws.DriveUploadOptions{Source: pdf, DriveFolder: "folder_12345678", HasDriveFolder: true},
			runFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
				return mustRes(map[string]any{"files": []any{}, "nextPageToken": "loop"}), nil
			},
			wantErr: "pagination",
		},
		{
			name: "empty-file-id",
			opts: gws.DriveUploadOptions{Source: pdf, DriveFolder: "folder_12345678", HasDriveFolder: true},
			runFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
				return mustRes(map[string]any{"files": []any{map[string]any{"id": "", "name": "deck.pdf"}}}), nil
			},
			wantErr: "missing a valid file id",
		},
		{
			name:      "empty-folder-flag",
			opts:      gws.DriveUploadOptions{Source: pdf, DriveFolder: "", HasDriveFolder: true, FileID: "file_12345678", HasFileID: true},
			wantErr:   "--drive-folder",
			wantUsage: true,
		},
		{
			name:      "empty-content-type-flag",
			opts:      gws.DriveUploadOptions{Source: pdf, DriveFolder: "folder_12345678", HasDriveFolder: true, ContentType: "", HasContentType: true},
			wantErr:   "--content-type",
			wantUsage: true,
		},
		{
			name:      "empty-target-mime-flag",
			opts:      gws.DriveUploadOptions{Source: pdf, DriveFolder: "folder_12345678", HasDriveFolder: true, TargetMIME: "", HasTargetMIME: true},
			wantErr:   "--target-mime",
			wantUsage: true,
		},
		{
			name:    "symlink-file",
			opts:    gws.DriveUploadOptions{Source: symPDF, DriveFolder: "folder_12345678", HasDriveFolder: true},
			wantErr: "symlink",
		},
		{
			name:    "symlink-dir",
			opts:    gws.DriveUploadOptions{Source: filepath.Join(symDir, "deck.pdf"), DriveFolder: "folder_12345678", HasDriveFolder: true},
			wantErr: "symlink",
		},
		{
			name:    "missing-source",
			opts:    gws.DriveUploadOptions{Source: filepath.Join(tmp, "missing.pdf"), DriveFolder: "folder_12345678", HasDriveFolder: true},
			wantErr: "no such file",
		},
		{
			name: "pretty-error-stdout",
			opts: gws.DriveUploadOptions{Source: pdf, DriveFolder: "folder_12345678", HasDriveFolder: true},
			runFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
				return runner.CommandResult{
					ReturnCode: 1,
					Stdout:     "{\n  \"error\": {\n    \"code\": 403,\n    \"message\": \"Quota exceeded\"\n  }\n}\n",
					Stderr:     "  \n",
				}, nil
			},
			wantErr: "Quota exceeded",
		},
		{
			name: "exit0-api-error",
			opts: gws.DriveUploadOptions{Source: pdf, DriveFolder: "folder_12345678", HasDriveFolder: true},
			runFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
				return mustRes(map[string]any{"error": map[string]any{"code": 403, "message": "Forbidden"}}), nil
			},
			wantErr: "Google API error",
		},
		{
			name: "missing-md5",
			opts: gws.DriveUploadOptions{Source: pdf, DriveFolder: "folder_12345678", HasDriveFolder: true},
			runFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
				switch args[3] {
				case "list":
					return mustRes(map[string]any{"files": []any{}}), nil
				case "create":
					return mustRes(map[string]any{"id": "file_12345678"}), nil
				default:
					return mustRes(map[string]any{"id": "file_12345678", "name": "deck.pdf", "mimeType": "application/pdf", "trashed": false, "size": len(pdfBytes)}), nil
				}
			},
			wantErr: "MD5 missing or mismatch",
		},
		{
			name: "bad-md5",
			opts: gws.DriveUploadOptions{Source: pdf, DriveFolder: "folder_12345678", HasDriveFolder: true},
			runFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
				switch args[3] {
				case "list":
					return mustRes(map[string]any{"files": []any{}}), nil
				case "create":
					return mustRes(map[string]any{"id": "file_12345678"}), nil
				default:
					return mustRes(map[string]any{"id": "file_12345678", "name": "deck.pdf", "mimeType": "application/pdf", "trashed": false, "md5Checksum": strings.Repeat("0", 32), "size": len(pdfBytes)}), nil
				}
			},
			wantErr: "MD5 missing or mismatch",
		},
		{
			name: "non-numeric-size",
			opts: gws.DriveUploadOptions{Source: pdf, DriveFolder: "folder_12345678", HasDriveFolder: true},
			runFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
				switch args[3] {
				case "list":
					return mustRes(map[string]any{"files": []any{}}), nil
				case "create":
					return mustRes(map[string]any{"id": "file_12345678"}), nil
				default:
					return mustRes(map[string]any{"id": "file_12345678", "name": "deck.pdf", "mimeType": "application/pdf", "trashed": false, "md5Checksum": digest, "size": "not-a-number"}), nil
				}
			},
			wantErr: "size missing or mismatch",
		},
		{
			name: "cross-mime-no-flag",
			opts: gws.DriveUploadOptions{Source: pdf, FileID: "file_12345678", HasFileID: true},
			runFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
				return mustRes(map[string]any{"id": "file_12345678", "mimeType": "text/plain", "trashed": false}), nil
			},
			wantErr: "expected 'application/pdf'",
		},
		{
			name: "redact-token",
			opts: gws.DriveUploadOptions{Source: pdf, DriveFolder: "folder_12345678", HasDriveFolder: true},
			runFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
				return runner.CommandResult{ReturnCode: 1, Stderr: "Authorization: Bearer ya29.secret_tok token=xyz999\n"}, nil
			},
			wantErr: "failed",
		},
		{
			name: "redact-exit0-api-error",
			opts: gws.DriveUploadOptions{Source: pdf, DriveFolder: "folder_12345678", HasDriveFolder: true},
			runFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
				return mustRes(map[string]any{"error": map[string]any{"message": "Bearer ya29.exit0_secret token=abc123"}}), nil
			},
			wantErr: "Google API error",
		},
		{
			name: "redact-exit0-bad-stdout",
			opts: gws.DriveUploadOptions{Source: pdf, DriveFolder: "folder_12345678", HasDriveFolder: true},
			runFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
				return runner.CommandResult{Stdout: "Authorization: Bearer ya29.bad_stdout token=zzz888"}, nil
			},
			wantErr: "expected valid JSON",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			st := app.New(tmp, true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
			st.Runner = &testkit.FakeRunner{
				WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "gws" },
				RunFn: func(args []string, opts runner.RunOptions) (runner.CommandResult, error) {
					if tc.runFn == nil {
						t.Fatalf("unexpected gws call: %v", args)
					}
					return tc.runFn(args, opts)
				},
			}
			err := gws.RunDriveUpload(t.Context(), st, tc.opts)
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.wantErr)) {
				t.Fatalf("%s: expected error containing %q, got %v", tc.name, tc.wantErr, err)
			}
			if _, isUsage := errors.AsType[*errs.UsageError](err); isUsage != tc.wantUsage {
				t.Fatalf("%s: isUsage=%v want %v (err=%v)", tc.name, isUsage, tc.wantUsage, err)
			}
			for _, secret := range []string{"ya29.secret_tok", "xyz999", "ya29.exit0_secret", "abc123", "ya29.bad_stdout", "zzz888"} {
				if strings.Contains(err.Error(), secret) {
					t.Fatalf("token %q leaked in error: %q", secret, err.Error())
				}
			}
		})
	}
}

func TestDriveUploadRetriesTransientStdoutErrorWithStderrWarning(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	pdfBytes := []byte("%PDF-1.7\nretry\n")
	pdf := filepath.Join(tmp, "retry.pdf")
	if err := os.WriteFile(pdf, pdfBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	digest := md5Hex(pdfBytes)
	calls := 0
	st := app.New(tmp, true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	st.Runner = &testkit.FakeRunner{
		WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "gws" },
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			calls++
			switch args[3] {
			case "list":
				if calls == 1 {
					return runner.CommandResult{
						ReturnCode: 1,
						Stdout:     `{"error":{"message":"HTTP request failed"}}`,
						Stderr:     "warning: retrying connection\n",
					}, nil
				}
				return runner.CommandResult{Stdout: `{"files":[]}`}, nil
			case "create":
				return runner.CommandResult{Stdout: `{"id":"file_12345678"}`}, nil
			default:
				b, err := json.Marshal(map[string]any{
					"id": "file_12345678", "name": "retry.pdf", "mimeType": "application/pdf",
					"trashed": false, "md5Checksum": digest, "size": len(pdfBytes),
				})
				if err != nil {
					t.Fatal(err)
				}
				return runner.CommandResult{Stdout: string(b)}, nil
			}
		},
	}
	if err := gws.RunDriveUpload(t.Context(), st, gws.DriveUploadOptions{
		Source:         pdf,
		DriveFolder:    "folder_12345678",
		HasDriveFolder: true,
		AsJSON:         true,
	}); err != nil {
		t.Fatalf("expected transient retry to succeed: %v", err)
	}
	if calls != 4 {
		t.Fatalf("expected 4 calls, got %d", calls)
	}
}

func TestChatPreservesUnicodeMarkdownAndRejectsBroken(t *testing.T) {
	t.Parallel()
	text := "*Update*\n- Médéric 😀\n`$(touch SHOULD_NOT_EXIST)` and `**kwargs`\n```\n# literal **code**\n```\n"
	var out bytes.Buffer
	st := app.New("", true, strings.NewReader(text), &out, &bytes.Buffer{})
	if err := gws.RunChatBody(st, gws.ChatOptions{Input: "-", Syntax: "chat", Thread: "spaces/example/threads/topic", HasThread: true}); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Text         string `json:"text"`
		MarkupSyntax string `json:"markupSyntax"`
		Thread       struct {
			Name string `json:"name"`
		} `json:"thread"`
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Text != text || got.MarkupSyntax != "MARKUP_SYNTAX_CHAT" || got.Thread.Name != "spaces/example/threads/topic" {
		t.Fatalf("unexpected chat body: %+v", got)
	}

	mdText := "# Title\n\n## Section\n\n### Details\n\n**Ready** [Read](https://example.com)\n\n| A | B |\n| --- | --- |\n| 1 | 2 |\n"
	out.Reset()
	st = app.New("", true, strings.NewReader(mdText), &out, &bytes.Buffer{})
	if err := gws.RunChatBody(st, gws.ChatOptions{Input: "-", Syntax: "markdown"}); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || got.Text != mdText || got.MarkupSyntax != "MARKUP_SYNTAX_MARKDOWN" {
		t.Fatalf("unexpected markdown chat body: %+v (err=%v)", got, err)
	}

	cases := []struct {
		name, text, syntax, thread, diag string
		hasThread, wantUsage             bool
	}{
		{"empty", " \n", "chat", "", "empty", false, false},
		{"heading", "# Heading\n", "chat", "", "bold label", false, false},
		{"deep-heading", "#### Deep heading\n", "markdown", "", "3 heading levels", false, false},
		{"table", "| A | B |\n| --- | --- |\n", "chat", "", "table", false, false},
		{"bold", "**bold**", "chat", "", "--syntax markdown", false, false},
		{"link", "[link](https://example.com)", "chat", "", "--syntax markdown", false, false},
		{"lang-fence", "```python\npass\n```", "chat", "", "language label", false, false},
		{"trailing-fence", "```\npass\n```extra", "chat", "", "fence", false, false},
		{"tilde-fence", "~~~python\npass\n~~~", "chat", "", "fence", false, false},
		{"unclosed-fence", "```\nmissing end", "chat", "", "close", false, false},
		{"oversized", strings.Repeat("😀", 7501), "chat", "", "30000-byte", false, false},
		{"empty-thread", "Ready", "chat", "", "thread", true, true},
		{"wrong-thread", "Ready", "chat", "spaces/example/messages/wrong", "thread", true, true},
		{"query-thread", "Ready", "chat", "spaces/a/threads/b?x=1", "thread", true, true},
		{"dot-thread", "Hello", "chat", "spaces/a/threads/.", "thread", true, true},
		{"dotdot-thread", "Hello", "chat", "spaces/a/threads/..", "thread", true, true},
		{"oversized-bytes", strings.Repeat("x", 35000), "chat", "", "30000-byte", false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			st := app.New("", true, strings.NewReader(tc.text), &bytes.Buffer{}, &bytes.Buffer{})
			err := gws.RunChatBody(st, gws.ChatOptions{Input: "-", Syntax: tc.syntax, Thread: tc.thread, HasThread: tc.hasThread})
			if err == nil || !strings.Contains(err.Error(), tc.diag) {
				t.Fatalf("expected error containing %q, got %v", tc.diag, err)
			}
			if _, isUsage := errors.AsType[*errs.UsageError](err); isUsage != tc.wantUsage {
				t.Fatalf("isUsage=%v want %v (err=%v)", isUsage, tc.wantUsage, err)
			}
		})
	}
}

func docsPara(text string) map[string]any {
	return map[string]any{"paragraph": map[string]any{"elements": []any{map[string]any{"textRun": map[string]any{"content": text}}}}}
}

func TestDocsTextExtractionChipsDropdownsSuggestionsAndErrors(t *testing.T) {
	t.Parallel()
	mustJSON := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	runDocs := func(input string) (string, error) {
		var out bytes.Buffer
		st := app.New("", true, strings.NewReader(input), &out, &bytes.Buffer{})
		err := gws.RunDocsText(st, "-")
		return out.String(), err
	}

	child := map[string]any{
		"tabProperties": map[string]any{"tabId": "child", "title": "Child"},
		"documentTab":   map[string]any{"body": map[string]any{"content": []any{docsPara("child\n")}}},
	}
	table := map[string]any{
		"table": map[string]any{"tableRows": []any{map[string]any{"tableCells": []any{
			map[string]any{"content": []any{docsPara("one\n")}},
			map[string]any{"content": []any{docsPara("two\n")}},
		}}}},
	}
	doc := map[string]any{
		"documentId": "doc",
		"body":       map[string]any{"content": []any{docsPara("legacy duplicate")}},
		"tabs": []any{map[string]any{
			"tabProperties": map[string]any{"tabId": "parent", "title": "Parent"},
			"documentTab": map[string]any{
				"body":      map[string]any{"content": []any{docsPara("intro 😀\n"), table}},
				"headers":   map[string]any{"h": map[string]any{"content": []any{docsPara("heading\n")}}},
				"footers":   map[string]any{"f": map[string]any{"content": []any{docsPara("footer\n")}}},
				"footnotes": map[string]any{"n": map[string]any{"content": []any{docsPara("note\n")}}},
			},
			"childTabs": []any{child},
		}},
	}
	got, err := runDocs(mustJSON(doc))
	if err != nil || strings.Contains(got, "legacy duplicate") {
		t.Fatalf("docs_text tabs failed: out=%s err=%v", got, err)
	}
	var parsed struct {
		Sections []struct {
			TabID string `json:"tabId"`
			Text  string `json:"text"`
		} `json:"sections"`
	}
	if err := json.Unmarshal([]byte(got), &parsed); err != nil {
		t.Fatal(err)
	}
	wantTexts := []string{"intro 😀\none\ttwo\n", "heading\n", "footer\n", "note\n", "child\n"}
	if len(parsed.Sections) != len(wantTexts) || parsed.Sections[len(parsed.Sections)-1].TabID != "child" {
		t.Fatalf("unexpected sections: %+v", parsed.Sections)
	}
	for i, w := range wantTexts {
		if parsed.Sections[i].Text != w {
			t.Fatalf("section %d = %q, want %q", i, parsed.Sections[i].Text, w)
		}
	}

	if legacy, err := runDocs(mustJSON(map[string]any{"body": map[string]any{"content": []any{docsPara("first")}}})); err != nil || !strings.Contains(legacy, "first tab") {
		t.Fatalf("legacy docs_text failed: out=%s err=%v", legacy, err)
	}

	chips := map[string]any{"body": map[string]any{"content": []any{map[string]any{"paragraph": map[string]any{"elements": []any{
		map[string]any{"textRun": map[string]any{"content": "Owner "}},
		map[string]any{"person": map[string]any{"personProperties": map[string]any{"name": "Ada Lovelace", "email": "ada@example.com"}}},
		map[string]any{"person": map[string]any{"personProperties": map[string]any{"email": "grace@example.com"}}},
		map[string]any{"richLink": map[string]any{"richLinkProperties": map[string]any{"title": "Q3 plan", "uri": "https://example.com/q3"}}},
		map[string]any{"dateElement": map[string]any{"dateElementProperties": map[string]any{"displayText": "Oct 2, 2026"}}},
		map[string]any{"dateElement": map[string]any{}},
		map[string]any{"textRun": map[string]any{"content": "\n"}},
	}}}}}}
	if chipOut, err := runDocs(mustJSON(chips)); err != nil || !strings.Contains(chipOut, "Owner [person: Ada Lovelace][person: grace@example.com][link: Q3 plan][date: Oct 2, 2026][date]\\n") {
		t.Fatalf("chips failed: out=%s err=%v", chipOut, err)
	}

	for _, tc := range []struct {
		props map[string]any
		want  string
	}{
		{map[string]any{"displayValue": "Blocked"}, "Status: [dropdown: Blocked]\\n"},
		{map[string]any{"displayValue": "En cours"}, "Status: [dropdown: En cours]\\n"}, // typos: ignore-line
		{map[string]any{}, "Status: [dropdown]\\n"},
		{map[string]any{"displayValue": ""}, "Status: [dropdown]\\n"},
	} {
		dd := map[string]any{"body": map[string]any{"content": []any{map[string]any{"paragraph": map[string]any{"elements": []any{
			map[string]any{"textRun": map[string]any{"content": "Status: "}},
			map[string]any{"dropdown": map[string]any{"dropdownProperties": tc.props}},
			map[string]any{"textRun": map[string]any{"content": "\n"}},
		}}}}}}
		if ddOut, err := runDocs(mustJSON(dd)); err != nil || !strings.Contains(ddOut, tc.want) {
			t.Fatalf("dropdown %v failed: out=%s err=%v", tc.props, ddOut, err)
		}
	}

	nullTR := map[string]any{"body": map[string]any{"content": []any{map[string]any{"paragraph": map[string]any{"elements": []any{
		map[string]any{"textRun": nil},
		map[string]any{"textRun": map[string]any{}},
		map[string]any{"textRun": map[string]any{"content": "safe"}},
		map[string]any{"footnoteReference": map[string]any{"footnoteId": "fn1", "footnoteNumber": "1"}},
		map[string]any{"textRun": map[string]any{"content": "\n"}},
	}}}}}}
	if out, err := runDocs(mustJSON(nullTR)); err != nil || !strings.Contains(out, "safe[footnote: 1]\\n") {
		t.Fatalf("null textRun failed: out=%s err=%v", out, err)
	}

	sugg := map[string]any{
		"documentId":          "doc1",
		"title":               "Proposal",
		"suggestionsViewMode": "SUGGESTIONS_INLINE",
		"body": map[string]any{"content": []any{map[string]any{"paragraph": map[string]any{"elements": []any{
			map[string]any{"textRun": map[string]any{"content": "Price: "}},
			map[string]any{"textRun": map[string]any{"content": "$100", "suggestedDeletionIds": []string{"s1"}}},
			map[string]any{"textRun": map[string]any{"content": "$200", "suggestedInsertionIds": []string{"s1"}}},
			map[string]any{"textRun": map[string]any{"content": "\n"}},
		}}}}},
	}
	if out, err := runDocs(mustJSON(sugg)); err != nil || !strings.Contains(out, "Price: [del: $100][ins: $200]\\n") {
		t.Fatalf("suggestions failed: out=%s err=%v", out, err)
	}

	for _, tc := range []struct{ text, recovery string }{
		{"[]", "expected a successful documents.get object"},
		{`{"error":{"message":"PRIVATE"}}`, "expected a successful documents.get object"},
		{`{"title":"PRIVATE"}`, "no body or tabs; fetch documents.get with includeTabsContent=true"},
		{`{"tabs":[{"tabProperties":{"tabId":"t1","title":"PRIVATE"},"documentTab":{}}]}`, "body missing; fetch document content without a metadata-only field mask"},
		{`{"title":"PRIVATE"`, "invalid JSON near character 18"},
		{`{"tabs":[{"title":"PRIVATE"}]}`, "invalid or unreadable Docs input (KeyError); fetch full tab content"},
	} {
		_, err := runDocs(tc.text)
		if err == nil || strings.Contains(err.Error(), "PRIVATE") || err.Error() != tc.recovery {
			t.Fatalf("recovery for %q = %v, want %q", tc.text, err, tc.recovery)
		}
	}

	badPath := filepath.Join(t.TempDir(), "document.json")
	if err := os.WriteFile(badPath, []byte("{\"title\":\"PRIVATE \xe9\"}"), 0o600); err != nil {
		t.Fatal(err)
	}
	st := app.New("", true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	if err := gws.RunDocsText(st, badPath); err == nil || err.Error() != "invalid or unreadable Docs input (UnicodeDecodeError); fetch full tab content" {
		t.Fatalf("bad UTF-8 docs error = %v", err)
	}
	if err := gws.RunDocsText(st, filepath.Join(t.TempDir(), "nonexistent.json")); err == nil || strings.Contains(err.Error(), "fetch full tab content") {
		t.Fatalf("missing docs file error = %v", err)
	}
}
