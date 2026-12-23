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

	if err := secret.ValidateName("bad-name"); errs.CodeOf(err) != errs.CodeUsage {
		t.Fatalf("expected usage error, got %v", err)
	}
	if err := secret.ValidateName("UV_PUBLISH_TOKEN"); errs.CodeOf(err) != errs.CodeUsage {
		t.Fatalf("expected UV_PUBLISH_TOKEN rejection, got %v", err)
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
	if err := secret.List(true, secret.Deps{Stdout: &out, Stderr: &errBuf, Home: "", NoColor: true}); errs.CodeOf(err) != errs.CodeConfig {
		t.Fatalf("expected CodeConfig on empty HOME, got %v", err)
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
