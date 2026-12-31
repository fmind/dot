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
			name:  "multi-at url userinfo",
			input: "fatal: https://alice@corp.example:MyP4ss!@git.example.com/repo.git",
			limit: 160,
			want:  "fatal: https://<redacted>@git.example.com/repo.git",
			deny:  "MyP4ss!",
		},
		{
			name:  "redacts prefixed token preceded by underscore",
			input: "TOKEN_" + ghTok,
			limit: 160,
			want:  "TOKEN_<redacted>",
			deny:  ghTok,
		},
		{
			name:  "redacts basic authorization",
			input: "Authorization: Basic dXNlcjpwYXNzd29yZA==",
			limit: 160,
			want:  "Authorization: Basic <redacted>",
			deny:  "dXNlcjpwYXNzd29yZA==",
		},
		{
			name:  "redacts pem key",
			input: "-----BEGIN PRIVATE KEY----- MIIEvgIBADANBg",
			limit: 160,
			want:  "<redacted>",
			deny:  "MIIEvgIBADANBg",
		},
		{
			name:  "ansi only leading line skipped",
			input: "\x1b[31m   \x1b[0m\nreal error here\n",
			limit: 80,
			want:  "real error here",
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

func TestOSRunnerUnsetEnvAndRedact(t *testing.T) {
	r := runner.OSRunner{TerminationGrace: 150 * time.Millisecond}

	t.Setenv("DOT_HOST_LEAK_SENTINEL", "must-not-leak")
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

func TestOSRunnerWhichGitEnvAndParallelEdges(t *testing.T) {
	t.Parallel()

	r := runner.OSRunner{TerminationGrace: 150 * time.Millisecond}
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
