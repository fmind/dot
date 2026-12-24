package main

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/testkit"
)

type errWriter struct{ err error }

func (w errWriter) Write([]byte) (int, error) { return 0, w.err }

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return runWithContext(context.Background(), args, stdin, stdout, stderr, nil)
}

func TestWithSecretInProcess(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("NO_COLOR", "1")
	secDir := filepath.Join(home, ".config/dot/secrets")
	if err := os.MkdirAll(secDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(secDir, "SAMPLE_KEY"), []byte("val\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	execWS := func(args ...string) (string, string, int) {
		t.Helper()
		var out, errBuf bytes.Buffer
		code := run(args, strings.NewReader(""), &out, &errBuf)
		return out.String(), errBuf.String(), code
	}

	if out, _, code := execWS("--help"); code != 0 || !strings.Contains(out, "with-secret") {
		t.Fatalf("--help = (%q, %d)", out, code)
	}
	if out, _, code := execWS("--version"); code != 0 || !strings.HasPrefix(out, "with-secret version ") {
		t.Fatalf("--version = (%q, %d)", out, code)
	}

	listOut, _, code := execWS("--list", "--json")
	if code != 0 {
		t.Fatalf("--list --json exit %d", code)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(listOut), &doc); err != nil || doc["mode"] != "list" {
		t.Fatalf("unexpected --list --json: %v %s", err, listOut)
	}

	checkOut, _, code := execWS("--check", "--json", "SAMPLE_KEY")
	if code != 0 || !strings.Contains(checkOut, `"SAMPLE_KEY"`) {
		t.Fatalf("--check --json = (%q, %d)", checkOut, code)
	}

	usageCases := [][]string{
		{"--check", "--list"},
		{"--list", "EXTRA"},
		{"--set", "--json", "SAMPLE_KEY"},
		{"--set"},
		{"--json", "SAMPLE_KEY", "echo"},
		{"SAMPLE_KEY"},
		{"--check", "UV_PUBLISH_TOKEN"},
		{"--version", "extra"},
		{"-V", "extra"},
		{"--list", "--version"},
		{"--version", "--list"},
	}
	for _, args := range usageCases {
		out, errOut, rc := execWS(args...)
		if rc != 2 || out != "" || errOut == "" {
			t.Fatalf("with-secret %v = (stdout=%q, stderr=%q, rc=%d), want empty/non-empty/2", args, out, errOut, rc)
		}
	}

	unknownFlagCases := [][]string{
		{"--bogus", "SAMPLE_KEY", "echo", "hi"},
		{"-x", "SAMPLE_KEY", "echo", "hi"},
		{"--check", "-x", "SAMPLE_KEY"},
		{"--list", "--bogus"},
		{"--set", "-x", "SAMPLE_KEY"},
	}
	for _, args := range unknownFlagCases {
		out, errOut, rc := execWS(args...)
		want := "unknown flag: "
		if args[0] == "--check" || args[0] == "--list" || args[0] == "--set" {
			want += args[1]
		} else {
			want += args[0]
		}
		if rc != 2 || out != "" || !strings.Contains(errOut, want) {
			t.Fatalf("with-secret %v = (stdout=%q, stderr=%q, rc=%d), want empty/%q/2", args, out, errOut, rc, want)
		}
	}
	ufOut, ufErr, ufRC := execWS("--check", "--json", "--bogus", "SAMPLE_KEY")
	if ufRC != 2 || ufOut != "" {
		t.Fatalf("with-secret --check --json --bogus = (%q, %q, %d), want empty/2", ufOut, ufErr, ufRC)
	}
	var ufEnv report.ErrorEnvelope
	if err := json.Unmarshal([]byte(ufErr), &ufEnv); err != nil || ufEnv.ErrorCode != "usage_error" || !strings.Contains(ufEnv.Message, "unknown flag: --bogus") {
		t.Fatalf("with-secret unknown flag JSON envelope = %v %+v (%q)", err, ufEnv, ufErr)
	}
	parsedChild := parseArgs([]string{"SAMPLE_KEY", "echo", "-n", "hi"})
	if parsedChild.parseErr != nil || strings.Join(parsedChild.rest, "|") != "SAMPLE_KEY|echo|-n|hi" {
		t.Fatalf("parseArgs child flags = %+v, want passthrough without error", parsedChild)
	}

	if rc := run([]string{"--help"}, strings.NewReader(""), errWriter{syscall.EPIPE}, &bytes.Buffer{}); rc != 0 {
		t.Fatalf("EPIPE exit = %d, want 0", rc)
	}

	// Canceled context during --set exits 130 cleanly without writing any secret or temp file.
	canceledCtx, cancel := context.WithCancel(t.Context())
	cancel()
	var setOut bytes.Buffer
	var setErr testkit.TTYBuffer
	if rc := runWithContext(canceledCtx, []string{"--set", "CANCELED_KEY"}, testkit.NewTTYReader(""), &setOut, &setErr, nil); rc != 130 {
		t.Fatalf("canceled --set exit = %d (stderr=%q), want 130", rc, setErr.String())
	}
	if !strings.Contains(setErr.String(), "Cancelled.") {
		t.Fatalf("expected Cancelled. on stderr, got %q", setErr.String())
	}
	if _, err := os.Stat(filepath.Join(secDir, "CANCELED_KEY")); err == nil {
		t.Fatal("canceled --set must not create secret file")
	}

	// Plain-text --list and --check, plus error paths.
	if out, _, code := execWS("--list"); code != 0 || !strings.Contains(out, "SAMPLE_KEY") {
		t.Fatalf("--list = (%q, %d)", out, code)
	}
	if out, _, code := execWS("--check", "SAMPLE_KEY"); code != 0 || !strings.Contains(out, "SAMPLE_KEY") {
		t.Fatalf("--check = (%q, %d)", out, code)
	}
	if _, _, code := execWS("--check", "MISSING_KEY"); code != 1 {
		t.Fatalf("--check MISSING_KEY exit = %d, want 1", code)
	}
	missOut, missErr, missCode := execWS("--check", "--json", "MISSING_KEY")
	if missCode != 1 || missOut == "" || missErr != "" {
		t.Fatalf("--check --json MISSING_KEY = (%q, %q, %d), want JSON stdout / empty stderr / exit 1", missOut, missErr, missCode)
	}
	for _, args := range [][]string{{"--list", "--json", "EXTRA"}, {"--set", "--json", "SAMPLE_KEY"}} {
		jOut, jErr, jCode := execWS(args...)
		if jCode != 2 || jOut != "" {
			t.Fatalf("with-secret %v = (%q, %q, %d), want empty/2", args, jOut, jErr, jCode)
		}
		var env report.ErrorEnvelope
		if err := json.Unmarshal([]byte(jErr), &env); err != nil || env.ErrorCode != "usage_error" || env.Message == "" || env.Hint == "" {
			t.Fatalf("with-secret %v unexpected error envelope: %v %+v (%q)", args, err, env, jErr)
		}
	}
	if _, errOut, code := execWS("SAMPLE_KEY", "--", "/definitely-missing-binary-for-test"); code != 1 || !strings.Contains(errOut, "with-secret: error:") {
		t.Fatalf("exec missing binary = (stderr=%q, code=%d), want 1", errOut, code)
	}
	if rc := run([]string{"--help"}, strings.NewReader(""), errWriter{os.ErrClosed}, &bytes.Buffer{}); rc != 1 {
		t.Fatalf("--help write error exit = %d, want 1", rc)
	}
	if rc := run([]string{"--version"}, strings.NewReader(""), errWriter{syscall.EPIPE}, &bytes.Buffer{}); rc != 0 {
		t.Fatalf("--version EPIPE exit = %d, want 0", rc)
	}
	if rc := run([]string{"--version"}, strings.NewReader(""), errWriter{os.ErrClosed}, &bytes.Buffer{}); rc != 1 {
		t.Fatalf("--version write error exit = %d, want 1", rc)
	}
}

func TestPromptPasswordWithCancelReader(t *testing.T) {
	t.Parallel()

	t.Run("normal read", func(t *testing.T) {
		t.Parallel()
		var errBuf bytes.Buffer
		exited := false
		prompt := promptPasswordWithCancelReader(t.Context(), strings.NewReader(""), &errBuf, func(int) {
			exited = true
		}, func(int) ([]byte, error) {
			return []byte("top-secret"), nil
		})
		got, err := prompt("Enter secret: ")
		if err != nil || got != "top-secret" {
			t.Fatalf("prompt = (%q, %v), want (%q, nil)", got, err, "top-secret")
		}
		if exited {
			t.Fatal("onExit should not fire on normal password read")
		}
		if errBuf.String() != "Enter secret: \n" {
			t.Fatalf("stderr = %q, want %q", errBuf.String(), "Enter secret: \n")
		}
	})

	t.Run("pre-canceled context", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		var errBuf bytes.Buffer
		calledReader := false
		prompt := promptPasswordWithCancelReader(ctx, strings.NewReader(""), &errBuf, func(int) {
			t.Error("onExit should not fire on pre-canceled context")
		}, func(int) ([]byte, error) {
			calledReader = true
			return nil, nil
		})
		if _, err := prompt("Enter secret: "); err == nil {
			t.Fatal("expected context error")
		}
		if calledReader || errBuf.Len() != 0 {
			t.Fatalf("pre-canceled prompt should not read or write stderr: called=%v stderr=%q", calledReader, errBuf.String())
		}
	})

	t.Run("cancel while reading without race", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(t.Context())
		var errBuf bytes.Buffer
		entered := make(chan struct{})
		release := make(chan struct{})
		exitCode := make(chan int, 1)

		prompt := promptPasswordWithCancelReader(ctx, strings.NewReader(""), &errBuf, func(code int) {
			exitCode <- code
			close(release)
		}, func(int) ([]byte, error) {
			close(entered)
			<-release
			return nil, context.Canceled
		})

		done := make(chan error, 1)
		go func() {
			_, err := prompt("Enter secret: ")
			done <- err
		}()

		<-entered
		cancel()
		code := <-exitCode
		err := <-done
		if code != 130 {
			t.Fatalf("exit code = %d, want 130", code)
		}
		if err == nil {
			t.Fatal("expected error after cancellation")
		}
		if got := errBuf.String(); !strings.Contains(got, "Enter secret: ") || !strings.Contains(got, "Cancelled.\n") {
			t.Fatalf("stderr = %q, want prompt and Cancelled.", got)
		}
	})
}
