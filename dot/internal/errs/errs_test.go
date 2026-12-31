package errs_test

import (
	"context"
	"errors"
	"testing"

	"github.com/fmind/dot/dot/internal/errs"
)

func TestErrorTypes(t *testing.T) {
	t.Parallel()

	cause := errors.New("root cause")
	if got := errs.NewUsage("bad flag").Error(); got != "bad flag" {
		t.Fatalf("UsageError.Error() = %q, want %q", got, "bad flag")
	}
	if err := (&errs.UsageError{Message: "bad", Err: cause}); !errors.Is(err, cause) {
		t.Fatalf("UsageError.Unwrap did not match cause: %v", err)
	}
	te := &errs.TimeoutError{Command: "git", Err: context.DeadlineExceeded}
	if got := te.Error(); got != "command timed out: git" {
		t.Fatalf("TimeoutError.Error() = %q, want %q", got, "command timed out: git")
	}
	if !errors.Is(te, context.DeadlineExceeded) {
		t.Fatalf("TimeoutError.Unwrap did not match DeadlineExceeded")
	}
	if got := (&errs.NotGitWorkTreeError{Path: "/tmp"}).Error(); got != "/tmp is not inside a git work tree" {
		t.Fatalf("NotGitWorkTreeError.Error() = %q", got)
	}
	nf := errs.NewNotFound("missing file", "Check the path.")
	if nf.Code != "not_found" || nf.Error() != "missing file" || nf.Hint != "Check the path." {
		t.Fatalf("NewNotFound = %+v", nf)
	}
	codeOnly := &errs.CodedError{Code: "io_error"}
	if codeOnly.Error() != "io_error" {
		t.Fatalf("codeOnly.Error() = %q, want io_error", codeOnly.Error())
	}
	silent := &errs.SilentExitError{Code: 1}
	if silent.ExitCode() != 1 || silent.Error() != "" {
		t.Fatalf("SilentExitError = (%d, %q), want (1, empty)", silent.ExitCode(), silent.Error())
	}
}
