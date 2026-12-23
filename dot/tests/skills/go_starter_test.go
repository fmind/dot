//go:build starter

package skills_test

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"encoding/json/v2"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

func materializeGoShared(tb testing.TB, project string, env []string, repl map[string]string) {
	tb.Helper()
	runStarterOK(tb, project, env, nil, 0, "git", "init", "-q", "-b", "main")
	writeFile(tb, project, "README.md", "# Starter Go\n")
	files := map[string]string{
		"LICENSE":                        "skills/github/references/project-license/templates/MIT",
		".gitattributes":                 "skills/go/references/foundation/templates/gitattributes",
		".gitignore":                     "skills/go/references/foundation/templates/gitignore",
		".ignore":                        "skills/go/references/foundation/templates/ignore",
		"AGENTS.md":                      "skills/go/references/foundation/templates/AGENTS.md.template",
		"mise.toml":                      "skills/go/references/foundation/templates/mise.toml",
		"lefthook.yml":                   "skills/go/references/foundation/templates/lefthook.yml",
		".golangci.yml":                  "skills/go/references/foundation/templates/golangci.yml",
		"dprint.jsonc":                   "skills/mise/templates/dprint.jsonc",
		".betterleaks.toml":              "skills/code-security/templates/betterleaks.toml",
		".github/workflows/ci.yml":       "skills/github/references/ci-cd/templates/ci-go.yml",
		".github/workflows/security.yml": "skills/github/references/ci-cd/templates/security-go.yml",
		".github/arbitre.yaml":           "skills/github/templates/arbitre.yaml",
		".github/dependabot.yml":         "skills/github/templates/dependabot-go.yml",
		"go.mod":                         "skills/go/references/foundation/templates/go.mod.template",
		"startergo.go":                   "skills/go/references/foundation/templates/lib.go.template",
		"startergo_test.go":              "skills/go/references/foundation/templates/lib_test.go.template",
	}
	for dst, src := range files {
		writeFile(tb, project, dst, renderTemplate(tb, src, repl))
	}
}

func populateGoProfile(tb testing.TB, project string, env []string, profile string, repl map[string]string) {
	tb.Helper()
	switch profile {
	case "library":
	case "cli":
		writeFile(tb, project, "cmd/starter-go/main.go", renderTemplate(tb, "skills/go/references/cli/templates/main.go.template", repl))
		writeFile(tb, project, "cmd/starter-go/main_test.go", renderTemplate(tb, "skills/go/references/cli/templates/main_test.go.template", repl))
	case "tui":
		writeFile(tb, project, "internal/tui/tui.go", renderTemplate(tb, "skills/go/references/cli/templates/tui.go.template", repl))
		writeFile(tb, project, "internal/tui/tui_test.go", renderTemplate(tb, "skills/go/references/cli/templates/tui_test.go.template", repl))
		proxy := []string{"GOPROXY=https://proxy.golang.org"}
		runStarterOK(tb, project, env, proxy, 0, "go", "get",
			"charm.land/bubbletea/v2@v2.4.1",
			"charm.land/lipgloss/v2@v2.1.1",
			"charm.land/bubbles/v2@v2.2.2",
			"github.com/charmbracelet/colorprofile@v0.4.3",
		)
	case "web":
		writeFile(tb, project, "cmd/starter-go/main.go", renderTemplate(tb, "skills/go/references/http-api/templates/main.go.template", repl))
		writeFile(tb, project, "server.go", renderTemplate(tb, "skills/go/references/http-api/templates/server.go.template", repl))
		writeFile(tb, project, "server_test.go", renderTemplate(tb, "skills/go/references/http-api/templates/server_test.go.template", repl))
		writeFile(tb, project, "telemetry.go", renderTemplate(tb, "skills/go/references/foundation/templates/telemetry.go.template", repl))
		writeFile(tb, project, ".env.example", renderTemplate(tb, "skills/go/references/http-api/templates/env.example", repl))
	case "web-ui":
		writeFile(tb, project, "templates/layout.templ", renderTemplate(tb, "skills/go/references/web-ui/templates/layout.templ.template", repl))
		writeFile(tb, project, "templates/home.templ", renderTemplate(tb, "skills/go/references/web-ui/templates/home.templ.template", repl))
		writeFile(tb, project, "assets/styles.css", renderTemplate(tb, "skills/go/references/web-ui/templates/styles.css", repl))
		writeFile(tb, project, "static/app.css", "body { margin: 0; }\n")
		writeFile(tb, project, "server.go", renderTemplate(tb, "skills/go/references/web-ui/templates/server.go.template", repl))
		writeFile(tb, project, "server_test.go", renderTemplate(tb, "skills/go/references/web-ui/templates/server_test.go.template", repl))
		runStarterOK(tb, project, env, nil, 0, "go", "get", "github.com/a-h/templ@v0.3.1118")
		runStarterOK(tb, project, env, nil, 0, "go", "run", "github.com/a-h/templ/cmd/templ@v0.3.1118", "generate")
	case "mcp":
		writeFile(tb, project, "cmd/starter-go/main.go", renderTemplate(tb, "skills/agent-frameworks/references/mcp/templates/server.go.template", repl))
		writeFile(tb, project, "cmd/starter-go/server_test.go", renderTemplate(tb, "skills/agent-frameworks/references/mcp/templates/test_protocol.go.template", repl))
	default:
		writeFile(tb, project, "cmd/starter-go/main.go", renderTemplate(tb, "skills/agent-frameworks/templates/adk_go_main.go.template", repl))
	}
}

