package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestDotTasksInProcess(t *testing.T) {
	t.Parallel()

	execTasks := func(args ...string) (string, string, int) {
		t.Helper()
		var out, errBuf bytes.Buffer
		code := run(append([]string{"dot-tasks"}, args...), strings.NewReader(""), &out, &errBuf)
		return out.String(), errBuf.String(), code
	}

	if out, _, code := execTasks("--help"); code != 0 || strings.Contains(out, "source-digest") || !strings.Contains(out, "build") || !strings.Contains(out, "deploy") || !strings.Contains(out, "repo-checks") {
		t.Fatalf("--help = (%q, %d)", out, code)
	}

	for _, args := range [][]string{
		{"nonexistent"},
		{"source-digest"},
		{"build", "extra"},
		{"deploy", "extra"},
		{"mise-refresh", "--check", "--tool", "alpha"},
		{"mise-refresh", "unexpected"},
		{"repo-checks"},
		{"repo-checks", "bogus"},
	} {
		_, errOut, rc := execTasks(args...)
		if rc != 2 || errOut == "" {
			t.Fatalf("dot-tasks %v = (stderr=%q, rc=%d), want non-empty/2", args, errOut, rc)
		}
	}
}
