package configsync_test

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/configsync"
)

func TestUnifiedDiffInMemoryWithoutTempDir(t *testing.T) {
	// Point TMPDIR at a nonexistent path so any implementation creating temp files fails.
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "does-not-exist"))

	diff := configsync.UnifiedDiff("line1\nold\nline3\n", "line1\nnew\nline3\n", "a/file", "b/file")
	want := "--- a/file\n+++ b/file\n@@ -1,3 +1,3 @@\n line1\n-old\n+new\n line3\n"
	if diff != want {
		t.Fatalf("diff =\n%q\nwant\n%q", diff, want)
	}
}

func TestUnifiedDiffEdgeCases(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		old  string
		new  string
		want string
	}{
		{
			name: "identical",
			old:  "a\nb\n",
			new:  "a\nb\n",
			want: "",
		},
		{
			name: "create from empty",
			old:  "",
			new:  "first\nsecond\n",
			want: "--- a/f\n+++ b/f\n@@ -0,0 +1,2 @@\n+first\n+second\n",
		},
		{
			name: "delete to empty",
			old:  "only\n",
			new:  "",
			want: "--- a/f\n+++ b/f\n@@ -1 +0,0 @@\n-only\n",
		},
		{
			name: "single line replace",
			old:  "before\n",
			new:  "after\n",
			want: "--- a/f\n+++ b/f\n@@ -1 +1 @@\n-before\n+after\n",
		},
		{
			name: "no trailing newline added",
			old:  "hello",
			new:  "hello\n",
			want: "--- a/f\n+++ b/f\n@@ -1 +1 @@\n-hello\n\\ No newline at end of file\n+hello\n",
		},
		{
			name: "no trailing newline removed",
			old:  "hello\n",
			new:  "hello",
			want: "--- a/f\n+++ b/f\n@@ -1 +1 @@\n-hello\n+hello\n\\ No newline at end of file\n",
		},
		{
			name: "two separate hunks",
			old:  "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n11\n12\n",
			new:  "1\nTWO\n3\n4\n5\n6\n7\n8\n9\n10\nELEVEN\n12\n",
			want: strings.Join([]string{
				"--- a/f",
				"+++ b/f",
				"@@ -1,5 +1,5 @@",
				" 1",
				"-2",
				"+TWO",
				" 3",
				" 4",
				" 5",
				"@@ -8,5 +8,5 @@",
				" 8",
				" 9",
				" 10",
				"-11",
				"+ELEVEN",
				" 12",
				"",
			}, "\n"),
		},
		{
			name: "interleaved insert delete equal with shared anchors",
			old:  "a\nb\nc\nd\ne\nf\ng\nh\n",
			new:  "x\na\nc\nd\nM1\nM2\ne\nf\nh\nz\n",
			want: strings.Join([]string{
				"--- a/f",
				"+++ b/f",
				"@@ -1,8 +1,10 @@",
				"+x",
				" a",
				"-b",
				" c",
				" d",
				"+M1",
				"+M2",
				" e",
				" f",
				"-g",
				" h",
				"+z",
				"",
			}, "\n"),
		},
		{
			name: "boundary insert and delete",
			old:  "keep1\nkeep2\nkeep3\nkeep4\nkeep5\nkeep6\nkeep7\nkeep8\ntail\n",
			new:  "head\nkeep1\nkeep2\nkeep3\nkeep4\nkeep5\nkeep6\nkeep7\nkeep8\n",
			want: strings.Join([]string{
				"--- a/f",
				"+++ b/f",
				"@@ -1,3 +1,4 @@",
				"+head",
				" keep1",
				" keep2",
				" keep3",
				"@@ -6,4 +7,3 @@",
				" keep6",
				" keep7",
				" keep8",
				"-tail",
				"",
			}, "\n"),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := configsync.UnifiedDiff(tc.old, tc.new, "a/f", "b/f")
			if got != tc.want {
				t.Fatalf("UnifiedDiff(%q, %q) =\n%q\nwant\n%q", tc.old, tc.new, got, tc.want)
			}
		})
	}
}

