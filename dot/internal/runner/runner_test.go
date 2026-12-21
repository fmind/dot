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
}
