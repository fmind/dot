package privacy

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func TestStagedBlobBatchAndLimit(t *testing.T) {
	t.Parallel()

	t.Run("real_git_flags_oversized_staged_blob", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		home := t.TempDir()
		gitBin := testkit.RequireNativeBinary(t, "git")
		env := testkit.BaseEnv(t, home, "PATH="+filepath.Dir(gitBin)+":/usr/bin:/bin")
		run := func(args ...string) {
			t.Helper()
			res := testkit.Run(t, testkit.RunOpts{Dir: repo, Env: env}, gitBin, args...)
			if res.ExitCode != 0 {
				t.Fatalf("git %v failed: %s%s", args, res.Stdout, res.Stderr)
			}
		}
		run("init", "-q", "-b", "main")
		if err := os.WriteFile(filepath.Join(repo, "oversized.txt"), bytes.Repeat([]byte("a"), 70*1024), 0o600); err != nil {
			t.Fatal(err)
		}
		run("add", "oversized.txt")
		hits, err := scanStagedFilesWithLimit(t.Context(), runner.NewOSRunner(), repo, compileTokens(nil), 64*1024)
		if err != nil || !strings.Contains(strings.Join(hits, "\n"), "staged blob exceeds size limit") {
			t.Fatalf("expected oversized staged blob flagged, got hits=%v err=%v", hits, err)
		}
	})

	t.Run("batches_multiple_blobs_into_single_cat_file_call", func(t *testing.T) {
		t.Parallel()
		const (
			sha1 = "1111111111111111111111111111111111111111"
			sha2 = "2222222222222222222222222222222222222222"
		)
		sampleEmail := "dev@" + "corp.org"
		batchCalls := 0
		fr := &testkit.FakeRunner{
			RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
				joined := strings.Join(args, " ")
				switch {
				case strings.Contains(joined, "cat-file --batch-check"):
					return runner.CommandResult{Stdout: sha1 + " blob 5\n" + sha2 + " blob 12\n"}, nil
				case strings.Contains(joined, "cat-file --batch"):
					batchCalls++
					return runner.CommandResult{Stdout: sha1 + " blob 5\nhello\n" + sha2 + " blob 12\n" + sampleEmail + "\n"}, nil
				default:
					return runner.CommandResult{}, errors.New("unexpected git call: " + joined)
				}
			},
		}
		hits, err := scanStagedBlobsWithLimit(t.Context(), fr, t.TempDir(), [][2]string{{"a.txt", sha1}, {"b.txt", sha2}}, compileTokens(nil), 64*1024)
		if err != nil {
			t.Fatal(err)
		}
		if batchCalls != 1 {
			t.Fatalf("expected 1 batched cat-file --batch call, got %d", batchCalls)
		}
		if !strings.Contains(strings.Join(hits, "\n"), sampleEmail) {
			t.Fatalf("expected email finding from batched blob, got %v", hits)
		}
	})

	t.Run("batch_truncated_stream_fails_closed", func(t *testing.T) {
		t.Parallel()
		const sha1 = "1111111111111111111111111111111111111111"
		fr := &testkit.FakeRunner{
			RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
				joined := strings.Join(args, " ")
				if strings.Contains(joined, "cat-file --batch-check") {
					return runner.CommandResult{Stdout: sha1 + " blob 10\n"}, nil
				}
				return runner.CommandResult{Stdout: sha1 + " blob 10\nshort\n"}, nil
			},
		}
		hits, err := scanStagedBlobsWithLimit(t.Context(), fr, t.TempDir(), [][2]string{{"a.txt", sha1}}, compileTokens(nil), 64*1024)
		if err != nil || !strings.Contains(strings.Join(hits, "\n"), "truncated") {
			t.Fatalf("expected truncated batch finding, got hits=%v err=%v", hits, err)
		}
	})
}
