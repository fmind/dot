package errs_test

import (
	"errors"
	"testing"

	"github.com/fmind/dot/dot/internal/errs"
)

func TestErrorTypesAndCodeOf(t *testing.T) {
	t.Parallel()

	base := errors.New("boom")
	wrapped := errs.Wrap(errs.CodeConfig, "bad config", base)
	if !errors.Is(wrapped, base) {
		t.Fatal("wrapped error did not match base")
	}
	if got := errs.CodeOf(wrapped); got != errs.CodeConfig {
		t.Fatalf("CodeOf(wrapped) = %q, want %q", got, errs.CodeConfig)
	}
	if got := errs.CodeOf(errs.NewUsage("bad flag")); got != errs.CodeUsage {
		t.Fatalf("CodeOf(usage) = %q, want %q", got, errs.CodeUsage)
	}
	if got := errs.CodeOf(&errs.TimeoutError{Command: "git"}); got != errs.CodeTimeout {
		t.Fatalf("CodeOf(timeout) = %q, want %q", got, errs.CodeTimeout)
	}
	if got := errs.CodeOf(&errs.NotGitWorkTreeError{Path: "/tmp"}); got != errs.CodeNotGit {
		t.Fatalf("CodeOf(notgit) = %q, want %q", got, errs.CodeNotGit)
	}
	if got := errs.CodeOf(base); got != errs.CodeRuntime {
		t.Fatalf("CodeOf(base) = %q, want %q", got, errs.CodeRuntime)
	}
	if got := errs.CodeOf(nil); got != "" {
		t.Fatalf("CodeOf(nil) = %q, want empty", got)
	}
	silent := &errs.SilentExitError{Code: 1}
	if silent.ExitCode() != 1 || silent.Error() != "" {
		t.Fatalf("SilentExitError = (%d, %q), want (1, empty)", silent.ExitCode(), silent.Error())
	}
}
