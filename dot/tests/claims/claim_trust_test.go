package claims_test

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/go-claims"
)

var modTrust = claims.Module{
	Title:       "Trust",
	Description: "Additive folder trust, listing, forbidden-path refusal, and stale-entry pruning across agent harnesses.",
}

func TestTrustLifecycleContracts(t *testing.T) {
	t.Parallel()

	modTrust.Test(t, claims.Spec{
		ID:          "TRUST-LIFECYCLE",
		Title:       "Trust previews, applies, lists, refuses HOME, and prunes stale entries",
		Description: "`dot trust` respects `--dry-run` and `-n`, records trusted folders additively, lists entries via `list`/`ls`, refuses trusting the home directory, and removes stale entries on `prune`.",
		Tags:        []string{"cli", "security", "storage"},
		Requires:    []string{"CLI-CONFIG"},
	}, func(c *claims.C) {
		c.Rules(
			claims.Accept("dry-run leaves files untouched while apply trusts and lists", func() {
				home, env := newIsolatedHome(c)
				proj := filepath.Join(home, "proj")
				if err := os.MkdirAll(proj, 0o700); err != nil {
					c.Fatalf("mkdir proj: %v", err)
				}
				piFile := filepath.Join(home, ".pi/agent/trust.json")
				writeFile(c, piFile, "{}\n")

				dryRes := runDot(c, home, env, "trust", "--dry-run", "--json", proj)
				if dryRes.ExitCode != 0 || !strings.Contains(dryRes.Stdout, `"would_trust"`) {
					c.Fatalf("trust --dry-run failed (%d): out=%q err=%q", dryRes.ExitCode, dryRes.Stdout, dryRes.Stderr)
				}
				afterDry, err := os.ReadFile(piFile)
				if err != nil || string(afterDry) != "{}\n" {
					c.Fatalf("dry-run mutated %s: %q (err=%v)", piFile, string(afterDry), err)
				}

				applyRes := runDot(c, home, env, "trust", "--json", proj)
				if applyRes.ExitCode != 0 || !strings.Contains(applyRes.Stdout, `"trusted"`) {
					c.Fatalf("trust apply failed (%d): out=%q err=%q", applyRes.ExitCode, applyRes.Stdout, applyRes.Stderr)
				}
				listRes := runDot(c, home, env, "trust", "ls", "--json")
				if listRes.ExitCode != 0 || !strings.Contains(listRes.Stdout, `"mode":"list"`) {
					c.Fatalf("trust ls failed (%d): out=%q err=%q", listRes.ExitCode, listRes.Stdout, listRes.Stderr)
				}
			}),
			claims.Reject("refuses trusting the home directory itself", func() {
				home, env := newIsolatedHome(c)
				writeFile(c, filepath.Join(home, ".pi/agent/trust.json"), "{}\n")
				res := runDot(c, home, env, "trust", "--json", home)
				if res.ExitCode != 1 || res.Stdout != "" || !strings.Contains(res.Stderr, "home directory") {
					c.Fatalf("expected home directory refusal, got (%q, %q, %d)", res.Stdout, res.Stderr, res.ExitCode)
				}
			}),
			claims.Accept("parent --dry-run keeps prune read-only while prune removes stale entries", func() {
				home, env := newIsolatedHome(c)
				piFile := filepath.Join(home, ".pi/agent/trust.json")
				staleBody := "{\"/nonexistent/stale\":true}\n"
				writeFile(c, piFile, staleBody)

				dryRes := runDot(c, home, env, "trust", "-n", "prune", "--json")
				if dryRes.ExitCode != 0 || !strings.Contains(dryRes.Stdout, `"mode":"dry_run"`) {
					c.Fatalf("trust -n prune failed (%d): out=%q err=%q", dryRes.ExitCode, dryRes.Stdout, dryRes.Stderr)
				}
				gotDry, err := os.ReadFile(piFile)
				if err != nil || string(gotDry) != staleBody {
					c.Fatalf("-n prune mutated %s: %q (err=%v)", piFile, string(gotDry), err)
				}

				pruneRes := runDot(c, home, env, "trust", "prune", "--json")
				if pruneRes.ExitCode != 0 {
					c.Fatalf("trust prune failed (%d): out=%q err=%q", pruneRes.ExitCode, pruneRes.Stdout, pruneRes.Stderr)
				}
				var doc struct {
					Mode   string `json:"mode"`
					Passed bool   `json:"passed"`
				}
				if err := json.Unmarshal([]byte(pruneRes.Stdout), &doc); err != nil || doc.Mode != "prune" || !doc.Passed {
					c.Fatalf("unexpected prune JSON: err=%v body=%q", err, pruneRes.Stdout)
				}
				gotAfter, err := os.ReadFile(piFile)
				if err != nil || strings.Contains(string(gotAfter), "/nonexistent/stale") {
					c.Fatalf("stale entry remained after prune: %q (err=%v)", string(gotAfter), err)
				}
			}),
		)
	})
}
