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
	verifyPrivateJQ      = "skills/gcloud/references/cloud-run/templates/verify-private.jq"
)

func runVerifyPrivateJQ(tb testing.TB, args ...string) testkit.Result {
	tb.Helper()
	jqBin := testkit.RequireNativeBinary(tb, "jq")
	script := filepath.Join(testkit.RepoRoot(tb), verifyPrivateJQ)
	fullArgs := append([]string{"-ern", "-f", script}, args...)
	return testkit.Run(tb, testkit.RunOpts{Env: testkit.BaseEnv(tb, tb.TempDir(), "PATH=/usr/bin:/bin")}, jqBin, fullArgs...)
}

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

func TestProbeCandidateCustomDomainSSRFPinning(t *testing.T) {
	t.Parallel()
	py := testkit.RequireNativeBinary(t, "python3")
	script := filepath.Join(testkit.RepoRoot(t), probeCandidateScript)
	code := `
import importlib.util, socket, ssl, sys
spec = importlib.util.spec_from_file_location("probe_candidate", sys.argv[1])
mod = importlib.util.module_from_spec(spec)
sys.dont_write_bytecode = True
spec.loader.exec_module(mod)

bad_cases = [
    ["0.0.0.1"],
    ["fe80::1%eth0"],
    ["2606:4700:4700::1111%eth0"],
    ["64:ff9b::169.254.169.254"],
    ["64:ff9b:1::1"],
    ["fec0::1"],
    ["100.64.0.1"],
    ["2002:a9fe:a9fe::1"],
    ["2001:0:4136:e378::1"],
    ["::ffff:0.0.0.1"],
    ["::ffff:0:127.0.0.1"],
    ["::ffff:169.254.169.254"],
    ["127.0.0.1"],
    ["93.184.216.34", "10.0.0.1"],
]
orig_getaddrinfo = socket.getaddrinfo
orig_create_conn = socket.create_connection
orig_ssl_ctx = ssl.create_default_context

for ips in bad_cases:
    socket.getaddrinfo = lambda h, p, type=0, _ips=ips: [
        (socket.AF_INET6 if ":" in ip else socket.AF_INET, socket.SOCK_STREAM, 6, "", (ip, p)) for ip in _ips
    ]
    try:
        mod._validate_global_addresses("api.example.com")
    except ValueError:
        pass
    else:
        raise AssertionError(f"expected rejection for {ips}")

resolve_calls = 0
def fake_getaddrinfo(host, port, type=0):
    global resolve_calls
    resolve_calls += 1
    ip = "93.184.216.34" if resolve_calls == 1 else "169.254.169.254"
    return [(socket.AF_INET, socket.SOCK_STREAM, 6, "", (ip, port))]

dialed = []
wrapped = []
statuses = iter([401, 403, 200, 200])

class FakeRawSock:
    def close(self): pass

class FakeTLSSock:
    def makefile(self, mode="r"):
        import io
        st = next(statuses)
        return io.BytesIO(f"HTTP/1.1 {st} OK\r\nContent-Length: 2\r\n\r\n{{}}".encode())
    def sendall(self, data): pass
    def close(self): pass

class FakeCtx:
    def __init__(self):
        self.minimum_version = None
    def wrap_socket(self, sock, server_hostname=None):
        wrapped.append((server_hostname, self.minimum_version))
        return FakeTLSSock()

def fake_create_conn(addr, timeout=None, source_address=None):
    dialed.append(addr)
    return FakeRawSock()

socket.getaddrinfo = fake_getaddrinfo
socket.create_connection = fake_create_conn
ssl.create_default_context = FakeCtx
try:
    mod.probe_candidate("https://api.example.com", token="tok", check_unauth=True, allow_custom_domain=True)
finally:
    socket.getaddrinfo = orig_getaddrinfo
    socket.create_connection = orig_create_conn
    ssl.create_default_context = orig_ssl_ctx

assert resolve_calls == 1, f"expected 1 DNS resolution, got {resolve_calls}"
assert len(dialed) == 4 and all(addr == ("93.184.216.34", 443) for addr in dialed), f"unexpected dialed addrs: {dialed}"
assert len(wrapped) == 4 and all(h == "api.example.com" and v >= ssl.TLSVersion.TLSv1_2 for h, v in wrapped), f"unexpected TLS wrap: {wrapped}"
`
	res := testkit.Run(t, testkit.RunOpts{}, py, "-I", "-c", code, script)
	if res.ExitCode != 0 {
		t.Fatalf("custom domain SSRF pinning check failed: %+v", res)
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
	svcPath := writeFile(t, tmp, "service.json", mustJSON(t, okPayload))
	res := runVerifyPrivateJQ(t, "--arg", "mode", "resolve", "--arg", "tag", "candidate", "--slurpfile", "svc", svcPath)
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

	if badMode := runVerifyPrivateJQ(t, "--arg", "mode", "invalid", "--slurpfile", "svc", svcPath); badMode.ExitCode == 0 || !strings.Contains(badMode.Stderr, "mode") {
		t.Fatalf("expected invalid mode failure, got %+v", badMode)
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
			map[string]any{"tag": "candidate", "revisionName": "svc-1\n", "url": "https://a.run.app"},
		}}}},
		{"candidate", map[string]any{"status": map[string]any{"url": "https://svc-abc123.a.run.app", "traffic": []any{
			map[string]any{"tag": "candidate", "revisionName": "svc-1", "url": "https://a.run.app\n"},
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
		bad := runVerifyPrivateJQ(t, "--arg", "mode", "resolve", "--arg", "tag", tc.tag, "--slurpfile", "svc", svcPath)
		if bad.ExitCode == 0 {
			t.Fatalf("expected failure for tag=%q payload=%v", tc.tag, tc.payload)
		}
	}
}

func TestVerifyPrivateHardeningRegressions(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	svcIAMPath := writeFile(t, tmp, "service-iam.json", `{"bindings": []}`)
	projIAMPath := writeFile(t, tmp, "project-iam.json", `{"bindings": []}`)

	svcPath := writeFile(t, tmp, "service.json", `{"metadata": {"name": "svc"}, "invokerIamDisabled": "false"}`)
	if r := runVerifyPrivateJQ(t, "--arg", "mode", "verify", "--arg", "service", "svc", "--slurpfile", "svc", svcPath, "--slurpfile", "svc_iam", svcIAMPath, "--slurpfile", "proj_iam", projIAMPath); r.ExitCode == 0 {
		t.Fatalf("unknown invokerIamDisabled should fail: %+v", r)
	}
	writeFile(t, tmp, "service.json", `{"metadata": {"name": "other"}}`)
	mismatch := runVerifyPrivateJQ(t, "--arg", "mode", "verify", "--arg", "service", "svc", "--slurpfile", "svc", svcPath, "--slurpfile", "svc_iam", svcIAMPath, "--slurpfile", "proj_iam", projIAMPath)
	if mismatch.ExitCode == 0 || !strings.Contains(strings.ToLower(mismatch.Stderr), "name") {
		t.Fatalf("service name mismatch unexpected: %+v", mismatch)
	}

	problems := []string{
		"none", "implicit-default", "etag-only-empty-policy", "disabled", "v2-disabled",
		"unknown-setting", "wrong-service", "service-public", "project-public",
		"empty-policy-object", "malformed-policy", "conditional-custom-role", "error-policy",
	}
	for _, problem := range problems {
		t.Run(problem, func(t *testing.T) {
			t.Parallel()
			caseDir := t.TempDir()
			meta := map[string]any{
				"name":        "fixture",
				"annotations": map[string]any{"run.googleapis.com/invoker-iam-disabled": "false"},
			}
			service := map[string]any{"metadata": meta}
			policies := map[string]any{
				"service": map[string]any{"bindings": []any{}},
				"project": map[string]any{"bindings": []any{}},
			}
			switch problem {
			case "implicit-default":
				delete(meta, "annotations")
			case "etag-only-empty-policy":
				policies["service"] = map[string]any{"etag": "ACAB"}
			case "v2-disabled":
				service["invokerIamDisabled"] = true
			case "disabled":
				meta["annotations"] = map[string]any{"run.googleapis.com/invoker-iam-disabled": "true"}
			case "unknown-setting":
				meta["annotations"] = map[string]any{"run.googleapis.com/invoker-iam-disabled": "unknown"}
			case "wrong-service":
				meta["name"] = "other"
			case "service-public", "project-public", "conditional-custom-role":
				role := "roles/run.invoker"
				if problem == "conditional-custom-role" {
					role = "projects/fixture/roles/customInvoker"
				}
				member := "allUsers"
				key := "service"
				if problem == "project-public" {
					member = "allAuthenticatedUsers"
					key = "project"
				}
				policies[key] = map[string]any{
					"bindings": []any{
						map[string]any{
							"role":      role,
							"members":   []string{member},
							"condition": map[string]any{"expression": "false"},
						},
					},
				}
			case "empty-policy-object":
				policies["service"] = map[string]any{}
			case "malformed-policy":
				policies["service"] = map[string]any{"bindings": "unknown"}
			case "error-policy":
				policies["project"] = map[string]any{"error": map[string]any{"code": 403}, "bindings": []any{}}
			}
			cSvc := writeFile(t, caseDir, "service.json", mustJSON(t, service))
			cSvcIAM := writeFile(t, caseDir, "service-iam.json", mustJSON(t, policies["service"]))
			cProjIAM := writeFile(t, caseDir, "project-iam.json", mustJSON(t, policies["project"]))

			r := runVerifyPrivateJQ(t, "--arg", "mode", "verify", "--arg", "service", "fixture", "--slurpfile", "svc", cSvc, "--slurpfile", "svc_iam", cSvcIAM, "--slurpfile", "proj_iam", cProjIAM)
			wantOK := problem == "none" || problem == "implicit-default" || problem == "etag-only-empty-policy"
			if (r.ExitCode == 0) != wantOK {
				t.Fatalf("problem=%s exit=%d wantOK=%v stdout=%q stderr=%q", problem, r.ExitCode, wantOK, r.Stdout, r.Stderr)
			}
		})
	}
}
