package auth

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/policy"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func TestGCEVMPaths(t *testing.T) {
	orig := gceDMIProductPath
	t.Cleanup(func() { gceDMIProductPath = orig })

	dmiFile := filepath.Join(t.TempDir(), "product_name")
	if err := os.WriteFile(dmiFile, []byte("Google Compute Engine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gceDMIProductPath = dmiFile

	t.Setenv("SSH_TTY", "/dev/pts/0")
	t.Setenv("CLOUDSDK_AUTH_CREDENTIAL_FILE_OVERRIDE", "")
	t.Setenv("CLOUDSDK_AUTH_ACCESS_TOKEN", "")
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", "")

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLOUDSDK_CONFIG", "")

	if !IsGCEVM() {
		t.Fatal("expected IsGCEVM() == true")
	}

	// GitHubPlaintextHeadlessOK accepts owned 0600 hosts.yml and rejects 0644 hosts.yml.
	hosts := filepath.Join(home, "hosts.yml")
	if err := os.WriteFile(hosts, []byte("tok: x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	entry := &GitHubEntry{TokenSource: hosts}
	if !GitHubPlaintextHeadlessOK(entry) {
		t.Fatal("expected 0600 owned hosts.yml to be accepted on headless GCE VM")
	}
	if err := os.Chmod(hosts, 0o644); err != nil {
		t.Fatal(err)
	}
	if GitHubPlaintextHeadlessOK(entry) {
		t.Fatal("expected 0644 hosts.yml to be rejected on headless GCE VM")
	}

	// activeGcloudIsServiceAccount identifies .gserviceaccount.com and allows normal user accounts.
	s := app.New("", true, strings.NewReader(""), nil, nil)
	s.Home = home
	s.Runner = &testkit.FakeRunner{RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
		return runner.CommandResult{Stdout: "123-compute@example.iam.gserviceaccount.com\n"}, nil
	}}
	if isSA, err := activeGcloudIsServiceAccount(t.Context(), s, "gcp"); err != nil || !isSA {
		t.Fatalf("activeGcloudIsServiceAccount = (%v, %v), want (true, nil)", isSA, err)
	}
	s.Runner = &testkit.FakeRunner{RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
		return runner.CommandResult{Stdout: "user@example.com\n"}, nil
	}}
	if isSA, err := activeGcloudIsServiceAccount(t.Context(), s, "gcp"); err != nil || isSA {
		t.Fatalf("activeGcloudIsServiceAccount(user) = (%v, %v), want (false, nil)", isSA, err)
	}

	// ADCReady returns false without calling gcloud when ADC file is absent on GCE VM, and calls gcloud when present.
	called := false
	s.Runner = &testkit.FakeRunner{RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
		called = true
		return runner.CommandResult{Stdout: "ya29.tok\n"}, nil
	}}
	if ready, err := ADCReady(t.Context(), s); err != nil || ready || called {
		t.Fatalf("ADCReady missing file = (ready=%v, err=%v, called=%v), want false/nil/false", ready, err, called)
	}
	adcPath := filepath.Join(home, ".config/gcloud/application_default_credentials.json")
	if err := os.MkdirAll(filepath.Dir(adcPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(adcPath, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if ready, err := ADCReady(t.Context(), s); err != nil || !ready || !called {
		t.Fatalf("ADCReady present file = (ready=%v, err=%v, called=%v), want true/nil/true", ready, err, called)
	}
}

func TestIdentityAndTimeoutInLoginCheck(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	var seenTimeout atomic.Int64
	ghPayload := `{"hosts":{"github.com":[{"active":true,"state":"success","login":"fmind","scopes":"` + strings.Join(policy.GitHubScopes, ", ") + `","tokenSource":"keyring"}]}}`
	wsScopes, err := json.Marshal(map[string]any{"auth_method": "oauth", "token_valid": true, "user": "me@example.com", "scopes": policy.WorkspaceScopes})
	if err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	s.Timeout = 7 * time.Second
	s.Runner = &testkit.FakeRunner{RunFn: func(args []string, opts runner.RunOptions) (runner.CommandResult, error) {
		seenTimeout.Store(int64(opts.Timeout))
		switch args[0] {
		case "gh":
			return runner.CommandResult{Stdout: ghPayload}, nil
		case "gws":
			return runner.CommandResult{Stdout: string(wsScopes)}, nil
		case "gcloud":
			if slices.Contains(args, "list") {
				return runner.CommandResult{Stdout: "cloud@example.com\n"}, nil
			}
			if slices.Contains(args, "get-value") {
				return runner.CommandResult{Stdout: "my-gcp-proj\n"}, nil
			}
			return runner.CommandResult{Stdout: "ya29.tok\n"}, nil
		default:
			return runner.CommandResult{}, nil
		}
	}}

	// Fake token output must not be mistaken for GCP account or project.
	sFake := app.New("", true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	sFake.Runner = &testkit.FakeRunner{RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
		return runner.CommandResult{Stdout: "ya29.tok\n"}, nil
	}}
	if acct, proj := GcloudIdentity(t.Context(), sFake); acct != "" || proj != "" {
		t.Fatalf("GcloudIdentity accepted token as identity: acct=%q proj=%q", acct, proj)
	}
	sUnset := app.New("", true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	sUnset.Runner = &testkit.FakeRunner{RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
		return runner.CommandResult{Stdout: "(unset)\n"}, nil
	}}
	if acct, proj := GcloudIdentity(t.Context(), sUnset); acct != "" || proj != "" {
		t.Fatalf("GcloudIdentity accepted (unset): acct=%q proj=%q", acct, proj)
	}

	if err := Run(t.Context(), s, Options{Check: true, AsJSON: true}); err != nil {
		t.Fatalf("check --json failed: %v", err)
	}
	if got := time.Duration(seenTimeout.Load()); got != 7*time.Second {
		t.Fatalf("expected custom timeout 7s propagated to probes, got %v", got)
	}
	var doc struct {
		Providers []struct {
			Provider string `json:"provider"`
			Account  string `json:"account"`
			Project  string `json:"project"`
		} `json:"providers"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	byName := make(map[string][2]string, len(doc.Providers))
	for _, p := range doc.Providers {
		byName[p.Provider] = [2]string{p.Account, p.Project}
	}
	if byName["github"] != [2]string{"fmind", ""} {
		t.Fatalf("unexpected github identity: %v", byName["github"])
	}
	if byName["workspace"] != [2]string{"me@example.com", ""} {
		t.Fatalf("unexpected workspace identity: %v", byName["workspace"])
	}
	if byName["gcp"] != [2]string{"cloud@example.com", "my-gcp-proj"} {
		t.Fatalf("unexpected gcp identity: %v", byName["gcp"])
	}

	out.Reset()
	if err := Run(t.Context(), s, Options{Check: true}); err != nil {
		t.Fatalf("check text failed: %v", err)
	}
	for _, want := range []string{"github: ready (fmind)", "workspace: ready (me@example.com)", "gcp: ready (cloud@example.com, project: my-gcp-proj)"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in check text:\n%s", want, out.String())
		}
	}
}

func TestGCPCheckCallsGcloudAuthListAtMostOnce(t *testing.T) {
	t.Parallel()
	var listCalls atomic.Int64
	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = t.TempDir()
	s.Runner = &testkit.FakeRunner{
		WhichFn: func(name string) (string, bool) { return "/usr/bin/" + name, name == "gcloud" },
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if slices.Contains(args, "list") {
				listCalls.Add(1)
				return runner.CommandResult{Stdout: "cloud@example.com\n"}, nil
			}
			if slices.Contains(args, "get-value") {
				return runner.CommandResult{Stdout: "my-gcp-proj\n"}, nil
			}
			return runner.CommandResult{Stdout: "ya29.tok\n"}, nil
		},
	}
	if err := Run(t.Context(), s, Options{Provider: "gcp", Check: true, AsJSON: true}); err != nil {
		t.Fatalf("gcp check failed: %v", err)
	}
	if got := listCalls.Load(); got != 1 {
		t.Fatalf("gcloud auth list called %d times, want 1", got)
	}
}
