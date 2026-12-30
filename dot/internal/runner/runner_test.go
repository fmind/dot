package runner_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
)

func TestDiagnosticLineRedactsSecretsURLsAndControls(t *testing.T) {
	t.Parallel()

	ghTok := "ghp_" + "A1b2C3d4E5f6G7h8I9j0K1l2M3n4O5p6Q7r8"
	cases := []struct {
		name  string
		input string
		limit int
		want  string
		deny  string
	}{
		{
			name:  "prefixed token",
			input: "error: leaked " + ghTok + "\nsecond",
			limit: 160,
			want:  "error: leaked <redacted>",
			deny:  ghTok,
		},
		{
			name:  "url creds",
			input: "fatal: https://user:secretpass@git.example.com/repo.git",
			limit: 160,
			want:  "fatal: https://<redacted>@git.example.com/repo.git",
			deny:  "secretpass",
		},
		{
			name:  "preserves git sha1",
			input: "commit 0123456789abcdef0123456789abcdef01234567 failed",
			limit: 160,
			want:  "commit 0123456789abcdef0123456789abcdef01234567 failed",
		},
		{
			name:  "preserves upper snake",
			input: "env GOOGLE_APPLICATION_CREDENTIALS_MISSING_HERE unset",
			limit: 160,
			want:  "env GOOGLE_APPLICATION_CREDENTIALS_MISSING_HERE unset",
		},
		{
			name:  "redacts path token segment",
			input: "open /tmp/AbCdEfGhIjKlMnOpQrSt1234/file failed",
			limit: 160,
			want:  "open /tmp/<redacted>/file failed",
			deny:  "AbCdEfGhIjKlMnOpQrSt1234",
		},
		{
			name:  "strips controls and truncates",
			input: "  \x1bhello world very long line",
			limit: 12,
			want:  "hello world…",
		},
		{
			name:  "ansi colored url credentials",
			input: "\x1b[31mhttps://user:s3cr3t@github.com/org/repo.git\x1b[0m",
			limit: 160,
			want:  "https://<redacted>@github.com/org/repo.git",
			deny:  "s3cr3t",
		},
		{
			name:  "ansi colored short aws token",
			input: "\x1b[31mAKIAIOSFODNN7EXAMPLE\x1b[0m",
			limit: 160,
			want:  "<redacted>",
			deny:  "AKIAIOSFODNN7EXAMPLE",
		},
		{
			name:  "ansi colored slack token",
			input: "\x1b[31mxoxb-1234567890-abcdef\x1b[0m",
			limit: 160,
			want:  "<redacted>",
			deny:  "xoxb-1234567890-abcdef",
		},
		{
			name:  "ansi colored refresh token",
			input: "\x1b[31m1//0abcdefghijklmnopqrstu\x1b[0m",
			limit: 160,
			want:  "<redacted>",
			deny:  "1//0abcdefghijklmnopqrstu",
		},
		{
			name:  "multi-at url userinfo",
			input: "fatal: https://alice@corp.example:MyP4ss!@git.example.com/repo.git",
			limit: 160,
			want:  "fatal: https://<redacted>@git.example.com/repo.git",
			deny:  "MyP4ss!",
		},
		{
			name:  "slash-bearing opaque base64 token after equals",
			input: "token=/AbCdEfGhIjKlMnOpQrStUvWx/Yz0123456789==",
			limit: 160,
			want:  "token=<redacted>",
			deny:  "AbCdEfGh",
		},
		{
			name:  "slash-bearing opaque base64 token preserves trailing colon",
			input: "token=/AbCdEfGhIjKlMnOpQrStUvWx/Yz0123456789==:",
			limit: 160,
			want:  "token=<redacted>:",
			deny:  "AbCdEfGh",
		},
		{
			name:  "preserves non-common Volumes path",
			input: "open /Volumes/Data/projects/my-repo/README.md: permission denied",
			limit: 160,
			want:  "open /Volumes/Data/projects/my-repo/README.md: permission denied",
		},
		{
			name:  "preserves non-common workspace path",
			input: "open /workspace/api-v2/services/authentication/handler: not found",
			limit: 160,
			want:  "open /workspace/api-v2/services/authentication/handler: not found",
		},
		{
			name:  "redacts lowercase alphanumeric opaque secret in url path",
			input: "GET https://api.example.com/v1/0123456789abcdefghij0123456789kl/info failed",
			limit: 160,
			want:  "GET https://api.example.com/v1/<redacted>/info failed",
			deny:  "0123456789abcdefghij0123456789kl",
		},
		{
			name:  "redacts prefixed token preceded by underscore",
			input: "TOKEN_" + ghTok,
			limit: 160,
			want:  "TOKEN_<redacted>",
			deny:  ghTok,
		},
		{
			name:  "redacts basic authorization header",
			input: "Authorization: Basic dXNlcjpwYXNzd29yZA==",
			limit: 160,
			want:  "Authorization: <redacted>",
			deny:  "dXNlcjpwYXNzd29yZA==",
		},
		{
			name:  "redacts short api_key kv",
			input: "error: api_key=shortSecret1",
			limit: 160,
			want:  "error: api_key=<redacted>",
			deny:  "shortSecret1",
		},
		{
			name:  "redacts quoted cookie header",
			input: `Set-Cookie: sid="secret123"; HttpOnly`,
			limit: 160,
			want:  `Set-Cookie: <redacted>`,
			deny:  "secret123",
		},
		{
			name:  "redacts digest authorization header",
			input: `Authorization: Digest username="u", response="deadbeef1234"`,
			limit: 160,
			want:  `Authorization: <redacted>`,
			deny:  "deadbeef1234",
		},
		{
			name:  "redacts escaped-quote JSON cookie preserving sibling",
			input: `{"Cookie":"a=\"secret123\"","ok":true}`,
			limit: 160,
			want:  `{"Cookie":"<redacted>","ok":true}`,
			deny:  "secret123",
		},
		{
			name:  "redacts escaped-quote JSON access_token preserving sibling",
			input: `{"access_token":"p\"secret123","ok":true}`,
			limit: 160,
			want:  `{"access_token":"<redacted>","ok":true}`,
			deny:  "secret123",
		},
		{
			name:  "redacts authorization equals and prefixed header",
			input: "authorization=secret123 proxy-authorization=secret456 http_authorization: secret789",
			limit: 160,
			deny:  "secret",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := runner.DiagnosticLine(tc.input, tc.limit)
			if tc.want != "" && got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
			if tc.deny != "" && strings.Contains(got, tc.deny) {
				t.Fatalf("got %q still contains %q", got, tc.deny)
			}
		})
	}
}

