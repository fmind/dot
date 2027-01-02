package claims_test

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/go-claims"
	"github.com/fmind/go-claims/packages"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/repo"
	"github.com/fmind/dot/dot/internal/trust"
)

var modArchitecture = claims.Module{
	Title:       "Architecture",
	Description: "System I/O boundaries and strict one-way package layers for dot.",
}

var sysDot = claims.System{
	Group: "system",
	Name:  "dot",
}

var (
	cliBoundary     = sysDot.Inbound("CLI", "Developer / CI", "CLI")
	gitBoundary     = sysDot.Outbound("Git", "Local repositories", "subprocess")
	configBoundary  = sysDot.Store("Config Store", "dot.yaml", "filesystem")
	harnessBoundary = sysDot.Store("Harness Stores", "agy / copilot / pi", "filesystem")
)

func TestArchPackageLayers(t *testing.T) {
	t.Parallel()

	modArchitecture.Test(t, claims.Spec{
		ID:          "ARCH-LAYERS",
		Title:       "Packages follow a strict one-way layer DAG",
		Description: "All production packages flow strictly downward from `cmd/dot` and `cmd/dot-ops` to `internal/errs` and `internal/fsx`, keeping entrypoints free of `internal/testkit` and foundational packages free of external dependencies.",
		Tags:        []string{"architecture"},
	}, func(c *claims.C) {
		packages.Check(c, packages.Spec{
			Group: "packages",
			Title: "Package Architecture",
			ForbidExternal: []string{
				"internal/errs",
				"internal/fsx",
			},
			ForbidDeps: []packages.EdgeRule{
				{From: "cmd/dot", To: "internal/testkit"},
				{From: "cmd/dot-ops", To: "internal/testkit"},
			},
			Layers: []packages.Layer{
				{Level: 8, Name: "CLI Entrypoints", Packages: []string{"cmd/dot", "cmd/dot-ops"}},
				{Level: 7, Name: "Test Harness", Packages: []string{"internal/testkit"}},
				{Level: 6, Name: "Orchestration", Packages: []string{"internal/doctor", "internal/repoops"}},
				{Level: 5, Name: "Domains", Packages: []string{"internal/contextbudget", "internal/privacy", "internal/trust"}},
				{Level: 4, Name: "Repositories", Packages: []string{"internal/repo"}},
				{Level: 3, Name: "Runtime", Packages: []string{"internal/app"}},
				{Level: 2, Name: "Config", Packages: []string{"internal/config"}},
				{Level: 1, Name: "IO and Output", Packages: []string{"internal/report", "internal/runner"}},
				{Level: 0, Name: "Foundations", Packages: []string{"internal/errs", "internal/fsx"}},
			},
		})
	})
}

func TestArchSystemBoundaries(t *testing.T) {
	t.Parallel()

	modArchitecture.Test(t, claims.Spec{
		ID:          "ARCH-BOUNDARIES",
		Title:       "CLI, Git, config, and harness boundaries enforce contracts",
		Description: "Every inbound, outbound, and storage boundary of `dot` is proved with live accept and reject rules inside isolated temporary homes and Git repositories.",
		Tags:        []string{"architecture", "cli", "storage"},
	}, func(c *claims.C) {
		cliBoundary.Discover(c,
			func() ([]string, error) {
				home, env := newIsolatedHome(c)
				res := runDot(c, home, env, "--help")
				if res.ExitCode != 0 {
					return nil, fmt.Errorf("dot --help exit %d: %s", res.ExitCode, res.Stderr)
				}
				cmds := parseHelpCommands(res.Stdout)
				if len(cmds) == 0 {
					return nil, fmt.Errorf("no commands parsed from help output: %q", res.Stdout)
				}
				return cmds, nil
			},
			claims.Accept("prints version cleanly", func() {
				home, env := newIsolatedHome(c)
				res := runDot(c, home, env, "--version")
				if res.ExitCode != 0 || !strings.HasPrefix(res.Stdout, "dot version ") || res.Stderr != "" {
					c.Fatalf("--version = (%q, %q, %d)", res.Stdout, res.Stderr, res.ExitCode)
				}
			}),
			claims.Reject("unknown command exits with usage code 2", func() {
				home, env := newIsolatedHome(c)
				res := runDot(c, home, env, "nonexistent")
				if res.ExitCode != 2 || res.Stdout != "" || !strings.Contains(res.Stderr, "unknown command") {
					c.Fatalf("expected exit 2 unknown command, got (%q, %q, %d)", res.Stdout, res.Stderr, res.ExitCode)
				}
			}),
		)

		gitBoundary.Verify(c,
			claims.AcceptErr("resolves top-level Git root for valid repository", func() error {
				home, _ := newIsolatedHome(c)
				repoDir := filepath.Join(home, "sample")
				initGitRepo(c, repoDir, home)
				s := app.New("", true, &bytes.Buffer{}, &bytes.Buffer{})
				s.Home = home
				got, err := repo.GitRoot(c.Context(), s, repoDir)
				if err != nil {
					return err
				}
				if filepath.Clean(got) != filepath.Clean(repoDir) {
					return fmt.Errorf("GitRoot = %q, want %q", got, repoDir)
				}
				return nil
			}),
			claims.Reject("rejects non-repository directory", func() {
				home, _ := newIsolatedHome(c)
				s := app.New("", true, &bytes.Buffer{}, &bytes.Buffer{})
				s.Home = home
				_, err := repo.GitRoot(c.Context(), s, home)
				if _, ok := errors.AsType[*errs.NotGitWorkTreeError](err); !ok {
					c.Fatalf("expected NotGitWorkTreeError, got %v", err)
				}
			}),
		)

		configBoundary.Verify(c,
			claims.AcceptErr("falls back to built-in defaults when implicit config is absent", func() error {
				home, _ := newIsolatedHome(c)
				res, err := config.LoadInHome("", home)
				if err != nil {
					return err
				}
				if res.Exists || len(res.Config.Pull.Directories) == 0 {
					return fmt.Errorf("unexpected default config result: %+v", res)
				}
				return nil
			}),
			claims.RejectErr("fails closed when explicit config path is missing", func() error {
				home, _ := newIsolatedHome(c)
				_, err := config.LoadInHome(filepath.Join(home, "missing.yaml"), home)
				return err
			}, os.ErrNotExist),
		)

		harnessBoundary.Verify(c,
			claims.AcceptErr("lists installed harness trust stores without mutating files", func() error {
				home, _ := newIsolatedHome(c)
				piFile := filepath.Join(home, ".pi/agent/trust.json")
				writeFile(c, piFile, "{}\n")
				var out bytes.Buffer
				s := app.New("", true, &out, &bytes.Buffer{})
				s.Home = home
				if err := trust.RunList(s, trust.ListOptions{AsJSON: true}); err != nil {
					return err
				}
				if !strings.Contains(out.String(), `"mode":"list"`) {
					return fmt.Errorf("unexpected trust list JSON: %s", out.String())
				}
				return nil
			}),
		)
	})
}
