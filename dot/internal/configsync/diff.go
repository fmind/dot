package configsync

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/fmind/dot/dot/internal/runner"
)

// UnifiedDiff produces a unified diff between oldText and newText using `diff -u`.
func UnifiedDiff(ctx context.Context, oldText, newText, fromFile, toFile string) string {
	if oldText == newText {
		return ""
	}
	tmp, err := os.MkdirTemp("", "dot-diff-*")
	if err != nil {
		return fmt.Sprintf("--- %s\n+++ %s\n", fromFile, toFile)
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	oldPath := filepath.Join(tmp, "old")
	newPath := filepath.Join(tmp, "new")
	if err := os.WriteFile(oldPath, []byte(oldText), 0o600); err != nil {
		return fmt.Sprintf("--- %s\n+++ %s\n", fromFile, toFile)
	}
	if err := os.WriteFile(newPath, []byte(newText), 0o600); err != nil {
		return fmt.Sprintf("--- %s\n+++ %s\n", fromFile, toFile)
	}
	r := runner.NewOSRunner()
	diffBin := "diff"
	if _, ok := r.Which("diff"); !ok {
		diffBin = "/usr/bin/diff"
	}
	res, err := r.Run(ctx, []string{diffBin, "-u", "-L", fromFile, "-L", toFile, oldPath, newPath}, runner.RunOptions{
		Timeout: 10 * time.Second,
		Check:   false,
	})
	if err == nil && (res.ReturnCode == 0 || res.ReturnCode == 1) {
		return res.Stdout
	}
	return fmt.Sprintf("--- %s\n+++ %s\n", fromFile, toFile)
}
