package skills_test

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

func TestGWSDocsTextScriptContracts(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	pyBin := testkit.RequireNativeBinary(t, "python3")
	script := filepath.Join(root, "skills/gws/scripts/docs_text.py")

	sampleDoc := `{
		"documentId": "doc123",
		"title": "Design Notes",
		"tabs": [{
			"tabProperties": {"tabId": "t.0", "title": "Overview"},
			"documentTab": {
				"body": {
					"content": [
						{"paragraph": {"paragraphStyle": {"namedStyleType": "HEADING_1"}, "elements": [{"textRun": {"content": "Summary\n"}}]}},
						{"paragraph": {"elements": [{"textRun": {"content": "Line one.\n"}}]}},
						{"table": {"tableRows": [{"tableCells": [
							{"content": [{"paragraph": {"elements": [{"textRun": {"content": "Key\n"}}]}}]},
							{"content": [{"paragraph": {"elements": [{"textRun": {"content": "Val\n"}}]}}]}
						]}]}}
					]
				}
			}
		}]
	}`

	res := testkit.Run(t, testkit.RunOpts{Stdin: sampleDoc}, pyBin, script, "-")
	if res.ExitCode != 0 {
		t.Fatalf("docs_text.py exit=%d stderr=%s", res.ExitCode, res.Stderr)
	}
	var payload struct {
		DocumentID string `json:"documentId"`
		Title      string `json:"title"`
		Coverage   string `json:"coverage"`
		Sections   []struct {
			TabID    string `json:"tabId"`
			TabTitle string `json:"tabTitle"`
			Kind     string `json:"kind"`
			Text     string `json:"text"`
		} `json:"sections"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &payload); err != nil {
		t.Fatalf("decode docs_text json: %v\n%s", err, res.Stdout)
	}
	if payload.DocumentID != "doc123" || payload.Title != "Design Notes" || len(payload.Sections) != 1 {
		t.Fatalf("unexpected docs_text payload: %+v", payload)
	}
	sec := payload.Sections[0]
	if sec.TabID != "t.0" || sec.TabTitle != "Overview" || sec.Kind != "body" ||
		!strings.Contains(sec.Text, "Summary") || !strings.Contains(sec.Text, "Key\tVal") {
		t.Fatalf("unexpected docs_text section: %+v", sec)
	}

	badRes := testkit.Run(t, testkit.RunOpts{Stdin: "{not-json"}, pyBin, script, "-")
	if badRes.ExitCode != 1 {
		t.Fatalf("invalid json exit = %d, want 1", badRes.ExitCode)
	}
}

func TestGWSDriveUploadScriptContracts(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	pyBin := testkit.RequireNativeBinary(t, "python3")
	script := filepath.Join(root, "skills/gws/scripts/drive_upload.py")
	tmp := t.TempDir()
	sample := writeFile(t, tmp, "report.pdf", "%PDF-1.4\nsample\n")

	dryRes := testkit.Run(t, testkit.RunOpts{Dir: tmp}, pyBin, script, sample, "--drive-folder", "folder_12345678", "--dry-run", "--json")
	if dryRes.ExitCode != 0 {
		t.Fatalf("drive_upload.py dry-run exit=%d stderr=%s", dryRes.ExitCode, dryRes.Stderr)
	}
	var plan struct {
		OK                bool   `json:"ok"`
		DryRun            bool   `json:"dry_run"`
		DriveFolder       string `json:"drive_folder"`
		RemoteName        string `json:"remote_name"`
		UploadContentType string `json:"upload_content_type"`
		TargetMIME        string `json:"target_mime"`
		Size              int    `json:"size"`
	}
	if err := json.Unmarshal([]byte(dryRes.Stdout), &plan); err != nil {
		t.Fatalf("decode drive_upload json: %v\n%s", err, dryRes.Stdout)
	}
	if !plan.OK || !plan.DryRun || plan.DriveFolder != "folder_12345678" || plan.RemoteName != "report.pdf" ||
		plan.UploadContentType != "application/pdf" || plan.TargetMIME != "application/pdf" || plan.Size != 16 {
		t.Fatalf("unexpected dry-run plan: %+v", plan)
	}

	usageRes := testkit.Run(t, testkit.RunOpts{Dir: tmp}, pyBin, script, sample)
	if usageRes.ExitCode != 2 {
		t.Fatalf("missing destination exit = %d, want 2 (stderr=%s)", usageRes.ExitCode, usageRes.Stderr)
	}

	refuseDoc := testkit.Run(t, testkit.RunOpts{Dir: tmp}, pyBin, script, sample, "--file-id", "doc_12345678", "--target-mime", "application/vnd.google-apps.document", "--dry-run")
	if refuseDoc.ExitCode != 1 || !strings.Contains(refuseDoc.Stderr, "Google Doc") {
		t.Fatalf("expected Google Doc update refusal, got exit=%d stderr=%q", refuseDoc.ExitCode, refuseDoc.Stderr)
	}

	missingRes := testkit.Run(t, testkit.RunOpts{Dir: tmp}, pyBin, script, filepath.Join(tmp, "absent.pdf"), "--drive-folder", "folder_12345678", "--dry-run")
	if missingRes.ExitCode != 1 {
		t.Fatalf("missing file exit = %d, want 1 (stderr=%s)", missingRes.ExitCode, missingRes.Stderr)
	}
}

func TestGWSDriveUploadExecutesWithIsolatedFakeGWS(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	pyBin := testkit.RequireNativeBinary(t, "python3")
	script := filepath.Join(root, "skills/gws/scripts/drive_upload.py")
	payload := "%PDF-1.4\nsample upload body\n"
	sum := md5.Sum([]byte(payload))
	wantMD5 := hex.EncodeToString(sum[:])

	fakeGWS := `#!/usr/bin/env python3
import json, os, pathlib, sys

args = sys.argv[1:]
mode = os.environ.get("FAKE_GWS_MODE", "create")
want_md5 = os.environ["FAKE_GWS_MD5"]
want_size = os.environ["FAKE_GWS_SIZE"]
log_path = pathlib.Path(os.environ["FAKE_GWS_LOG"])

# Verify isolated .env sentinel exists in cwd and staged upload file is local when uploading.
if not pathlib.Path(".env").is_file():
    sys.stderr.write("missing .env sentinel in gws cwd\n")
    sys.exit(9)
if "--upload" in args:
    up_name = args[args.index("--upload") + 1]
    if not pathlib.Path(up_name).is_file():
        sys.stderr.write(f"missing staged file {up_name}\n")
        sys.exit(8)

with log_path.open("a", encoding="utf-8") as f:
    f.write(" ".join(args) + "\n")

op = args[2]
if op == "list":
    if mode == "keyring-error":
        sys.stderr.write("Using keyring backend: keyring\nerror[403]: permission denied on folder\n")
        print(json.dumps({"error": {"code": 403, "message": "Forbidden by Drive ACL"}}))
        sys.exit(1)
    if mode == "check-config-dir":
        cfg = os.environ.get("GOOGLE_WORKSPACE_CLI_CONFIG_DIR", "")
        if cfg != os.environ.get("FAKE_WANT_CONFIG_DIR", ""):
            sys.stderr.write(f"wrong config dir: {cfg!r}\n")
            sys.exit(6)
        print(json.dumps({"files": []}))
    elif mode == "upsert":
        print(json.dumps({"files": [{"id": "existing_1234", "name": "report.pdf", "mimeType": "application/pdf"}]}))
    elif mode == "existing-doc":
        print(json.dumps({"files": [{"id": "gdoc_12345678", "name": "report", "mimeType": "application/vnd.google-apps.document"}]}))
    else:
        print(json.dumps({"files": []}))
elif op in ("create", "update"):
    fid = "existing_1234" if op == "update" else "created_12345"
    print(json.dumps({"id": fid}))
elif op == "get":
    if mode == "readback-fail":
        sys.stderr.write("Using keyring backend: keyring\nerror[503]: transient backend error\n")
        sys.exit(1)
    if mode == "readback-timeout":
        import time
        time.sleep(5)
    md5_out = "00000000000000000000000000000000" if mode == "bad-md5" else want_md5
    print(json.dumps({
        "id": "existing_1234" if mode == "upsert" else "created_12345",
        "name": "report.pdf",
        "mimeType": "application/pdf",
        "webViewLink": "https://drive.google.com/file/d/created_12345/view",
        "trashed": False,
        "md5Checksum": md5_out,
        "size": want_size,
        "copyRequiresWriterPermission": True,
    }))
else:
    sys.stderr.write(f"unexpected op {op}\n")
    sys.exit(7)
`

	runMode := func(t *testing.T, mode string, extraArgs ...string) (testkit.Result, []string) {
		t.Helper()
		tmp := t.TempDir()
		binDir := filepath.Join(tmp, "bin")
		logFile := filepath.Join(tmp, "gws.log")
		sample := writeFile(t, tmp, "report.pdf", payload)
		testkit.WriteExecutable(t, filepath.Join(binDir, "gws"), fakeGWS, 0o755)
		env := []string{
			"HOME=" + tmp,
			"PATH=" + binDir + string(os.PathListSeparator) + filepath.Dir(pyBin) + ":/usr/bin:/bin",
			"FAKE_GWS_MODE=" + mode,
			"FAKE_GWS_MD5=" + wantMD5,
			"FAKE_GWS_SIZE=" + strconv.Itoa(len(payload)),
			"FAKE_GWS_LOG=" + logFile,
		}
		argv := append([]string{script, sample}, extraArgs...)
		res := testkit.Run(t, testkit.RunOpts{Dir: tmp, Env: env}, pyBin, argv...)
		var calls []string
		if raw, err := os.ReadFile(logFile); err == nil {
			calls = testkit.SplitLines(string(raw))
		}
		return res, calls
	}

	t.Run("create-with-protect-copy-and-readback", func(t *testing.T) {
		t.Parallel()
		res, calls := runMode(t, "create", "--drive-folder", "folder_12345678", "--protect-copy", "--json")
		if res.ExitCode != 0 {
			t.Fatalf("create failed (exit %d): %s\n%s", res.ExitCode, res.Stdout, res.Stderr)
		}
		var out struct {
			OK          bool   `json:"ok"`
			Action      string `json:"action"`
			ID          string `json:"id"`
			Size        int    `json:"size"`
			ProtectCopy bool   `json:"protect_copy"`
		}
		if err := json.Unmarshal([]byte(res.Stdout), &out); err != nil {
			t.Fatalf("decode create json: %v\n%s", err, res.Stdout)
		}
		if !out.OK || out.Action != "created" || out.ID != "created_12345" || out.Size != len(payload) || !out.ProtectCopy {
			t.Fatalf("unexpected create report: %+v", out)
		}
		if len(calls) != 3 || !strings.Contains(calls[1], "drive files create") {
			t.Fatalf("unexpected create gws calls: %v", calls)
		}
	})

	t.Run("upsert-existing-file-in-folder", func(t *testing.T) {
		t.Parallel()
		res, calls := runMode(t, "upsert", "--drive-folder", "folder_12345678", "--json")
		if res.ExitCode != 0 || !strings.Contains(res.Stdout, `"action": "updated"`) {
			t.Fatalf("upsert failed: exit=%d stdout=%s stderr=%s", res.ExitCode, res.Stdout, res.Stderr)
		}
		if len(calls) != 3 || !strings.Contains(calls[1], "drive files update") {
			t.Fatalf("unexpected upsert gws calls: %v", calls)
		}
	})

	t.Run("refuses-existing-google-doc-in-folder", func(t *testing.T) {
		t.Parallel()
		res, calls := runMode(t, "existing-doc", "--drive-folder", "folder_12345678", "--target-mime", "application/vnd.google-apps.document")
		if res.ExitCode != 1 || !strings.Contains(res.Stderr, "refusing drive.files.update") {
			t.Fatalf("expected Google Doc refusal, got exit=%d stderr=%q", res.ExitCode, res.Stderr)
		}
		if len(calls) != 1 {
			t.Fatalf("should stop after files.list, got calls=%v", calls)
		}
	})

	t.Run("fails-closed-on-readback-md5-mismatch", func(t *testing.T) {
		t.Parallel()
		res, _ := runMode(t, "bad-md5", "--drive-folder", "folder_12345678")
		if res.ExitCode != 1 || !strings.Contains(res.Stderr, "read-back MD5") || !strings.Contains(res.Stderr, "created_12345") {
			t.Fatalf("expected MD5 mismatch error with file ID, got exit=%d stderr=%q", res.ExitCode, res.Stderr)
		}
	})

	t.Run("surfaces-real-error-past-keyring-banner", func(t *testing.T) {
		t.Parallel()
		res, _ := runMode(t, "keyring-error", "--drive-folder", "folder_12345678")
		if res.ExitCode != 1 || strings.Contains(res.Stderr, "Using keyring backend") || !strings.Contains(res.Stderr, "Forbidden by Drive ACL") {
			t.Fatalf("expected real Drive API error past keyring banner, got exit=%d stderr=%q", res.ExitCode, res.Stderr)
		}
	})

	t.Run("preserves-file-id-on-readback-failure", func(t *testing.T) {
		t.Parallel()
		res, _ := runMode(t, "readback-fail", "--drive-folder", "folder_12345678")
		if res.ExitCode != 1 || !strings.Contains(res.Stderr, "created_12345") || !strings.Contains(res.Stderr, "transient backend error") {
			t.Fatalf("expected created file ID and real read-back error, got exit=%d stderr=%q", res.ExitCode, res.Stderr)
		}
	})

	t.Run("refuses-folder-overwrite-under-create-only", func(t *testing.T) {
		t.Parallel()
		res, calls := runMode(t, "upsert", "--drive-folder", "folder_12345678", "--create-only")
		if res.ExitCode != 1 || !strings.Contains(res.Stderr, "--create-only") {
			t.Fatalf("expected --create-only refusal, got exit=%d stderr=%q", res.ExitCode, res.Stderr)
		}
		if len(calls) != 1 {
			t.Fatalf("should stop after files.list, got calls=%v", calls)
		}
	})

	t.Run("resolves-mise-config-dir-before-entering-temp-cwd", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()
		binDir := filepath.Join(tmp, "bin")
		logFile := filepath.Join(tmp, "gws.log")
		sample := writeFile(t, tmp, "report.pdf", payload)
		wantCfg := filepath.Join(tmp, "gws-profile")
		testkit.WriteExecutable(t, filepath.Join(binDir, "gws"), fakeGWS, 0o755)
		fakeMise := "#!/usr/bin/env python3\nimport json, os\nprint(json.dumps({'GOOGLE_WORKSPACE_CLI_CONFIG_DIR': os.environ['FAKE_WANT_CONFIG_DIR']}))\n"
		testkit.WriteExecutable(t, filepath.Join(binDir, "mise"), fakeMise, 0o755)
		env := []string{
			"HOME=" + tmp,
			"PATH=" + binDir + string(os.PathListSeparator) + filepath.Dir(pyBin) + ":/usr/bin:/bin",
			"FAKE_GWS_MODE=check-config-dir",
			"FAKE_GWS_MD5=" + wantMD5,
			"FAKE_GWS_SIZE=" + strconv.Itoa(len(payload)),
			"FAKE_GWS_LOG=" + logFile,
			"FAKE_WANT_CONFIG_DIR=" + wantCfg,
		}
		res := testkit.Run(t, testkit.RunOpts{Dir: tmp, Env: env}, pyBin, script, sample, "--drive-folder", "folder_12345678", "--json")
		if res.ExitCode != 0 {
			t.Fatalf("mise config dir propagation failed (exit %d): stdout=%s stderr=%s", res.ExitCode, res.Stdout, res.Stderr)
		}
	})

	t.Run("fails-closed-when-mise-env-errors-or-returns-invalid-json", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name       string
			miseScript string
			wantStderr string
		}{
			{
				name:       "nonzero_exit",
				miseScript: "#!/usr/bin/env python3\nimport sys\nsys.stderr.write('config untrusted\\n')\nsys.exit(1)\n",
				wantStderr: "mise env --json failed",
			},
			{
				name:       "invalid_json",
				miseScript: "#!/usr/bin/env python3\nprint('{not-json')\n",
				wantStderr: "invalid JSON",
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				tmp := t.TempDir()
				binDir := filepath.Join(tmp, "bin")
				logFile := filepath.Join(tmp, "gws.log")
				sample := writeFile(t, tmp, "report.pdf", payload)
				testkit.WriteExecutable(t, filepath.Join(binDir, "gws"), fakeGWS, 0o755)
				testkit.WriteExecutable(t, filepath.Join(binDir, "mise"), tc.miseScript, 0o755)
				env := []string{
					"HOME=" + tmp,
					"PATH=" + binDir + string(os.PathListSeparator) + filepath.Dir(pyBin) + ":/usr/bin:/bin",
					"FAKE_GWS_MODE=create",
					"FAKE_GWS_MD5=" + wantMD5,
					"FAKE_GWS_SIZE=" + strconv.Itoa(len(payload)),
					"FAKE_GWS_LOG=" + logFile,
				}
				res := testkit.Run(t, testkit.RunOpts{Dir: tmp, Env: env}, pyBin, script, sample, "--drive-folder", "folder_12345678")
				if res.ExitCode != 1 || !strings.Contains(res.Stderr, tc.wantStderr) {
					t.Fatalf("expected fail-closed mise env error %q, got exit=%d stderr=%q", tc.wantStderr, res.ExitCode, res.Stderr)
				}
				if _, err := os.Stat(logFile); err == nil {
					t.Fatal("gws must not be invoked when mise env --json fails")
				}
			})
		}
	})

	t.Run("preserves-file-id-on-readback-timeout", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()
		binDir := filepath.Join(tmp, "bin")
		logFile := filepath.Join(tmp, "gws.log")
		sample := writeFile(t, tmp, "report.pdf", payload)
		testkit.WriteExecutable(t, filepath.Join(binDir, "gws"), fakeGWS, 0o755)
		env := []string{
			"HOME=" + tmp,
			"PATH=" + binDir + string(os.PathListSeparator) + filepath.Dir(pyBin) + ":/usr/bin:/bin",
			"PYTHONDONTWRITEBYTECODE=1",
			"FAKE_GWS_MODE=readback-timeout",
			"FAKE_GWS_MD5=" + wantMD5,
			"FAKE_GWS_SIZE=" + strconv.Itoa(len(payload)),
			"FAKE_GWS_LOG=" + logFile,
		}
		pyCode := "import importlib.util, sys; " +
			"spec = importlib.util.spec_from_file_location('drive_upload', sys.argv[1]); " +
			"mod = importlib.util.module_from_spec(spec); sys.modules['drive_upload'] = mod; spec.loader.exec_module(mod); " +
			"mod.DEFAULT_TIMEOUT_S = 1.0; " +
			"raise SystemExit(mod.main([sys.argv[2], '--drive-folder', 'folder_12345678']))"
		res := testkit.Run(t, testkit.RunOpts{Dir: tmp, Env: env}, pyBin, "-B", "-c", pyCode, script, sample)
		if res.ExitCode != 1 || !strings.Contains(res.Stderr, "created_12345") || !strings.Contains(res.Stderr, "read-back failed") {
			t.Fatalf("expected created file ID on read-back timeout, got exit=%d stderr=%q", res.ExitCode, res.Stderr)
		}
	})
}
