package claims_test

import (
	"encoding/json/v2"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/go-claims"
)

var modContext = claims.Module{
	Title:       "Context Budgets",
	Description: "Context budget measurement and duplicate discovery checks for instructions, skills, and subagents.",
}

func TestContextBudgetContracts(t *testing.T) {
	t.Parallel()

	modContext.Test(t, claims.Spec{
		ID:          "CTX-BUDGET",
		Title:       "Context command checks budgets, duplicates, and conflicting flags",
		Description: "`dot context --check` accepts clean workspaces within token budgets, fails on duplicate skill names, and rejects conflicting flags such as `--quiet` with `--details` or positional paths combined with `--project`.",
		Tags:        []string{"cli", "context"},
		Requires:    []string{"CLI-CONTRACTS"},
	}, func(c *claims.C) {
		c.Rules(
			claims.Accept("passes clean project scope within token budget", func() {
				home, env := newIsolatedHome(c)
				project := filepath.Join(home, "project")
				writeFile(c, filepath.Join(project, "AGENTS.md"), "# Project\n\nKeep changes minimal.\n")
				res := runDot(c, home, env, "context", "--check", "--json", project)
				if res.ExitCode != 0 || res.Stderr != "" {
					c.Fatalf("context --check failed (%d): %s", res.ExitCode, res.Stderr)
				}
				var doc struct {
					Passed bool `json:"passed"`
				}
				if err := json.Unmarshal([]byte(res.Stdout), &doc); err != nil || !doc.Passed {
					c.Fatalf("expected passed=true, got err=%v body=%q", err, res.Stdout)
				}
			}),
			claims.Reject("fails --check when duplicate skill names exist", func() {
				home, env := newIsolatedHome(c)
				skillDoc := "---\nname: demo-skill\ndescription: Demo.\n---\n"
				writeFile(c, filepath.Join(home, ".agents/skills/demo-skill/SKILL.md"), skillDoc)
				project := filepath.Join(home, "project")
				writeFile(c, filepath.Join(project, ".agents/skills/demo-skill/SKILL.md"), skillDoc)
				res := runDot(c, home, env, "context", "--check", "--json", project)
				if res.ExitCode != 1 || !strings.Contains(res.Stdout, "demo-skill") {
					c.Fatalf("expected duplicate failure for demo-skill, got (%q, %q, %d)", res.Stdout, res.Stderr, res.ExitCode)
				}
			}),
			claims.Reject("rejects conflicting --quiet/--details and positional/--project flags", func() {
				home, env := newIsolatedHome(c)
				for _, args := range [][]string{
					{"context", "--quiet", "--details", home},
					{"context", "--project", home, home},
				} {
					res := runDot(c, home, env, args...)
					if res.ExitCode != 2 || res.Stdout != "" {
						c.Fatalf("dot %v: expected exit 2, got (%q, %q, %d)", args, res.Stdout, res.Stderr, res.ExitCode)
					}
				}
			}),
		)
	})
}
