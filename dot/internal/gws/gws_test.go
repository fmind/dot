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
	"syscall"
	"testing"
	"testing/synctest"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/gws"
	"github.com/fmind/dot/dot/internal/runctx"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func TestSessionParseAndRedact(t *testing.T) {
	t.Parallel()
	sess, err := gws.NewSession("test-gws-")
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(sess.Dir, ".env"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 .env sentinel, info=%v err=%v", info, err)
	}
	sess.Close()
	if _, err := os.Stat(sess.Dir); err == nil {
		t.Fatal("session dir not cleaned up")
	}

	for _, tc := range []struct {
		raw      string
		leaks    []string
		preserve string
	}{
		{raw: "Bearer ya29.secret token=abc123", leaks: []string{"ya29.secret", "abc123"}},
		{raw: `{"access_token":"tok_json_1","refresh_token":"ref_json_2","client_secret":"sec_json_3"}`, leaks: []string{"tok_json_1", "ref_json_2", "sec_json_3"}},
		{raw: `{\"id_token\":\"id_esc_4\",\"client_secret\":\"sec_esc_5\"}`, leaks: []string{"id_esc_4", "sec_esc_5"}},
		{raw: `{\\\"access_token\\\":\\\"ya29.dbl_secret\\\",\\\"ok\\\":true}`, leaks: []string{"ya29.dbl_secret"}, preserve: `\\\"ok\\\":true`},
		{raw: `{"refresh_token":"1\/\/0gSlashSecret","ok":true}`, leaks: []string{"0gSlashSecret"}, preserve: `"ok":true`},
		{raw: `{\"refresh_token\":\"1\\/\\/0gEscSlash\",\"ok\":true}`, leaks: []string{"0gEscSlash"}, preserve: `\"ok\":true`},
	} {
		got := runner.RedactText(tc.raw)
		for _, leak := range tc.leaks {
			if strings.Contains(got, leak) {
				t.Fatalf("secret %q leaked in %q", leak, got)
			}
		}
		if tc.preserve != "" && !strings.Contains(got, tc.preserve) {
			t.Fatalf("expected %q preserved in %q", tc.preserve, got)
		}
	}
	frTimeout := &testkit.FakeRunner{
		WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "gws" },
		RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{}, &errs.TimeoutError{Command: "gws"}
		},
	}
	if _, err := gws.RunRaw(t.Context(), frTimeout, []string{"drive", "files", "list"}, gws.RunOptions{Dir: t.TempDir()}); err == nil {
		t.Fatal("expected timeout error")
	} else if _, ok := errors.AsType[*errs.TimeoutError](err); !ok {
		t.Fatalf("expected *errs.TimeoutError preserved in chain, got %T: %v", err, err)
	}
	raw, err := gws.ParseJSONRaw("keyring note\n{\"ok\":true}\n", "test")
	if err != nil || string(raw) != `{"ok":true}` {
		t.Fatalf("ParseJSONRaw = (%q, %v)", string(raw), err)
	}
	if _, err := gws.ParseJSONRaw("{\"error\":{\"message\":\"Bearer ya29.leak\"}}", "test"); err == nil || strings.Contains(err.Error(), "ya29.leak") {
		t.Fatalf("API error failed wrong: %v", err)
	}
	if _, err := gws.ParseJSONRaw(`{"error":{"message":"{\"access_token\":\"ya29.nested_secret\",\"refresh_token\":\"1\\/\\/0gNested\"}"}}`, "test"); err == nil || strings.Contains(err.Error(), "ya29.leak") || strings.Contains(err.Error(), "ya29.nested_secret") || strings.Contains(err.Error(), "0gNested") {
		t.Fatalf("nested API error leaked secret: %v", err)
	}
	if obj, err := gws.ParseJSONRaw(`{"ok":true,"error":null}`, "test"); err != nil || string(obj) != `{"ok":true,"error":null}` {
		t.Fatalf("ParseJSONRaw rejected null error: obj=%q err=%v", string(obj), err)
	}
	if _, err := gws.ExtractDocsTextRaw([]byte(`{"documentId":"d1","error":null,"body":{"content":[{"paragraph":{"elements":[{"textRun":{"content":"ok"}}]}}]}}`)); err != nil {
		t.Fatalf("ExtractDocsTextRaw rejected null error: %v", err)
	}
	pdfBytes := []byte("twelve bytes")
	pdf := filepath.Join(t.TempDir(), "frac.bin")
	if err := os.WriteFile(pdf, pdfBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := md5.Sum(pdfBytes)
	digest := hex.EncodeToString(sum[:])
	stFrac := runctx.New(true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	stFrac.Runner = &testkit.FakeRunner{
		WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "gws" },
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			switch args[3] {
			case "list":
				return runner.CommandResult{Stdout: `{"files":[]}`}, nil
			case "create":
				return runner.CommandResult{Stdout: `{"id":"file_12345678"}`}, nil
			default:
				return runner.CommandResult{Stdout: `{"id":"file_12345678","name":"frac.bin","mimeType":"application/octet-stream","trashed":false,"md5Checksum":"` + digest + `","size":12.5}`}, nil
			}
		},
	}
	if err := gws.RunDriveUpload(t.Context(), stFrac, gws.DriveUploadOptions{Source: pdf, DriveFolder: "folder_12345678", HasDriveFolder: true}); err == nil || !strings.Contains(err.Error(), "size") {
		t.Fatalf("expected fractional Drive size rejected, got %v", err)
	}
}

