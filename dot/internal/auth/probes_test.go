package auth

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/app"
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
