package errs_test

import (
	"errors"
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
	nf := errs.NewNotFound("missing file", "Check the path.")
	if nf.Code != "not_found" || nf.Error() != "missing file" || nf.Hint != "Check the path." {
		t.Fatalf("NewNotFound = %+v", nf)
	}
	ar := errs.NewAuthRequired("login needed", "Run dot login.")
	if ar.Code != "auth_required" || ar.Error() != "login needed" {
		t.Fatalf("NewAuthRequired = %+v", ar)
	}
	cf := errs.NewConflict("drift detected", "Re-run sync.")
	if cf.Code != "conflict" || cf.Error() != "drift detected" {
		t.Fatalf("NewConflict = %+v", cf)
	}
	base := errors.New("boom")
	wrapped := &errs.CodedError{Code: "io_error", Err: base}
	if wrapped.Error() != "boom" || !errors.Is(wrapped, base) {
		t.Fatalf("wrapped CodedError = (%q, %v)", wrapped.Error(), wrapped.Unwrap())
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
