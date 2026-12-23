package skills_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/testkit"
)

const (
	probeCandidateScript = "skills/gcloud/references/cloud-run/templates/probe-candidate.py"
	verifyPrivateScript  = "skills/gcloud/references/cloud-run/templates/verify-private.py"
)

func TestProbeCandidateCLIValidationAndFlagGuards(t *testing.T) {
	t.Parallel()
	// Strict black-box CLI coverage (Decision 2.1): test URL rejection, reserved hosts,
	// mutually exclusive flags, and oversized token rejection without internal DNS/HTTP mocks.
	env := testkit.BaseEnv(t, t.TempDir())
	for _, bad := range []string{
		"http://cand.a.run.app",
		"https://cand.a.run.app/path",
		"https://user@cand.example.com",
		"https://169.254.169.254",
		"https://svc..a.run.app",
		"https://custom.example.com",
		"",
	} {
		res := testkit.RunPythonScript(t, probeCandidateScript, testkit.RunOpts{Env: env, Stdin: "valid-test-token\n"}, "--token-stdin", bad)
		if res.ExitCode == 0 || !strings.Contains(res.Stderr, "Candidate URL") {
			t.Fatalf("bad URL %q should fail with Candidate URL error: %+v", bad, res)
		}
	}
	for _, reserved := range []string{"https://metadata.google.internal", "https://svc.local", "https://box.lan"} {
		res := testkit.RunPythonScript(t, probeCandidateScript, testkit.RunOpts{Env: env, Stdin: "valid-test-token\n"}, "--allow-custom-domain", "--token-stdin", reserved)
		if res.ExitCode == 0 || !strings.Contains(res.Stderr, "Candidate URL") {
			t.Fatalf("reserved URL %q should fail: %+v", reserved, res)
		}
	}
	if r := testkit.RunPythonScript(t, probeCandidateScript, testkit.RunOpts{Env: env}, "--token-stdin", "--impersonate-service-account=sa@example.com", "https://c.a.run.app"); r.ExitCode != 2 {
		t.Fatalf("mutually exclusive flags expected exit 2: %+v", r)
	}
	if r := testkit.RunPythonScript(t, probeCandidateScript, testkit.RunOpts{Env: env, Stdin: "bad token\nwith newline"}, "--token-stdin", "https://cand.a.run.app"); r.ExitCode != 1 || !strings.Contains(strings.ToLower(r.Stderr), "token") {
		t.Fatalf("bad token should fail: %+v", r)
	}
	if r := testkit.RunPythonScript(t, probeCandidateScript, testkit.RunOpts{Env: env, Stdin: strings.Repeat("a", 70000)}, "--token-stdin", "https://cand.a.run.app"); r.ExitCode != 1 {
		t.Fatalf("oversized token should fail: %+v", r)
	}

	// Fake gcloud returning invalid token fails closed before any network connection.
	tmp := t.TempDir()
	testkit.WriteExecutable(t, filepath.Join(tmp, "gcloud"), "#!/bin/sh\necho 'not valid token'\n", 0o755)
	gcloudEnv := testkit.BaseEnv(t, tmp, "PATH="+tmp+string(os.PathListSeparator)+"/usr/bin:/bin")
	if r := testkit.RunPythonScript(t, probeCandidateScript, testkit.RunOpts{Env: gcloudEnv}, "https://candidate---svc-abc123.a.run.app"); r.ExitCode != 1 || !strings.Contains(r.Stderr, "identity token") {
		t.Fatalf("invalid gcloud token should fail: %+v", r)
	}
}

func TestProbeEndpointContentLengthHandling(t *testing.T) {
	t.Parallel()
	py := testkit.RequireNativeBinary(t, "python3")
	script := filepath.Join(testkit.RepoRoot(t), probeCandidateScript)
	code := `
import importlib.util, sys
from pathlib import Path
spec = importlib.util.spec_from_file_location("probe_candidate", sys.argv[1])
mod = importlib.util.module_from_spec(spec)
sys.dont_write_bytecode = True
spec.loader.exec_module(mod)

class FakeResp:
    def __init__(self, body, declared_len):
        self._body = body
        self.length = declared_len
        self.status = 200
    def read(self, n=-1):
        data = self._body if n < 0 else self._body[:n]
        if isinstance(self.length, int):
            self.length = max(0, self.length - len(data))
        return data

class FakeConn:
    def __init__(self, body, declared_len):
        self._resp = FakeResp(body, declared_len)
    def request(self, *a, **kw): pass
    def getresponse(self): return self._resp
    def close(self): pass

# Complete non-empty Content-Length body must pass (regression for pre-read length bug).
assert mod.probe_endpoint("cand.a.run.app", "/health", "tok", connection_factory=lambda *a, **kw: FakeConn(b'{"ok":true}', 11)) == 200
# Truncated Content-Length body must fail closed.
try:
    mod.probe_endpoint("cand.a.run.app", "/health", "tok", connection_factory=lambda *a, **kw: FakeConn(b'{"ok":', 11))
except RuntimeError as exc:
    assert "truncated" in str(exc), exc
else:
    raise AssertionError("expected truncation error")
`
	res := testkit.Run(t, testkit.RunOpts{}, py, "-I", "-c", code, script)
	if res.ExitCode != 0 {
		t.Fatalf("probe_endpoint Content-Length check failed: %+v", res)
	}
}

