package claims_test

import (
	"encoding/json/v2"
	"slices"
	"testing"

	"github.com/fmind/go-claims"
)

var modDoctor = claims.Module{
	Title:       "Doctor",
	Description: "Read-only workstation health checks across sync, Git signing, agents, context, and trust.",
}

func TestDoctorContracts(t *testing.T) {
	t.Parallel()

	modDoctor.Test(t, claims.Spec{
		ID:          "DOC-HYGIENE",
		Title:       "Doctor emits grouped read-only checks and honors quiet filtering",
		Description: "`dot doctor --json` inspects sync and agent health inside an isolated home with explicit `sync`/`agents` groups and condition descriptions, and `--quiet` filters passing or skipped checks without altering exit semantics.",
		Tags:        []string{"cli", "doctor"},
		Requires:    []string{"CTX-BUDGET", "TRUST-LIFECYCLE"},
	}, func(c *claims.C) {
		c.Rules(
			claims.Accept("emits workstation scope with grouped checks", func() {
				home, env := newIsolatedHome(c)
				res := runDot(c, home, env, "doctor", "--json")
				if (res.ExitCode != 0 && res.ExitCode != 1) || res.Stderr != "" {
					c.Fatalf("doctor --json unexpected exit (%d): stderr=%q", res.ExitCode, res.Stderr)
				}
				var doc struct {
					Scope  string `json:"scope"`
					Checks []struct {
						Group     string `json:"group"`
						Name      string `json:"name"`
						Status    string `json:"status"`
						Condition string `json:"condition"`
					} `json:"checks"`
				}
				if err := json.Unmarshal([]byte(res.Stdout), &doc); err != nil {
					c.Fatalf("parse doctor JSON: %v\n%s", err, res.Stdout)
				}
				if doc.Scope != "workstation" || len(doc.Checks) == 0 {
					c.Fatalf("unexpected doctor report: %+v", doc)
				}
				var groups []string
				for _, ch := range doc.Checks {
					if ch.Condition == "" {
						c.Fatalf("doctor check %s/%s missing condition", ch.Group, ch.Name)
					}
					if !slices.Contains(groups, ch.Group) {
						groups = append(groups, ch.Group)
					}
				}
				if !slices.Contains(groups, "sync") || !slices.Contains(groups, "agents") {
					c.Fatalf("expected sync and agents groups, got %v", groups)
				}
			}),
			claims.Accept("quiet mode omits pass and skip checks", func() {
				home, env := newIsolatedHome(c)
				res := runDot(c, home, env, "doctor", "--quiet", "--json")
				if (res.ExitCode != 0 && res.ExitCode != 1) || res.Stderr != "" {
					c.Fatalf("doctor --quiet --json unexpected exit (%d): stderr=%q", res.ExitCode, res.Stderr)
				}
				var doc struct {
					Checks []struct {
						Status string `json:"status"`
					} `json:"checks"`
				}
				if err := json.Unmarshal([]byte(res.Stdout), &doc); err != nil {
					c.Fatalf("parse doctor quiet JSON: %v\n%s", err, res.Stdout)
				}
				for _, ch := range doc.Checks {
					if ch.Status != "fail" && ch.Status != "warn" {
						c.Fatalf("quiet mode included non-actionable check status %q", ch.Status)
					}
				}
			}),
		)
	})
}