func TestGoStarterInstallCheckTestBuildAndEntrypoint(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	repl := map[string]string{
		"<owner>":       "example",
		"<slug>":        "starter-go",
		"<package>":     "startergo",
		"<import_path>": "github.com/example/starter-go",
		"<description>": "Starter Go application",
		"<holder>":      "Fixture Author",
		"<year>":        "2026",
	}
	for _, profile := range []string{"library", "cli", "tui", "web", "web-ui", "mcp", "adk"} {
		t.Run(profile, func(t *testing.T) {
			t.Parallel()
			testkit.AcquireHeavy(t)
			tmp := t.TempDir()
			project := filepath.Join(tmp, "starter-go")
			if err := os.MkdirAll(project, 0o755); err != nil {
				t.Fatal(err)
			}
			env := goStarterEnv(t, tmp)
			materializeGoShared(t, project, env, repl)
			populateGoProfile(t, project, env, profile, repl)
			runStarterOK(t, project, env, nil, 0, "go", "mod", "tidy")
			runStarterOK(t, project, env, nil, 0, "dprint", "fmt")
			runStarterOK(t, project, env, nil, 0, "dprint", "check")
			runStarterOK(t, project, env, nil, 0, "lefthook", "validate")
			runStarterOK(t, project, env, nil, 0, "lychee", "--offline", "--include-fragments", "--no-progress", "--extensions", "md", ".")
			runStarterOK(t, project, env, nil, 0, "typos", "--config", filepath.Join(root, "skills/docs/references/site/templates/typos.toml"))
			runStarterOK(t, project, env, nil, 0, "arbitre", "--strict-exit")
			runStarterOK(t, project, env, nil, 0, "betterleaks", "fs", ".", "--config", ".betterleaks.toml", "--redact=100", "--no-banner")
			runStarterOK(t, project, env, nil, 0, "golangci-lint", "config", "verify")
			runStarterOK(t, project, env, nil, 0, "golangci-lint", "fmt")
			runStarterOK(t, project, env, nil, 0, "golangci-lint", "fmt", "--diff")
			runStarterOK(t, project, env, nil, 0, "golangci-lint", "run", "./...")
			runStarterOK(t, project, env, nil, 0, "go", "mod", "tidy", "-diff")
			runStarterOK(t, project, env, nil, 0, "go", "mod", "verify")
			runStarterOK(t, project, env, nil, 0, "gotestsum", "--format", "pkgname", "--format-hide-empty-pkg", "--", "-race", "-count=1", "-shuffle=on", "./...")
			runStarterOK(t, project, env, []string{"CGO_ENABLED=0"}, 0, "go", "build", "-trimpath", "./...")
			if profile == "cli" || profile == "web" || profile == "mcp" {
				bin := filepath.Join(project, "bin/starter-go")
				runStarterOK(t, project, env, []string{"CGO_ENABLED=0"}, 0, "go", "build", "-o", bin, "./cmd/starter-go")
				if !strings.Contains(runStarterOK(t, project, env, nil, 0, bin, "--version"), "dev") {
					t.Fatal("missing dev in --version")
				}
				if !strings.Contains(runStarterOK(t, project, env, nil, 0, bin, "--help"), "starter-go") {
					t.Fatal("missing name in --help")
				}
				runStarterOK(t, project, env, nil, 2, bin, "--unknown-flag")
				if profile == "cli" {
					runStarterOK(t, project, env, nil, 2, bin, "unknown-subcommand")
					runStarterOK(t, project, env, nil, 2, bin, "greet", "--unknown-flag")
					if got := runStarterOK(t, project, env, []string{"GREET_NAME=Ada"}, 0, bin, "greet"); got != "Hello, Ada!\n" {
						t.Fatalf("greet = %q", got)
					}
					var msg struct {
						Message string `json:"message"`
					}
					raw := runStarterOK(t, project, env, []string{"GREET_NAME=Ada"}, 0, bin, "greet", "--json")
					if err := json.Unmarshal([]byte(raw), &msg); err != nil || msg.Message != "Hello, Ada!" {
						t.Fatalf("greet --json = %q (err=%v)", raw, err)
					}
					if !strings.Contains(runStarterOK(t, project, env, nil, 0, bin, "completion", "fish"), "complete") {
						t.Fatal("missing complete in fish completion")
					}
				}
			}
		})
	}
}