func TestVerifyPrivateResolveCandidate(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	okPayload := map[string]any{
		"status": map[string]any{
			"url": "https://svc-abc123.a.run.app",
			"traffic": []any{
				map[string]any{
					"tag":          "candidate",
					"revisionName": "svc-00002-xyz",
					"url":          "https://candidate---svc-abc123.a.run.app",
				},
			},
		},
	}
	writeFile(t, tmp, "service.json", mustJSON(t, okPayload))
	res := testkit.RunPythonScript(t, verifyPrivateScript, testkit.RunOpts{}, "--resolve-candidate", "candidate", tmp)
	want := []string{
		"revision=svc-00002-xyz",
		"url=https://candidate---svc-abc123.a.run.app",
		"service_url=https://svc-abc123.a.run.app",
	}
	if res.ExitCode != 0 {
		t.Fatalf("resolve-candidate failed: %+v", res)
	}
	if diff := cmp.Diff(want, splitLines(res.Stdout)); diff != "" {
		t.Fatalf("resolve-candidate output mismatch (-want +got):\n%s", diff)
	}

	longHost := strings.Repeat(strings.Repeat("a", 60)+".", 5) + "run.app"
	for _, tc := range []struct {
		tag     string
		payload map[string]any
	}{
		{"candidate", map[string]any{"status": map[string]any{"url": "https://svc-abc123.a.run.app", "traffic": []any{}}}},
		{"candidate", map[string]any{"status": map[string]any{"url": "https://svc-abc123.a.run.app", "traffic": []any{
			map[string]any{"tag": "candidate", "revisionName": "svc-1", "url": "https://a.run.app"},
			map[string]any{"tag": "candidate", "revisionName": "svc-2", "url": "https://b.run.app"},
		}}}},
		{"candidate", map[string]any{"status": map[string]any{"url": "https://svc-abc123.a.run.app", "traffic": []any{
			map[string]any{"tag": "candidate", "revisionName": "bad_rev", "url": "https://a.run.app"},
		}}}},
		{"candidate", map[string]any{"status": map[string]any{"url": "https://svc-abc123.a.run.app", "traffic": []any{
			map[string]any{"tag": "candidate", "revisionName": "svc-1", "url": "https://evil.example.com"},
		}}}},
		{"", map[string]any{"status": map[string]any{"url": "https://s.a.run.app", "traffic": []any{}}}},
		{"cand", map[string]any{"error": map[string]any{"code": 500}, "status": map[string]any{"url": "https://s.a.run.app", "traffic": []any{}}}},
		{"cand", map[string]any{"kind": "Job", "status": map[string]any{"url": "https://s.a.run.app", "traffic": []any{}}}},
		{"cand", map[string]any{"status": map[string]any{"url": "https://" + longHost, "traffic": []any{
			map[string]any{"tag": "cand", "revisionName": "r-1", "url": "https://c.a.run.app"},
		}}}},
	} {
		writeFile(t, tmp, "service.json", mustJSON(t, tc.payload))
		bad := testkit.RunPythonScript(t, verifyPrivateScript, testkit.RunOpts{}, "--resolve-candidate", tc.tag, tmp)
		if bad.ExitCode == 0 {
			t.Fatalf("expected failure for tag=%q payload=%v", tc.tag, tc.payload)
		}
	}
}

func TestVerifyPrivateHardeningRegressions(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	writeFile(t, tmp, "service-iam.json", `{"bindings": []}`)
	writeFile(t, tmp, "project-iam.json", `{"bindings": []}`)

	writeFile(t, tmp, "service.json", `{"metadata": {"name": "svc"}, "invokerIamDisabled": "false"}`)
	if r := testkit.RunPythonScript(t, verifyPrivateScript, testkit.RunOpts{}, tmp, "svc"); r.ExitCode == 0 {
		t.Fatalf("unknown invokerIamDisabled should fail: %+v", r)
	}
	writeFile(t, tmp, "service.json", `{"metadata": {"name": "other"}}`)
	mismatch := testkit.RunPythonScript(t, verifyPrivateScript, testkit.RunOpts{}, tmp, "svc")
	if mismatch.ExitCode == 0 || !strings.Contains(strings.ToLower(mismatch.Stderr), "name") {
		t.Fatalf("service name mismatch unexpected: %+v", mismatch)
	}
}
