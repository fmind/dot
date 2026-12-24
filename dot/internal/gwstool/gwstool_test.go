package gwstool_test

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
	"testing/synctest"

	dotcli "github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/gwstool"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func TestSessionParseAndRedact(t *testing.T) {
	t.Parallel()
	sess, err := gwstool.NewSession("test-gws-")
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
		got := gwstool.RedactText(tc.raw)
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
	if _, err := gwstool.RunGWS(t.Context(), frTimeout, []string{"drive", "files", "list"}, gwstool.RunOptions{Dir: t.TempDir()}); err == nil {
		t.Fatal("expected timeout error")
	} else if _, ok := errors.AsType[*errs.TimeoutError](err); !ok {
		t.Fatalf("expected *errs.TimeoutError preserved in chain, got %T: %v", err, err)
	}
	obj, err := gwstool.ParseGWSJSON("keyring note\n{\"ok\":true}\n", "test")
	if err != nil || obj["ok"] != true { //nolint:revive // explicit JSON boolean check
		t.Fatalf("ParseGWSJSON = (%v, %v)", obj, err)
	}
	if _, err := gwstool.ParseGWSJSON("{\"error\":{\"message\":\"Bearer ya29.leak\"}}", "test"); err == nil || strings.Contains(err.Error(), "ya29.leak") {
		t.Fatalf("API error failed wrong: %v", err)
	}
	if _, err := gwstool.ParseGWSJSON(`{"error":{"message":"{\"access_token\":\"ya29.nested_secret\",\"refresh_token\":\"1\\/\\/0gNested\"}"}}`, "test"); err == nil || strings.Contains(err.Error(), "ya29.nested_secret") || strings.Contains(err.Error(), "0gNested") {
		t.Fatalf("nested API error leaked secret: %v", err)
	}
}

func TestChatDocsPagesAndDriveUpload(t *testing.T) {
	t.Parallel()
	var out, errBuf bytes.Buffer
	st := dotcli.New("", true, strings.NewReader("*Hi* `**ok**`\n"), &out, &errBuf)
	if err := gwstool.RunChatBody(st, gwstool.ChatOptions{Input: "-", Syntax: "chat", Thread: "spaces/a/threads/b", HasThread: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "MARKUP_SYNTAX_CHAT") {
		t.Fatalf("unexpected chat output: %s", out.String())
	}

	out.Reset()
	st = dotcli.New("", true, strings.NewReader(`{"body":{"content":[{"paragraph":{"elements":[{"textRun":{"content":"hello"}}]}}]},"documentId":"d1"}`), &out, &errBuf)
	if err := gwstool.RunDocsText(st, "-"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"text":"hello"`) {
		t.Fatalf("unexpected docs output: %s", out.String())
	}

	out.Reset()
	st = dotcli.New("", true, strings.NewReader("{\"files\":[{\"id\":\"1\"}]}\n"), &out, &errBuf)
	if err := gwstool.RunPages(st, gwstool.PagesOptions{Input: "-", Items: "files"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"complete":true`) {
		t.Fatalf("unexpected pages output: %s", out.String())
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
	st = dotcli.New("", true, strings.NewReader(""), &out, &errBuf)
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
				})
				if merr != nil {
					t.Fatal(merr)
				}
				return runner.CommandResult{Stdout: string(b)}, nil
			}
		},
	}
	if err := gwstool.RunDriveUpload(t.Context(), st, gwstool.DriveUploadOptions{
		Source: pdf, DriveFolder: "folder_12345678", HasDriveFolder: true, AsJSON: true,
	}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"action":"created"`) {
		t.Fatalf("unexpected drive upload output: %s", out.String())
	}
}

func TestRunGWSRetryTransientAndPermanent(t *testing.T) {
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
		got, err := gwstool.RunGWS(t.Context(), fr, []string{"drive", "files", "list"}, gwstool.RunOptions{Dir: t.TempDir(), RetryTransient: true})
		if err != nil || got["ok"] != true || calls != 2 { //nolint:revive // explicit JSON boolean check
			t.Fatalf("transient retry = (%v, %v, calls=%d)", got, err, calls)
		}

		permCalls := 0
		frPerm := &testkit.FakeRunner{
			WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "gws" },
			RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
				permCalls++
				return runner.CommandResult{ReturnCode: 1, Stderr: "permission denied"}, nil
			},
		}
		if _, err := gwstool.RunGWS(t.Context(), frPerm, []string{"drive", "files", "list"}, gwstool.RunOptions{Dir: t.TempDir(), RetryTransient: true}); err == nil || permCalls != 1 {
			t.Fatalf("permanent failure retried: err=%v calls=%d", err, permCalls)
		}
	})

	t.Run("redact_extended_and_chat_symlink_ancestor", func(t *testing.T) {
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
			got := gwstool.RedactText(sample)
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
		if err := os.WriteFile(filepath.Join(realDir, "msg.txt"), []byte("hello"), 0o600); err != nil {
			t.Fatal(err)
		}
		linkDir := filepath.Join(tmp, "linkdir")
		if err := os.Symlink(realDir, linkDir); err != nil {
			t.Fatal(err)
		}
		st := dotcli.New("", true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
		if err := gwstool.RunChatBody(st, gwstool.ChatOptions{Input: filepath.Join(linkDir, "msg.txt"), Syntax: "chat"}); err == nil {
			t.Fatal("expected symlink ancestor rejected by RunChatBody")
		}
	})
}