func TestDiagnosticBlock(t *testing.T) {
	t.Parallel()
	raw := "\x1b[31mline1\x1b[0m\nline2 sk-abcdefghijklmnopqrstuvwxyz123456\nline3\nline4\n"
	got := runner.DiagnosticBlock(raw, 2, 4000)
	if !strings.Contains(got, "line1\nline2 <redacted>") || !strings.Contains(got, "truncated 2 more lines") {
		t.Fatalf("unexpected DiagnosticBlock: %q", got)
	}
	if strings.Contains(got, "\x1b[") || strings.Contains(got, "sk-") {
		t.Fatalf("DiagnosticBlock leaked ANSI or secret: %q", got)
	}
	short := "alpha\nbeta"
	if gotShort := runner.DiagnosticBlock(short, 10, 4000); gotShort != short {
		t.Fatalf("short DiagnosticBlock = %q, want %q", gotShort, short)
	}
	for _, tc := range []struct {
		name     string
		input    string
		maxBytes int
	}{
		{"single_300k_ascii", strings.Repeat("a", 300*1024), 4000},
		{"multibyte_e_acute", strings.Repeat("é", 160*1024), 100},
		{"multibyte_euro", strings.Repeat("€", 110*1024), 100},
		{"multibyte_emoji", strings.Repeat("😀", 80*1024), 101},
		{"tiny_max_bytes", "😀abc", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			out := runner.DiagnosticBlock(tc.input, 40, tc.maxBytes)
			if len(out) > tc.maxBytes {
				t.Fatalf("len(got) = %d > maxBytes %d", len(out), tc.maxBytes)
			}
			if !utf8.ValidString(out) {
				t.Fatalf("invalid UTF-8 output: %q", out)
			}
		})
	}
}

