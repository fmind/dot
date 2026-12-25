package main

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/testkit"
)

func TestDotSecretInProcess(t *testing.T) {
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

	execSecret := func(args ...string) (string, string, int) {
		t.Helper()
		var out, errBuf bytes.Buffer
		code := runCLI(append([]string{"dot", "secret"}, args...), strings.NewReader(""), &out, &errBuf)
		return out.String(), errBuf.String(), code
	}

	if out, _, code := execSecret("--help"); code != 0 || !strings.Contains(out, "dot secret") {
		t.Fatalf("secret --help = (%q, %d)", out, code)
	}

	listOut, _, code := execSecret("list", "--json")
	if code != 0 {
		t.Fatalf("list --json exit %d", code)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(listOut), &doc); err != nil || doc["mode"] != "list" {
		t.Fatalf("unexpected list --json: %v %s", err, listOut)
	}

	checkOut, _, code := execSecret("check", "--json", "SAMPLE_KEY")
	if code != 0 || !strings.Contains(checkOut, `"SAMPLE_KEY"`) {
		t.Fatalf("check --json = (%q, %d)", checkOut, code)
	}

	usageCases := [][]string{
		{},
		{"--list"},
		{"SAMPLE_KEY", "echo"},
		{"check", "--list"},
		{"check", "--delete"},
		{"delete"},
		{"list", "EXTRA"},
		{"set", "--json", "SAMPLE_KEY"},
		{"set"},
		{"exec", "--json", "SAMPLE_KEY", "echo"},
		{"delete", "UV_PUBLISH_TOKEN"},
		{"exec", "SAMPLE_KEY"},
		{"check", "UV_PUBLISH_TOKEN"},
		{"--version"},
		{"exec", "--", "echo", "hi"},
		{"exec", "SAMPLE_KEY", "--"},
	}
	for _, args := range usageCases {
		out, errOut, rc := execSecret(args...)
		if rc != 2 || out != "" || errOut == "" {
			t.Fatalf("dot secret %v = (stdout=%q, stderr=%q, rc=%d), want empty/non-empty/2", args, out, errOut, rc)
		}
	}

	unknownFlagCases := [][]string{
		{"--bogus"},
		{"exec", "--bogus", "SAMPLE_KEY", "echo", "hi"},
		{"exec", "-x", "SAMPLE_KEY", "echo", "hi"},
		{"check", "-x", "SAMPLE_KEY"},
		{"list", "--bogus"},
		{"set", "-x", "SAMPLE_KEY"},
	}
	for _, args := range unknownFlagCases {
		out, errOut, rc := execSecret(args...)
		if rc != 2 || out != "" || errOut == "" {
			t.Fatalf("dot secret %v = (stdout=%q, stderr=%q, rc=%d), want empty/non-empty/2", args, out, errOut, rc)
		}
	}
	ufOut, ufErr, ufRC := execSecret("check", "--json", "--bogus", "SAMPLE_KEY")
	if ufRC != 2 || ufOut != "" {
		t.Fatalf("dot secret check --json --bogus = (%q, %q, %d), want empty/2", ufOut, ufErr, ufRC)
	}
	var ufEnv report.ErrorEnvelope
	if err := json.Unmarshal([]byte(ufErr), &ufEnv); err != nil || ufEnv.ErrorCode != "usage_error" {
		t.Fatalf("dot secret unknown flag JSON envelope = %v %+v (%q)", err, ufEnv, ufErr)
	}
	for _, args := range [][]string{
		{"check", "--bogus", "--json", "SAMPLE_KEY"},
		{"check", "--list", "--json"},
	} {
		out, errOut, rc := execSecret(args...)
		if rc != 2 || out != "" {
			t.Fatalf("dot secret %v = (%q, %q, %d), want empty/2", args, out, errOut, rc)
		}
		var env report.ErrorEnvelope
		if err := json.Unmarshal([]byte(errOut), &env); err != nil || env.ErrorCode != "usage_error" {
			t.Fatalf("dot secret %v JSON envelope = %v %+v (%q)", args, err, env, errOut)
		}
	}
	plainOut, plainErr, plainRC := execSecret("check", "--json", "--bogus", "--json=false", "SAMPLE_KEY")
	if plainRC != 2 || plainOut != "" || !strings.HasPrefix(plainErr, "dot: ") || strings.HasPrefix(strings.TrimSpace(plainErr), "{") {
		t.Fatalf("--json=false after parse error = (%q, %q, %d), want plain-text exit 2", plainOut, plainErr, plainRC)
	}

	// --color=always overrides NO_COLOR; invalid and conflicting color flags fail closed; child args pass through.
	cOut, cErr, cRC := execSecret("--color=always", "list")
	if cRC != 0 || cErr != "" || !strings.Contains(cOut, "\x1b[") {
		t.Fatalf("secret --color=always list = (%q, %q, %d), want ANSI escapes and exit 0", cOut, cErr, cRC)
	}
	for _, args := range [][]string{
		{"--color=bogus", "list"},
		{"--color", "bogus", "list"},
		{"--color"},
		{"--color=always", "--no-color", "list"},
		{"--no-color", "--color=always", "list"},
	} {
		out, errOut, rc := execSecret(args...)
		if rc != 2 || out != "" || errOut == "" {
			t.Fatalf("dot secret %v = (%q, %q, %d), want empty/non-empty/2", args, out, errOut, rc)
		}
	}
	var rootConflictOut, rootConflictErr bytes.Buffer
	if rc := runCLI([]string{"dot", "--no-color", "secret", "--color=always", "list"}, strings.NewReader(""), &rootConflictOut, &rootConflictErr); rc != 2 || rootConflictOut.Len() != 0 {
		t.Fatalf("dot --no-color secret --color=always list = (%q, %q, %d), want empty/2", rootConflictOut.String(), rootConflictErr.String(), rc)
	}
	// Root -c/--config is rejected on secret subcommands including exec.
	var cfgExecOut, cfgExecErr bytes.Buffer
	if rc := runCLI([]string{"dot", "-c", "/tmp/x.yaml", "secret", "exec", "SAMPLE_KEY", "echo", "hi"}, strings.NewReader(""), &cfgExecOut, &cfgExecErr); rc != 2 || cfgExecOut.Len() != 0 || !strings.Contains(cfgExecErr.String(), "--config is not supported") {
		t.Fatalf("dot -c /tmp/x.yaml secret exec = (%q, %q, %d), want --config usage error (exit 2)", cfgExecOut.String(), cfgExecErr.String(), rc)
	}
	passOut, passErr, passRC := execSecret("exec", "SAMPLE_KEY", "/definitely-missing-binary-for-test", "--color=bogus")
	if passRC != 1 || passOut != "" || !strings.Contains(passErr, "required tools are missing") {
		t.Fatalf("child --color=bogus must pass through untouched: (%q, %q, %d)", passOut, passErr, passRC)
	}

	// Child flags (-c, --json, --help) after positional NAME must pass through verbatim.
	cFlagOut, cFlagErr, cFlagRC := execSecret("exec", "SAMPLE_KEY", "/definitely-missing-binary-for-test", "-c", "printf ok")
	if cFlagRC != 1 || cFlagOut != "" || !strings.Contains(cFlagErr, "required tools are missing") {
		t.Fatalf("child -c must pass through untouched: (%q, %q, %d)", cFlagOut, cFlagErr, cFlagRC)
	}
	childOut, childErr, childRC := execSecret("exec", "SAMPLE_KEY", "/definitely-missing-binary-for-test", "--json")
	if childRC != 1 || childOut != "" || !strings.HasPrefix(childErr, "dot:") || strings.HasPrefix(strings.TrimSpace(childErr), "{") {
		t.Fatalf("child --json must not trigger dot JSON error envelope: (%q, %q, %d)", childOut, childErr, childRC)
	}
	helpOut, helpErr, helpRC := execSecret("exec", "SAMPLE_KEY", "/definitely-missing-binary-for-test", "--help")
	if helpRC != 1 || helpOut != "" || !strings.Contains(helpErr, "required tools are missing") {
		t.Fatalf("child --help must pass through untouched: (%q, %q, %d)", helpOut, helpErr, helpRC)
	}
	// Verify prescanRunFlags stops at positional argument for dot secret exec.
	rootCmd := newCommand(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{}, new(string), new(runFlags))
	if pf := prescanRunFlags(rootCmd, []string{"secret", "exec", "SAMPLE_KEY", "sh", "-c", "echo hi", "--json"}); pf.asJSON || pf.explicitConfig {
		t.Fatalf("prescanRunFlags must stop at positional argument for dot secret exec: %+v", pf)
	}

	if rc := runCLI([]string{"dot", "secret", "--help"}, strings.NewReader(""), errWriter{syscall.EPIPE}, &bytes.Buffer{}); rc != 0 {
		t.Fatalf("EPIPE exit = %d, want 0", rc)
	}
	if execHelp, _, execHelpRC := execSecret("exec", "--help"); execHelpRC != 0 || !strings.Contains(execHelp, "exec") {
		t.Fatalf("secret exec --help = (%q, %d)", execHelp, execHelpRC)
	}

	// Canceled context during set returns context.Canceled and exits 130 via production app.HandleEarlyExit.
	canceledCtx, cancel := context.WithCancel(t.Context())
	cancel()
	var setOut bytes.Buffer
	var setErr testkit.TTYBuffer
	var unknownCmd string
	var flags runFlags
	cmd := newCommandWithExit(testkit.NewTTYReader(""), &setOut, &setErr, &unknownCmd, &flags, os.Exit)
	err := cmd.Run(canceledCtx, []string{"dot", "secret", "set", "CANCELED_KEY"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled set err = %v, want context.Canceled", err)
	}
	if code, handled := app.HandleEarlyExit(canceledCtx, err, &setErr); !handled || code != 130 {
		t.Fatalf("HandleEarlyExit canceled set = (%d, %v, stderr=%q), want (130, true)", code, handled, setErr.String())
	}
	if !strings.Contains(setErr.String(), "Cancelled.") {
		t.Fatalf("expected Cancelled. on stderr, got %q", setErr.String())
	}
	if _, statErr := os.Stat(filepath.Join(secDir, "CANCELED_KEY")); statErr == nil {
		t.Fatal("canceled set must not create secret file")
	}

	// Trailing --json and --json=false stay synchronized with stderr error formatting.
	trOut, trErr, trRC := execSecret("check", "BAD-NAME", "--json")
	if trRC != 2 || trOut != "" {
		t.Fatalf("trailing --json = (%q, %q, %d), want empty/2", trOut, trErr, trRC)
	}
	var trEnv report.ErrorEnvelope
	if err := json.Unmarshal([]byte(trErr), &trEnv); err != nil || trEnv.ErrorCode != "usage_error" {
		t.Fatalf("trailing --json error envelope = %v %+v (%q)", err, trEnv, trErr)
	}
	jfOut, jfErr, jfRC := execSecret("check", "--json", "MISSING_KEY", "--json=false")
	if jfRC != 1 || jfOut != "" || !strings.HasPrefix(jfErr, "dot: ") || strings.HasPrefix(strings.TrimSpace(jfErr), "{") {
		t.Fatalf("--json=false override = (%q, %q, %d), want plain-text exit 1", jfOut, jfErr, jfRC)
	}

	// ls alias lists stored secrets; rm alias deletes stored secret cleanly.
	lsOut, lsErr, lsCode := execSecret("ls", "--json")
	if lsCode != 0 || lsErr != "" || !strings.Contains(lsOut, `"mode":"list"`) || !strings.Contains(lsOut, `"SAMPLE_KEY"`) {
		t.Fatalf("ls --json = (%q, %q, %d)", lsOut, lsErr, lsCode)
	}
	if err := os.WriteFile(filepath.Join(secDir, "TEMP_RM"), []byte("gone\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rmOut, rmErr, rmCode := execSecret("rm", "--json", "TEMP_RM")
	if rmCode != 0 || rmErr != "" || !strings.Contains(rmOut, `"mode":"delete"`) || !strings.Contains(rmOut, `"status":"deleted"`) {
		t.Fatalf("rm --json = (%q, %q, %d)", rmOut, rmErr, rmCode)
	}
	for _, sub := range []string{"check", "delete", "exec", "list", "set"} {
		hOut, _, hCode := execSecret(sub, "--help")
		if hCode != 0 || !strings.Contains(hOut, "Examples:") {
			t.Fatalf("secret %s --help missing Examples: (%d, %q)", sub, hCode, hOut)
		}
	}

	// delete removes secret and returns JSON status.
	if err := os.WriteFile(filepath.Join(secDir, "TEMP_DEL"), []byte("gone\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	delOut, delErr, delCode := execSecret("delete", "--json", "TEMP_DEL")
	if delCode != 0 || delErr != "" || !strings.Contains(delOut, `"mode":"delete"`) || !strings.Contains(delOut, `"status":"deleted"`) {
		t.Fatalf("delete --json = (%q, %q, %d)", delOut, delErr, delCode)
	}
	delMissOut, delMissErr, delMissCode := execSecret("delete", "TEMP_DEL")
	if delMissCode != 1 || delMissOut != "" || !strings.Contains(delMissErr, "not found") {
		t.Fatalf("delete missing = (%q, %q, %d)", delMissOut, delMissErr, delMissCode)
	}

	// Plain-text list and check, plus error paths.
	if out, _, code := execSecret("list"); code != 0 || !strings.Contains(out, "SAMPLE_KEY") {
		t.Fatalf("list = (%q, %d)", out, code)
	}
	if out, _, code := execSecret("check", "SAMPLE_KEY"); code != 0 || !strings.Contains(out, "SAMPLE_KEY") {
		t.Fatalf("check = (%q, %d)", out, code)
	}
	if _, _, code := execSecret("check", "MISSING_KEY"); code != 1 {
		t.Fatalf("check MISSING_KEY exit = %d, want 1", code)
	}
	missOut, missErr, missCode := execSecret("check", "--json", "MISSING_KEY")
	if missCode != 1 || missOut == "" || missErr != "" {
		t.Fatalf("check --json MISSING_KEY = (%q, %q, %d), want JSON stdout / empty stderr / exit 1", missOut, missErr, missCode)
	}
	jOut, jErr, jCode := execSecret("list", "--json", "EXTRA")
	if jCode != 2 || jOut != "" {
		t.Fatalf("dot secret list --json EXTRA = (%q, %q, %d), want empty/2", jOut, jErr, jCode)
	}
	var env report.ErrorEnvelope
	if err := json.Unmarshal([]byte(jErr), &env); err != nil || env.ErrorCode != "usage_error" || env.Message == "" || env.Hint == "" {
		t.Fatalf("dot secret list --json EXTRA unexpected error envelope: %v %+v (%q)", err, env, jErr)
	}
	setJOut, setErrText, setCode := execSecret("set", "--json", "SAMPLE_KEY")
	if setCode != 2 || setJOut != "" || !strings.HasPrefix(setErrText, "dot: ") || strings.HasPrefix(strings.TrimSpace(setErrText), "{") || !strings.Contains(setErrText, "-json") {
		t.Fatalf("dot secret set --json SAMPLE_KEY = (%q, %q, %d), want plain-text exit 2 rejecting -json", setJOut, setErrText, setCode)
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
