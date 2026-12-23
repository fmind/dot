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
	"github.com/fmind/dot/dot/internal/secret"
)

type fakeTTYReader struct{ *strings.Reader }

func (fakeTTYReader) IsTTY() bool { return true }

type fakeTTYWriter struct{ bytes.Buffer }

func (*fakeTTYWriter) IsTTY() bool { return true }

func TestValidateNameAndListCheckSetExec(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("MY_TEST_KEY", "")
	_ = os.Unsetenv("MY_TEST_KEY")

	if _, ok := errors.AsType[*errs.UsageError](secret.ValidateName("bad-name")); !ok {
		t.Fatalf("expected usage error for bad-name")
	}
	if _, ok := errors.AsType[*errs.UsageError](secret.ValidateName("UV_PUBLISH_TOKEN")); !ok {
		t.Fatalf("expected UV_PUBLISH_TOKEN rejection")
	}

	var out bytes.Buffer
	var errBuf fakeTTYWriter
	err := secret.Set(t.Context(), "MY_TEST_KEY", secret.Deps{
		Stdin:    fakeTTYReader{strings.NewReader("")},
		Stdout:   &out,
		Stderr:   &errBuf,
		Home:     home,
		NoColor:  true,
		PromptFn: func(string) (string, error) { return "super-secret-value", nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "super-secret-value") {
		t.Fatal("Set leaked value to stdout")
	}

	out.Reset()
	if err := secret.List(true, secret.Deps{Stdout: &out, Stderr: &errBuf, Home: home, NoColor: true}); err != nil {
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

	// Mark file insecure and verify --list fails closed.
	p := filepath.Join(home, ".config/dot/secrets/MY_TEST_KEY")
	if err := os.Chmod(p, 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	err = secret.List(true, secret.Deps{Stdout: &out, Stderr: &errBuf, Home: home, NoColor: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1) on insecure file, got %v", err)
	}
	if err := os.Chmod(p, 0o600); err != nil {
		t.Fatal(err)
	}

	out.Reset()
	if err := secret.Check([]string{"MY_TEST_KEY"}, true, secret.Deps{Stdout: &out, Stderr: &errBuf, Home: home, NoColor: true}); err != nil {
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
	err = secret.RunExec("MY_TEST_KEY", []string{"sh", "-c", "true"}, secret.Deps{
		Stdout:  &out,
		Stderr:  &errBuf,
		Home:    home,
		NoColor: true,
		ExecFn: func(_ string, _, envv []string) error {
			gotEnv = envv
			return nil
		},
	})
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
	err = secret.List(true, secret.Deps{Stdout: &out, Stderr: &errBuf, Home: home, NoColor: true})
	if err == nil {
		t.Fatal("expected rejection of 01700 secrets dir")
	}
	if err := os.Chmod(secDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, os.ModeSticky|0o600); err != nil {
		t.Fatal(err)
	}
	err = secret.List(true, secret.Deps{Stdout: &out, Stderr: &errBuf, Home: home, NoColor: true})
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
	if err := secret.Check([]string{"MY_TEST_KEY"}, true, secret.Deps{Stdout: &out, Stderr: &errBuf, Home: symHome, NoColor: true}); err == nil {
		t.Fatal("expected symlink ancestor rejection on Check")
	}

	// Empty HOME fails closed.
	t.Setenv("HOME", "")
	if err := secret.List(true, secret.Deps{Stdout: &out, Stderr: &errBuf, Home: "", NoColor: true}); err == nil || !strings.Contains(err.Error(), "home directory") {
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
		var errBuf fakeTTYWriter
		err := secret.Set(ctx, "CANCEL_KEY", secret.Deps{
			Stdin:   fakeTTYReader{strings.NewReader("")},
			Stdout:  &out,
			Stderr:  &errBuf,
			Home:    home,
			NoColor: true,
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
		var errBuf fakeTTYWriter
		err := secret.Set(ctx, "CANCEL_KEY", secret.Deps{
			Stdin:   fakeTTYReader{strings.NewReader("")},
			Stdout:  &out,
			Stderr:  &errBuf,
			Home:    home,
			NoColor: true,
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
	var errBuf fakeTTYWriter
	deps := secret.Deps{
		Stdin:   fakeTTYReader{strings.NewReader("")},
		Stdout:  &out,
		Stderr:  &errBuf,
		Home:    home,
		NoColor: true,
	}

	// Empty secrets dir plain-text list.
	if err := secret.List(false, deps); err != nil {
		t.Fatalf("List empty failed: %v", err)
	}
	if !strings.Contains(out.String(), "No secrets stored") {
		t.Fatalf("List empty output = %q", out.String())
	}

	// Set rejects non-TTY, empty input, NUL bytes, invalid UTF-8, multiline, oversized >64KiB.
	nonTTY := deps
	nonTTY.Stdin = strings.NewReader("")
	nonTTY.Stderr = &bytes.Buffer{}
	if err := secret.Set(t.Context(), "GOOD_KEY", nonTTY); err == nil || !strings.Contains(err.Error(), "interactive terminal") {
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
		d := deps
		d.PromptFn = func(string) (string, error) { return tc.val, nil }
		if err := secret.Set(t.Context(), "TEST_KEY", d); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("Set(%s) err = %v, want %q", tc.name, err, tc.want)
		}
	}

	// Save valid secret then replace it (exercises existing-file path) and list in plain text with both ok and invalid entries.
	dSave := deps
	dSave.PromptFn = func(string) (string, error) { return "first-val", nil }
	if err := secret.Set(t.Context(), "GOOD_KEY", dSave); err != nil {
		t.Fatalf("Set first: %v", err)
	}
	dSave.PromptFn = func(string) (string, error) { return "second-val", nil }
	if err := secret.Set(t.Context(), "GOOD_KEY", dSave); err != nil {
		t.Fatalf("Set replace: %v", err)
	}
	// Add a non-regular entry (subdir) to secrets dir to verify List reports INVALID in text table.
	if err := os.Mkdir(filepath.Join(home, ".config/dot/secrets/SUBDIR"), 0o700); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	err := secret.List(false, deps)
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("List with subdir err = %v, want SilentExitError(1)", err)
	}
	if !strings.Contains(out.String(), "GOOD_KEY") || !strings.Contains(out.String(), "INVALID") {
		t.Fatalf("List text table = %q", out.String())
	}

	// Check with env var (valid & invalid multiline), missing secret in JSON mode, and empty names usage error.
	if _, ok := errors.AsType[*errs.UsageError](secret.Check(nil, false, deps)); !ok {
		t.Fatal("expected usage error for empty Check names")
	}
	t.Setenv("ENV_KEY", "from-env")
	out.Reset()
	if err := secret.Check([]string{"ENV_KEY", "GOOD_KEY"}, false, deps); err != nil {
		t.Fatalf("Check text failed: %v", err)
	}
	if !strings.Contains(out.String(), "ENV_KEY: ok (env)") || !strings.Contains(out.String(), "GOOD_KEY: ok (file)") {
		t.Fatalf("Check text = %q", out.String())
	}
	t.Setenv("BAD_ENV_KEY", "a\nb")
	if err := secret.Check([]string{"BAD_ENV_KEY"}, false, deps); err == nil || !strings.Contains(err.Error(), "line break") {
		t.Fatalf("Check bad env err = %v", err)
	}
	out.Reset()
	err = secret.Check([]string{"MISSING_KEY"}, true, deps)
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("Check missing JSON err = %v, want SilentExitError(1)", err)
	}

	// RunExec usage/missing binary/exec error paths.
	if _, ok := errors.AsType[*errs.UsageError](secret.RunExec("GOOD_KEY", nil, deps)); !ok {
		t.Fatal("expected usage error for empty cmd")
	}
	if err := secret.RunExec("GOOD_KEY", []string{"nonexistent-dot-secret-cmd"}, deps); err == nil || !strings.Contains(err.Error(), "required tools are missing") {
		t.Fatalf("RunExec missing bin err = %v", err)
	}
	dExecErr := deps
	dExecErr.ExecFn = func(string, []string, []string) error { return errors.New("exec boom") }
	if err := secret.RunExec("GOOD_KEY", []string{"sh"}, dExecErr); err == nil || !strings.Contains(err.Error(), "exec boom") {
		t.Fatalf("RunExec ExecFn error = %v", err)
	}
}