func TestGoReleaserStarterValidatesAndSnapshots(t *testing.T) {
	t.Parallel()
	testkit.AcquireHeavy(t)
	tmp := t.TempDir()
	project := filepath.Join(tmp, "release-go")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	env := goStarterEnv(t, tmp)
	repl := map[string]string{
		"<owner>":       "example",
		"<slug>":        "starter-go",
		"<package>":     "startergo",
		"<import_path>": "github.com/example/starter-go",
		"<description>": "Starter Go CLI release",
		"<holder>":      "Fixture Author",
		"<year>":        "2026",
	}
	materializeGoShared(t, project, env, repl)
	populateGoProfile(t, project, env, "cli", repl)
	writeFile(t, project, ".goreleaser.yaml", renderTemplate(t, "skills/go/references/release/templates/goreleaser.yaml", repl))
	runStarterOK(t, project, env, nil, 0, "go", "mod", "tidy")
	runStarterOK(t, project, env, nil, 0, "git", "config", "user.name", "Fixture Author")
	runStarterOK(t, project, env, nil, 0, "git", "config", "user.email", "fixture@example.invalid")
	runStarterOK(t, project, env, nil, 0, "git", "remote", "add", "origin", "https://github.com/example/starter-go.git")
	runStarterOK(t, project, env, nil, 0, "git", "add", ".")
	runStarterOK(t, project, env, nil, 0, "git", "commit", "-q", "-m", "initial")
	runStarterOK(t, project, env, nil, 0, "goreleaser", "check")
	runStarterOK(t, project, env, nil, 0, "goreleaser", "release", "--snapshot", "--clean")

	archives, err := filepath.Glob(filepath.Join(project, "dist", "*.tar.gz"))
	if err != nil || len(archives) != 4 {
		t.Fatalf("expected 4 archives, got %v (err=%v)", archives, err)
	}
	f, err := os.Open(archives[0])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	gr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = gr.Close() }()
	tr := tar.NewReader(gr)
	foundBin := false
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if hdr.Uname != "root" || hdr.Gname != "root" {
			t.Fatalf("archive member %s owner %s:%s, want root:root", hdr.Name, hdr.Uname, hdr.Gname)
		}
		if filepath.Base(hdr.Name) == "starter-go" {
			foundBin = true
			if hdr.Mode&0o777 != 0o755 {
				t.Fatalf("binary mode = %o, want 0755", hdr.Mode&0o777)
			}
		} else if hdr.Mode&0o777 != 0o644 {
			t.Fatalf("file %s mode = %o, want 0644", hdr.Name, hdr.Mode&0o777)
		}
	}
	if !foundBin {
		t.Fatal("archive missing starter-go binary")
	}
	if _, err := os.Stat(filepath.Join(project, "dist/checksums.txt")); err != nil {
		t.Fatalf("missing checksums.txt: %v", err)
	}
	zips, err := filepath.Glob(filepath.Join(project, "dist", "*.zip"))
	if err != nil || len(zips) != 2 {
		t.Fatalf("expected 2 windows zip archives, got %v (err=%v)", zips, err)
	}
	zr, err := zip.OpenReader(zips[0])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = zr.Close() }()
	var foundExe, foundLicense, foundReadme bool
	for _, zf := range zr.File {
		base := filepath.Base(zf.Name)
		switch {
		case base == "starter-go.exe":
			foundExe = true
		case strings.HasPrefix(base, "LICENSE"):
			foundLicense = true
		case strings.HasPrefix(base, "README"):
			foundReadme = true
		}
	}
	if !foundExe || !foundLicense || !foundReadme {
		t.Fatalf("zip %s missing expected entries: exe=%v license=%v readme=%v", zips[0], foundExe, foundLicense, foundReadme)
	}
}

