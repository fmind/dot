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
	probeCandidateScript = "skills/gcloud/references/cloud-run/templates/probe-candidate.sh"
	verifyPrivateJQ      = "skills/gcloud/references/cloud-run/templates/verify-private.jq"
)

func runProbeCandidateSh(tb testing.TB, env []string, stdin string, args ...string) testkit.Result {
	tb.Helper()
	script := filepath.Join(testkit.RepoRoot(tb), probeCandidateScript)
	fullArgs := append([]string{script}, args...)
	return testkit.Run(tb, testkit.RunOpts{Env: env, Stdin: stdin}, "bash", fullArgs...)
}

func runVerifyPrivateJQ(tb testing.TB, args ...string) testkit.Result {
	tb.Helper()
	jqBin := testkit.RequireNativeBinary(tb, "jq")
	script := filepath.Join(testkit.RepoRoot(tb), verifyPrivateJQ)
	fullArgs := append([]string{"-ern", "-f", script}, args...)
	return testkit.Run(tb, testkit.RunOpts{Env: testkit.BaseEnv(tb, tb.TempDir(), "PATH=/usr/bin:/bin")}, jqBin, fullArgs...)
}

func TestProbeCandidateCLIValidationAndProxyGuards(t *testing.T) {
	t.Parallel()
	env := testkit.BaseEnv(t, t.TempDir())
	for _, bad := range []string{
		"http://cand.a.run.app",
		"https://cand.a.run.app/path",
		"https://cand.a.run.app:8443",
		"https://user" + "@" + "cand.a.run.app",
		"https://169.254.169.254",
		"https://svc..a.run.app",
		"https://custom.example.com",
		"",
	} {
		res := runProbeCandidateSh(t, env, "valid-test-token\n", "--token-stdin", bad)
		if res.ExitCode == 0 {
			t.Fatalf("bad URL %q should fail: %+v", bad, res)
		}
	}

	if r := runProbeCandidateSh(t, env, "", "--token-stdin", "--impersonate-service-account=sa@example.com", "https://c.a.run.app"); r.ExitCode != 2 {
		t.Fatalf("mutually exclusive flags expected exit 2: %+v", r)
	}
	if r := runProbeCandidateSh(t, env, "bad token\nwith newline", "--token-stdin", "https://cand.a.run.app"); r.ExitCode != 1 || !strings.Contains(strings.ToLower(r.Stderr), "token") {
		t.Fatalf("bad token should fail: %+v", r)
	}
	if r := runProbeCandidateSh(t, env, strings.Repeat("a", 70000), "--token-stdin", "https://cand.a.run.app"); r.ExitCode != 1 {
		t.Fatalf("oversized token should fail: %+v", r)
	}

	// HTTPS_PROXY is rejected; benign NO_PROXY is permitted.
	proxyEnv := testkit.EnvWith(env, "HTTPS_PROXY=http://127.0.0.1:8080")
	if r := runProbeCandidateSh(t, proxyEnv, "valid-tok", "--token-stdin", "https://cand.a.run.app"); r.ExitCode != 1 || !strings.Contains(r.Stderr, "proxy") {
		t.Fatalf("HTTPS_PROXY should fail: %+v", r)
	}

	// Fake curl verifies token arrives via stdin config (never argv), benign NO_PROXY passes,
	// and unauth 401/403 + auth 200 succeed on /health and /ready.
	tmp := t.TempDir()
	argvLog := filepath.Join(tmp, "curl-argv.log")
	cfgLog := filepath.Join(tmp, "curl-cfg.log")
	fakeCurl := `#!/usr/bin/env bash
printf '%s\n' "$@" >> "$ARGV_LOG"
cfg="$(cat)"
printf '%s\n---\n' "$cfg" >> "$CFG_LOG"
if printf '%s' "$cfg" | grep -q 'Authorization: Bearer secret-id-tok'; then
  printf '200'
else
  printf '403'
fi
`
	testkit.WriteExecutable(t, filepath.Join(tmp, "curl"), fakeCurl, 0o700)
	okEnv := testkit.BaseEnv(t, tmp,
		"PATH="+tmp+string(os.PathListSeparator)+"/usr/bin:/bin",
		"NO_PROXY=localhost,127.0.0.1",
		"ARGV_LOG="+argvLog,
		"CFG_LOG="+cfgLog,
	)
	res := runProbeCandidateSh(t, okEnv, "secret-id-tok", "--check-unauth", "--audience", "https://svc-abc.a.run.app", "--token-stdin", "https://cand---svc-abc.a.run.app")
	if res.ExitCode != 0 {
		t.Fatalf("valid probe with NO_PROXY failed: %+v", res)
	}
	argvData, _ := os.ReadFile(argvLog)
	if strings.Contains(string(argvData), "secret-id-tok") {
		t.Fatalf("token leaked into curl argv: %s", string(argvData))
	}
	cfgData, _ := os.ReadFile(cfgLog)
	if strings.Count(string(cfgData), "Authorization: Bearer secret-id-tok") != 2 {
		t.Fatalf("expected 2 authenticated curl probes, got:\n%s", string(cfgData))
	}

	// Fake gcloud returning invalid token fails closed before calling curl.
	testkit.WriteExecutable(t, filepath.Join(tmp, "gcloud"), "#!/bin/sh\necho 'not valid token'\n", 0o755)
	if r := runProbeCandidateSh(t, okEnv, "", "https://candidate---svc-abc123.a.run.app"); r.ExitCode != 1 || !strings.Contains(r.Stderr, "token") {
		t.Fatalf("invalid gcloud token should fail: %+v", r)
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
