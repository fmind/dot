package config_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/report"
)

func TestLoadDefaultsAndStrictValidation(t *testing.T) {
	t.Parallel()
	home := t.TempDir()

	res, err := config.LoadInHome("", home)
	if err != nil {
		t.Fatalf("Load default: %v", err)
	}
	if res.Exists || len(res.Config.Pull.Directories) != 1 || res.Config.Pull.Directories[0] != "~/fmind" {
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
		{"retired auth section", "auth:\n  login: [github]\n", "auth: unknown setting"},
		{"retired review section", "review:\n  model: x\n", "review: unknown setting"},
		{"retired agy_projects", "trust:\n  agy_projects: [~/a]\n", "trust.agy_projects: unknown setting"},
		{"unknown key", "extra_field: 1\n", "extra_field: unknown setting"},
		{"deeply nested yaml", "a:\n  " + strings.Repeat("[", 70) + strings.Repeat("]", 70) + "\n", "nesting depth"},
		{"excessive nodes", "privacy:\n  allowed_tokens:\n" + strings.Repeat("    - tok\n", 10005), "node count"},
		{"duplicate key", "pull:\n  directories: [~/a]\n  directories: [~/b]\n", "duplicate YAML key"},
		{"non-string scalar key", "123: foo\n", "keys must be strings"},
		{"multi doc", "pull: {}\n---\npull: {}\n", "exactly one YAML document"},
		{"relative workspace", "pull:\n  directories: [rel/dir]\n", "pull.directories.0"},
		{"whitespace workspace", "pull:\n  directories: [\"~/   \"]\n", "pull.directories.0"},
		{"bad github owner", "trust:\n  github_owners: [\"-bad\"]\n", "trust.github_owners.0"},
		{"long github owner", "trust:\n  github_owners: [" + strings.Repeat("a", 40) + "]\n", "at most 39"},
		{"non-string token", "privacy:\n  allowed_tokens: [123]\n", "must be a string"},
		{"empty token", "privacy:\n  allowed_tokens: [\"\"]\n", "privacy.allowed_tokens.0"},
		{"padded token", "privacy:\n  allowed_tokens: [\" padded \"]\n", "privacy.allowed_tokens.0"},
		{"newline token", "privacy:\n  allowed_tokens: [\"bad\\ntok\"]\n", "privacy.allowed_tokens.0"},
		{"duplicate token case insensitive", "privacy:\n  allowed_tokens: [PublicName, publicname]\n", "duplicate"},
		{"bad email domain", "privacy:\n  allowed_email_domains: [BAD]\n", "privacy.allowed_email_domains.0"},
		{"bad yaml", "pull: [\n", "invalid YAML"},
		{"yaml alias", "pull: &p\n  directories: [~/a]\nother: *p\n", "YAML aliases are not supported"},
		{"secret not echoed", "trust:\n  github_owners: [bad$secretvalue!]\n", "does not match required format"},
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

	nullSections := filepath.Join(home, "null_sections.yaml")
	if err := os.WriteFile(nullSections, []byte("pull: null\ntrust:\nprivacy: null\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	nullRes, err := config.LoadInHome(nullSections, home)
	if err != nil || len(nullRes.Config.Pull.Directories) != 1 {
		t.Fatalf("known null sections = (%+v, %v)", nullRes, err)
	}

	for name, body := range map[string]string{"empty.yaml": "", "null_doc.yaml": "null\n"} {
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

func TestPositiveOverridesAndWriteReport(t *testing.T) {
	t.Parallel()
	home := t.TempDir()

	cfgPath := filepath.Join(home, "full.yaml")
	body := strings.Join([]string{
		"pull:",
		"  directories: [~/code, /opt/repos]",
		"trust:",
		"  github_owners: [fmind, acme-org]",
		"privacy:",
		"  allowed_tokens: [publictoken]",
		"  deny_tokens: [secretclient]",
		"  allowed_email_domains: [acme.example]",
		"",
	}, "\n")
	if err := os.WriteFile(cfgPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := config.LoadInHome(cfgPath, home)
	if err != nil {
		t.Fatalf("LoadInHome full: %v", err)
	}
	if diff := cmp.Diff([]string{"~/code", "/opt/repos"}, res.Config.Pull.Directories); diff != "" {
		t.Fatalf("pull.directories diff:\n%s", diff)
	}
	if diff := cmp.Diff([]string{"fmind", "acme-org"}, res.Config.Trust.GitHubOwners); diff != "" {
		t.Fatalf("trust.github_owners diff:\n%s", diff)
	}
	if diff := cmp.Diff([]string{"publictoken"}, res.Config.Privacy.AllowedTokens); diff != "" {
		t.Fatalf("privacy.allowed_tokens diff:\n%s", diff)
	}

	var jsonOut, textOut bytes.Buffer
	if err := config.WriteReport(res, &jsonOut, home, report.ColorNever, true); err != nil {
		t.Fatalf("WriteReport json: %v", err)
	}
	var doc struct {
		Path   string        `json:"path"`
		Source string        `json:"source"`
		Config config.Config `json:"config"`
	}
	if err := json.Unmarshal(jsonOut.Bytes(), &doc); err != nil {
		t.Fatalf("decode WriteReport json: %v", err)
	}
	if doc.Source != "file" || doc.Path != cfgPath {
		t.Fatalf("unexpected WriteReport json: %+v", doc)
	}

	if err := config.WriteReport(res, &textOut, home, report.ColorNever, false); err != nil {
		t.Fatalf("WriteReport text: %v", err)
	}
	for _, want := range []string{"pull.directories", "trust.github_owners", "privacy.allowed_tokens", "file"} {
		if !strings.Contains(textOut.String(), want) {
			t.Fatalf("WriteReport text missing %q:\n%s", want, textOut.String())
		}
	}
}
