package claims_test

import (
	"encoding/json/v2"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/go-claims"

	"github.com/fmind/dot/dot/internal/report"
)

var modCLI = claims.Module{
	Title:       "CLI",
	Description: "Shared exit-code, JSON error envelope, and configuration loading contracts.",
}

func TestCLIContracts(t *testing.T) {
	t.Parallel()

	modCLI.Test(t, claims.Spec{
		ID:          "CLI-CONTRACTS",
		Title:       "CLI enforces exit codes and JSON error envelopes",
		Description: "Invalid flags, extra arguments, and unknown commands exit 2 with empty stdout, emit structured JSON error envelopes when `--json` is active, honor `--json=false` overrides, and avoid treating flag values resembling `-j` as JSON mode.",
		Tags:        []string{"cli"},
		Requires:    []string{"ARCH-BOUNDARIES"},
	}, func(c *claims.C) {
		c.Rules(
			claims.Reject("usage errors exit 2 with structured JSON error envelopes", func() {
				home, env := newIsolatedHome(c)
				res := runDot(c, home, env, "config", "--json", "unexpected")
				if res.ExitCode != 2 || res.Stdout != "" {
					c.Fatalf("expected exit 2 and empty stdout, got (%q, %q, %d)", res.Stdout, res.Stderr, res.ExitCode)
				}
				var envDoc report.ErrorEnvelope
				if err := json.Unmarshal([]byte(res.Stderr), &envDoc); err != nil || envDoc.ErrorCode != "usage_error" || envDoc.Message == "" {
					c.Fatalf("unexpected usage envelope: err=%v body=%q", err, res.Stderr)
				}
			}),
			claims.Reject("operational errors exit 1 with coded JSON error envelopes", func() {
				home, env := newIsolatedHome(c)
				missingCfg := filepath.Join(home, "missing.yaml")
				res := runDot(c, home, env, "config", "--config", missingCfg, "--json")
				if res.ExitCode != 1 || res.Stdout != "" {
					c.Fatalf("expected exit 1 and empty stdout, got (%q, %q, %d)", res.Stdout, res.Stderr, res.ExitCode)
				}
				var envDoc report.ErrorEnvelope
				if err := json.Unmarshal([]byte(res.Stderr), &envDoc); err != nil || envDoc.ErrorCode != "not_found" {
					c.Fatalf("unexpected not_found envelope: err=%v body=%q", err, res.Stderr)
				}
			}),
			claims.Accept("later --json=false reverts errors to plain text", func() {
				home, env := newIsolatedHome(c)
				res := runDot(c, home, env, "config", "--json", "--json=false", "unexpected")
				if res.ExitCode != 2 || res.Stdout != "" || !strings.HasPrefix(res.Stderr, "dot: ") {
					c.Fatalf("expected plain-text exit 2, got (%q, %q, %d)", res.Stdout, res.Stderr, res.ExitCode)
				}
			}),
			claims.Accept("flag value resembling -j does not enable JSON mode", func() {
				home, env := newIsolatedHome(c)
				res := runDot(c, home, env, "context", "--project", "-j")
				if res.ExitCode != 1 || res.Stdout != "" || strings.HasPrefix(strings.TrimSpace(res.Stderr), "{") {
					c.Fatalf("expected plain-text exit 1, got (%q, %q, %d)", res.Stdout, res.Stderr, res.ExitCode)
				}
			}),
		)
	})
}

func TestCLIConfigLoading(t *testing.T) {
	t.Parallel()

	modCLI.Test(t, claims.Spec{
		ID:          "CLI-CONFIG",
		Title:       "Config loads defaults and validates dot.yaml strictly",
		Description: "`dot config` falls back to built-in defaults when `~/.config/dot.yaml` is absent, reads valid YAML files, and rejects unknown keys, YAML aliases, and invalid schema entries without echoing rejected values.",
		Tags:        []string{"cli", "config", "security"},
		Requires:    []string{"CLI-CONTRACTS"},
	}, func(c *claims.C) {
		c.Rules(
			claims.Accept("reports built-in defaults when config file is absent", func() {
				home, env := newIsolatedHome(c)
				res := runDot(c, home, env, "config", "--json")
				if res.ExitCode != 0 || res.Stderr != "" {
					c.Fatalf("config defaults failed (%d): %s", res.ExitCode, res.Stderr)
				}
				var doc struct {
					Source string `json:"source"`
					Config struct {
						Pull struct {
							Directories []string `json:"directories"`
						} `json:"pull"`
					} `json:"config"`
				}
				if err := json.Unmarshal([]byte(res.Stdout), &doc); err != nil || doc.Source != "defaults" || len(doc.Config.Pull.Directories) == 0 {
					c.Fatalf("unexpected config defaults JSON: err=%v body=%q", err, res.Stdout)
				}
			}),
			claims.Accept("loads explicit valid dot.yaml file", func() {
				home, env := newIsolatedHome(c)
				cfgPath := filepath.Join(home, "custom.yaml")
				writeFile(c, cfgPath, "pull:\n  directories:\n    - ~/code\ntrust:\n  github_owners:\n    - example-org\n")
				res := runDot(c, home, env, "config", "--config", cfgPath, "--json")
				if res.ExitCode != 0 || res.Stderr != "" || !strings.Contains(res.Stdout, `"source":"file"`) || !strings.Contains(res.Stdout, `"example-org"`) {
					c.Fatalf("config file load failed (%d): out=%q err=%q", res.ExitCode, res.Stdout, res.Stderr)
				}
			}),
			claims.Reject("rejects unknown fields, YAML aliases, and invalid domains without echoing values", func() {
				home, env := newIsolatedHome(c)
				badDomain := "BAD_DOMAIN_SENTINEL"
				cases := []struct {
					name string
					yaml string
					leak string
				}{
					{"unknown field", "unknown_key: true\n", ""},
					{"yaml alias", "pull: &p\n  directories: [~/a]\nother: *p\n", ""},
					{"invalid domain", "privacy:\n  allowed_email_domains:\n    - " + badDomain + "\n", badDomain},
				}
				for _, tc := range cases {
					cfgPath := filepath.Join(home, strings.ReplaceAll(tc.name, " ", "_")+".yaml")
					writeFile(c, cfgPath, tc.yaml)
					res := runDot(c, home, env, "config", "--config", cfgPath, "--json")
					if res.ExitCode != 1 || res.Stdout != "" {
						c.Fatalf("%s: expected exit 1, got (%q, %q, %d)", tc.name, res.Stdout, res.Stderr, res.ExitCode)
					}
					if tc.leak != "" && strings.Contains(res.Stderr, tc.leak) {
						c.Fatalf("%s: rejected value leaked in stderr: %q", tc.name, res.Stderr)
					}
				}
			}),
		)
	})
}
