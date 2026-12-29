package policy_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/fmind/dot/dot/internal/policy"
)

func TestDoctorToolsSortedAndIncludesCoreTools(t *testing.T) {
	t.Parallel()
	if !slices.Contains(policy.DoctorTools, "go") || !slices.Contains(policy.DoctorTools, "golangci-lint") || !slices.Contains(policy.DoctorTools, "witr") {
		t.Fatalf("DoctorTools missing go, golangci-lint, or witr: %v", policy.DoctorTools)
	}
	if !slices.IsSorted(policy.DoctorTools) {
		t.Fatalf("DoctorTools must remain sorted: %v", policy.DoctorTools)
	}
}

func TestExpandGoogleScopeAndValidation(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in    string
		want  string
		valid bool
	}{
		{"openid", "openid", true},
		{"email", "https://www.googleapis.com/auth/userinfo.email", true},
		{"profile", "https://www.googleapis.com/auth/userinfo.profile", true},
		{"analytics.readonly", "https://www.googleapis.com/auth/analytics.readonly", true},
		{"https://mail.google.com/", "https://mail.google.com/", true},
		{"http://www.googleapis.com//auth/drive/", "https://www.googleapis.com/auth/drive", true},
		{"", "", false},
		{"/", "", false},
		{"https://www.googleapis.com/auth", "https://www.googleapis.com/auth", false},
		{"https://www.googleapis.com/other", "https://www.googleapis.com/other", false},
		{"javascript:alert(1)", "https://www.googleapis.com/auth/javascript:alert%281%29", false},
	}
	for _, tc := range cases {
		got := policy.ExpandGoogleScope(tc.in)
		if got != tc.want {
			t.Errorf("ExpandGoogleScope(%q) = %q, want %q", tc.in, got, tc.want)
		}
		if valid := policy.IsValidGoogleScope(got); valid != tc.valid {
			t.Errorf("IsValidGoogleScope(%q) = %v, want %v", got, valid, tc.valid)
		}
	}
}

func FuzzExpandGoogleScope(f *testing.F) {
	f.Add("analytics.readonly")
	f.Add("https://mail.google.com/")
	f.Add("email")
	f.Add("javascript:alert(1)")
	f.Fuzz(func(t *testing.T, scope string) {
		once := policy.ExpandGoogleScope(scope)
		twice := policy.ExpandGoogleScope(once)
		if twice != once {
			t.Fatalf("not idempotent: %q -> %q -> %q", scope, once, twice)
		}
		if policy.IsValidGoogleScope(once) {
			for _, r := range once {
				if unicode.IsSpace(r) || !unicode.IsPrint(r) {
					t.Fatalf("valid scope contains bad rune %U: %q", r, once)
				}
			}
			if strings.Contains(once, "://") && !strings.HasPrefix(once, "http://") && !strings.HasPrefix(once, "https://") {
				t.Fatalf("valid scope has bad scheme: %q", once)
			}
		}
	})
}

