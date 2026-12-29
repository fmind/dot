package doctor_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/doctor"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/policy"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func writeFileMode(t *testing.T, p, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
}

func setupConfiguredAgents(t *testing.T, home string) {
	t.Helper()
	persona := filepath.Join(home, ".agents/AGENTS.md")
	writeFileMode(t, persona, "# Persona\n", 0o600)
	skill := filepath.Join(home, ".agents/skills/demo/SKILL.md")
	writeFileMode(t, skill, "---\nname: demo\ndescription: Demo.\n---\n", 0o600)
	for _, pair := range [][2]string{
		{".gemini/GEMINI.md", persona},
		{".gemini/config/skills", filepath.Join(home, ".agents/skills")},
		{".copilot/copilot-instructions.md", persona},
		{".pi/agent/AGENTS.md", persona},
	} {
		dst := filepath.Join(home, pair[0])
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(pair[1], dst); err != nil {
			t.Fatal(err)
		}
	}
	writeFileMode(t, filepath.Join(home, ".gemini/config/agents/fmind-review-code.md"), "ok\n", 0o600)
	writeFileMode(t, filepath.Join(home, ".copilot/agents/fmind-review-code.agent.md"), "ok\n", 0o600)
	writeFileMode(t, filepath.Join(home, ".pi/agent/agents/fmind-review-code.md"), "ok\n", 0o600)
}

func findCheck(checks []doctor.CheckResult, group, name string) (doctor.CheckResult, bool) {
	for _, c := range checks {
		if c.Group == group && c.Name == name {
			return c, true
		}
	}
	return doctor.CheckResult{}, false
}

