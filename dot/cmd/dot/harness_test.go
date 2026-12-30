package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestHarnessCLIUsageAndHelp(t *testing.T) {
	t.Parallel()
	run := func(args ...string) (outStr, errStr string, code int) {
		var stdout, stderr bytes.Buffer
		rc := runCLI(append([]string{"dot"}, args...), strings.NewReader(""), &stdout, &stderr)
		return stdout.String(), stderr.String(), rc
	}

	out, errStr, rc := run("harness", "--help")
	if rc != 0 || errStr != "" || !strings.Contains(out, "TOOL [ARGS...]") {
		t.Fatalf("harness --help = (%q, %q, %d)", out, errStr, rc)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"harness"}, "usage: dot harness"},
		{[]string{"harness", "--"}, "usage: dot harness"},
		{[]string{"harness", "--bad"}, "unknown flag"},
	} {
		out, errStr, rc := run(tc.args...)
		if rc != 2 || out != "" || !strings.Contains(errStr, tc.want) {
			t.Fatalf("dot %v = (%q, %q, %d), want exit 2 containing %q", tc.args, out, errStr, rc, tc.want)
		}
	}

	out, errStr, rc = run("harness", "--", "no-such-dot-harness-binary-xyz")
	if rc != 127 || out != "" || !strings.Contains(errStr, "command not found") {
		t.Fatalf("missing binary = (%q, %q, %d), want exit 127", out, errStr, rc)
	}
}