func TestExpandAntigravityDenyRulesEnvOverrides(t *testing.T) {
	home := t.TempDir()
	xdg := filepath.Join(t.TempDir(), "xdg-config")
	for _, d := range []string{"gws", "gws-work"} {
		if err := os.MkdirAll(filepath.Join(xdg, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("CLOUDSDK_CONFIG", filepath.Join(home, "custom-gcloud"))
	t.Setenv("GOOGLE_WORKSPACE_CLI_CONFIG_DIR", filepath.Join(home, "custom-gws"))
	t.Setenv("GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE", filepath.Join(home, "custom-creds.json"))
	t.Setenv("SONARQUBE_CLI_KEYCHAIN_FILE", filepath.Join(home, "custom-sonar.json"))

	realRules := policy.ExpandAntigravityDenyRules(home)
	joined := strings.Join(realRules, "\n")
	for _, want := range []string{
		"read_file(" + filepath.Join(home, ".config/gcloud/legacy_credentials") + ")",
		"read_file(" + filepath.Join(xdg, "gws") + ")",
		"read_file(" + filepath.Join(xdg, "gws-work") + ")",
		"read_file(" + filepath.Join(xdg, "dot/secrets") + ")",
		"read_file(" + filepath.Join(xdg, "chezmoi/key.txt") + ")",
		"read_file(" + filepath.Join(xdg, "bf/credentials") + ")",
		"read_file(" + filepath.Join(xdg, "gcloud/application_default_credentials.json") + ")",
		"read_file(" + filepath.Join(xdg, "gcloud/legacy_credentials") + ")",
		"read_file(" + filepath.Join(home, "custom-gcloud/legacy_credentials") + ")",
		"read_file(" + filepath.Join(home, "custom-gws") + ")",
		"read_file(" + filepath.Join(home, "custom-creds.json") + ")",
		"read_file(" + filepath.Join(home, "custom-sonar.json") + ")",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("real home rules missing %q:\n%s", want, joined)
		}
	}
	for _, excluded := range []string{
		"read_file(" + filepath.Join(xdg, "gh/hosts.yml") + ")",
		"read_file(" + filepath.Join(xdg, "gcloud") + ")",
		"read_file(" + filepath.Join(xdg, "pup") + ")",
		"read_file(" + filepath.Join(home, ".databrickscfg") + ")",
		"read_file(" + filepath.Join(home, ".kube/config") + ")",
		"read_file(" + filepath.Join(home, ".docker/config.json") + ")",
	} {
		if strings.Contains(joined, excluded) {
			t.Fatalf("real home rules unexpectedly included mixed path %q:\n%s", excluded, joined)
		}
	}

	// Empty home matches real HOME and retains host env overrides and XDG mirrors.
	emptyHomeJoined := strings.Join(policy.ExpandAntigravityDenyRules(""), "\n")
	for _, want := range []string{
		"read_file(" + filepath.Join(xdg, "gws-work") + ")",
		"read_file(" + filepath.Join(xdg, "dot/secrets") + ")",
		"read_file(" + filepath.Join(home, "custom-sonar.json") + ")",
	} {
		if !strings.Contains(emptyHomeJoined, want) {
			t.Fatalf("empty home rules missing %q:\n%s", want, emptyHomeJoined)
		}
	}

	// Symlinked alias to real home still resolves as real home and retains host env overrides.
	homeLink := filepath.Join(t.TempDir(), "home-link")
	if err := os.Symlink(home, homeLink); err != nil {
		t.Fatal(err)
	}
	linkJoined := strings.Join(policy.ExpandAntigravityDenyRules(homeLink), "\n")
	for _, want := range []string{
		"read_file(" + filepath.Join(xdg, "gws-work") + ")",
		"read_file(" + filepath.Join(xdg, "gcloud/application_default_credentials.json") + ")",
		"read_file(" + filepath.Join(home, "custom-sonar.json") + ")",
	} {
		if !strings.Contains(linkJoined, want) {
			t.Fatalf("symlinked home rules missing %q:\n%s", want, linkJoined)
		}
	}

	otherHome := t.TempDir()
	otherJoined := strings.Join(policy.ExpandAntigravityDenyRules(otherHome), "\n")
	for _, leak := range []string{"gws-work", filepath.Join(xdg, "dot/secrets"), "custom-gcloud", "custom-gws", "custom-creds.json", "custom-sonar.json"} {
		if strings.Contains(otherJoined, leak) {
			t.Fatalf("non-real home rules leaked host env override %q:\n%s", leak, otherJoined)
		}
	}

	relXDG := t.TempDir()
	if err := os.MkdirAll(filepath.Join(relXDG, "rel-xdg", "gws-rel"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(relXDG)
	t.Setenv("XDG_CONFIG_HOME", "rel-xdg")
	if strings.Contains(strings.Join(policy.ExpandAntigravityDenyRules(home), "\n"), "gws-rel") {
		t.Fatal("relative XDG_CONFIG_HOME must be ignored")
	}
}

func TestResolveDoctorSecretFilesAndGWSDirs(t *testing.T) {
	home := t.TempDir()
	xdg := filepath.Join(t.TempDir(), "xdg")
	gcloudDir := filepath.Join(t.TempDir(), "gcloud")
	if err := os.MkdirAll(filepath.Join(xdg, "gws-client"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("CLOUDSDK_CONFIG", gcloudDir)
	t.Setenv("GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE", filepath.Join(home, "gws-creds.json"))
	t.Setenv("SONARQUBE_CLI_KEYCHAIN_FILE", filepath.Join(home, "sonar.json"))

	files := policy.ResolveDoctorSecretFiles(home)
	paths := make([]string, len(files))
	for i, f := range files {
		paths[i] = f.Path
	}
	for _, want := range []string{
		filepath.Join(home, ".ssh/id_ed25519"),
		filepath.Join(home, ".config/gcloud/credentials.db"),
		filepath.Join(home, ".config/gcloud/access_tokens.db"),
		filepath.Join(home, ".config/gcloud/application_default_credentials.json"),
		filepath.Join(xdg, "gcloud/credentials.db"),
		filepath.Join(gcloudDir, "application_default_credentials.json"),
		filepath.Join(home, "gws-creds.json"),
		filepath.Join(home, "sonar.json"),
	} {
		if !slices.Contains(paths, want) {
			t.Fatalf("ResolveDoctorSecretFiles missing %q", want)
		}
	}
	gwsDirs := policy.ResolveDoctorGWSDirs(home)
	foundXDG := false
	for _, d := range gwsDirs {
		if d.Path == filepath.Join(xdg, "gws-client") {
			foundXDG = true
		}
	}
	if !foundXDG {
		t.Fatalf("ResolveDoctorGWSDirs missing XDG gws-client dir: %+v", gwsDirs)
	}
	dirs := policy.ResolveDoctorSecretDirs(home)
	dirPaths := make([]string, len(dirs))
	var sonarTarget policy.DoctorSecretTarget
	var foundSonar bool
	for i, d := range dirs {
		dirPaths[i] = d.Path
		if d.Label == "~/.sonar/sonarqube-cli" {
			sonarTarget = d
			foundSonar = true
		}
	}
	for _, want := range []string{
		filepath.Join(home, ".config/gcloud/legacy_credentials"),
		filepath.Join(xdg, "gcloud/legacy_credentials"),
		filepath.Join(gcloudDir, "legacy_credentials"),
	} {
		if !slices.Contains(dirPaths, want) {
			t.Fatalf("ResolveDoctorSecretDirs missing %q in %v", want, dirPaths)
		}
	}
	if !foundSonar || sonarTarget.Recurse || sonarTarget.MatchFile != "tokens.json" {
		t.Fatalf("unexpected sonar dir target: found=%v target=%+v", foundSonar, sonarTarget)
	}
}

func TestSigningKeyDiscoveryParity(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"id_ed25519_signing_work", "id_ed25519_signing_personal", "id_ed25519_signing_personal.pub"} {
		if err := os.WriteFile(filepath.Join(sshDir, name), []byte("k\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	keys := policy.ResolveDoctorSigningKeys(home)
	wantLabels := []string{"~/.ssh/id_ed25519_signing", "~/.ssh/id_ed25519_signing_personal", "~/.ssh/id_ed25519_signing_work"}
	gotLabels := make([]string, len(keys))
	for i, k := range keys {
		gotLabels[i] = k.Label
	}
	if !slices.Equal(gotLabels, wantLabels) {
		t.Fatalf("ResolveDoctorSigningKeys labels = %v, want %v", gotLabels, wantLabels)
	}
	rules := policy.ExpandAntigravityDenyRules(home)
	for _, want := range []string{
		"read_file(" + filepath.Join(sshDir, "id_ed25519_signing") + ")",
		"read_file(" + filepath.Join(sshDir, "id_ed25519_signing_personal") + ")",
		"read_file(" + filepath.Join(sshDir, "id_ed25519_signing_work") + ")",
	} {
		if !slices.Contains(rules, want) {
			t.Fatalf("ExpandAntigravityDenyRules missing %q", want)
		}
	}
	pubRule := "read_file(" + filepath.Join(sshDir, "id_ed25519_signing_personal.pub") + ")"
	if slices.Contains(rules, pubRule) {
		t.Fatalf("ExpandAntigravityDenyRules must not include public key %q", pubRule)
	}
}
