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

	t.Run("real_git_skips_oversized_binary_and_flags_plaintext_diff", func(t *testing.T) {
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
		bigBin := make([]byte, 70*1024)
		bigBin[0], bigBin[1], bigBin[2], bigBin[3], bigBin[4] = 0x89, 'P', 'N', 'G', 0x00
		if err := os.WriteFile(filepath.Join(repo, "asset.bin"), bigBin, 0o600); err != nil {
			t.Fatal(err)
		}
		run("add", "asset.bin")
		hits, err := scanStagedFilesWithLimit(t.Context(), runner.NewOSRunner(), repo, compileTokens(nil), 64*1024)
		if err != nil || len(hits) != 0 {
			t.Fatalf("expected oversized binary skipped, got hits=%v err=%v", hits, err)
		}
		if err := os.WriteFile(filepath.Join(repo, ".gitattributes"), []byte("*.txt -diff binary\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, "spoofed.txt"), bytes.Repeat([]byte("a"), 70*1024), 0o600); err != nil {
			t.Fatal(err)
		}
		run("add", ".gitattributes", "spoofed.txt")
		hits, err = scanStagedFilesWithLimit(t.Context(), runner.NewOSRunner(), repo, compileTokens(nil), 64*1024)
		if err != nil || !strings.Contains(strings.Join(hits, "\n"), "staged text blob exceeds size limit") {
			t.Fatalf("expected oversized -diff plaintext flagged, got hits=%v err=%v", hits, err)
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