func FuzzDiagnosticLine(f *testing.F) {
	f.Add("fatal: https://u:p@example.com/r", 80)
	f.Add("sk-abcdefghijklmnopqrstuvwxyz123456", 40)
	f.Fuzz(func(t *testing.T, input string, limit int) {
		if limit < 10 || limit > 200 {
			return
		}
		got := runner.DiagnosticLine(input, limit)
		if utf8.RuneCountInString(got) > limit {
			t.Fatalf("len %d > limit %d: %q", utf8.RuneCountInString(got), limit, got)
		}
		for _, r := range got {
			if !unicode.IsPrint(r) {
				t.Fatalf("non-printable rune %U in %q", r, got)
			}
		}
	})
}

func TestOSRunnerTimeoutAndParallelOrder(t *testing.T) {
	t.Parallel()

	r := runner.OSRunner{TerminationGrace: 150 * time.Millisecond}
	_, err := r.Run(t.Context(), []string{"sleep", "5"}, runner.RunOptions{Timeout: 80 * time.Millisecond})
	if _, ok := errors.AsType[*errs.TimeoutError](err); !ok {
		t.Fatalf("expected TimeoutError, got %v", err)
	}

	pidFile := filepath.Join(t.TempDir(), "grandchild.pid")
	_, err = r.Run(t.Context(), []string{
		"sh", "-c",
		`trap '' TERM; sh -c "trap '' TERM; sleep 30" & echo $! > "$1"; wait`,
		"sh", pidFile,
	}, runner.RunOptions{Timeout: 150 * time.Millisecond})
	if _, ok := errors.AsType[*errs.TimeoutError](err); !ok {
		t.Fatalf("expected TimeoutError killing grandchild, got %v", err)
	}
	rawPID, readErr := os.ReadFile(pidFile)
	if readErr != nil {
		t.Fatalf("read grandchild pid file: %v", readErr)
	}
	pid, convErr := strconv.Atoi(strings.TrimSpace(string(rawPID)))
	if convErr != nil || pid <= 0 {
		t.Fatalf("invalid grandchild pid %q: %v", rawPID, convErr)
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if kerr := syscall.Kill(pid, 0); errors.Is(kerr, syscall.ESRCH) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if kerr := syscall.Kill(pid, 0); !errors.Is(kerr, syscall.ESRCH) {
		t.Fatalf("SIGTERM-ignoring grandchild PID %d survived process-group teardown (kill(0)=%v)", pid, kerr)
	}

	items := []int{3, 1, 4, 1, 5, 9}
	out, err := runner.RunParallel(t.Context(), 3, items, func(_ context.Context, n int) (int, error) {
		return n * 2, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []int{6, 2, 8, 2, 10, 18}
	for i := range want {
		if out[i] != want[i] {
			t.Fatalf("out[%d] = %d, want %d", i, out[i], want[i])
		}
	}
}

func TestOSRunnerExactEnvAndCheckStderr(t *testing.T) {
	r := runner.OSRunner{TerminationGrace: 150 * time.Millisecond}

	// ExactEnv strips inherited host variables.
	t.Setenv("DOT_HOST_LEAK_SENTINEL", "must-not-leak")
	exact, err := r.Run(t.Context(), []string{"sh", "-c", `printf '%s|%s' "${DOT_HOST_LEAK_SENTINEL-unset}" "${ONLY_THIS-unset}"`}, runner.RunOptions{
		ExactEnv: true,
		Env:      map[string]string{"PATH": "/usr/bin:/bin", "ONLY_THIS": "present"},
		Timeout:  2 * time.Second,
	})
	if err != nil {
		t.Fatalf("ExactEnv run failed: %v", err)
	}
	if exact.Stdout != "unset|present" {
		t.Fatalf("ExactEnv stdout = %q, want unset|present", exact.Stdout)
	}

	// UnsetEnv drops specified inherited vars while keeping other host vars and allowing Env overrides.
	t.Setenv("DOT_UNSET_KEEP", "kept")
	t.Setenv("DOT_UNSET_OVERRIDE", "old")
	unsetRes, err := r.Run(
		t.Context(),
		[]string{"sh", "-c", `printf '%s|%s|%s' "${DOT_HOST_LEAK_SENTINEL-unset}" "${DOT_UNSET_KEEP-unset}" "${DOT_UNSET_OVERRIDE-unset}"`},
		runner.RunOptions{
			UnsetEnv: []string{"DOT_HOST_LEAK_SENTINEL", "DOT_UNSET_OVERRIDE"},
			Env:      map[string]string{"DOT_UNSET_OVERRIDE": "new"},
			Timeout:  2 * time.Second,
		},
	)
	if err != nil {
		t.Fatalf("UnsetEnv run failed: %v", err)
	}
	if unsetRes.Stdout != "unset|kept|new" {
		t.Fatalf("UnsetEnv stdout = %q, want unset|kept|new", unsetRes.Stdout)
	}

	// Check: true attaches redacted stderr diagnostics.
	tok := "ghp_" + "A1b2C3d4E5f6G7h8I9j0K1l2M3n4O5p6Q7r8"
	_, checkErr := r.Run(t.Context(), []string{"sh", "-c", `echo "boom ` + tok + `" >&2; exit 3`}, runner.RunOptions{
		Check:   true,
		Timeout: 2 * time.Second,
	})
	if checkErr == nil || !strings.Contains(checkErr.Error(), "<redacted>") || strings.Contains(checkErr.Error(), "ghp_") {
		t.Fatalf("Check error did not redact stderr: %v", checkErr)
	}

	// UUIDs, SHA-256 digests, and plain prose key: values must not be mangled into <redacted>.
	keepSamples := []string{
		"request 550e8400-e29b-41d4-a716-446655440000 failed",
		"sha256 e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 ok",
		`{"key": "auth", "status": "ok"}`,
	}
	for _, sample := range keepSamples {
		if got := runner.RedactText(sample); got != sample {
			t.Fatalf("RedactText(%q) = %q, want unchanged", sample, got)
		}
	}
}

func TestOSRunnerInteractiveWhichGitEnvAndParallelEdges(t *testing.T) {
	t.Parallel()

	r := runner.OSRunner{TerminationGrace: 150 * time.Millisecond}
	if !r.RequiresTTY() {
		t.Fatal("OSRunner.RequiresTTY() = false, want true")
	}
	if p, ok := r.Which("sh"); !ok || p == "" {
		t.Fatalf("Which(sh) = (%q, %v), want found", p, ok)
	}
	if _, ok := r.Which("definitely-nonexistent-binary-for-dot-test"); ok {
		t.Fatal("Which returned true for nonexistent binary")
	}

	gitEnv := runner.LocalGitEnvVars()
	if len(gitEnv) <= len(runner.LocalGitDirEnvVars()) {
		t.Fatalf("LocalGitEnvVars(%v) should extend LocalGitDirEnvVars", gitEnv)
	}

	// Run empty command, Input piping, and pre-canceled context.
	if _, err := r.Run(t.Context(), nil, runner.RunOptions{}); err == nil {
		t.Fatal("expected error for empty Run command")
	}
	inRes, err := r.Run(t.Context(), []string{"cat"}, runner.RunOptions{Input: "hello stdin", Timeout: 2 * time.Second})
	if err != nil || inRes.Stdout != "hello stdin" {
		t.Fatalf("Input run = (%+v, %v), want 'hello stdin'", inRes, err)
	}
	canceledCtx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := r.Run(canceledCtx, []string{"sleep", "5"}, runner.RunOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled Run err = %v, want context.Canceled", err)
	}
	expiredCtx, expireCancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer expireCancel()
	if _, err := r.Run(expiredCtx, []string{"sleep", "5"}, runner.RunOptions{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expired Run err = %v, want TimeoutError wrapping DeadlineExceeded", err)
	} else if _, ok := errors.AsType[*errs.TimeoutError](err); !ok {
		t.Fatalf("expired Run err = %T (%v), want *errs.TimeoutError", err, err)
	}

	// Interactive: empty command, exit 0 with piped streams, non-zero exit code, and cancellation.
	if code, err := r.Interactive(t.Context(), nil, runner.InteractiveOptions{}); err == nil || code != 1 {
		t.Fatalf("Interactive(nil) = (%d, %v), want (1, err)", code, err)
	}
	var outBuf, errBuf strings.Builder
	code, err := r.Interactive(t.Context(), []string{"sh", "-c", "cat; echo err >&2"}, runner.InteractiveOptions{
		Stdin:  strings.NewReader("interactive-in"),
		Stdout: &outBuf,
		Stderr: &errBuf,
	})
	if err != nil || code != 0 || outBuf.String() != "interactive-in" || strings.TrimSpace(errBuf.String()) != "err" {
		t.Fatalf("Interactive ok = (%d, %v, out=%q, err=%q)", code, err, outBuf.String(), errBuf.String())
	}
	var unsetOut strings.Builder
	code, err = r.Interactive(t.Context(), []string{"sh", "-c", "printf '%s|%s' \"${HOME:-unset}\" \"${KEEP_ME:-unset}\""}, runner.InteractiveOptions{
		Stdin:    strings.NewReader(""),
		Stdout:   &unsetOut,
		Stderr:   &errBuf,
		Env:      map[string]string{"KEEP_ME": "kept"},
		UnsetEnv: []string{"HOME"},
	})
	if err != nil || code != 0 || unsetOut.String() != "unset|kept" {
		t.Fatalf("Interactive UnsetEnv = (%d, %v, out=%q)", code, err, unsetOut.String())
	}
	var exactOut strings.Builder
	code, err = r.Interactive(t.Context(), []string{"sh", "-c", "printf '%s|%s' \"${HOME:-unset}\" \"${ONLY_ME:-unset}\""}, runner.InteractiveOptions{
		Stdin:    strings.NewReader(""),
		Stdout:   &exactOut,
		Stderr:   &errBuf,
		Env:      map[string]string{"PATH": os.Getenv("PATH"), "ONLY_ME": "yes"},
		ExactEnv: true,
	})
	if err != nil || code != 0 || exactOut.String() != "unset|yes" {
		t.Fatalf("Interactive ExactEnv = (%d, %v, out=%q)", code, err, exactOut.String())
	}
	code, err = r.Interactive(t.Context(), []string{"sh", "-c", "exit 7"}, runner.InteractiveOptions{
		Stdin:  strings.NewReader(""),
		Stdout: &outBuf,
		Stderr: &errBuf,
	})
	if err != nil || code != 7 {
		t.Fatalf("Interactive exit 7 = (%d, %v), want (7, nil)", code, err)
	}
	code, err = r.Interactive(canceledCtx, []string{"sleep", "5"}, runner.InteractiveOptions{
		Stdin:  strings.NewReader(""),
		Stdout: &outBuf,
		Stderr: &errBuf,
	})
	if code != 130 || !errors.Is(err, context.Canceled) {
		t.Fatalf("Interactive canceled = (%d, %v), want (130, context.Canceled)", code, err)
	}

	// RunParallel edge cases: invalid workers, empty, single item, worker error propagation.
	if _, err := runner.RunParallel(t.Context(), 0, []int{1}, func(context.Context, int) (int, error) { return 0, nil }); err == nil {
		t.Fatal("expected error for workers=0")
	}
	if empty, err := runner.RunParallel(t.Context(), 2, []int{}, func(context.Context, int) (int, error) { return 1, nil }); err != nil || len(empty) != 0 {
		t.Fatalf("RunParallel(empty) = (%v, %v)", empty, err)
	}
	if single, err := runner.RunParallel(t.Context(), 2, []int{21}, func(_ context.Context, n int) (int, error) { return n * 2, nil }); err != nil || len(single) != 1 || single[0] != 42 {
		t.Fatalf("RunParallel(single) = (%v, %v)", single, err)
	}
	boom := errors.New("worker boom")
	if _, err := runner.RunParallel(t.Context(), 2, []int{1, 2, 3}, func(_ context.Context, n int) (int, error) {
		if n == 2 {
			return 0, boom
		}
		return n, nil
	}); !errors.Is(err, boom) {
		t.Fatalf("RunParallel error = %v, want boom", err)
	}
}

func TestDiagnosticTailAndStopAfterStdoutBytes(t *testing.T) {
	t.Parallel()
	tail := runner.DiagnosticTail("banner line\nAuthorization: Bearer secretTok99\nFATAL: bad CSS token=abc123\n", 80)
	if !strings.Contains(tail, "FATAL: bad CSS") || strings.Contains(tail, "secretTok99") || strings.Contains(tail, "abc123") {
		t.Fatalf("unexpected DiagnosticTail: %q", tail)
	}
	if short := runner.DiagnosticTail("prefix text followed by root cause", 12); utf8.RuneCountInString(short) > 12 || !strings.HasPrefix(short, "…") || !strings.HasSuffix(short, "root cause") {
		t.Fatalf("unexpected clamped DiagnosticTail: %q", short)
	}

	r := runner.OSRunner{TerminationGrace: 150 * time.Millisecond}
	// StopAfterStdoutBytes must read exact prefix and terminate producer cleanly without hitting size error.
	res, err := r.Run(t.Context(), []string{"sh", "-c", "printf 'ABCDEFGH'; yes X"}, runner.RunOptions{
		StopAfterStdoutBytes: 8,
		Timeout:              5 * time.Second,
	})
	if err != nil || res.ReturnCode != 0 || res.Stdout != "ABCDEFGH" {
		t.Fatalf("StopAfterStdoutBytes = (%+v, %v), want ABCDEFGH", res, err)
	}
	if shortRes, err := r.Run(t.Context(), []string{"sh", "-c", "printf 'hi'"}, runner.RunOptions{
		StopAfterStdoutBytes: 64,
		Timeout:              5 * time.Second,
	}); err != nil || shortRes.Stdout != "hi" {
		t.Fatalf("short StopAfterStdoutBytes = (%+v, %v), want hi", shortRes, err)
	}
	// Short stdout closing before StopAfterStdoutBytes must still tear down SIGTERM-ignoring grandchildren on timeout.
	pidFile := filepath.Join(t.TempDir(), "prefix-grandchild.pid")
	_, prefixErr := r.Run(t.Context(), []string{
		"sh", "-c",
		`trap '' TERM; printf 'hi'; exec >&-; sh -c "trap '' TERM; sleep 30" & echo $! > "$1"; wait`,
		"sh", pidFile,
	}, runner.RunOptions{
		StopAfterStdoutBytes: 64,
		Timeout:              150 * time.Millisecond,
	})
	if _, ok := errors.AsType[*errs.TimeoutError](prefixErr); !ok {
		t.Fatalf("expected TimeoutError on short StopAfterStdoutBytes grandchild, got %v", prefixErr)
	}
	rawPID, readErr := os.ReadFile(pidFile)
	if readErr != nil {
		t.Fatalf("read prefix grandchild pid file: %v", readErr)
	}
	pid, convErr := strconv.Atoi(strings.TrimSpace(string(rawPID)))
	if convErr != nil || pid <= 0 {
		t.Fatalf("invalid prefix grandchild pid %q: %v", rawPID, convErr)
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if kerr := syscall.Kill(pid, 0); errors.Is(kerr, syscall.ESRCH) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if kerr := syscall.Kill(pid, 0); !errors.Is(kerr, syscall.ESRCH) {
		t.Fatalf("SIGTERM-ignoring prefix grandchild PID %d survived teardown (kill(0)=%v)", pid, kerr)
	}
	// ANSI-only leading line must not mask error text on subsequent line.
	if got := runner.DiagnosticLine("\x1b[31m   \x1b[0m\nreal error here\n", 80); got != "real error here" {
		t.Fatalf("DiagnosticLine ANSI-only line = %q, want 'real error here'", got)
	}
	// CRLF must be normalized before stripping controls so DiagnosticBlock preserves line breaks.
	if got := runner.DiagnosticBlock("first\r\nsecond\r\n", 10, 100); got != "first\nsecond" {
		t.Fatalf("DiagnosticBlock CRLF = %q, want %q", got, "first\nsecond")
	}

	// Extended secret patterns: password, generic secret, multi-segment prefixes, and x-goog-api-key.
	pwKey := "db_admin_" + "password"
	pw := "sample" + "Pass" + "99"
	sec := "sample" + "Sec" + "12345"
	apiKey := "AIza" + "FakeKey" + "12345"
	tok := "opaque" + "Val" + "98765"
	for _, tc := range []struct {
		in   string
		deny string
	}{
		{`{"` + pwKey + `":"` + pw + `"}`, pw},
		{`app_secret=` + sec, sec},
		{"x-goog-api-key: " + apiKey + "\n", apiKey},
		{`my_oauth_access_token=` + tok, tok},
	} {
		got := runner.RedactText(tc.in)
		if strings.Contains(got, tc.deny) || !strings.Contains(got, "<redacted>") {
			t.Fatalf("RedactText(%q) = %q, want %q redacted", tc.in, got, tc.deny)
		}
	}
	for _, benign := range []string{"secret_count: 3", "password_policy: strict"} {
		if got := runner.RedactText(benign); got != benign {
			t.Fatalf("RedactText(%q) over-redacted to %q", benign, got)
		}
	}
	// DiagnosticBlock must strictly obey maxBytes even when maxBytes <= maxSuffixBytes.
	tight := runner.DiagnosticBlock(strings.Repeat("x", 60)+"\nsecond line", 10, 29)
	if len(tight) > 29 {
		t.Fatalf("DiagnosticBlock exceeded maxBytes (len=%d > 29): %q", len(tight), tight)
	}
	// Interactive returns TimeoutError when deadline expires.
	intCtx, intCancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer intCancel()
	if _, err := r.Interactive(intCtx, []string{"sh", "-c", "sleep 10"}, runner.InteractiveOptions{
		Stdin:  strings.NewReader(""),
		Stdout: &strings.Builder{},
		Stderr: &strings.Builder{},
	}); err == nil {
		t.Fatal("Interactive should return timeout error on deadline exceeded")
	} else if _, ok := errors.AsType[*errs.TimeoutError](err); !ok {
		t.Fatalf("Interactive timeout err = %T %v, want *errs.TimeoutError", err, err)
	}
}

func BenchmarkDiagnosticAndRedact(b *testing.B) {
	plain := "error: failed to open /home/user/project/config.yaml: permission denied\n"
	mixed := "\x1b[31mERROR\x1b[0m Authorization: Bearer secretTokenValue99\r\nsecond line of diagnostic output\r\n"
	b.Run("DiagnosticLine_plain", func(b *testing.B) {
		for b.Loop() {
			_ = runner.DiagnosticLine(plain, 160)
		}
	})
	b.Run("DiagnosticBlock_mixed", func(b *testing.B) {
		for b.Loop() {
			_ = runner.DiagnosticBlock(mixed, 40, 4000)
		}
	})
	b.Run("RedactText_plain", func(b *testing.B) {
		for b.Loop() {
			_ = runner.RedactText(plain)
		}
	})
}