func TestUnifiedDiffLargeFallbackBounded(t *testing.T) {
	t.Parallel()

	var oldB, newB strings.Builder
	oldB.WriteString("prefix\n")
	newB.WriteString("prefix\n")
	for i := range 700 {
		fmt.Fprintf(&oldB, "old-line-%d\n", i)
		fmt.Fprintf(&newB, "new-line-%d\n", i)
		if i == 350 {
			oldB.WriteString("mid-anchor\n")
			newB.WriteString("mid-anchor\n")
		}
	}
	oldB.WriteString("suffix\n")
	newB.WriteString("suffix\n")

	got := configsync.UnifiedDiff(oldB.String(), newB.String(), "a/big", "b/big")
	// Exceeding maxMyersD emits a coarse single block (-mid-anchor/+mid-anchor) instead of splitting on mid-anchor.
	if !strings.Contains(got, "-mid-anchor\n") || !strings.Contains(got, "+mid-anchor\n") ||
		!strings.Contains(got, "@@ -1,703 +1,703 @@\n prefix\n-old-line-0\n") ||
		!strings.Contains(got, "+new-line-699\n suffix\n") {
		t.Fatalf("large fallback diff did not emit expected coarse single hunk:\nhead=%q\ntail=%q", got[:min(len(got), 160)], got[max(0, len(got)-160):])
	}
}

func TestUnifiedDiffMatchesSystemDiff(t *testing.T) {
	t.Parallel()
	diffBin, err := exec.LookPath("diff")
	if err != nil {
		t.Skip("system diff not on PATH")
	}
	fixtures := []struct {
		name, old, new string
	}{
		{"mixed_multi_hunk", "a\nb\nc\nd\ne\nf\ng\nh\ni\nj\nk\nl\nm\nn\n", "a\nB1\nB2\nc\nd\ne\nf\ng\nh\nj\nk\nl\nM\nn\no\n"},
		{"repeated_lines", "x\ny\nx\ny\nx\nz\n", "x\ny\nx\nx\ny\nw\nz\n"},
		{"insert_only_middle", "1\n2\n3\n4\n", "1\n2\nA\nB\n3\n4\n"},
		{"delete_only_middle", "1\n2\nA\nB\n3\n4\n", "1\n2\n3\n4\n"},
	}
	for _, tc := range fixtures {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			oldPath := filepath.Join(tmp, "old")
			newPath := filepath.Join(tmp, "new")
			writeFile := func(p, s string) {
				t.Helper()
				if err := exec.CommandContext(t.Context(), "sh", "-c", "printf '%s' \"$1\" > \"$2\"", "--", s, p).Run(); err != nil {
					t.Fatal(err)
				}
			}
			writeFile(oldPath, tc.old)
			writeFile(newPath, tc.new)
			out, runErr := exec.CommandContext(t.Context(), diffBin, "-u", "-L", "a/f", "-L", "b/f", oldPath, newPath).Output()
			if runErr != nil {
				if exitErr, ok := errors.AsType[*exec.ExitError](runErr); !ok || exitErr.ExitCode() != 1 {
					t.Fatalf("system diff failed: %v", runErr)
				}
			}
			want := string(out)
			got := configsync.UnifiedDiff(tc.old, tc.new, "a/f", "b/f")
			if got != want {
				t.Fatalf("UnifiedDiff mismatch vs diff -u:\ngot:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

func BenchmarkUnifiedDiff(b *testing.B) {
	oldText := "line1\nline2\nline3\nline4\nline5\nline6\nline7\nline8\nline9\nline10\n"
	newText := "line1\nline2\nchanged3\nline4\nline5\nadded\nline6\nline7\nline8\nline10\n"
	for b.Loop() {
		_ = configsync.UnifiedDiff(oldText, newText, "a/f", "b/f")
	}
}