func TestDocsAndDriveUpload(t *testing.T) {
	t.Parallel()
	var out, errBuf bytes.Buffer
	st := runctx.New(true, strings.NewReader(`{"body":{"content":[{"paragraph":{"elements":[{"textRun":{"content":"hello"}}]}}]},"documentId":"d1"}`), &out, &errBuf)
	if err := gws.RunDocsText(st, "-"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"text":"hello"`) {
		t.Fatalf("unexpected docs output: %s", out.String())
	}

	// Drive upload via FakeRunner.
	tmp := t.TempDir()
	pdf := filepath.Join(tmp, "doc.pdf")
	data := []byte("%PDF-1.7\n")
	if err := os.WriteFile(pdf, data, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := md5.Sum(data)
	sumHex := hex.EncodeToString(sum[:])
	out.Reset()
	st = runctx.New(true, strings.NewReader(""), &out, &errBuf)
	st.Runner = &testkit.FakeRunner{
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			switch args[3] {
			case "list":
				return runner.CommandResult{Stdout: `{"files":[]}`}, nil
			case "create":
				return runner.CommandResult{Stdout: `{"id":"file_12345678"}`}, nil
			default:
				b, merr := json.Marshal(map[string]any{
					"id": "file_12345678", "name": "doc.pdf", "mimeType": "application/pdf",
					"trashed": false, "md5Checksum": sumHex, "size": len(data),
					"copyRequiresWriterPermission": true,
				})
				if merr != nil {
					t.Fatal(merr)
				}
				return runner.CommandResult{Stdout: string(b)}, nil
			}
		},
	}
	if err := gws.RunDriveUpload(t.Context(), st, gws.DriveUploadOptions{
		Source: pdf, DriveFolder: "folder_12345678", HasDriveFolder: true, ProtectCopy: true, AsJSON: true,
	}); err != nil {
		t.Fatal(err)
	}
	var rep gws.DriveUploadReport
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("decode drive upload JSON: %v\n%s", err, out.String())
	}
	if rep.Action != "created" || rep.Size != int64(len(data)) || !rep.ProtectCopy {
		t.Fatalf("unexpected drive upload report: %+v", rep)
	}
}

func TestRunRetryTransientAndPermanent(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		fr := &testkit.FakeRunner{
			WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "gws" },
			RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
				calls++
				if calls == 1 {
					return runner.CommandResult{ReturnCode: 1, Stderr: "HTTP request failed: reset"}, nil
				}
				return runner.CommandResult{Stdout: `{"ok":true}`}, nil
			},
		}
		got, err := gws.RunJSON[struct {
			OK bool `json:"ok"`
		}](t.Context(), fr, []string{"drive", "files", "list"}, gws.RunOptions{Dir: t.TempDir(), RetryTransient: true})
		if err != nil || !got.OK || calls != 2 {
			t.Fatalf("transient retry = (%+v, %v, calls=%d)", got, err, calls)
		}

		permCalls := 0
		frPerm := &testkit.FakeRunner{
			WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "gws" },
			RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
				permCalls++
				return runner.CommandResult{ReturnCode: 1, Stderr: "permission denied"}, nil
			},
		}
		if _, err := gws.RunRaw(t.Context(), frPerm, []string{"drive", "files", "list"}, gws.RunOptions{Dir: t.TempDir(), RetryTransient: true}); err == nil || permCalls != 1 {
			t.Fatalf("permanent failure retried: err=%v calls=%d", err, permCalls)
		}
	})

	t.Run("redact_extended_and_docs_symlink_ancestor", func(t *testing.T) {
		t.Parallel()
		for _, sample := range []string{
			"api_key=secret123",
			"oauth_token=secret123",
			"authorization: Basic secret123",
			"Authorization: CustomScheme secret123",
			"authorization=secret123",
			"proxy-authorization=secret123",
			"http_authorization: secret123",
			`Set-Cookie: sid="secret123"; HttpOnly`,
			`Authorization: Digest username="u", response="secret123"`,
			`{"Cookie":"a=\"secret123\"","ok":true}`,
			`{"access_token":"p\"secret123","ok":true}`,
			"Cookie: a=1; sid=secret123",
			"Set-Cookie: sid=secret123; HttpOnly",
			`{"private_key":"-----BEGIN PRIVATE KEY-----\nMIIEsecret123\n-----END PRIVATE KEY-----","ok":true}`,
			"invalid credential ya29.a0AfH6SMsecret1234567890",
			"cookie=secret123",
			"https://example.com/a?key=secret123",
		} {
			got := runner.RedactText(sample)
			if strings.Contains(got, "secret123") {
				t.Fatalf("RedactText(%q) leaked value: %q", sample, got)
			}
			if strings.Contains(sample, `"ok":true`) && !strings.Contains(got, `"ok":true`) {
				t.Fatalf("RedactText(%q) damaged adjacent JSON: %q", sample, got)
			}
		}
		tmp := t.TempDir()
		realDir := filepath.Join(tmp, "real")
		if err := os.MkdirAll(realDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(realDir, "doc.json"), []byte(`{"body":{"content":[]}}`), 0o600); err != nil {
			t.Fatal(err)
		}
		linkDir := filepath.Join(tmp, "linkdir")
		if err := os.Symlink(realDir, linkDir); err != nil {
			t.Fatal(err)
		}
		st := runctx.New(true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
		if err := gws.RunDocsText(st, filepath.Join(linkDir, "doc.json")); err == nil {
			t.Fatal("expected symlink ancestor rejected by RunDocsText")
		}
	})
}

func TestResolveWorkspaceEnv(t *testing.T) {
	unsetKeys := []string{"GOOGLE_WORKSPACE_CLI_CONFIG_DIR"}
	clearEnv := func(t *testing.T) {
		t.Helper()
		for _, k := range unsetKeys {
			t.Setenv(k, "")
			if err := os.Unsetenv(k); err != nil {
				t.Fatal(err)
			}
		}
	}

	t.Run("resolves_and_forwards_only_workspace_vars", func(t *testing.T) {
		clearEnv(t)
		proj := t.TempDir()
		if err := os.WriteFile(filepath.Join(proj, "mise.toml"), []byte("[env]\nGOOGLE_WORKSPACE_CLI_CONFIG_DIR = \"/tenant\"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Chdir(proj)
		sess, err := gws.NewSession("test-env-")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(sess.Close)

		var sawDir string
		fr := &testkit.FakeRunner{
			WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "mise" || name == "gws" },
			RunFn: func(args []string, opts runner.RunOptions) (runner.CommandResult, error) {
				if filepath.Base(args[0]) == "mise" {
					sawDir = opts.Dir
					return runner.CommandResult{Stdout: `{"GOOGLE_WORKSPACE_CLI_CONFIG_DIR":"/tenant","UNRELATED":"secret"}`}, nil
				}
				return runner.CommandResult{Stdout: `{"ok":true}`}, nil
			},
		}
		got, err := sess.ResolveEnv(t.Context(), fr)
		if err != nil {
			t.Fatalf("ResolveEnv failed: %v", err)
		}
		if sawDir != sess.CallerDir {
			t.Fatalf("mise env dir = %q, want %q", sawDir, sess.CallerDir)
		}
		want := map[string]string{
			"GOOGLE_WORKSPACE_CLI_CONFIG_DIR": "/tenant",
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Fatalf("ResolveEnv mismatch (-want +got):\n%s", diff)
		}
		if _, err := gws.RunRaw(t.Context(), fr, []string{"drive", "files", "list"}, gws.RunOptions{Dir: sess.Dir, Env: got}); err != nil {
			t.Fatalf("gws.RunRaw failed: %v", err)
		}
		calls := fr.Calls()
		if diff := cmp.Diff(want, calls[len(calls)-1].Opts.Env); diff != "" {
			t.Fatalf("forwarded gws env mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("existing_env_wins", func(t *testing.T) {
		clearEnv(t)
		t.Setenv("GOOGLE_WORKSPACE_CLI_CONFIG_DIR", "/explicit")
		proj := t.TempDir()
		if err := os.WriteFile(filepath.Join(proj, "mise.toml"), []byte("[env]\nGOOGLE_WORKSPACE_CLI_CONFIG_DIR = \"/tenant\"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Chdir(proj)
		sess, err := gws.NewSession("test-env-override-")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(sess.Close)
		fr := &testkit.FakeRunner{
			WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "mise" },
			RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
				return runner.CommandResult{Stdout: `{"GOOGLE_WORKSPACE_CLI_CONFIG_DIR":"/tenant"}`}, nil
			},
		}
		got, err := sess.ResolveEnv(t.Context(), fr)
		if err != nil {
			t.Fatalf("ResolveEnv failed: %v", err)
		}
		if len(got) != 0 {
			t.Fatalf("ResolveEnv override mismatch: got %v, want empty", got)
		}
	})

	t.Run("failing_mise_fails_closed", func(t *testing.T) {
		clearEnv(t)
		proj := t.TempDir()
		if err := os.WriteFile(filepath.Join(proj, ".mise.toml"), []byte("_.file = '.env'\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Chdir(proj)
		sess, err := gws.NewSession("test-env-fail-")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(sess.Close)
		fr := &testkit.FakeRunner{
			WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "mise" },
			RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
				return runner.CommandResult{ReturnCode: 1, Stderr: "config untrusted"}, nil
			},
		}
		if _, err := sess.ResolveEnv(t.Context(), fr); err == nil || !strings.Contains(err.Error(), "untrusted") {
			t.Fatalf("expected fail-closed mise error, got %v", err)
		}
	})

	t.Run("no_workspace_env_skips_mise", func(t *testing.T) {
		clearEnv(t)
		proj := t.TempDir()
		if err := os.WriteFile(filepath.Join(proj, "mise.toml"), []byte("[tools]\ngo = \"1.27\"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Chdir(proj)
		sess, err := gws.NewSession("test-env-skip-")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(sess.Close)
		fr := &testkit.FakeRunner{
			WhichFn: func(string) (string, bool) {
				t.Fatal("mise must not be queried when no workspace env marker exists")
				return "", false
			},
		}
		got, err := sess.ResolveEnv(t.Context(), fr)
		if err != nil || len(got) != 0 {
			t.Fatalf("ResolveEnv = (%v, %v), want (empty, nil)", got, err)
		}
	})

	for _, tc := range []struct {
		name    string
		rel     string
		content string
	}{
		{"dot_config_mise_toml", ".config/mise.toml", "[env]\nGOOGLE_WORKSPACE_CLI_CONFIG_DIR = \"/tenant\"\n"},
		{"dot_mise_env_config", ".mise/config.prod.toml", "[env]\nGOOGLE_WORKSPACE_CLI_CONFIG_DIR = \"/tenant\"\n"},
		{"underscore_source_marker", "mise.toml", "_.source = './env.sh'\n"},
		{"env_underscore_file_table", "mise.toml", "[env._]\nfile = \".env\"\n"},
		{"env_underscore_source_table", "mise.toml", "[env._]\nsource = \"./env.sh\"\n"},
		{"env_underscore_dotted_key", "mise.toml", "env._.file = \".env\"\n"},
		{"env_underscore_array_of_tables", "mise.toml", "[[env._]]\nfile = \".env\"\n"},
		{"env_underscore_quoted_table", "mise.toml", "[env.\"_\"]\nfile = \".env\"\n"},
		{"env_underscore_inline_table", "mise.toml", "[env]\n\"_\" = { file = \".env\" }\n"},
		{"env_inline_table_with_underscore", "mise.toml", "env = { _ = { file = \".env\" } }\n"},
		{"root_quoted_underscore_inline", "mise.toml", "'_' = { file = \".env\" }\n"},
		{"root_quoted_env_file", "mise.toml", "\"env_file\" = \".env\"\n"},
		{"settings_env_file", "mise.toml", "[settings]\nenv_file = \".env\"\n"},
		{"root_env_file", "mise.toml", "env_file = \".env\"\n"},
		{"tera_template_parse_error_fails_closed", "mise.toml", "[env]\nFOO = {{ exec(command=\"echo x\") }}\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearEnv(t)
			proj := t.TempDir()
			cfgPath := filepath.Join(proj, filepath.FromSlash(tc.rel))
			if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(cfgPath, []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Chdir(proj)
			sess, err := gws.NewSession("test-env-loc-")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(sess.Close)
			fr := &testkit.FakeRunner{
				WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "mise" },
				RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
					return runner.CommandResult{Stdout: `{"GOOGLE_WORKSPACE_CLI_CONFIG_DIR":"/tenant"}`}, nil
				},
			}
			got, err := sess.ResolveEnv(t.Context(), fr)
			if err != nil {
				t.Fatalf("ResolveEnv failed: %v", err)
			}
			if diff := cmp.Diff(map[string]string{"GOOGLE_WORKSPACE_CLI_CONFIG_DIR": "/tenant"}, got); diff != "" {
				t.Fatalf("ResolveEnv mismatch (-want +got):\n%s", diff)
			}
		})
	}

	t.Run("commented_workspace_env_skips_mise", func(t *testing.T) {
		clearEnv(t)
		proj := t.TempDir()
		if err := os.WriteFile(filepath.Join(proj, "mise.toml"), []byte("[env]\n# GOOGLE_WORKSPACE_CLI_CONFIG_DIR = \"/x\"\nFOO = \"bar\"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Chdir(proj)
		sess, err := gws.NewSession("test-env-comment-")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(sess.Close)
		fr := &testkit.FakeRunner{
			WhichFn: func(string) (string, bool) {
				t.Fatal("commented-out workspace env must not trigger mise env --json")
				return "", false
			},
		}
		got, err := sess.ResolveEnv(t.Context(), fr)
		if err != nil || len(got) != 0 {
			t.Fatalf("ResolveEnv = (%v, %v), want (empty, nil)", got, err)
		}
	})

	t.Run("fifo_mise_toml_fails_closed", func(t *testing.T) {
		clearEnv(t)
		proj := t.TempDir()
		if err := syscall.Mkfifo(filepath.Join(proj, "mise.toml"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Chdir(proj)
		sess, err := gws.NewSession("test-env-fifo-")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(sess.Close)
		fr := &testkit.FakeRunner{WhichFn: func(string) (string, bool) { return "", false }}
		if _, err := sess.ResolveEnv(t.Context(), fr); err == nil || !strings.Contains(err.Error(), "regular file") {
			t.Fatalf("expected non-regular FIFO rejection, got %v", err)
		}
	})

	t.Run("xdg_subdir_skips_global_config_mise", func(t *testing.T) {
		clearEnv(t)
		fakeHome := t.TempDir()
		t.Setenv("HOME", fakeHome)
		globalMise := filepath.Join(fakeHome, ".config", "mise", "config.toml")
		proj := filepath.Join(fakeHome, ".config", "myproj")
		for _, d := range []string{filepath.Dir(globalMise), proj} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(globalMise, []byte("[env]\nGOOGLE_WORKSPACE_CLI_CONFIG_DIR = \"/global\"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Chdir(proj)
		sess, err := gws.NewSession("test-env-home-")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(sess.Close)
		fr := &testkit.FakeRunner{
			WhichFn: func(string) (string, bool) {
				t.Fatal("global ~/.config/mise must not trigger ResolveEnv")
				return "", false
			},
		}
		got, err := sess.ResolveEnv(t.Context(), fr)
		if err != nil || len(got) != 0 {
			t.Fatalf("ResolveEnv = (%v, %v), want (empty, nil)", got, err)
		}
	})
}

func TestRunDriveUploadForwardsWorkspaceEnv(t *testing.T) {
	for _, k := range []string{"GOOGLE_WORKSPACE_CLI_CONFIG_DIR"} {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	proj := t.TempDir()
	if err := os.WriteFile(filepath.Join(proj, "mise.toml"), []byte("[env]\nGOOGLE_WORKSPACE_CLI_CONFIG_DIR = \"/tenant-upload\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pdf := filepath.Join(proj, "doc.pdf")
	data := []byte("%PDF-1.7\n")
	if err := os.WriteFile(pdf, data, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := md5.Sum(data)
	sumHex := hex.EncodeToString(sum[:])
	t.Chdir(proj)

	var out, errBuf bytes.Buffer
	st := runctx.New(true, strings.NewReader(""), &out, &errBuf)
	var gwsEnvs []map[string]string
	st.Runner = &testkit.FakeRunner{
		WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "mise" || name == "gws" },
		RunFn: func(args []string, opts runner.RunOptions) (runner.CommandResult, error) {
			if filepath.Base(args[0]) == "mise" {
				return runner.CommandResult{Stdout: `{"GOOGLE_WORKSPACE_CLI_CONFIG_DIR":"/tenant-upload"}`}, nil
			}
			gwsEnvs = append(gwsEnvs, opts.Env)
			switch args[3] {
			case "list":
				return runner.CommandResult{Stdout: `{"files":[]}`}, nil
			case "create":
				return runner.CommandResult{Stdout: `{"id":"file_12345678"}`}, nil
			default:
				b, merr := json.Marshal(map[string]any{
					"id": "file_12345678", "name": "doc.pdf", "mimeType": "application/pdf",
					"trashed": false, "md5Checksum": sumHex, "size": len(data),
				})
				if merr != nil {
					t.Fatal(merr)
				}
				return runner.CommandResult{Stdout: string(b)}, nil
			}
		},
	}
	if err := gws.RunDriveUpload(t.Context(), st, gws.DriveUploadOptions{
		Source: pdf, DriveFolder: "folder_12345678", HasDriveFolder: true, AsJSON: true,
	}); err != nil {
		t.Fatal(err)
	}
	if len(gwsEnvs) != 3 {
		t.Fatalf("gws calls = %d, want 3", len(gwsEnvs))
	}
	wantEnv := map[string]string{"GOOGLE_WORKSPACE_CLI_CONFIG_DIR": "/tenant-upload"}
	for i, env := range gwsEnvs {
		if diff := cmp.Diff(wantEnv, env); diff != "" {
			t.Fatalf("gws call %d env mismatch (-want +got):\n%s", i, diff)
		}
	}
}

func TestGWSErrorRedactsMultilineHeadersAndStripsANSI(t *testing.T) {
	t.Parallel()
	_, err := gws.ParseJSONRaw("\x1b[31mfail\x1b[0m\nAuthorization: Bearer superSecretToken123\n", "docs")
	if err == nil {
		t.Fatal("expected ParseJSONRaw error")
	}
	msg := err.Error()
	if strings.Contains(msg, "superSecretToken123") || strings.ContainsRune(msg, '\x1b') || !strings.Contains(msg, "<redacted>") {
		t.Fatalf("ParseJSONRaw error leaked secret or ANSI: %q", msg)
	}
}
