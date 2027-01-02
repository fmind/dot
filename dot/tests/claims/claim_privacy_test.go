package claims_test

import (
	"encoding/json/v2"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/go-claims"
)

var modPrivacy = claims.Module{
	Title:       "Privacy",
	Description: "Working-tree and staged Git privacy scanning against configured tokens and unapproved emails.",
}

func TestPrivacyScanContracts(t *testing.T) {
	t.Parallel()

	modPrivacy.Test(t, claims.Spec{
		ID:          "PRIV-SCAN",
		Title:       "Privacy scan flags denied tokens and staged leaks",
		Description: "`dot privacy` accepts clean repositories, rejects working-tree files containing configured `deny_tokens` or unapproved emails, catches leaks in staged Git blobs via `--staged`, and skips lockfiles.",
		Tags:        []string{"cli", "privacy", "security"},
		Requires:    []string{"CLI-CONFIG"},
	}, func(c *claims.C) {
		c.Rules(
			claims.Accept("passes clean repository and skips lockfiles", func() {
				home, env := newIsolatedHome(c)
				denyTok := "syn" + "client" + "tok"
				cfgPath := filepath.Join(home, "dot.yaml")
				writeFile(c, cfgPath, "privacy:\n  deny_tokens:\n    - "+denyTok+"\n")
				repoDir := filepath.Join(home, "clean")
				initGitRepo(c, repoDir, home)
				writeFile(c, filepath.Join(repoDir, "go.sum"), denyTok+"\n")
				res := runDot(c, repoDir, env, "privacy", "--config", cfgPath, "--json", repoDir)
				if res.ExitCode != 0 || res.Stderr != "" {
					c.Fatalf("privacy clean failed (%d): out=%q err=%q", res.ExitCode, res.Stdout, res.Stderr)
				}
				var doc struct {
					Passed bool `json:"passed"`
				}
				if err := json.Unmarshal([]byte(res.Stdout), &doc); err != nil || !doc.Passed {
					c.Fatalf("expected passed=true, got err=%v body=%q", err, res.Stdout)
				}
			}),
			claims.Reject("rejects configured deny_tokens in working tree and staged blobs", func() {
				home, env := newIsolatedHome(c)
				denyTok := "syn" + "secret" + "marker"
				cfgPath := filepath.Join(home, "dot.yaml")
				writeFile(c, cfgPath, "privacy:\n  deny_tokens:\n    - "+denyTok+"\n")
				repoDir := filepath.Join(home, "dirty")
				initGitRepo(c, repoDir, home)
				writeFile(c, filepath.Join(repoDir, "notes.txt"), "contains "+denyTok+"\n")

				wtRes := runDot(c, repoDir, env, "privacy", "--config", cfgPath, "--json", repoDir)
				if wtRes.ExitCode != 1 || !strings.Contains(wtRes.Stdout, "notes.txt") {
					c.Fatalf("expected working-tree finding, got (%q, %q, %d)", wtRes.Stdout, wtRes.Stderr, wtRes.ExitCode)
				}

				runGit(c, repoDir, home, "add", "notes.txt")
				stRes := runDot(c, repoDir, env, "privacy", "--config", cfgPath, "--staged", "--json", repoDir)
				if stRes.ExitCode != 1 || !strings.Contains(stRes.Stdout, "notes.txt") {
					c.Fatalf("expected staged finding, got (%q, %q, %d)", stRes.Stdout, stRes.Stderr, stRes.ExitCode)
				}
			}),
			claims.Reject("rejects unapproved email addresses in scanned files", func() {
				home, env := newIsolatedHome(c)
				repoDir := filepath.Join(home, "emails")
				initGitRepo(c, repoDir, home)
				badEmail := "alice" + "@" + "corp.private"
				writeFile(c, filepath.Join(repoDir, "contact.md"), badEmail+"\n")
				res := runDot(c, repoDir, env, "privacy", "--config=", "--json", repoDir)
				if res.ExitCode != 1 || !strings.Contains(res.Stdout, "contact.md") {
					c.Fatalf("expected email finding, got (%q, %q, %d)", res.Stdout, res.Stderr, res.ExitCode)
				}
			}),
		)
	})
}