func TestGoClaimsStarterGeneratesAndChecks(t *testing.T) {
	t.Parallel()
	testkit.AcquireHeavy(t)
	tmp := t.TempDir()
	project := filepath.Join(tmp, "claims-go")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	env := goStarterEnv(t, tmp)
	repl := map[string]string{
		"<owner>":       "example",
		"<slug>":        "starter-go",
		"<package>":     "startergo",
		"<import_path>": "github.com/example/starter-go",
		"<description>": "Starter Go library with go-claims",
		"<holder>":      "Fixture Author",
		"<year>":        "2026",
	}
	materializeGoShared(t, project, env, repl)
	const secret = "synth-starter-token-7419"
	writeFile(t, project, "claim_starter_test.go", "package startergo_test\n\nimport (\n\t\"testing\"\n\n\t\"github.com/fmind/go-claims\"\n\n\t\"github.com/example/starter-go\"\n)\n\nvar modStarter = claims.Module{\n\tSlug:        \"starter\",\n\tTitle:       \"Starter\",\n\tDescription: \"Greeting contract for the Go starter.\",\n}\n\nfunc TestStarterGreet(t *testing.T) {\n\tt.Parallel()\n\n\tmodStarter.Test(t, claims.Spec{\n\t\tID:    \"START-GREET\",\n\t\tTitle: \"Greet returns a formatted greeting\",\n\t}, func(c *claims.C) {\n\t\tc.Step(\"Greet Ada and mask synthetic token\", func() {\n\t\t\tgot, err := startergo.Greet(\"Ada\")\n\t\t\tif err != nil {\n\t\t\t\tc.Fatalf(\"unexpected error: %v\", err)\n\t\t\t}\n\t\t\tif got != \"Hello, Ada!\" {\n\t\t\t\tc.Fatalf(\"got %q, want %q\", got, \"Hello, Ada!\")\n\t\t\t}\n\t\t\tc.Record(\"greeting\", got)\n\t\t\tc.Record(\"token\", claims.Mask(\""+secret+"\"))\n\t\t})\n\t})\n}\n")
	proxy := []string{"GOPROXY=https://proxy.golang.org"}
	runStarterOK(t, project, env, proxy, 0, "go", "get", "github.com/fmind/go-claims@v0.2.4")
	runStarterOK(t, project, env, proxy, 0, "go", "get", "-tool", "github.com/fmind/go-claims/cmd/go-claims@v0.2.4")
	runStarterOK(t, project, env, proxy, 0, "go", "mod", "tidy")
	runStarterOK(t, project, env, nil, 0, "go", "tool", "go-claims", "generate", "-race", "./...")
	runStarterOK(t, project, env, nil, 0, "gotestsum", "--format", "pkgname", "--format-hide-empty-pkg", "--raw-command", "--", "go", "tool", "go-claims", "check", "-test-json", "-race", "./...", "--", "-shuffle=on")
	if prev := runStarterOK(t, project, env, nil, 0, "go", "tool", "go-claims", "preview", "-run", "TestStarterGreet", "./..."); !strings.Contains(prev, "START-GREET") {
		t.Fatalf("preview missing START-GREET: %s", prev)
	}
	for _, rel := range []string{"claims/README.md", "claims/starter.md", "claims/json/index.json", "claims/json/starter.json"} {
		data, err := os.ReadFile(filepath.Join(project, rel))
		if err != nil {
			t.Fatalf("missing %s: %v", rel, err)
		}
		if strings.Contains(string(data), secret) {
			t.Fatalf("%s leaked masked secret", rel)
		}
		if strings.HasSuffix(rel, ".md") && !strings.Contains(string(data), "<!-- Generated by go-claims. Do not edit. -->") {
			t.Fatalf("%s missing marker", rel)
		}
	}
}

func TestGoDockerfileStarterPassesTrivyConfig(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	tmp := t.TempDir()
	df := writeFile(t, tmp, "Dockerfile", renderTemplate(t, "skills/infra/references/containerize/templates/Dockerfile.go", map[string]string{"<slug>": "starter-go"}))
	runStarterOK(t, tmp, goStarterEnv(t, tmp), nil, 0, "trivy", "--quiet", "--config", filepath.Join(root, "skills/code-security/references/trivy/templates/trivy.yaml"), "config", "--severity", "MEDIUM,HIGH,CRITICAL", df)
}
