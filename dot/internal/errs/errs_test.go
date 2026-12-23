package errs_test

import (
	"testing"

	"github.com/fmind/dot/dot/internal/errs"
)

func TestErrorTypes(t *testing.T) {
	t.Parallel()

	if got := errs.NewUsage("bad flag").Error(); got != "bad flag" {
		t.Fatalf("UsageError.Error() = %q, want %q", got, "bad flag")
	}
	if got := (&errs.TimeoutError{Command: "git"}).Error(); got != "command timed out: git" {
		t.Fatalf("TimeoutError.Error() = %q, want %q", got, "command timed out: git")
	}
	if got := (&errs.NotGitWorkTreeError{Path: "/tmp"}).Error(); got != "/tmp is not inside a git work tree" {
		t.Fatalf("NotGitWorkTreeError.Error() = %q", got)
	}
	silent := &errs.SilentExitError{Code: 1}
	if silent.ExitCode() != 1 || silent.Error() != "" {
		t.Fatalf("SilentExitError = (%d, %q), want (1, empty)", silent.ExitCode(), silent.Error())
	}
}
