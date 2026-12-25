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
	t.Setenv("GOOGLE_WORKSPACE_CLI_CONFIG_DIR", filepath.Join(home, "custom-gws"))
	t.Setenv("GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE", filepath.Join(home, "custom-creds.json"))
	t.Setenv("SONARQUBE_CLI_KEYCHAIN_FILE", filepath.Join(home, "custom-sonar.json"))

	realRules := policy.ExpandAntigravityDenyRules(home)
	joined := strings.Join(realRules, "\n")
	for _, want := range []string{
		"read_file(" + filepath.Join(xdg, "gws") + ")",
		"read_file(" + filepath.Join(xdg, "gws-work") + ")",
		"read_file(" + filepath.Join(xdg, "dot/secrets") + ")",
		"read_file(" + filepath.Join(xdg, "chezmoi/key.txt") + ")",
		"read_file(" + filepath.Join(xdg, "bf/credentials") + ")",
		"read_file(" + filepath.Join(xdg, "gcloud/application_default_credentials.json") + ")",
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
	for _, leak := range []string{"gws-work", filepath.Join(xdg, "dot/secrets"), "custom-gws", "custom-creds.json", "custom-sonar.json"} {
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