func TestHeadroomAndFlagConflicts(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GOMODCACHE", filepath.Join(home, "go", "pkg", "mod"))
	t.Setenv("GOCACHE", filepath.Join(home, ".cache", "go-build"))
	t.Setenv("UV_CACHE_DIR", filepath.Join(home, ".cache", "uv"))
	t.Setenv("MISE_DATA_DIR", filepath.Join(home, ".local", "share", "mise"))

	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home

	if _, ok := errors.AsType[*errs.UsageError](doctor.Run(t.Context(), s, doctor.Options{Headroom: true, Fix: true})); !ok {
		t.Fatal("expected usage error for --headroom --fix")
	}
	if _, ok := errors.AsType[*errs.UsageError](doctor.Run(t.Context(), s, doctor.Options{Headroom: true, Deep: true})); !ok {
		t.Fatal("expected usage error for --headroom --deep")
	}
	if _, ok := errors.AsType[*errs.UsageError](doctor.Run(t.Context(), s, doctor.Options{Details: true})); !ok {
		t.Fatal("expected usage error for --details without --headroom")
	}
	if _, ok := errors.AsType[*errs.UsageError](doctor.Run(t.Context(), s, doctor.Options{Headroom: true, Details: true, Quiet: true})); !ok {
		t.Fatal("expected usage error for --details with --quiet")
	}

	out.Reset()
	s.Runner = &testkit.FakeRunner{
		WhichFn: func(name string) (string, bool) { return "/usr/bin/" + name, name == "docker" },
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[0] == "docker" {
				return runner.CommandResult{Stdout: "Images\t1.2GB\t500MB\n"}, nil
			}
			return runner.CommandResult{ReturnCode: 1}, nil
		},
	}
	if err := doctor.Run(t.Context(), s, doctor.Options{Headroom: true, Details: true, AsJSON: true}); err != nil {
		if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
			t.Fatalf("unexpected headroom details error: %v", err)
		}
	}
	var detDoc struct {
		Caches []doctor.CacheUsage `json:"caches"`
	}
	if err := json.Unmarshal(out.Bytes(), &detDoc); err != nil || len(detDoc.Caches) == 0 {
		t.Fatalf("unexpected headroom details json: %v %s", err, out.String())
	}
	out.Reset()
	if err := doctor.Run(t.Context(), s, doctor.Options{Headroom: true, Details: true}); err != nil {
		if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
			t.Fatalf("unexpected headroom details text error: %v", err)
		}
	}
	if !strings.Contains(out.String(), "CACHE") {
		t.Fatalf("expected CACHE table in headroom --details text: %q", out.String())
	}
	out.Reset()

	err := doctor.Run(t.Context(), s, doctor.Options{Headroom: true, AsJSON: true})
	if err != nil {
		if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	var doc struct {
		Scope  string               `json:"scope"`
		Checks []doctor.CheckResult `json:"checks"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Scope != "headroom" || len(doc.Checks) < 2 {
		t.Fatalf("unexpected headroom doc: %+v", doc)
	}
	for _, c := range doc.Checks {
		if c.Condition == "" {
			t.Fatalf("headroom check %s missing condition: %+v", c.Name, c)
		}
	}

	out.Reset()
	err = doctor.Run(t.Context(), s, doctor.Options{Headroom: true, Quiet: true})
	if err != nil {
		if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
			t.Fatalf("unexpected headroom text error: %v", err)
		}
	}
	if !strings.Contains(out.String(), "headroom:") {
		t.Fatalf("expected headroom summary line, got %q", out.String())
	}
}

func TestDoctorSecretsFixAndAgentsAndInstall(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GOOGLE_WORKSPACE_CLI_CONFIG_DIR", "")
	t.Setenv("SONARQUBE_CLI_KEYCHAIN_FILE", "")

	// Insecure signing key without .pub, insecure dual signing key, insecure dot/secrets, gws, and sonar dirs.
	sshKey := filepath.Join(home, ".ssh/id_ed25519_signing")
	writeFileMode(t, sshKey, "key\n", 0o644)
	dualKey := filepath.Join(home, ".ssh/id_ed25519_signing_personal")
	writeFileMode(t, dualKey, "dual-key\n", 0o644)
	dotSecDir := filepath.Join(home, ".config/dot/secrets")
	writeFileMode(t, filepath.Join(dotSecDir, "API_KEY"), "val\n", 0o644)
	if err := os.Chmod(dotSecDir, 0o755); err != nil {
		t.Fatal(err)
	}
	gwsDir := filepath.Join(home, ".config/gws")
	writeFileMode(t, filepath.Join(gwsDir, "token.json"), "{}\n", 0o644)
	writeFileMode(t, filepath.Join(gwsDir, "notes.txt"), "ok\n", 0o644)
	sonarDir := filepath.Join(home, ".sonar/sonarqube-cli")
	writeFileMode(t, filepath.Join(sonarDir, "tokens.json"), "{}\n", 0o600)
	writeFileMode(t, filepath.Join(sonarDir, "config.toml"), "ok = true\n", 0o644)
	writeFileMode(t, filepath.Join(sonarDir, "cache/entry.txt"), "cached\n", 0o644)
	if err := os.Chmod(filepath.Join(sonarDir, "cache"), 0o755); err != nil {
		t.Fatal(err)
	}
	legacyGcloudDir := filepath.Join(home, ".config/gcloud/legacy_credentials")
	writeFileMode(t, filepath.Join(legacyGcloudDir, "user@example.com/adc.json"), "{}\n", 0o644)
	if err := os.Chmod(legacyGcloudDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mcpTokens := filepath.Join(home, ".gemini/antigravity/mcp_oauth_tokens.json")
	writeFileMode(t, mcpTokens, "{}\n", 0o644)
	pupDir := filepath.Join(home, ".config/pup")
	writeFileMode(t, filepath.Join(pupDir, "token.json"), "{}\n", 0o644)
	if err := os.Chmod(pupDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Fake chezmoi source checkout with a stale .chezmoi.toml.tmpl relative to config mtime.
	src := filepath.Join(home, "src")
	writeFileMode(t, filepath.Join(src, "dot/go.mod"), "module example.com/dot\n", 0o644)
	writeFileMode(t, filepath.Join(src, ".chezmoi.toml.tmpl"), "# tmpl\n", 0o644)
	czCfg := filepath.Join(home, ".config/chezmoi/chezmoi.toml")
	writeFileMode(t, czCfg, "[data]\n", 0o600)
	oldTime := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(czCfg, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	commitTS := strconv.FormatInt(time.Now().Add(-time.Hour).Unix(), 10)

	setupConfiguredAgents(t, home)

	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	s.Runner = &testkit.FakeRunner{
		WhichFn: func(cmd string) (string, bool) {
			if cmd == "docker" {
				return "", false
			}
			return "/usr/bin/" + cmd, true
		},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			switch args[0] {
			case "chezmoi":
				return runner.CommandResult{Stdout: src + "\n"}, nil
			case "git":
				return runner.CommandResult{Stdout: commitTS + "\n"}, nil
			default:
				return runner.CommandResult{}, nil
			}
		},
	}

	// Read-only run reports insecure permissions and stale chezmoi config.
	err := doctor.Run(t.Context(), s, doctor.Options{AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected exit 1 on insecure secrets, got %v", err)
	}
	var doc struct {
		Passed bool                 `json:"passed"`
		Checks []doctor.CheckResult `json:"checks"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Passed {
		t.Fatalf("expected passed=false: %+v", doc.Checks)
	}
	for _, c := range doc.Checks {
		if c.Condition == "" {
			t.Fatalf("doctor check %s/%s missing condition: %+v", c.Group, c.Name, c)
		}
	}
	if c, ok := findCheck(doc.Checks, "auth", "authentication"); !ok || c.Status != "skip" || c.Condition != "skipped" {
		t.Fatalf("expected auth skip/skipped, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "secrets", "~/.ssh/id_ed25519_signing"); !ok || c.Status != "fail" || c.Condition != "insecure" {
		t.Fatalf("expected signing key fail/insecure, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "secrets", "~/.ssh/id_ed25519_signing.pub"); !ok || c.Status != "warn" || c.Condition != "missing" {
		t.Fatalf("expected missing .pub warn/missing, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "secrets", "~/.ssh/id_ed25519_signing_personal"); !ok || c.Status != "fail" || c.Condition != "insecure" {
		t.Fatalf("expected dual signing key fail/insecure, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "secrets", "~/.ssh/id_ed25519_signing_personal.pub"); !ok || c.Status != "warn" || c.Condition != "missing" {
		t.Fatalf("expected missing dual .pub warn/missing, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "secrets", "~/.config/gws"); !ok || c.Status != "fail" || c.Condition != "insecure" {
		t.Fatalf("expected gws fail/insecure, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "secrets", "~/.sonar/sonarqube-cli"); !ok || c.Status != "pass" || c.Condition != "healthy" {
		t.Fatalf("expected sonar pass/healthy, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "secrets", "~/.config/gcloud/legacy_credentials"); !ok || c.Status != "fail" || c.Condition != "insecure" {
		t.Fatalf("expected legacy_credentials fail/insecure, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "secrets", "~/.gemini/antigravity/mcp_oauth_tokens.json"); !ok || c.Status != "fail" || c.Condition != "insecure" {
		t.Fatalf("expected mcp_oauth_tokens.json fail/insecure, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "secrets", "~/.config/pup"); !ok || c.Status != "fail" || c.Condition != "insecure" {
		t.Fatalf("expected pup fail/insecure, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "resources", "disk"); !ok || c.Condition == "" {
		t.Fatalf("expected disk check with condition, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "docker", "docker"); !ok || c.Status != "skip" {
		t.Fatalf("expected docker skip, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "agents", "agy"); !ok || c.Status != "pass" {
		t.Fatalf("expected agy pass, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "install", "chezmoi-config"); !ok || c.Status != "warn" {
		t.Fatalf("expected chezmoi-config warn, got %+v (%v)", c, ok)
	}

	// --fix repairs file and directory modes cleanly.
	out.Reset()
	err = doctor.Run(t.Context(), s, doctor.Options{Fix: true, AsJSON: true})
	if err != nil {
		// Disk headroom in sandbox may fail, so check secrets directly below.
		if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
			t.Fatalf("unexpected --fix error: %v", err)
		}
	}
	doc.Checks = nil
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"~/.ssh/id_ed25519_signing", "~/.ssh/id_ed25519_signing_personal", "~/.config/dot/secrets", "~/.config/gcloud/legacy_credentials", "~/.config/gws"} {
		if c, ok := findCheck(doc.Checks, "secrets", name); !ok || c.Status != "pass" || c.Condition != "healthy" {
			t.Fatalf("expected %s repaired pass/healthy, got %+v (%v)", name, c, ok)
		}
	}
	if info, err := os.Stat(filepath.Join(sonarDir, "config.toml")); err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("non-secret sonar config.toml mutated: info=%v err=%v", info, err)
	}
	if info, err := os.Stat(filepath.Join(sonarDir, "cache")); err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("non-secret sonar cache dir mutated: info=%v err=%v", info, err)
	}
	if info, err := os.Stat(sshKey); err != nil {
		t.Fatalf("stat signing key: %v", err)
	} else if info.Mode().Perm() != 0o600 {
		t.Fatalf("signing key mode = %v, want 0600", info.Mode().Perm())
	}
	if info, err := os.Stat(filepath.Join(gwsDir, "notes.txt")); err != nil {
		t.Fatalf("stat notes.txt: %v", err)
	} else if info.Mode().Perm() != 0o644 {
		t.Fatalf("non-secret gws file should be untouched, got %v", info.Mode().Perm())
	}
}

func TestDoctorRejectsSymlinkedSecretAncestor(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GOOGLE_WORKSPACE_CLI_CONFIG_DIR", "")
	t.Setenv("SONARQUBE_CLI_KEYCHAIN_FILE", "")

	outside := t.TempDir()
	outsideSecrets := filepath.Join(outside, "secrets")
	writeFileMode(t, filepath.Join(outsideSecrets, "API_KEY"), "val\n", 0o644)
	if err := os.Chmod(outsideSecrets, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".config"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(home, ".config/dot")); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	s.Runner = &testkit.FakeRunner{WhichFn: func(string) (string, bool) { return "", false }}

	if err := doctor.Run(t.Context(), s, doctor.Options{Fix: true, AsJSON: true}); err == nil {
		t.Fatal("expected failure on symlinked ~/.config/dot ancestor")
	}
	var doc struct {
		Checks []doctor.CheckResult `json:"checks"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if c, ok := findCheck(doc.Checks, "secrets", "~/.config/dot/secrets"); !ok || c.Status != "fail" || c.Condition != "insecure" || !strings.Contains(strings.ToLower(c.Details), "symlink") {
		t.Fatalf("expected symlink fail/insecure for ~/.config/dot/secrets, got %+v (%v)", c, ok)
	}
	if info, err := os.Stat(outsideSecrets); err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("doctor --fix mutated external dir through symlink ancestor: mode=%v err=%v", info.Mode().Perm(), err)
	}
}

func TestDoctorDeepToolsAuthDockerAndQuietText(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", "")
	t.Setenv("CLOUDSDK_AUTH_CREDENTIAL_FILE_OVERRIDE", "")
	t.Setenv("CLOUDSDK_AUTH_ACCESS_TOKEN", "")
	t.Setenv("SSH_TTY", "")
	t.Setenv("SSH_CONNECTION", "")
	t.Setenv("DISPLAY", ":0")

	// Plaintext hosts.yml triggers gh warn on desktop, while missing agents trigger fail.
	ghPayload := `{"hosts":{"github.com":[{"active":true,"state":"success","scopes":"` + strings.Join(policy.GitHubScopes, ", ") + `","tokenSource":"/tmp/hosts.yml"}]}}`

	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	s.Runner = &testkit.FakeRunner{
		WhichFn: func(cmd string) (string, bool) {
			if cmd == "ast-grep" || cmd == "chezmoi" {
				return "", false
			}
			return "/usr/bin/" + cmd, true
		},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			base := filepath.Base(args[0])
			switch base {
			case "mise":
				if len(args) > 1 && args[1] == "bin-paths" {
					return runner.CommandResult{Stdout: "/usr/bin\n"}, nil
				}
				return runner.CommandResult{Stdout: "mise 1.0\n"}, nil
			case "docker":
				return runner.CommandResult{ReturnCode: 1, Stderr: "daemon down"}, nil
			case "gh":
				if len(args) > 1 && args[1] == "auth" {
					return runner.CommandResult{Stdout: ghPayload}, nil
				}
				return runner.CommandResult{Stdout: "gh 2.0\n"}, nil
			case "gcloud":
				if len(args) > 1 && args[1] == "auth" {
					if len(args) > 2 && args[2] == "application-default" {
						return runner.CommandResult{}, &errs.TimeoutError{Command: "gcloud"}
					}
					return runner.CommandResult{Stdout: "ya29.token\n"}, nil
				}
				return runner.CommandResult{ReturnCode: 1, Stderr: "broken binary\n"}, nil
			case "gws":
				if len(args) > 1 && args[1] == "auth" {
					return runner.CommandResult{Stdout: `{"auth_method":"none","token_valid":false}`}, nil
				}
				return runner.CommandResult{}, &errs.TimeoutError{Command: "gws"}
			case "duckdb":
				return runner.CommandResult{}, errors.New("exec format error")
			case "go":
				if len(args) != 2 || args[1] != "version" {
					return runner.CommandResult{ReturnCode: 2, Stderr: "flag provided but not defined: -version\n"}, nil
				}
				return runner.CommandResult{Stdout: "go version go1.27.5 darwin/arm64\n"}, nil
			default:
				return runner.CommandResult{Stdout: "ok\n"}, nil
			}
		},
	}

	err := doctor.Run(t.Context(), s, doctor.Options{Deep: true, AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected exit 1, got %v", err)
	}
	var doc struct {
		Checks []doctor.CheckResult `json:"checks"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if c, ok := findCheck(doc.Checks, "auth", "gh"); !ok || c.Status != "warn" {
		t.Fatalf("expected gh plaintext warn, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "auth", "gcloud"); !ok || c.Status != "pass" {
		t.Fatalf("expected gcloud pass, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "auth", "gcloud-adc"); !ok || c.Status != "fail" || !strings.Contains(c.Details, "timed out") {
		t.Fatalf("expected gcloud-adc timeout fail, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "auth", "gws"); !ok || c.Status != "fail" || c.Condition != "unauthenticated" {
		t.Fatalf("expected gws unauthenticated fail, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "docker", "docker"); !ok || c.Status != "warn" {
		t.Fatalf("expected docker warn, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "tools", "ast-grep"); !ok || c.Condition != "missing" {
		t.Fatalf("expected ast-grep missing, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "tools", "gcloud"); !ok || !strings.Contains(c.Details, "broken binary") {
		t.Fatalf("expected gcloud broken probe, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "tools", "gws"); !ok || !strings.Contains(c.Details, "timed out") {
		t.Fatalf("expected gws timeout probe, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "tools", "duckdb"); !ok || !strings.Contains(c.Details, "capability probe failed (exec format error)") {
		t.Fatalf("expected duckdb error detail, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "tools", "go"); !ok || c.Status != "pass" {
		t.Fatalf("expected go version probe to pass, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "agents", "agy"); !ok || c.Status != "fail" {
		t.Fatalf("expected unconfigured agy fail, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "install", "dot"); !ok || c.Status != "skip" {
		t.Fatalf("expected chezmoi-absent install skip, got %+v (%v)", c, ok)
	}

	// Text and quiet text render tables and summary verdict cleanly.
	out.Reset()
	_ = doctor.Run(t.Context(), s, doctor.Options{Deep: false, Quiet: false})
	if !strings.Contains(out.String(), "GROUP") || !strings.Contains(out.String(), "tools (") {
		t.Fatalf("expected workstation table with collapsed tools, got:\n%s", out.String())
	}
	if strings.Contains(out.String(), "all checked tools ready") {
		t.Fatalf("mixed tools output must not claim all checked tools ready:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "checked tools ready") {
		t.Fatalf("expected partial tools ready summary, got:\n%s", out.String())
	}
	// When every tool passes, the collapsed row says "all checked tools ready".
	sAll := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	sAll.Home = home
	sAll.Runner = &testkit.FakeRunner{}
	out.Reset()
	_ = doctor.Run(t.Context(), sAll, doctor.Options{Deep: false, Quiet: false})
	if !strings.Contains(out.String(), "all checked tools ready") {
		t.Fatalf("expected all checked tools ready when 0 tools fail, got:\n%s", out.String())
	}
	out.Reset()
	_ = doctor.Run(t.Context(), s, doctor.Options{Deep: false, Quiet: true})
	if !strings.Contains(out.String(), "doctor:") {
		t.Fatalf("expected quiet doctor summary, got:\n%s", out.String())
	}
}

func TestDoctorToolsIncludesGoAndGolangciLint(t *testing.T) {
	t.Parallel()

	if !slices.Contains(policy.DoctorTools, "go") || !slices.Contains(policy.DoctorTools, "golangci-lint") || !slices.Contains(policy.DoctorTools, "witr") {
		t.Fatalf("DoctorTools missing go, golangci-lint, or witr: %v", policy.DoctorTools)
	}
	if !slices.IsSorted(policy.DoctorTools) {
		t.Fatalf("DoctorTools must remain sorted: %v", policy.DoctorTools)
	}
	if got := fsx.ParseMiseBinPaths("/a/bin\n/b/bin\n"); got != "/a/bin:/b/bin" {
		t.Fatalf("ParseMiseBinPaths = %q, want /a/bin:/b/bin", got)
	}
	if got := fsx.ParseMiseBinPaths("relative/bin\n"); got != "" {
		t.Fatalf("ParseMiseBinPaths relative = %q, want empty", got)
	}
}

func TestMemoryParsersAndUnstampedOrMissingVersion(t *testing.T) {
	t.Parallel()

	mem, ok := doctor.ParseMemInfoBytes([]byte("MemTotal: 16384 kB\nMemAvailable: 4096 kB\n"))
	if !ok || mem != 4096*1024 {
		t.Fatalf("ParseMemInfoBytes = (%d, %v), want (%d, true)", mem, ok, 4096*1024)
	}
	if _, ok := doctor.ParseMemInfoBytes([]byte("MemTotal: 16384 kB\n")); ok {
		t.Fatal("expected ParseMemInfoBytes failure without MemAvailable")
	}

	vmText := "Mach Virtual Memory Statistics: (page size of 16384 bytes)\nPages free: 10.\nPages inactive: 20.\nPages speculative: 5.\n"
	vm, ok := doctor.ParseVMStatBytes(vmText)
	if !ok || vm != 35*16384 {
		t.Fatalf("ParseVMStatBytes = (%d, %v), want (%d, true)", vm, ok, 35*16384)
	}
	if _, ok := doctor.ParseVMStatBytes("no page size header"); ok {
		t.Fatal("expected ParseVMStatBytes failure without header")
	}
}

func TestDoctorExpandsGWSEnvOverrideAgainstInjectedHome(t *testing.T) {
	realHome := t.TempDir()
	injectedHome := t.TempDir()
	t.Setenv("HOME", realHome)
	t.Setenv("GOOGLE_WORKSPACE_CLI_CONFIG_DIR", "~/custom-gws")
	t.Setenv("SONARQUBE_CLI_KEYCHAIN_FILE", "")

	gwsDir := filepath.Join(injectedHome, "custom-gws")
	writeFileMode(t, filepath.Join(gwsDir, "token.json"), "{}\n", 0o644)

	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = injectedHome
	s.Runner = &testkit.FakeRunner{WhichFn: func(string) (string, bool) { return "", false }}

	_ = doctor.Run(t.Context(), s, doctor.Options{AsJSON: true})
	var doc struct {
		Checks []doctor.CheckResult `json:"checks"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if c, ok := findCheck(doc.Checks, "secrets", "~/custom-gws"); !ok || c.Status != "fail" {
		t.Fatalf("expected custom-gws under injectedHome to fail insecure perms, got %+v (%v) in %+v", c, ok, doc.Checks)
	}
}

func TestDoctorHeadroomDetailsDockerAndTimeout(t *testing.T) {
	home := t.TempDir()
	t.Setenv("GOMODCACHE", filepath.Join(home, "go", "pkg", "mod"))
	t.Setenv("GOCACHE", filepath.Join(home, ".cache", "go-build"))
	t.Setenv("UV_CACHE_DIR", filepath.Join(home, ".cache", "uv"))
	t.Setenv("MISE_DATA_DIR", filepath.Join(home, ".local", "share", "mise"))
	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	s.Runner = &testkit.FakeRunner{
		WhichFn: func(cmd string) (string, bool) { return "/usr/bin/" + cmd, cmd == "docker" },
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if len(args) >= 3 && args[1] == "system" && args[2] == "df" {
				return runner.CommandResult{Stdout: "Images\t2.0GB\t1.0GB (50%)\nBuild Cache\t9.5GB\t9.5GB\n"}, nil
			}
			return runner.CommandResult{}, nil
		},
	}
	if err := doctor.Run(t.Context(), s, doctor.Options{Headroom: true, Details: true, AsJSON: true}); err != nil {
		// Disk headroom in sandbox may fail, so inspect JSON caches directly if SilentExitError.
		if _, ok := errors.AsType[*errs.SilentExitError](err); !ok {
			t.Fatalf("unexpected headroom details error: %v", err)
		}
	}
	var doc struct {
		Caches []doctor.CacheUsage `json:"caches"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	var sawImages, sawBuildCache bool
	for _, c := range doc.Caches {
		if c.Name == "docker-images" && c.Human == "2.0GB" && c.Details == "reclaimable 1.0GB (50%)" {
			sawImages = true
		}
		if c.Name == "docker-build-cache" && c.Human == "9.5GB" && c.Details == "reclaimable 9.5GB" {
			sawBuildCache = true
		}
	}
	if !sawImages || !sawBuildCache {
		t.Fatalf("expected docker-images and docker-build-cache in %+v", doc.Caches)
	}

	out.Reset()
	s.Runner = &testkit.FakeRunner{
		WhichFn: func(cmd string) (string, bool) { return "/usr/bin/" + cmd, cmd == "docker" },
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if len(args) >= 3 && args[1] == "system" && args[2] == "df" {
				return runner.CommandResult{}, &errs.TimeoutError{Command: "docker"}
			}
			return runner.CommandResult{}, nil
		},
	}
	if err := doctor.Run(t.Context(), s, doctor.Options{Headroom: true, Details: true, AsJSON: true}); err != nil {
		if _, ok := errors.AsType[*errs.SilentExitError](err); !ok {
			t.Fatalf("unexpected timeout headroom error: %v", err)
		}
	}
	doc.Caches = nil
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	sawTimeout := false
	for _, c := range doc.Caches {
		if c.Name == "docker" && c.Human == "?" && c.Details == "timed out" {
			sawTimeout = true
		}
	}
	if !sawTimeout {
		t.Fatalf("expected docker timeout cache entry in %+v", doc.Caches)
	}

	// Canceled context propagates context.Canceled without emitting output.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	out.Reset()
	if err := doctor.Run(ctx, s, doctor.Options{Headroom: true, Details: true, AsJSON: true}); !errors.Is(err, context.Canceled) || out.Len() != 0 {
		t.Fatalf("canceled headroom = (err=%v, out=%q), want (context.Canceled, empty)", err, out.String())
	}

	// Explicit s.Timeout propagates to docker system df and mise ls --prunable.
	var gotDockerTimeout, gotMiseTimeout time.Duration
	s.Timeout = 2 * time.Second
	s.Runner = &testkit.FakeRunner{
		WhichFn: func(cmd string) (string, bool) { return "/usr/bin/" + cmd, cmd == "docker" || cmd == "mise" },
		RunFn: func(args []string, opts runner.RunOptions) (runner.CommandResult, error) {
			switch filepath.Base(args[0]) {
			case "docker":
				gotDockerTimeout = opts.Timeout
			case "mise":
				gotMiseTimeout = opts.Timeout
			}
			return runner.CommandResult{}, nil
		},
	}
	out.Reset()
	_ = doctor.Run(t.Context(), s, doctor.Options{Headroom: true, Details: true, AsJSON: true})
	if gotDockerTimeout != 2*time.Second || gotMiseTimeout != 2*time.Second {
		t.Fatalf("probe timeouts = (docker=%v, mise=%v), want (2s, 2s)", gotDockerTimeout, gotMiseTimeout)
	}
}

func TestDoctorAuthScopeMismatchReportsCondition(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	s.Runner = &testkit.FakeRunner{
		WhichFn: func(cmd string) (string, bool) { return "/usr/bin/" + cmd, cmd == "gh" || cmd == "gws" },
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			switch filepath.Base(args[0]) {
			case "gh":
				return runner.CommandResult{Stdout: `{"hosts":{"github.com":[{"active":true,"state":"success","login":"fmind","scopes":"repo","tokenSource":"keyring"}]}}`}, nil
			case "gws":
				return runner.CommandResult{Stdout: `{"user":"u@fmind.dev","token_valid":true,"scopes":["https://www.googleapis.com/auth/drive.readonly"]}`}, nil
			default:
				return runner.CommandResult{}, nil
			}
		},
	}
	_ = doctor.Run(t.Context(), s, doctor.Options{Only: []string{"auth"}, AsJSON: true})
	var doc struct {
		Checks []doctor.CheckResult `json:"checks"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"gh", "gws"} {
		c, ok := findCheck(doc.Checks, "auth", name)
		if !ok || c.Condition != "scopes_mismatch" || strings.Contains(c.Details, "NOT authenticated") || !strings.Contains(c.Details, "missing:") {
			t.Fatalf("%s check = %+v (found=%v), want condition=scopes_mismatch with missing scopes", name, c, ok)
		}
	}
}
