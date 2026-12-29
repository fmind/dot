package misecheck_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/misecheck"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func TestRunAuditFixableUnfixedAndDedupe(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	vulnJSON := `{"vulnerabilities":[
		{"source":{"path":"mise.lock"},"tool":"ruff","version":"0.1.0","id":"GHSA-1","fixed":["0.2.0"]},
		{"source":{"path":"mise.lock"},"tool":"ruff","version":"0.1.0","id":"GHSA-1","fixed":["0.2.0"]},
		{"source":{"path":"mise.lock"},"tool":"jq","version":"1.7.0","id":"GHSA-2","fixed":""}
	]}`
	cleanJSON := `{"vulnerabilities":[]}`

	r := &testkit.FakeRunner{
		Bins: map[string]string{"mise": "/usr/bin/mise"},
		RunFn: func(args []string, opts runner.RunOptions) (runner.CommandResult, error) {
			if slices.Contains(args, "--no-global") && opts.Dir == "/proj" {
				return runner.CommandResult{ReturnCode: 1, Stdout: vulnJSON}, nil
			}
			return runner.CommandResult{ReturnCode: 0, Stdout: cleanJSON}, nil
		},
	}

	var out, errBuf bytes.Buffer
	st := &app.State{Home: home, Runner: r, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errBuf}
	err := misecheck.RunAudit(t.Context(), st, misecheck.AuditOptions{Dirs: []string{"/proj"}, Global: true, AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
	var got misecheck.AuditResult
	if uerr := json.Unmarshal(out.Bytes(), &got); uerr != nil {
		t.Fatalf("unmarshal audit json: %v (%s)", uerr, out.String())
	}
	if got.Passed || len(got.Fixable) != 1 || len(got.Unfixed) != 1 {
		t.Fatalf("unexpected audit result: %+v", got)
	}
	if diff := cmp.Diff([]string{"/proj", "global"}, got.Targets); diff != "" {
		t.Fatalf("targets mismatch (-want +got):\n%s", diff)
	}

	// Quiet JSON omits unfixed warnings.
	out.Reset()
	errBuf.Reset()
	err = misecheck.RunAudit(t.Context(), st, misecheck.AuditOptions{Dirs: []string{"/proj"}, AsJSON: true, Quiet: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1) quiet, got %v", err)
	}
	if uerr := json.Unmarshal(out.Bytes(), &got); uerr != nil {
		t.Fatal(uerr)
	}
	if len(got.Unfixed) != 0 || len(got.Fixable) != 1 {
		t.Fatalf("quiet should drop unfixed advisories: %+v", got)
	}

	// Text failure and clean pass.
	out.Reset()
	errBuf.Reset()
	err = misecheck.RunAudit(t.Context(), st, misecheck.AuditOptions{Dirs: []string{"/proj"}})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 || !strings.Contains(out.String(), "fail:") || !strings.Contains(out.String(), "warn:") {
		t.Fatalf("text fail = (err=%v, stdout=%q, stderr=%q)", err, out.String(), errBuf.String())
	}
	out.Reset()
	errBuf.Reset()
	st.Runner = &testkit.FakeRunner{
		Bins: map[string]string{"mise": "/usr/bin/mise"},
		RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{Stdout: cleanJSON}, nil
		},
	}
	if err := misecheck.RunAudit(t.Context(), st, misecheck.AuditOptions{Dirs: []string{"."}}); err != nil || !strings.Contains(out.String(), "PASS mise audit") {
		t.Fatalf("text pass = (err=%v, stdout=%q)", err, out.String())
	}

	// Unfixed-only text output notes advisory count unless quiet.
	out.Reset()
	errBuf.Reset()
	st.Runner = &testkit.FakeRunner{
		Bins: map[string]string{"mise": "/usr/bin/mise"},
		RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{ReturnCode: 1, Stdout: `{"vulnerabilities":[{"tool":"jq","version":"1.7.0","id":"GHSA-9","fixed":null}]}`}, nil
		},
	}
	if err := misecheck.RunAudit(t.Context(), st, misecheck.AuditOptions{}); err != nil || !strings.Contains(out.String(), "1 unfixed advisory") {
		t.Fatalf("unfixed text = (err=%v, stdout=%q)", err, out.String())
	}

	out.Reset()
	st.Runner = &testkit.FakeRunner{
		Bins: map[string]string{"mise": "/usr/bin/mise"},
		RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{ReturnCode: 1, Stdout: `{"vulnerabilities":[
				{"tool":"jq","version":"1.7.0","id":"GHSA-9","fixed":null},
				{"tool":"yq","version":"4.0.0","id":"GHSA-10","fixed":null}
			]}`}, nil
		},
	}
	if err := misecheck.RunAudit(t.Context(), st, misecheck.AuditOptions{}); err != nil || !strings.Contains(out.String(), "2 unfixed advisories") {
		t.Fatalf("multiple unfixed text = (err=%v, stdout=%q)", err, out.String())
	}
}

func TestParseAuditOutputErrors(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		res  runner.CommandResult
	}{
		{"bad_exit", runner.CommandResult{ReturnCode: 2, Stderr: "boom"}},
		{"bad_exit_stdout", runner.CommandResult{ReturnCode: 2, Stdout: "out"}},
		{"invalid_json", runner.CommandResult{ReturnCode: 0, Stdout: "{bad"}},
		{"invalid_json_with_stderr", runner.CommandResult{ReturnCode: 1, Stdout: "{bad", Stderr: "err"}},
		{"missing_list", runner.CommandResult{ReturnCode: 0, Stdout: "{}"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := misecheck.ParseAuditOutput("proj", tc.res); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func TestRunAuditRelativeSourcePathScopedPerDir(t *testing.T) {
	t.Parallel()
	vulnJSON := `{"vulnerabilities":[{"source":{"path":"mise.lock"},"tool":"ruff","version":"0.1.0","id":"GHSA-1","fixed":["0.2.0"]}]}`
	r := &testkit.FakeRunner{
		Bins: map[string]string{"mise": "/usr/bin/mise"},
		RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{ReturnCode: 1, Stdout: vulnJSON}, nil
		},
	}
	res, err := misecheck.RunAuditTargets(t.Context(), r, []misecheck.AuditTarget{
		{Label: "app-a", Dir: "/tmp/app-a", Cmd: []string{"mise", "audit", "--json"}},
		{Label: "app-b", Dir: "/tmp/app-b", Cmd: []string{"mise", "audit", "--json"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Fixable) != 2 {
		t.Fatalf("expected 2 distinct findings across dirs, got %+v", res.Fixable)
	}
}
