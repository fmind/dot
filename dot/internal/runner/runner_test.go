package runner_test

import (
	"context"
	"errors"
	"strings"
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

	r := runner.NewOSRunner()
	_, err := r.Run(t.Context(), []string{"sleep", "5"}, runner.RunOptions{Timeout: 80 * time.Millisecond})
	if _, ok := errors.AsType[*errs.TimeoutError](err); !ok {
		t.Fatalf("expected TimeoutError, got %v", err)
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
	r := runner.NewOSRunner()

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

	// MaxOutputBytes bounds captured stdout/stderr without blocking and returns an error.
	_, boundErr := r.Run(t.Context(), []string{"sh", "-c", `printf '%0100d' 0`}, runner.RunOptions{
		MaxOutputBytes: 32,
		Timeout:        2 * time.Second,
	})
	if boundErr == nil || !strings.Contains(boundErr.Error(), "exceeded size limit") {
		t.Fatalf("expected output size limit error, got %v", boundErr)
	}

	// Non-zero exit with Check: false must also error on truncated output.
	_, boundNZErr := r.Run(t.Context(), []string{"sh", "-c", `printf '%0100d' 0; exit 2`}, runner.RunOptions{
		MaxOutputBytes: 32,
		Check:          false,
		Timeout:        2 * time.Second,
	})
	if boundNZErr == nil || !strings.Contains(boundNZErr.Error(), "exceeded size limit") {
		t.Fatalf("expected non-zero exit output size limit error, got %v", boundNZErr)
	}
}
