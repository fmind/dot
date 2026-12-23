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
)

type errWriter struct{ err error }

func (w errWriter) Write([]byte) (int, error) { return 0, w.err }

type ttyReader struct{ *strings.Reader }

func (ttyReader) IsTTY() bool { return true }

type ttyWriter struct{ bytes.Buffer }

func (*ttyWriter) IsTTY() bool { return true }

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
	}
	for _, args := range usageCases {
		_, errOut, rc := execWS(args...)
		if rc != 2 || errOut == "" {
			t.Fatalf("with-secret %v = (stderr=%q, rc=%d), want non-empty/2", args, errOut, rc)
		}
	}

	if rc := run([]string{"--help"}, strings.NewReader(""), errWriter{syscall.EPIPE}, &bytes.Buffer{}); rc != 0 {
		t.Fatalf("EPIPE exit = %d, want 0", rc)
	}

	// Canceled context during --set exits 130 cleanly without writing any secret or temp file.
	canceledCtx, cancel := context.WithCancel(t.Context())
	cancel()
	var setOut bytes.Buffer
	var setErr ttyWriter
	if rc := runWithContext(canceledCtx, []string{"--set", "CANCELED_KEY"}, ttyReader{strings.NewReader("")}, &setOut, &setErr, nil); rc != 130 {
		t.Fatalf("canceled --set exit = %d (stderr=%q), want 130", rc, setErr.String())
	}
	if !strings.Contains(setErr.String(), "Cancelled.") {
		t.Fatalf("expected Cancelled. on stderr, got %q", setErr.String())
	}
	if _, err := os.Stat(filepath.Join(secDir, "CANCELED_KEY")); err == nil {
		t.Fatal("canceled --set must not create secret file")
	}
}
