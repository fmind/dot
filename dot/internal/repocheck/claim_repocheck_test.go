package repocheck_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/go-claims"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/repocheck"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

var modHygiene = claims.Module{
	Slug:        "hygiene",
	Title:       "Repository hygiene enforcement",
	Description: "AST typed-map enforcement and isolated Go tool module requirements enforced by dot check repo.",
}

func TestClaimRepocheckDynamicMapsAndIsolatedTools(t *testing.T) {
	t.Parallel()
	modHygiene.Test(t, claims.Spec{
		ID:          "DOT-REPOCHECK-001",
		Title:       "Go repository hygiene enforces typed maps and isolated tool modules",
		Description: "dot check repo flags unannotated map[string]any/interface{} in production Go and requires isolated tools/govulncheck.mod and tools/capslock.mod files.",
		Tags:        []string{"hygiene", "go"},
	}, func(c *claims.C) {
		home := c.TempDir()
		src := filepath.Join(home, "dot")
		write := func(rel, body string) {
			c.Helper()
			full := filepath.Join(home, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
				c.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
				c.Fatal(err)
			}
		}

		var out bytes.Buffer
		var runErr error

		c.Step("Set up a Go repository with untyped maps and a root tool directive", func() {
			write("dot/mise.toml", "min_version = \"2026.12.12\"\n[vars]\ngovulncheck_version = \"v1.11.0\"\n")
			write("dot/mise.lock", "[[tools.go]]\nversion = \"1.27.5\"\n")
			write("dot/dot/tools/govulncheck.mod", "module example.com/dot/tools/govulncheck\n\ngo 1.27\n\nrequire golang.org/x/vuln v1.11.0 // indirect\n")
			write("dot/dot/tools/capslock.mod", "module example.com/dot/tools/capslock\n\ngo 1.27\n\nrequire github.com/google/capslock v0.3.4 // indirect\n")
			write("dot/dot_agents/AGENTS.md", "# Global\n")
			write("dot/skills/demo/SKILL.md", "---\nname: demo\ndescription: Demo.\n---\n")
			write("app/go.mod", "module example.com/app\n\ngo 1.27\n\ntool golang.org/x/vuln/cmd/govulncheck\n")
			write("app/mise.toml", "min_version = \"2026.12.12\"\n[settings]\nminimum_release_age = \"2d\"\n[tool_config]\nlocked = true\n[task_config]\ndir = \"{{config_root}}\"\n[env]\nGOTOOLCHAIN = \"local\"\n")
			write("app/mise.lock", "")
			write("app/.betterleaks.toml", "")
			write("app/main.go", "package main\nvar untyped map[string]any\n//allow:dynamic-map dynamic payload\nvar ok map[string]any\n")
		})

		c.Step("Run repocheck against the repository", func() {
			r := &testkit.FakeRunner{
				Bins: map[string]string{"git": "/usr/bin/git"},
				RunFn: func(_ []string, opts runner.RunOptions) (runner.CommandResult, error) {
					return runner.CommandResult{Stdout: opts.Dir + "\n"}, nil
				},
			}
			st := &app.State{Home: home, Runner: r, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}, NoColor: true}
			runErr = repocheck.Run(c.Context(), st, repocheck.Options{
				Paths:       []string{filepath.Join(home, "app")},
				Source:      src,
				SkipContext: true,
			})
		})

		c.Step("Verify repocheck fails closed with actionable drift messages", func() {
			if runErr == nil {
				c.Fatal("expected repocheck drift error")
			}
			got := out.String()
			for _, want := range []string{
				"1 unannotated map[string]any/interface{}",
				"move tool golang.org/x/vuln/cmd/govulncheck to tools/govulncheck.mod",
				"missing tools/capslock.mod",
			} {
				if !strings.Contains(got, want) {
					c.Fatalf("missing drift %q in output:\n%s", want, got)
				}
			}
		})
	})
}
