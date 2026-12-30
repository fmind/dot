package secret_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runctx"
	"github.com/fmind/dot/dot/internal/secret"
	"github.com/fmind/dot/dot/internal/testkit"
)

func TestValidateNameAndListCheckSetExec(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("MY_TEST_KEY", "")
	_ = os.Unsetenv("MY_TEST_KEY")

	if _, ok := errors.AsType[*errs.UsageError](secret.ValidateName("bad-name")); !ok {
		t.Fatalf("expected usage error for bad-name")
	}
	if err := secret.ValidateName("UV_PUBLISH_TOKEN"); err != nil {
		t.Fatalf("expected UV_PUBLISH_TOKEN to be accepted as a valid env var name, got %v", err)
	}

	var out bytes.Buffer
	var errBuf testkit.TTYBuffer
	st := &runctx.State{
		Stdin:   testkit.NewTTYReader(""),
		Stdout:  &out,
		Stderr:  &errBuf,
		Home:    home,
		NoColor: true,
	}
	err := secret.Set(t.Context(), st, "MY_TEST_KEY", secret.SetOptions{
		PromptFn: func(string) (string, error) { return "super-secret-value", nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "super-secret-value") {
		t.Fatal("Set leaked value to stdout")
	}

	out.Reset()
	if err := secret.List(st, secret.ListOptions{AsJSON: true}); err != nil {
		t.Fatal(err)
	}
	var listDoc struct {
		Mode    string         `json:"mode"`
		Passed  bool           `json:"passed"`
		Secrets []secret.Entry `json:"secrets"`
	}
	if err := json.Unmarshal(out.Bytes(), &listDoc); err != nil {
		t.Fatal(err)
	}
	if listDoc.Mode != "list" || !listDoc.Passed || len(listDoc.Secrets) != 1 || listDoc.Secrets[0].Name != "MY_TEST_KEY" {
		t.Fatalf("unexpected list doc: %+v", listDoc)
	}

	// Quiet list omits ok entries in JSON and emits empty text on clean pass.
	out.Reset()
	if err := secret.List(st, secret.ListOptions{AsJSON: true, Quiet: true}); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(out.Bytes(), &listDoc); err != nil || !listDoc.Passed || len(listDoc.Secrets) != 0 {
		t.Fatalf("quiet list JSON = %s (err=%v)", out.String(), err)
	}
	out.Reset()
	if err := secret.List(st, secret.ListOptions{Quiet: true}); err != nil || out.Len() != 0 {
		t.Fatalf("quiet list text = (%q, %v), want empty/nil", out.String(), err)
	}

	// Mark file insecure and verify --list fails closed.
	p := filepath.Join(home, ".config/dot/secrets/MY_TEST_KEY")
	if err := os.Chmod(p, 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	err = secret.List(st, secret.ListOptions{AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1) on insecure file, got %v", err)
	}
	if err := os.Chmod(p, 0o600); err != nil {
		t.Fatal(err)
	}

	out.Reset()
	if err := secret.Check(st, []string{"MY_TEST_KEY"}, secret.CheckOptions{AsJSON: true}); err != nil {
		t.Fatal(err)
	}
	var checkDoc struct {
		Passed  bool           `json:"passed"`
		Secrets []secret.Entry `json:"secrets"`
	}
	if err := json.Unmarshal(out.Bytes(), &checkDoc); err != nil {
		t.Fatal(err)
	}
	if !checkDoc.Passed || len(checkDoc.Secrets) != 1 || checkDoc.Secrets[0].Source != "file" {
		t.Fatalf("unexpected check doc: %+v", checkDoc)
	}

	var gotEnv []string
	execSt := *st
	execSt.ExecFn = func(_ string, _, envv []string) error {
		gotEnv = envv
		return nil
	}
	err = secret.RunExec(&execSt, "MY_TEST_KEY", []string{"sh", "-c", "true"})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, kv := range gotEnv {
		if kv == "MY_TEST_KEY=super-secret-value" {
			found = true
		}
	}
	if !found {
		t.Fatal("injected secret missing from child env")
	}

	// Sticky/setgid mode bits (0o1700 on dir, 0o1600 on file) are rejected fail-closed.
	secDir := filepath.Dir(p)
	if err := os.Chmod(secDir, os.ModeSticky|0o700); err != nil {
		t.Fatal(err)
	}
	err = secret.List(st, secret.ListOptions{AsJSON: true})
	if err == nil {
		t.Fatal("expected rejection of 01700 secrets dir")
	}
	if err := os.Chmod(secDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, os.ModeSticky|0o600); err != nil {
		t.Fatal(err)
	}
	err = secret.List(st, secret.ListOptions{AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1) on 01600 file, got %v", err)
	}
	if err := os.Chmod(p, 0o600); err != nil {
		t.Fatal(err)
	}

	// Symlink ancestor on secrets path is rejected on read.
	symHome := t.TempDir()
	realCfg := filepath.Join(t.TempDir(), "dot")
	if err := os.MkdirAll(filepath.Join(realCfg, "secrets"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(symHome, ".config"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realCfg, filepath.Join(symHome, ".config/dot")); err != nil {
		t.Fatal(err)
	}
	symSt := *st
	symSt.Home = symHome
	if err := secret.Check(&symSt, []string{"MY_TEST_KEY"}, secret.CheckOptions{AsJSON: true}); err == nil {
		t.Fatal("expected symlink ancestor rejection on Check")
	}

	// Empty HOME fails closed.
	t.Setenv("HOME", "")
	emptySt := *st
	emptySt.Home = ""
	if err := secret.List(&emptySt, secret.ListOptions{AsJSON: true}); err == nil || !strings.Contains(err.Error(), "home directory") {
		t.Fatalf("expected home directory error on empty HOME, got %v", err)
	}
}

func TestSetCanceledLeavesNoSecretOrTempFile(t *testing.T) {
	t.Parallel()

	t.Run("pre-canceled-skips-prompt", func(t *testing.T) {
		t.Parallel()
		home := t.TempDir()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		prompted := false
		var out bytes.Buffer
		var errBuf testkit.TTYBuffer
		st := &runctx.State{
			Stdin:   testkit.NewTTYReader(""),
			Stdout:  &out,
			Stderr:  &errBuf,
			Home:    home,
			NoColor: true,
		}
		err := secret.Set(ctx, st, "CANCEL_KEY", secret.SetOptions{
			PromptFn: func(string) (string, error) {
				prompted = true
				return "secret-val", nil
			},
		})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
		if prompted {
			t.Fatal("PromptFn should not run when context is already canceled")
		}
		if _, statErr := os.Stat(filepath.Join(home, ".config/dot/secrets/CANCEL_KEY")); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("secret file must not exist after cancel: err=%v", statErr)
		}
	})

	t.Run("canceled-during-prompt-writes-nothing", func(t *testing.T) {
		t.Parallel()
		home := t.TempDir()
		ctx, cancel := context.WithCancel(t.Context())
		var out bytes.Buffer
		var errBuf testkit.TTYBuffer
		st := &runctx.State{
			Stdin:   testkit.NewTTYReader(""),
			Stdout:  &out,
			Stderr:  &errBuf,
			Home:    home,
			NoColor: true,
		}
		err := secret.Set(ctx, st, "CANCEL_KEY", secret.SetOptions{
			PromptFn: func(string) (string, error) {
				cancel()
				return "secret-val", nil
			},
		})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
		entries, readErr := os.ReadDir(filepath.Join(home, ".config/dot/secrets"))
		if readErr != nil {
			t.Fatalf("ReadDir secrets: %v", readErr)
		}
		if len(entries) != 0 {
			t.Fatalf("expected zero secret or temp files after cancel, got %d", len(entries))
		}
	})
}

func TestSecretValidationDecodeListTextCheckEnvAndExecErrors(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	var out bytes.Buffer
	var errBuf testkit.TTYBuffer
	st := &runctx.State{
		Stdin:   testkit.NewTTYReader(""),
		Stdout:  &out,
		Stderr:  &errBuf,
		Home:    home,
		NoColor: true,
	}

	// Empty secrets dir plain-text list.
	if err := secret.List(st, secret.ListOptions{}); err != nil {
		t.Fatalf("List empty failed: %v", err)
	}
	if !strings.Contains(out.String(), "No secrets stored") {
		t.Fatalf("List empty output = %q", out.String())
	}
	out.Reset()
	if err := secret.List(st, secret.ListOptions{Quiet: true}); err != nil || out.Len() != 0 {
		t.Fatalf("List empty quiet = (%q, %v), want empty/nil", out.String(), err)
	}

	// Set rejects non-TTY, empty input, NUL bytes, invalid UTF-8, multiline, oversized >64KiB.
	nonTTY := *st
	nonTTY.Stdin = strings.NewReader("")
	nonTTY.Stderr = &bytes.Buffer{}
	if err := secret.Set(t.Context(), &nonTTY, "GOOD_KEY", secret.SetOptions{}); err == nil || !strings.Contains(err.Error(), "interactive terminal") {
		t.Fatalf("non-TTY Set err = %v", err)
	}
	for _, tc := range []struct {
		name string
		val  string
		want string
	}{
		{"empty", "", "cancelled"},
		{"nul", "abc\x00def", "NUL byte"},
		{"invalid utf8", "\xff\xfe", "valid UTF-8"},
		{"multiline", "line1\nline2", "line break"},
		{"oversized", strings.Repeat("a", 65537), "exceeds 64 KiB"},
	} {
		opts := secret.SetOptions{PromptFn: func(string) (string, error) { return tc.val, nil }}
		if err := secret.Set(t.Context(), st, "TEST_KEY", opts); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("Set(%s) err = %v, want %q", tc.name, err, tc.want)
		}
	}

	// Save valid secret then replace it (exercises existing-file path) and list in plain text with both ok and invalid entries.
	if err := secret.Set(t.Context(), st, "GOOD_KEY", secret.SetOptions{
		PromptFn: func(string) (string, error) { return "first-val", nil },
	}); err != nil {
		t.Fatalf("Set first: %v", err)
	}
	if err := secret.Set(t.Context(), st, "GOOD_KEY", secret.SetOptions{
		PromptFn: func(string) (string, error) { return "second-val", nil },
	}); err != nil {
		t.Fatalf("Set replace: %v", err)
	}
	// Add a non-regular entry (subdir) to secrets dir to verify List reports INVALID in text table.
	if err := os.Mkdir(filepath.Join(home, ".config/dot/secrets/SUBDIR"), 0o700); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	err := secret.List(st, secret.ListOptions{})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("List with subdir err = %v, want SilentExitError(1)", err)
	}
	if !strings.Contains(out.String(), "GOOD_KEY") || !strings.Contains(out.String(), "INVALID") {
		t.Fatalf("List text table = %q", out.String())
	}

	// Check with env var (valid & invalid multiline), missing secret in JSON mode, and empty names usage error.
	if _, ok := errors.AsType[*errs.UsageError](secret.Check(st, nil, secret.CheckOptions{})); !ok {
		t.Fatal("expected usage error for empty Check names")
	}
	t.Setenv("ENV_KEY", "from-env")
	out.Reset()
	if err := secret.Check(st, []string{"ENV_KEY", "GOOD_KEY"}, secret.CheckOptions{}); err != nil {
		t.Fatalf("Check text failed: %v", err)
	}
	if !strings.Contains(out.String(), "ENV_KEY: ok (env)") || !strings.Contains(out.String(), "GOOD_KEY: ok (file)") {
		t.Fatalf("Check text = %q", out.String())
	}
	out.Reset()
	if err := secret.Check(st, []string{"ENV_KEY", "GOOD_KEY"}, secret.CheckOptions{Quiet: true}); err != nil || out.Len() != 0 {
		t.Fatalf("Check quiet text = (%q, %v), want empty/nil", out.String(), err)
	}
	out.Reset()
	if err := secret.Check(st, []string{"ENV_KEY", "GOOD_KEY"}, secret.CheckOptions{AsJSON: true, Quiet: true}); err != nil || !strings.Contains(out.String(), `"secrets":[]`) {
		t.Fatalf("Check quiet JSON = (%q, %v)", out.String(), err)
	}
	t.Setenv("BAD_ENV_KEY", "a\nb")
	if err := secret.Check(st, []string{"BAD_ENV_KEY"}, secret.CheckOptions{}); err == nil || !strings.Contains(err.Error(), "line break") {
		t.Fatalf("Check bad env err = %v", err)
	}
	out.Reset()
	err = secret.Check(st, []string{"MISSING_KEY"}, secret.CheckOptions{AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("Check missing JSON err = %v, want SilentExitError(1)", err)
	}

	// RunExec usage/missing binary/exec error paths.
	if _, ok := errors.AsType[*errs.UsageError](secret.RunExec(st, "GOOD_KEY", nil)); !ok {
		t.Fatal("expected usage error for empty cmd")
	}
	if err := secret.RunExec(st, "GOOD_KEY", []string{"nonexistent-dot-secret-cmd"}); err == nil || !strings.Contains(err.Error(), "required tools are missing") {
		t.Fatalf("RunExec missing bin err = %v", err)
	}
	execErrSt := *st
	execErrSt.ExecFn = func(string, []string, []string) error { return errors.New("exec boom") }
	if err := secret.RunExec(&execErrSt, "GOOD_KEY", []string{"sh"}); err == nil || !strings.Contains(err.Error(), "exec boom") {
		t.Fatalf("RunExec ExecFn error = %v", err)
	}

	// readSecretFile rejects oversized, NUL, invalid UTF-8, and symlink files on disk.
	secDir := filepath.Join(home, ".config/dot/secrets")
	for _, tc := range []struct {
		name string
		data []byte
		want string
	}{
		{"DISK_BIG", bytes.Repeat([]byte("x"), 65537), "exceeds 64 KiB"},
		{"DISK_NUL", []byte("a\x00b\n"), "NUL byte"},
		{"DISK_UTF8", []byte{0xff, 0xfe, '\n'}, "valid UTF-8"},
	} {
		if err := os.WriteFile(filepath.Join(secDir, tc.name), tc.data, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := secret.Check(st, []string{tc.name}, secret.CheckOptions{}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("Check(%s) err = %v, want %q", tc.name, err, tc.want)
		}
	}
	symPath := filepath.Join(secDir, "DISK_SYM")
	if err := os.Symlink(filepath.Join(secDir, "GOOD_KEY"), symPath); err != nil {
		t.Fatal(err)
	}
	if err := secret.Check(st, []string{"DISK_SYM"}, secret.CheckOptions{}); err == nil {
		t.Fatal("expected Check to reject symlink secret file")
	}

	// Set refuses symlink and directory targets.
	setOpts := secret.SetOptions{PromptFn: func(string) (string, error) { return "val", nil }}
	if err := secret.Set(t.Context(), st, "DISK_SYM", setOpts); err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("Set symlink err = %v", err)
	}
	if err := secret.Set(t.Context(), st, "SUBDIR", setOpts); err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("Set subdir err = %v", err)
	}

	// RunExec replaces an existing env var without duplicating it.
	var envSeen []string
	replaceSt := *st
	replaceSt.ExecFn = func(_ string, _, envv []string) error {
		envSeen = envv
		return nil
	}
	replaceSt.Env = []string{"PATH=" + os.Getenv("PATH"), "REPLACE_KEY=new-value", "OTHER=1"}
	if err := secret.RunExec(&replaceSt, "REPLACE_KEY", []string{"sh"}); err != nil {
		t.Fatalf("RunExec replace err = %v", err)
	}
	count := 0
	for _, kv := range envSeen {
		if strings.HasPrefix(kv, "REPLACE_KEY=") {
			count++
			if kv != "REPLACE_KEY=new-value" {
				t.Fatalf("unexpected REPLACE_KEY entry: %q", kv)
			}
		}
	}
	if count != 1 {
		t.Fatalf("REPLACE_KEY count = %d, want 1", count)
	}

	// RunExecMany injects multiple secrets atomically and deduplicates names.
	var multiEnv []string
	multiSt := *st
	multiSt.Env = []string{"PATH=" + os.Getenv("PATH"), "MULTI_A=val-a", "MULTI_B=val-b"}
	multiSt.ExecFn = func(_ string, _, envv []string) error {
		multiEnv = envv
		return nil
	}
	if err := secret.RunExecMany(&multiSt, []string{"MULTI_A", "MULTI_B", "MULTI_A"}, []string{"sh"}); err != nil {
		t.Fatalf("RunExecMany err = %v", err)
	}
	var gotA, gotB int
	for _, kv := range multiEnv {
		if kv == "MULTI_A=val-a" {
			gotA++
		}
		if kv == "MULTI_B=val-b" {
			gotB++
		}
	}
	if gotA != 1 || gotB != 1 {
		t.Fatalf("RunExecMany counts = (%d, %d), want (1, 1)", gotA, gotB)
	}
	if err := secret.RunExecMany(&multiSt, []string{"MULTI_A", "NO_SUCH_KEY_XYZ"}, []string{"sh"}); err == nil {
		t.Fatal("expected RunExecMany to fail closed when any secret is missing")
	}

	// Delete removes regular files, reports missing entries, and refuses symlinks/dirs.
	delFile := filepath.Join(secDir, "DEL_OK")
	if err := os.WriteFile(delFile, []byte("secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := secret.Delete(st, []string{"DEL_OK"}, secret.DeleteOptions{AsJSON: true}); err != nil || !strings.Contains(out.String(), `"status":"deleted"`) {
		t.Fatalf("Delete json = (%q, %v)", out.String(), err)
	}
	if _, statErr := os.Stat(delFile); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("DEL_OK still exists after Delete: %v", statErr)
	}
	delQuiet := filepath.Join(secDir, "DEL_QUIET")
	if err := os.WriteFile(delQuiet, []byte("secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := secret.Delete(st, []string{"DEL_QUIET"}, secret.DeleteOptions{Quiet: true}); err != nil || out.Len() != 0 {
		t.Fatalf("Delete quiet text = (%q, %v), want empty/nil", out.String(), err)
	}
	out.Reset()
	if err := secret.Delete(st, []string{"DEL_OK"}, secret.DeleteOptions{AsJSON: true}); err == nil || !strings.Contains(out.String(), `"status":"not_found"`) {
		t.Fatalf("Delete missing json = (%q, %v)", out.String(), err)
	}
	if err := secret.Delete(st, []string{"DISK_SYM"}, secret.DeleteOptions{}); err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("Delete symlink = %v", err)
	}
	if err := secret.Delete(st, []string{"SUBDIR"}, secret.DeleteOptions{}); err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("Delete dir = %v", err)
	}
	if err := secret.Delete(st, nil, secret.DeleteOptions{}); err == nil {
		t.Fatal("expected usage error for empty Delete names")
	}

	// Non-JSON Delete validates all requested names before unlinking any file.
	keepFile := filepath.Join(secDir, "KEEP_OK")
	if err := os.WriteFile(keepFile, []byte("secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := secret.Delete(st, []string{"KEEP_OK", "MISSING_KEY"}, secret.DeleteOptions{}); err == nil {
		t.Fatal("expected error when deleting missing key alongside valid key")
	}
	if _, statErr := os.Stat(keepFile); statErr != nil {
		t.Fatalf("KEEP_OK was partially deleted before failing on MISSING_KEY: %v", statErr)
	}

	// JSON Delete is also atomic: it must not unlink KEEP_OK when MISSING_KEY fails validation.
	out.Reset()
	if err := secret.Delete(st, []string{"KEEP_OK", "MISSING_KEY"}, secret.DeleteOptions{AsJSON: true}); err == nil {
		t.Fatal("expected error on JSON delete with missing key")
	}
	if _, statErr := os.Stat(keepFile); statErr != nil {
		t.Fatalf("KEEP_OK was partially deleted under --json before failing on MISSING_KEY: %v", statErr)
	}
	if !strings.Contains(out.String(), `"status":"skipped"`) || !strings.Contains(out.String(), `"status":"not_found"`) || !strings.Contains(out.String(), `"passed":false`) {
		t.Fatalf("unexpected atomic JSON delete output: %s", out.String())
	}

	// Duplicate names in Delete are deduplicated in both text and JSON modes.
	dupText := filepath.Join(secDir, "DUP_TEXT")
	if err := os.WriteFile(dupText, []byte("secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := secret.Delete(st, []string{"DUP_TEXT", "DUP_TEXT"}, secret.DeleteOptions{}); err != nil {
		t.Fatalf("Delete duplicate text failed: %v (out=%s)", err, out.String())
	}
	if strings.Count(out.String(), "DUP_TEXT") != 1 {
		t.Fatalf("Delete duplicate text printed DUP_TEXT more than once: %q", out.String())
	}
	if _, statErr := os.Stat(dupText); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("DUP_TEXT still exists after duplicate Delete: %v", statErr)
	}
	dupJSON := filepath.Join(secDir, "DUP_JSON")
	if err := os.WriteFile(dupJSON, []byte("secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := secret.Delete(st, []string{"DUP_JSON", "DUP_JSON"}, secret.DeleteOptions{AsJSON: true}); err != nil {
		t.Fatalf("Delete duplicate json failed: %v (out=%s)", err, out.String())
	}
	if !strings.Contains(out.String(), `"passed":true`) || strings.Count(out.String(), `"DUP_JSON"`) != 1 || !strings.Contains(out.String(), `"status":"deleted"`) {
		t.Fatalf("unexpected duplicate JSON delete output: %s", out.String())
	}
	if _, statErr := os.Stat(dupJSON); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("DUP_JSON still exists after duplicate JSON Delete: %v", statErr)
	}
	// Exact 64 KiB secret round-trips through Set -> Check/Resolve (with trailing newline).
	maxVal := strings.Repeat("a", 65536)
	out.Reset()
	setSt := *st
	setSt.Stdin = &testkit.TTYBuffer{}
	setSt.Stderr = &testkit.TTYBuffer{}
	if err := secret.Set(t.Context(), &setSt, "MAX_KEY", secret.SetOptions{
		PromptFn: func(string) (string, error) { return maxVal, nil },
	}); err != nil {
		t.Fatalf("Set(64 KiB) failed: %v", err)
	}
	if err := secret.Check(st, []string{"MAX_KEY"}, secret.CheckOptions{}); err != nil {
		t.Fatalf("Check(64 KiB) failed: %v", err)
	}
	// Multi-key Delete against an insecure dir attributes errors per entry.
	badHome := t.TempDir()
	badSecDir := filepath.Join(badHome, ".config/dot/secrets")
	if err := os.MkdirAll(badSecDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(badSecDir, 0o755); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	badSt := *st
	badSt.Home = badHome
	_ = secret.Delete(&badSt, []string{"KEY_ONE", "KEY_TWO"}, secret.DeleteOptions{AsJSON: true})
	if !strings.Contains(out.String(), `"error":"KEY_ONE: `) || !strings.Contains(out.String(), `"error":"KEY_TWO: `) {
		t.Fatalf("Delete dir error misattributed across keys: %s", out.String())
	}
}

func TestResolve(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	secDir := filepath.Join(home, ".config/dot/secrets")
	if err := os.MkdirAll(secDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(secDir, "FILE_KEY"), []byte("file-secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, _, err := secret.Resolve(home, "bad-name", nil); err == nil {
		t.Fatal("expected error for invalid secret name")
	}
	if _, _, err := secret.Resolve(home, "MISSING_KEY", nil); err == nil {
		t.Fatal("expected error for missing secret file")
	}

	val, src, err := secret.Resolve("", "FILE_KEY", nil)
	if err != nil || val != "file-secret" || src != "file" {
		t.Fatalf("Resolve(FILE_KEY) = (%q, %q, %v), want (file-secret, file, nil)", val, src, err)
	}

	val, src, err = secret.Resolve(home, "FILE_KEY", func(k string) (string, bool) {
		return "env-secret", k == "FILE_KEY"
	})
	if err != nil || val != "env-secret" || src != "env" {
		t.Fatalf("Resolve(env FILE_KEY) = (%q, %q, %v), want (env-secret, env, nil)", val, src, err)
	}

	// .DS_Store is ignored in List, and write-only 0200 files fail closed.
	if err := os.WriteFile(filepath.Join(secDir, ".DS_Store"), []byte("junk"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	st := &runctx.State{Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}, Home: home, NoColor: true}
	if err := secret.List(st, secret.ListOptions{AsJSON: true}); err != nil || strings.Contains(out.String(), ".DS_Store") {
		t.Fatalf("List should ignore .DS_Store: err=%v out=%s", err, out.String())
	}
	if err := os.Chmod(filepath.Join(secDir, "FILE_KEY"), 0o200); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(secDir, "FILE_KEY"), 0o600) })
	if _, _, err := secret.Resolve(home, "FILE_KEY", nil); err == nil {
		t.Fatal("expected mode 0200 secret file to be rejected")
	}
}
