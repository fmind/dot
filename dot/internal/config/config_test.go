package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"

	"github.com/fmind/dot/dot/internal/config"
)

func TestLoadDefaultsAndStrictValidation(t *testing.T) {
	t.Parallel()
	home := t.TempDir()

	res, err := config.LoadInHome("", home)
	if err != nil {
		t.Fatalf("Load default: %v", err)
	}
	if res.Exists || res.Config.SchemaVersion != 3 || len(res.Config.Auth.Login) != 3 {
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
		{"bad schema", "schema_version: 2\n", "schema_version: must be 3"},
		{"null schema", "schema_version: null\n", "schema_version: must be an integer"},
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
		{"multi doc", "schema_version: 3\n---\nschema_version: 3\n", "exactly one YAML document"},
		{"relative workspace", "pull:\n  directories: [rel/dir]\n", "pull.directories.0"},
		{"empty login", "auth:\n  login: []\n", "at least one provider"},
		{"forbidden scope", "auth:\n  workspace:\n    extra_scopes: [https://mail.google.com/]\n", "forbidden"},
		{"cloud-platform", "auth:\n  workspace:\n    extra_scopes: [cloud-platform]\n", "forbidden"},
		{"non-string token", "privacy:\n  allowed_tokens: [123]\n", "must be a string"},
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
	if nullRes.Config.SchemaVersion != 3 || len(nullRes.Config.Auth.Login) != 3 {
		t.Fatalf("unexpected defaults for known null sections: %+v", nullRes.Config)
	}
}

func FuzzCheckDuplicateKeys(f *testing.F) {
	f.Add([]byte("schema_version: 3\n"))
	f.Add([]byte("a: &a\n  b: *a\n"))
	f.Add([]byte("a: &a [1, 2]\nb: [*a, *a]\n"))
	f.Fuzz(func(_ *testing.T, data []byte) {
		_, _, _ = config.DecodeSingleYAMLDocument(data, "fuzz.yaml")
	})
}

func FuzzExpandGoogleScope(f *testing.F) {
	f.Add("analytics.readonly")
	f.Add("https://mail.google.com/")
	f.Add("email")
	f.Add("javascript:alert(1)")
	f.Fuzz(func(t *testing.T, scope string) {
		once := config.ExpandGoogleScope(scope)
		twice := config.ExpandGoogleScope(once)
		if twice != once {
			t.Fatalf("not idempotent: %q -> %q -> %q", scope, once, twice)
		}
		if config.IsValidGoogleScope(once) {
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
