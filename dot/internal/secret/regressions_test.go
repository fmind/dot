package secret

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runctx"
)

func TestHandleDeleteDirError(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	st := &runctx.State{Stdout: &out, NoColor: true}
	err := handleDeleteDirError([]string{"KEY_A"}, os.ErrNotExist, st, DeleteOptions{AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("handleDeleteDirError json missing = %v, want SilentExitError(1)", err)
	}
	if !strings.Contains(out.String(), `"not_found"`) {
		t.Fatalf("unexpected JSON output: %s", out.String())
	}
	err = handleDeleteDirError([]string{"KEY_A"}, os.ErrNotExist, &runctx.State{Stdout: &bytes.Buffer{}, NoColor: true}, DeleteOptions{})
	if _, ok := errors.AsType[*errs.CodedError](err); !ok {
		t.Fatalf("handleDeleteDirError text missing = %v, want CodedError", err)
	}
	boom := errors.New("permission denied")
	err = handleDeleteDirError([]string{"KEY_A"}, boom, &runctx.State{Stdout: &bytes.Buffer{}, NoColor: true}, DeleteOptions{})
	if !errors.Is(err, boom) {
		t.Fatalf("handleDeleteDirError text error = %v, want %v", err, boom)
	}
}
