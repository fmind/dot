package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/policy"
)

func TestLoadDefaultsAndStrictValidation(t *testing.T) {
	t.Parallel()
	home := t.TempDir()

	res, err := config.LoadInHome("", home)
	if err != nil {
		t.Fatalf("Load default: %v", err)
	}
	if res.Exists || len(res.Config.Auth.Login) != 3 {
		t.Fatalf("unexpected default load result: %+v", res)
	}

	explicitMissing := filepath.Join(home, "missing.yaml")
	if _, err := config.LoadInHome(explicitMissing, home); err == nil {
		t.Fatal("expected error on missing explicit config")
	} else if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing explicit config err = %v, want wrapped os.ErrNotExist", err)
	}

	cases := []struct {
		name string
		yaml string
		want string
	}{
		{"retired schema_version", "schema_version: 3\n", "schema_version: unknown setting"},
		{"null schema_version", "schema_version: null\n", "schema_version: unknown setting"},
		{"unknown key", "extra_field: 1\n", "extra_field: unknown setting"},
		{"nested unknown key", "auth:\n  unknown_opt: 1\n", "auth.unknown_opt: unknown setting"},
		{"deeply nested yaml", "a:\n" + strings.Repeat("  ", 1) + strings.Repeat("[", 70) + strings.Repeat("]", 70) + "\n", "nesting depth"},
		{"deep block yaml", func() string {
			var b strings.Builder
			for i := range 70 {
				b.WriteString(strings.Repeat("  ", i))
				b.WriteString("k:\n")
			}
			b.WriteString(strings.Repeat("  ", 70))
			b.WriteString("v: 1\n")
			return b.String()
		}(), "nesting depth"},
		{"excessive nodes", "privacy:\n  allowed_tokens:\n" + strings.Repeat("    - tok\n", 10005), "node count"},
		{"duplicate key", "pull:\n  directories: [~/a]\n  directories: [~/b]\n", "duplicate YAML key"},
		{"tagged duplicate key", "pull:\n  directories: [~/a]\n!dup pull:\n  directories: [~/b]\n", "keys must be strings"},
		{"non-string scalar key", "123: foo\n", "keys must be strings"},
		{"multi doc", "pull: {}\n---\npull: {}\n", "exactly one YAML document"},
		{"relative workspace", "pull:\n  directories: [rel/dir]\n", "pull.directories.0"},
		{"whitespace workspace", "pull:\n  directories: [\"~/   \"]\n", "pull.directories.0"},
		{"cr workspace", "pull:\n  directories: [\"~/foo\\rbar\"]\n", "pull.directories.0"},
		{"empty login", "auth:\n  login: []\n", "at least one provider"},
		{"duplicate login", "auth:\n  login: [github, github]\n", "duplicate provider"},
		{"bad login provider", "auth:\n  login: [bitbucket]\n", "auth.login.0"},
		{"forbidden scope", "auth:\n  workspace:\n    extra_scopes: [https://mail.google.com/]\n", "forbidden"},
		{"cloud-platform", "auth:\n  workspace:\n    extra_scopes: [cloud-platform]\n", "forbidden"},
		{"scope limit exceeded", func() string {
			var b strings.Builder
			b.WriteString("auth:\n  workspace:\n    extra_scopes:\n")
			for i := range 25 {
				b.WriteString("      - custom.scope")
				b.WriteString(strings.Repeat("a", i%3))
				b.WriteRune(rune('a' + i))
				b.WriteString("\n")
			}
			return b.String()
		}(), "cannot exceed"},
		{"bad github owner", "trust:\n  github_owners: [\"-bad\"]\n", "trust.github_owners.0"},
		{"long github owner", "trust:\n  github_owners: [" + strings.Repeat("a", 40) + "]\n", "at most 39"},
		{"bad agy project", "trust:\n  agy_projects: [relative/path]\n", "trust.agy_projects.0"},
		{"non-string token", "privacy:\n  allowed_tokens: [123]\n", "must be a string"},
		{"empty token", "privacy:\n  allowed_tokens: [\"\"]\n", "privacy.allowed_tokens.0"},
		{"padded token", "privacy:\n  allowed_tokens: [\" padded \"]\n", "privacy.allowed_tokens.0"},
		{"newline token", "privacy:\n  allowed_tokens: [\"bad\\ntok\"]\n", "privacy.allowed_tokens.0"},
		{"duplicate token case insensitive", "privacy:\n  allowed_tokens: [PublicName, publicname]\n", "duplicate"},
		{"bad yaml", "pull: [\n", "invalid YAML"},
		{"yaml alias", "pull: &p\n  directories: [~/a]\nother: *p\n", "YAML aliases are not supported"},
		{"secret not echoed", "trust:\n  github_owners: [bad$secretvalue!]\n", "does not match required format"},
		{"null unknown root key", "retired_key: null\n", "retired_key: unknown setting"},
		{"empty unknown root key", "unknown_empty:\n", "unknown_empty: unknown setting"},
		{"null unknown auth key", "auth:\n  legacy_opt: null\n", "auth.legacy_opt: unknown setting"},
		{"null unknown workspace key", "auth:\n  workspace:\n    unknown_ws: ~\n", "auth.workspace.unknown_ws: unknown setting"},
		{"null unknown pull key", "pull:\n  legacy_pull: null\n", "pull.legacy_pull: unknown setting"},
		{"null unknown trust key", "trust:\n  old_setting: null\n", "trust.old_setting: unknown setting"},
		{"null unknown privacy key", "privacy:\n  unknown_priv: null\n", "privacy.unknown_priv: unknown setting"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := filepath.Join(home, strings.ReplaceAll(tc.name, " ", "_")+".yaml")
			if err := os.WriteFile(p, []byte(tc.yaml), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := config.LoadInHome(p, home)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want substring %q", err, tc.want)
			}
			if tc.name == "secret not echoed" && strings.Contains(err.Error(), "bad$secretvalue") {
				t.Fatalf("error leaked invalid value: %v", err)
			}
		})
	}

	// Known empty/null sections keep defaults without relaxing unknown-key checks.
	nullSections := filepath.Join(home, "null_sections.yaml")
	if err := os.WriteFile(nullSections, []byte("auth:\npull: null\ntrust:\nprivacy: null\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	nullRes, err := config.LoadInHome(nullSections, home)
	if err != nil {
		t.Fatalf("known null sections failed: %v", err)
	}
	if len(nullRes.Config.Auth.Login) != 3 {
		t.Fatalf("unexpected defaults for known null sections: %+v", nullRes.Config)
	}

	// Empty file and null document both load cleanly.
	for name, body := range map[string]string{
		"empty.yaml":    "",
		"null_doc.yaml": "null\n",
	} {
		p := filepath.Join(home, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := config.LoadInHome(p, home)
		if err != nil || !got.Exists {
			t.Fatalf("%s: got=(%+v, %v), want Exists=true err=nil", name, got, err)
		}
	}
}

func TestLoadFileBoundaryGuards(t *testing.T) {
	t.Parallel()

	t.Run("implicit dangling symlink fails closed", func(t *testing.T) {
		t.Parallel()
		home := t.TempDir()
		cfgPath := filepath.Join(home, ".config", "dot.yaml")
		if err := os.MkdirAll(filepath.Dir(cfgPath), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(home, "missing-target.yaml"), cfgPath); err != nil {
			t.Fatal(err)
		}
		if _, err := config.LoadInHome("", home); err == nil || !strings.Contains(err.Error(), "broken symlink") {
			t.Fatalf("dangling symlink err = %v, want broken symlink error", err)
		}
	})

	t.Run("valid symlink to regular file loads", func(t *testing.T) {
		t.Parallel()
		home := t.TempDir()
		target := filepath.Join(home, ".config", "dot.client.yaml")
		cfgPath := filepath.Join(home, ".config", "dot.yaml")
		if err := os.MkdirAll(filepath.Dir(cfgPath), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte("pull:\n  directories: [~/client]\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, cfgPath); err != nil {
			t.Fatal(err)
		}
		res, err := config.LoadInHome("", home)
		if err != nil || !res.Exists {
			t.Fatalf("valid symlink LoadInHome = (%+v, %v)", res, err)
		}
		if diff := cmp.Diff([]string{"~/client"}, res.Config.Pull.Directories); diff != "" {
			t.Fatalf("directories diff (-want +got):\n%s", diff)
		}
	})

	t.Run("directory config rejected", func(t *testing.T) {
		t.Parallel()
		home := t.TempDir()
		dir := filepath.Join(home, "dir.yaml")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if _, err := config.LoadInHome(dir, home); err == nil || !strings.Contains(err.Error(), "not a regular file") {
			t.Fatalf("directory config err = %v, want not a regular file", err)
		}
	})

	t.Run("oversized config rejected", func(t *testing.T) {
		t.Parallel()
		home := t.TempDir()
		big := filepath.Join(home, "big.yaml")
		payload := "#" + strings.Repeat("a", 1024*1024+10) + "\n"
		if err := os.WriteFile(big, []byte(payload), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := config.LoadInHome(big, home); err == nil || !strings.Contains(err.Error(), "1 MiB") {
			t.Fatalf("oversized config err = %v, want 1 MiB limit", err)
		}
	})
}

func TestPositiveOverridesAndScopes(t *testing.T) {
	t.Parallel()
	home := t.TempDir()

	cfgPath := filepath.Join(home, "full.yaml")
	body := strings.Join([]string{
		"auth:",
		"  login: [github, workspace]",
		"  workspace:",
		"    extra_scopes:",
		"      - email",
		"      - analytics.readonly",
		"      - https://www.googleapis.com/auth/analytics.readonly/",
		"pull:",
		"  directories: [~/code, /opt/repos]",
		"trust:",
		"  github_owners: [fmind, acme-org]",
		"  agy_projects: [~/code/*]",
		"privacy:",
		"  allowed_tokens: [publictoken]",
		"",
	}, "\n")
	if err := os.WriteFile(cfgPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := config.LoadInHome(cfgPath, home)
	if err != nil {
		t.Fatalf("LoadInHome full: %v", err)
	}
	if diff := cmp.Diff([]string{"github", "workspace"}, res.Config.Auth.Login); diff != "" {
		t.Fatalf("auth.login diff:\n%s", diff)
	}
	if diff := cmp.Diff([]string{"~/code", "/opt/repos"}, res.Config.Pull.Directories); diff != "" {
		t.Fatalf("pull.directories diff:\n%s", diff)
	}
	if diff := cmp.Diff([]string{"fmind", "acme-org"}, res.Config.Trust.GitHubOwners); diff != "" {
		t.Fatalf("trust.github_owners diff:\n%s", diff)
	}
	if diff := cmp.Diff([]string{"~/code/*"}, res.Config.Trust.AgyProjects); diff != "" {
		t.Fatalf("trust.agy_projects diff:\n%s", diff)
	}
	if diff := cmp.Diff([]string{"publictoken"}, res.Config.Privacy.AllowedTokens); diff != "" {
		t.Fatalf("privacy.allowed_tokens diff:\n%s", diff)
	}
	scopes := res.Config.Auth.Workspace.Scopes()
	wantAnalytics := "https://www.googleapis.com/auth/analytics.readonly"
	count := 0
	for _, s := range scopes {
		if s == wantAnalytics {
			count++
		}
	}
	if count != 1 || len(scopes) != len(policy.WorkspaceScopes)+1 {
		t.Fatalf("expected deduplicated expanded scope (+1 over %d), got %d (analytics count=%d)", len(policy.WorkspaceScopes), len(scopes), count)
	}
}

func TestReviewConfigValidationAndEffortSuffixSemantics(t *testing.T) {
	t.Parallel()
	home := t.TempDir()

	write := func(name, body string) string {
		t.Helper()
		p := filepath.Join(home, name+".yaml")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}

	// Defaults apply when review is omitted.
	def, err := config.LoadInHome("", home)
	if err != nil {
		t.Fatalf("default load: %v", err)
	}
	if diff := cmp.Diff(config.ReviewConfig{Harness: "agy", Model: "gemini-helium", Effort: "medium", Timeout: "20m"}, def.Config.Review); diff != "" {
		t.Fatalf("default review diff:\n%s", diff)
	}

	// Effort-suffixed model without explicit effort clears default effort.
	suffixed, err := config.LoadInHome(write("suffixed", "review:\n  model: gemini-neon-high\n"), home)
	if err != nil {
		t.Fatalf("suffixed model load: %v", err)
	}
	if suffixed.Config.Review.Model != "gemini-neon-high" || suffixed.Config.Review.Effort != "" || suffixed.Config.Review.Timeout != "20m" {
		t.Fatalf("unexpected suffixed review config: %+v", suffixed.Config.Review)
	}

	// Explicit model + effort + timeout (canonicalized) succeed.
	custom, err := config.LoadInHome(write("custom", "review:\n  model: \"Gemini Helium\"\n  effort: high\n  timeout: \"120\"\n"), home)
	if err != nil {
		t.Fatalf("custom review load: %v", err)
	}
	if diff := cmp.Diff(config.ReviewConfig{Harness: "agy", Model: "Gemini Helium", Effort: "high", Timeout: "120s"}, custom.Config.Review); diff != "" {
		t.Fatalf("custom review diff:\n%s", diff)
	}
	if !custom.Overrides["review.model"] || !custom.Overrides["review.effort"] || !custom.Overrides["review.timeout"] {
		t.Fatalf("expected review overrides recorded, got %+v", custom.Overrides)
	}

	// Non-agy harness without explicit model/effort leaves them empty (harness default) instead of leaking agy defaults.
	piDef, err := config.LoadInHome(write("pi_def", "review:\n  harness: pi\n"), home)
	if err != nil {
		t.Fatalf("pi default load: %v", err)
	}
	if diff := cmp.Diff(config.ReviewConfig{Harness: "pi", Model: "", Effort: "", Timeout: "20m"}, piDef.Config.Review); diff != "" {
		t.Fatalf("pi default review diff:\n%s", diff)
	}
	copilotExplicit, err := config.LoadInHome(write("copilot_explicit", "review:\n  harness: copilot\n  model: gpt-5\n  effort: max\n"), home)
	if err != nil {
		t.Fatalf("copilot explicit load: %v", err)
	}
	if diff := cmp.Diff(config.ReviewConfig{Harness: "copilot", Model: "gpt-5", Effort: "max", Timeout: "20m"}, copilotExplicit.Config.Review); diff != "" {
		t.Fatalf("copilot explicit review diff:\n%s", diff)
	}

	badCases := []struct {
		name string
		body string
		want string
	}{
		{"unknown key", "review:\n  unknown: x\n", "review.unknown: unknown setting"},
		{"invalid harness", "review:\n  harness: bogus\n", "review.harness"},
		{"leading dash model", "review:\n  model: -bad\n", "review.model"},
		{"empty model", "review:\n  model: \"   \"\n", "review.model"},
		{"control char model", "review:\n  model: \"bad\\nmodel\"\n", "review.model"},
		{"invalid effort", "review:\n  effort: turbo\n", "review.effort"},
		{"empty effort without suffix", "review:\n  effort: \"\"\n", "review.effort"},
		{"suffix plus explicit effort", "review:\n  model: gemini-neon-high\n  effort: low\n", "review.effort"},
		{"timeout zero", "review:\n  timeout: 0s\n", "review.timeout"},
		{"timeout too large", "review:\n  timeout: 25h\n", "review.timeout"},
		{"timeout overflow", "review:\n  timeout: \"999999999999999999999\"\n", "review.timeout"},
		{"timeout bogus", "review:\n  timeout: soon\n", "review.timeout"},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := config.LoadInHome(write("bad_"+strings.ReplaceAll(tc.name, " ", "_"), tc.body), home); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
	if _, _, err := config.ParseReviewTimeout("999999999999999999999"); err == nil || !strings.Contains(err.Error(), "<= 24h") {
		t.Fatalf("ParseReviewTimeout overflow err = %v, want <= 24h", err)
	}
}
