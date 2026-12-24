package skills_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/testkit"
)

const (
	goProbeCandidateScript = "skills/gcloud/references/cloud-run/templates/probe-candidate/main.go"
	goVerifyPrivateScript  = "skills/gcloud/references/cloud-run/templates/verify-private/main.go"
	goCloudRunWorkflow     = "skills/gcloud/references/cloud-run/templates/deploy-go.yml"
)

func cloudRunGoWorkflowSteps(tb testing.TB) []map[string]any {
	tb.Helper()
	wf := readYAMLMap(tb, filepath.Join(testkit.RepoRoot(tb), goCloudRunWorkflow))
	jobs, _ := wf["jobs"].(map[string]any)
	job, _ := jobs["deploy-cloud-run"].(map[string]any)
	rawSteps, _ := job["steps"].([]any)
	out := make([]map[string]any, 0, len(rawSteps))
	for _, s := range rawSteps {
		if m, ok := s.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func buildGoHelper(tb testing.TB, relPath, binName string) string {
	tb.Helper()
	root := testkit.RepoRoot(tb)
	goBin := testkit.RequireNativeBinary(tb, "go")
	workDir := tb.TempDir()
	cacheDir := tb.TempDir()

	writeFile(tb, workDir, "go.mod", "module example.com/helper\n\ngo 1.27\n")
	copyFile(tb, filepath.Join(root, relPath), filepath.Join(workDir, filepath.Base(relPath)))
	outBin := filepath.Join(workDir, binName)
	env := testkit.EnvWith(
		testkit.BaseEnv(tb, workDir, "PATH="+filepath.Dir(goBin)+":/usr/bin:/bin", "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local"),
		goToolCacheEnv(tb, cacheDir)...,
	)
	res := testkit.Run(tb, testkit.RunOpts{Dir: workDir, Env: env, Timeout: 60 * time.Second}, goBin, "build", "-o", outBin, ".")
	if res.ExitCode != 0 {
		tb.Fatalf("offline go build %s failed (%d):\n%s\n%s", relPath, res.ExitCode, res.Stdout, res.Stderr)
	}
	return outBin
}

func TestGoCloudRunHelpersCompileAndLintOffline(t *testing.T) {
	t.Parallel()
	testkit.AcquireHeavy(t)
	root := testkit.RepoRoot(t)
	goBin := testkit.RequireNativeBinary(t, "go")
	gciBin := testkit.RequireNativeBinary(t, "golangci-lint")
	lintCfg := filepath.Join(root, "skills/go/references/foundation/templates/golangci.yml")

	// Copy both helpers into one consumer module under .github/scripts/<name>/main.go to catch package main collisions.
	workDir := t.TempDir()
	cacheDir := t.TempDir()
	writeFile(t, workDir, "go.mod", "module example.com/helper\n\ngo 1.27\n")
	copyFile(t, filepath.Join(root, goVerifyPrivateScript), filepath.Join(workDir, ".github/scripts/verify-private/main.go"))
	copyFile(t, filepath.Join(root, goProbeCandidateScript), filepath.Join(workDir, ".github/scripts/probe-candidate/main.go"))
	copyFile(t, lintCfg, filepath.Join(workDir, ".golangci.yml"))

	env := testkit.EnvWith(
		testkit.BaseEnv(t, workDir, "PATH="+strings.Join([]string{filepath.Dir(gciBin), filepath.Dir(goBin), "/usr/bin:/bin"}, string(os.PathListSeparator)), "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local"),
		goToolCacheEnv(t, cacheDir)...,
	)
	if res := testkit.Run(t, testkit.RunOpts{Dir: workDir, Env: env, Timeout: 60 * time.Second}, goBin, "vet", "./.github/scripts/..."); res.ExitCode != 0 {
		t.Fatalf("go vet failed (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
	}
	if res := testkit.Run(t, testkit.RunOpts{Dir: workDir, Env: env, Timeout: 60 * time.Second}, goBin, "build", "./.github/scripts/..."); res.ExitCode != 0 {
		t.Fatalf("go build failed (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
	}
	if res := testkit.Run(t, testkit.RunOpts{Dir: workDir, Env: env, Timeout: 120 * time.Second}, gciBin, "run", "./.github/scripts/..."); res.ExitCode != 0 {
		t.Fatalf("golangci-lint run failed (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
	}
}

func TestGoVerifyPrivateResolveCandidateAndHardening(t *testing.T) {
	t.Parallel()
	bin := buildGoHelper(t, goVerifyPrivateScript, "verify_private")
	env := testkit.BaseEnv(t, t.TempDir(), "PATH=/usr/bin:/bin")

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
	res := testkit.Run(t, testkit.RunOpts{Env: env}, bin, "--resolve-candidate", "candidate", tmp)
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
		bad := testkit.Run(t, testkit.RunOpts{Env: env}, bin, "--resolve-candidate", tc.tag, tmp)
		if bad.ExitCode == 0 {
			t.Fatalf("expected failure for tag=%q payload=%v", tc.tag, tc.payload)
		}
	}

	writeFile(t, tmp, "service-iam.json", `{"bindings": []}`)
	writeFile(t, tmp, "project-iam.json", `{"bindings": []}`)

	writeFile(t, tmp, "service.json", `{"metadata": {"name": "svc"}, "invokerIamDisabled": "false"}`)
	if r := testkit.Run(t, testkit.RunOpts{Env: env}, bin, tmp, "svc"); r.ExitCode == 0 {
		t.Fatalf("non-bool invokerIamDisabled should fail: %+v", r)
	}
	writeFile(t, tmp, "service.json", `{"metadata": {"name": "other"}}`)
	mismatch := testkit.Run(t, testkit.RunOpts{Env: env}, bin, tmp, "svc")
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
			writeFile(t, caseDir, "service.json", mustJSON(t, service))
			writeFile(t, caseDir, "service-iam.json", mustJSON(t, policies["service"]))
			writeFile(t, caseDir, "project-iam.json", mustJSON(t, policies["project"]))

			r := testkit.Run(t, testkit.RunOpts{Env: env}, bin, caseDir, "fixture")
			wantOK := problem == "none" || problem == "implicit-default" || problem == "etag-only-empty-policy"
			if (r.ExitCode == 0) != wantOK {
				t.Fatalf("problem=%s exit=%d wantOK=%v stdout=%q stderr=%q", problem, r.ExitCode, wantOK, r.Stdout, r.Stderr)
			}
		})
	}
}

func TestGoProbeCandidateCLIAndSSRFPinning(t *testing.T) {
	t.Parallel()
	bin := buildGoHelper(t, goProbeCandidateScript, "probe_candidate")
	env := testkit.BaseEnv(t, t.TempDir(), "PATH=/usr/bin:/bin")

	for _, bad := range []string{
		"http://cand.a.run.app",
		"https://cand.a.run.app/path",
		"https://user@cand.example.com",
		"https://169.254.169.254",
		"https://svc..a.run.app",
		"https://custom.example.com",
		"",
	} {
		res := testkit.Run(t, testkit.RunOpts{Env: env, Stdin: "valid-test-token\n"}, bin, "--token-stdin", bad)
		if res.ExitCode == 0 || !strings.Contains(res.Stderr, "Candidate URL") {
			t.Fatalf("bad URL %q should fail with Candidate URL error: %+v", bad, res)
		}
	}
	for _, reserved := range []string{"https://metadata.google.internal", "https://svc.local", "https://box.lan"} {
		res := testkit.Run(t, testkit.RunOpts{Env: env, Stdin: "valid-test-token\n"}, bin, "--allow-custom-domain", "--token-stdin", reserved)
		if res.ExitCode == 0 || !strings.Contains(res.Stderr, "Candidate URL") {
			t.Fatalf("reserved URL %q should fail: %+v", reserved, res)
		}
	}
	if r := testkit.Run(t, testkit.RunOpts{Env: env}, bin, "--token-stdin", "--impersonate-service-account=sa@example.com", "https://c.a.run.app"); r.ExitCode != 2 {
		t.Fatalf("mutually exclusive flags expected exit 2: %+v", r)
	}
	if r := testkit.Run(t, testkit.RunOpts{Env: env, Stdin: "bad token\nwith newline"}, bin, "--token-stdin", "https://cand.a.run.app"); r.ExitCode != 1 || !strings.Contains(strings.ToLower(r.Stderr), "token") {
		t.Fatalf("bad token should fail: %+v", r)
	}
	if r := testkit.Run(t, testkit.RunOpts{Env: env, Stdin: strings.Repeat("a", 70000)}, bin, "--token-stdin", "https://cand.a.run.app"); r.ExitCode != 1 {
		t.Fatalf("oversized token should fail: %+v", r)
	}
	proxyEnv := testkit.EnvWith(env, "HTTPS_PROXY=http://127.0.0.1:9999")
	if r := testkit.Run(t, testkit.RunOpts{Env: proxyEnv, Stdin: "valid-test-token\n"}, bin, "--token-stdin", "https://cand.a.run.app"); r.ExitCode != 1 || !strings.Contains(strings.ToLower(r.Stderr), "proxy") {
		t.Fatalf("HTTPS_PROXY should fail closed: %+v", r)
	}

	tmp := t.TempDir()
	testkit.WriteExecutable(t, filepath.Join(tmp, "gcloud"), "#!/bin/sh\necho 'not valid token'\n", 0o755)
	gcloudEnv := testkit.BaseEnv(t, tmp, "PATH="+tmp+string(os.PathListSeparator)+"/usr/bin:/bin")
	if r := testkit.Run(t, testkit.RunOpts{Env: gcloudEnv}, bin, "https://candidate---svc-abc123.a.run.app"); r.ExitCode != 1 || !strings.Contains(r.Stderr, "identity token") {
		t.Fatalf("invalid gcloud token should fail: %+v", r)
	}

	// Run in-package unit harness covering IP validation, DNS pinning, TLS SNI/version, redirect refusal, and response bounds.
	root := testkit.RepoRoot(t)
	goBin := testkit.RequireNativeBinary(t, "go")
	harnessDir := t.TempDir()
	cacheDir := t.TempDir()
	writeFile(t, harnessDir, "go.mod", "module example.com/probeharness\n\ngo 1.27\n")
	copyFile(t, filepath.Join(root, goProbeCandidateScript), filepath.Join(harnessDir, "probe_candidate.go"))
	writeFile(t, harnessDir, "probe_harness_test.go", `package main

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
)

func TestValidatePublicIPCases(t *testing.T) {
	t.Parallel()
	bad := []string{
		"0.0.0.1",
		"fe80::1%eth0",
		"2606:4700:4700::1111%eth0",
		"64:ff9b::169.254.169.254",
		"64:ff9b:1::1",
		"fec0::1",
		"100.64.0.1",
		"2002:a9fe:a9fe::1",
		"2001:0:4136:e378::1",
		"::ffff:0.0.0.1",
		"::ffff:0:127.0.0.1",
		"::ffff:169.254.169.254",
		"127.0.0.1",
		"10.0.0.1",
	}
	for _, raw := range bad {
		if _, err := validatePublicIP(raw); err == nil {
			t.Errorf("validatePublicIP(%q) succeeded, want error", raw)
		}
	}
	for _, good := range []string{"93.184.216.34", "2606:4700:4700::1111"} {
		if _, err := validatePublicIP(good); err != nil {
			t.Errorf("validatePublicIP(%q) unexpected error: %v", good, err)
		}
	}
}

func TestValidateGlobalAddressesRejectsMixedList(t *testing.T) {
	t.Parallel()
	lookup := func(_ context.Context, _ string) ([]netip.Addr, error) {
		return []netip.Addr{
			netip.MustParseAddr("93.184.216.34"),
			netip.MustParseAddr("10.0.0.1"),
		}, nil
	}
	if _, err := resolveGlobalAddresses(t.Context(), "api.example.com", lookup); err == nil {
		t.Fatal("expected rejection when DNS returns mixed public and private IPs")
	}
}

func TestProbeCandidatePinningRedirectsAndBounds(t *testing.T) {
	t.Parallel()
	var reqCount atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := reqCount.Add(1)
		if r.Header.Get("Authorization") == "" && n <= 2 {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte("{}"))
			return
		}
		if r.URL.Path == "/health" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`+"`"+`{"ok":true}`+"`"+`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("{}"))
	}))
	defer srv.Close()

	srvAddr := srv.Listener.Addr().String()
	var resolveCalls atomic.Int32
	var dialedAddrs []string
	var seenSNI []string
	var seenMinTLS []uint16

	deps := probeDeps{
		lookup: func(_ context.Context, _ string) ([]netip.Addr, error) {
			if resolveCalls.Add(1) == 1 {
				return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
			}
			return []netip.Addr{netip.MustParseAddr("169.254.169.254")}, nil
		},
		dialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			dialedAddrs = append(dialedAddrs, addr)
			var d net.Dialer
			return d.DialContext(ctx, network, srvAddr)
		},
		baseTLS: func(host string) *tls.Config {
			cfg := srv.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
			cfg.MinVersion = tls.VersionTLS12
			cfg.ServerName = host
			cfg.InsecureSkipVerify = true
			seenSNI = append(seenSNI, cfg.ServerName)
			seenMinTLS = append(seenMinTLS, cfg.MinVersion)
			return cfg
		},
		fetchToken: func(_ context.Context, _ string) (string, error) {
			return "", errors.New("unexpected token fetch")
		},
		hasProxy: func() bool { return false },
	}
	err := probeCandidateWithDeps(t.Context(), "https://api.example.com", probeConfig{
		token:             "tok",
		checkUnauth:       true,
		allowCustomDomain: true,
	}, deps)
	if err != nil {
		t.Fatalf("probeCandidateWithDeps failed: %v", err)
	}
	if resolveCalls.Load() != 1 {
		t.Fatalf("resolveCalls = %d, want 1", resolveCalls.Load())
	}
	if len(dialedAddrs) != 4 {
		t.Fatalf("dialedAddrs len = %d, want 4 (%v)", len(dialedAddrs), dialedAddrs)
	}
	for _, a := range dialedAddrs {
		if a != "93.184.216.34:443" {
			t.Fatalf("dialed %q, want 93.184.216.34:443", a)
		}
	}
	for i := range seenSNI {
		if seenSNI[i] != "api.example.com" || seenMinTLS[i] < tls.VersionTLS12 {
			t.Fatalf("bad TLS config[%d]: sni=%q min=%x", i, seenSNI[i], seenMinTLS[i])
		}
	}

	// Redirect must not be followed (302 fails auth check).
	publicLookup := func(_ context.Context, _ string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
	}
	redirSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/other", http.StatusFound)
	}))
	defer redirSrv.Close()
	redirDeps := deps
	redirDeps.lookup = publicLookup
	redirDeps.dialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, network, redirSrv.Listener.Addr().String())
	}
	redirDeps.baseTLS = func(host string) *tls.Config {
		cfg := redirSrv.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
		cfg.ServerName = host
		cfg.InsecureSkipVerify = true
		return cfg
	}
	if err := probeCandidateWithDeps(t.Context(), "https://api.example.com", probeConfig{token: "tok", allowCustomDomain: true}, redirDeps); err == nil || !strings.Contains(err.Error(), "302") {
		t.Fatalf("expected HTTP 302 redirect failure, got %v", err)
	}

	// Oversized response body (> 65536 bytes) must fail closed.
	bigSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", maxResponseBytes+10)))
	}))
	defer bigSrv.Close()
	bigDeps := deps
	bigDeps.lookup = publicLookup
	bigDeps.dialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, network, bigSrv.Listener.Addr().String())
	}
	bigDeps.baseTLS = func(host string) *tls.Config {
		cfg := bigSrv.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
		cfg.ServerName = host
		cfg.InsecureSkipVerify = true
		return cfg
	}
	if err := probeCandidateWithDeps(t.Context(), "https://api.example.com", probeConfig{token: "tok", allowCustomDomain: true}, bigDeps); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("expected oversized response error, got %v", err)
	}

	// Truncated Content-Length body must fail closed.
	truncSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hj, ok := w.(http.Hijacker)
		if !ok {
			t.Error("response writer missing Hijacker")
			return
		}
		conn, buf, err := hj.Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_, _ = buf.WriteString("HTTP/1.1 200 OK\r\nContent-Length: 50\r\nConnection: close\r\n\r\nshort")
		_ = buf.Flush()
		_ = conn.Close()
	}))
	defer truncSrv.Close()
	truncDeps := deps
	truncDeps.lookup = publicLookup
	truncDeps.dialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, network, truncSrv.Listener.Addr().String())
	}
	truncDeps.baseTLS = func(host string) *tls.Config {
		cfg := truncSrv.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
		cfg.ServerName = host
		cfg.InsecureSkipVerify = true
		return cfg
	}
	if err := probeCandidateWithDeps(t.Context(), "https://api.example.com", probeConfig{token: "tok", allowCustomDomain: true}, truncDeps); err == nil || (!strings.Contains(err.Error(), "truncated") && !strings.Contains(err.Error(), "read failed")) {
		t.Fatalf("expected truncated Content-Length response error, got %v", err)
	}
}

func TestRunCanceledContextReturns130(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var out, errBuf strings.Builder
	code := run(ctx, []string{"--token-stdin", "https://cand.a.run.app"}, strings.NewReader("valid-token\n"), &out, &errBuf)
	if code != 130 {
		t.Fatalf("canceled run returned %d, want 130 (stderr=%q)", code, errBuf.String())
	}
}
`)
	harnessEnv := testkit.EnvWith(
		testkit.BaseEnv(t, harnessDir, "PATH="+filepath.Dir(goBin)+":/usr/bin:/bin", "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local"),
		goToolCacheEnv(t, cacheDir)...,
	)
	if res := testkit.Run(t, testkit.RunOpts{Dir: harnessDir, Env: harnessEnv, Timeout: 60 * time.Second}, goBin, "test", "-race", "-count=1", "./..."); res.ExitCode != 0 {
		t.Fatalf("probe_candidate harness tests failed (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
	}
}

func TestCloudRunGoWorkflowContract(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	rawBytes, err := os.ReadFile(filepath.Join(root, goCloudRunWorkflow))
	if err != nil {
		t.Fatalf("read %s: %v", goCloudRunWorkflow, err)
	}
	raw := string(rawBytes)
	if strings.Contains(raw, "python3") {
		t.Fatalf("%s must not invoke python3", goCloudRunWorkflow)
	}

	steps := cloudRunGoWorkflowSteps(t)
	setupIdx, pushIdx, firstUseIdx := -1, -1, -1
	attestSBOMIdx, attestProvIdx, deployIdx, verifyIdx, resolveIdx, probeIdx := -1, -1, -1, -1, -1, -1
	toolRe := regexp.MustCompile(`\b(?:cosign|trivy)\b`)
	var sbomStep map[string]any
	for i, s := range steps {
		uses, _ := s["uses"].(string)
		run, _ := s["run"].(string)
		if strings.HasPrefix(uses, "jdx/mise-action@") && setupIdx < 0 {
			setupIdx = i
		}
		if strings.HasPrefix(uses, "docker/build-push-action@") && pushIdx < 0 {
			pushIdx = i
		}
		if firstUseIdx < 0 && toolRe.MatchString(run) {
			firstUseIdx = i
		}
		if s["name"] == "Scan image and generate SBOM" {
			sbomStep = s
		}
		if s["name"] == "Sign, attest, and verify image" {
			attestSBOMIdx = i
		}
		if s["name"] == "Attest build provenance" {
			attestProvIdx = i
		}
		if strings.HasPrefix(uses, "google-github-actions/deploy-cloudrun@") {
			deployIdx = i
		}
		if s["name"] == "Verify private invocation" {
			verifyIdx = i
		}
		if s["id"] == "candidate" {
			resolveIdx = i
		}
		if s["name"] == "Verify the candidate on its tag URL" {
			probeIdx = i
		}
	}
	if setupIdx < 0 || pushIdx < 0 || firstUseIdx < 0 || setupIdx >= min(firstUseIdx, pushIdx) {
		t.Fatalf("bad setup ordering: setup=%d firstUse=%d push=%d", setupIdx, firstUseIdx, pushIdx)
	}
	if attestSBOMIdx < 0 || attestProvIdx <= attestSBOMIdx || deployIdx <= attestProvIdx || verifyIdx <= deployIdx || resolveIdx <= verifyIdx || probeIdx <= resolveIdx {
		t.Fatalf("bad deploy ordering: sbom=%d prov=%d deploy=%d verify=%d resolve=%d probe=%d", attestSBOMIdx, attestProvIdx, deployIdx, verifyIdx, resolveIdx, probeIdx)
	}
	if run, _ := sbomStep["run"].(string); !strings.Contains(run, "--scanners ''") {
		t.Fatalf("SBOM step missing --scanners '': %s", run)
	}
	dw := fmt.Sprint(steps[deployIdx]["with"])
	if !strings.Contains(dw, "--invoker-iam-check") || !strings.Contains(dw, "--no-allow-unauthenticated") {
		t.Fatalf("deploy step missing private flags: %s", dw)
	}
	verifyRun, _ := steps[verifyIdx]["run"].(string)
	if !strings.Contains(verifyRun, "go run ./.github/scripts/verify-private") {
		t.Fatalf("verify step missing go run verify-private: %s", verifyRun)
	}
	resolveRun, _ := steps[resolveIdx]["run"].(string)
	if !strings.Contains(resolveRun, "go run ./.github/scripts/verify-private --resolve-candidate") {
		t.Fatalf("resolve step missing go run verify-private --resolve-candidate: %s", resolveRun)
	}
	probeRun, _ := steps[probeIdx]["run"].(string)
	if !strings.Contains(probeRun, "go run ./.github/scripts/probe-candidate") {
		t.Fatalf("probe step missing go run probe-candidate: %s", probeRun)
	}

	// Execute Verify private invocation step end-to-end with fake gcloud and real verify_private.go.
	goBin := testkit.RequireNativeBinary(t, "go")
	helperPath := filepath.Join(root, goVerifyPrivateScript)
	cacheDir := t.TempDir()
	for _, tc := range []struct {
		name   string
		svc    map[string]any
		svcIAM map[string]any
		wantOK bool
	}{
		{
			name:   "private-ok",
			svc:    map[string]any{"metadata": map[string]any{"name": "fixture", "annotations": map[string]any{"run.googleapis.com/invoker-iam-disabled": "false"}}},
			svcIAM: map[string]any{"bindings": []any{}},
			wantOK: true,
		},
		{
			name:   "public-rejected",
			svc:    map[string]any{"metadata": map[string]any{"name": "fixture"}},
			svcIAM: map[string]any{"bindings": []any{map[string]any{"role": "roles/run.invoker", "members": []string{"allUsers"}}}},
			wantOK: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			writeFile(t, tmp, "go.mod", "module example.com/wfverify\n\ngo 1.27\n")
			copyFile(t, helperPath, filepath.Join(tmp, ".github/scripts/verify-private/main.go"))
			svcJSON := mustJSON(t, tc.svc)
			svcIAMJSON := mustJSON(t, tc.svcIAM)
			projIAMJSON := `{"bindings":[]}`
			gcloud := fmt.Sprintf(`#!/bin/sh
case "$*" in
  *describe*) printf '%%s\n' %q ;;
  *projects*) printf '%%s\n' %q ;;
  *) printf '%%s\n' %q ;;
esac
`, svcJSON, projIAMJSON, svcIAMJSON)
			testkit.WriteExecutable(t, filepath.Join(tmp, "gcloud"), gcloud, 0o755)
			env := testkit.EnvWith(
				testkit.BaseEnv(t, tmp,
					"PATH="+strings.Join([]string{tmp, filepath.Dir(goBin), "/usr/bin:/bin"}, string(os.PathListSeparator)),
					"RUNNER_TEMP="+tmp,
					"GCP_PROJECT=fixture-project",
					"GCP_REGION=europe-west1",
					"CLOUDRUN_SERVICE=fixture",
					"GOPROXY=off",
					"GOSUMDB=off",
					"GOTOOLCHAIN=local",
				),
				goToolCacheEnv(t, cacheDir)...,
			)
			res := testkit.Run(t, testkit.RunOpts{Dir: tmp, Env: env, Timeout: 60 * time.Second}, "bash", "-e", "-o", "pipefail", "-c", verifyRun)
			if (res.ExitCode == 0) != tc.wantOK {
				t.Fatalf("case=%s exit=%d wantOK=%v stderr=%s", tc.name, res.ExitCode, tc.wantOK, res.Stderr)
			}
		})
	}
}
