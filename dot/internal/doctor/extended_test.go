package doctor_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/doctor"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func TestDoctorExtendedChecksAndOnlyFilter(t *testing.T) {
	home := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(home); err == nil {
		home = resolved
	}
	t.Setenv("HOME", home)
	t.Setenv("GOOGLE_WORKSPACE_CLI_CONFIG_DIR", "")
	t.Setenv("SONARQUBE_CLI_KEYCHAIN_FILE", "")

	// Expanded optional secret file with insecure permissions.
	writeFileMode(t, filepath.Join(home, ".config/gh/hosts.yml"), "github.com: {}\n", 0o644)
	// Existing signing key for git-signing pass check.
	sigKey := filepath.Join(home, ".ssh/id_ed25519_signing")
	writeFileMode(t, sigKey, "key\n", 0o600)
	writeFileMode(t, sigKey+".pub", "pub\n", 0o600)

	// Fake chezmoi source with drifted Antigravity security floor.
	src := filepath.Join(home, "chezmoi-src")
	writeFileMode(t, filepath.Join(src, "configs/antigravity-settings.json"), `{"target":"~/.gemini/antigravity-cli/settings.json","mode":"0600","managed":{"permissions":{"deny":["read_file(.env)"]}}}`, 0o600)
	writeFileMode(t, filepath.Join(home, ".gemini/antigravity-cli/settings.json"), `{"trustedWorkspaces":["`+home+`"]}`, 0o600)

	// Global context budget exceeded.
	writeFileMode(t, filepath.Join(home, ".agents/AGENTS.md"), strings.Repeat("a", 21000), 0o600)

	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	s.Runner = &testkit.FakeRunner{
		WhichFn: func(name string) (string, bool) {
			return "/usr/bin/" + name, name == "chezmoi" || name == "git"
		},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			switch args[0] {
			case "chezmoi":
				return runner.CommandResult{Stdout: src + "\n"}, nil
			case "git":
				if slices.Contains(args, "--get-regexp") {
					if !slices.Contains(args, "--includes") {
						t.Fatalf("git config signing probe must pass --includes: %v", args)
					}
					return runner.CommandResult{Stdout: "gpg.format ssh\ncommit.gpgsign true\nuser.signingkey ~/.ssh/id_ed25519_signing\n"}, nil
				}
				return runner.CommandResult{}, nil
			default:
				return runner.CommandResult{}, nil
			}
		},
	}

	// Usage errors for --only.
	if _, ok := errors.AsType[*errs.UsageError](doctor.Run(t.Context(), s, doctor.Options{Only: []string{"bogus"}})); !ok {
		t.Fatal("expected UsageError for unknown --only group")
	}
	if _, ok := errors.AsType[*errs.UsageError](doctor.Run(t.Context(), s, doctor.Options{Headroom: true, Only: []string{"resources"}})); !ok {
		t.Fatal("expected UsageError for --headroom with --only")
	}

	err := doctor.Run(t.Context(), s, doctor.Options{Only: []string{"secrets,sync", "agents"}, AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
	var doc struct {
		Passed bool                 `json:"passed"`
		Checks []doctor.CheckResult `json:"checks"`
	}
	if uerr := json.Unmarshal(out.Bytes(), &doc); uerr != nil {
		t.Fatalf("decode doctor json: %v\n%s", uerr, out.String())
	}
	if doc.Passed {
		t.Fatalf("expected passed=false: %+v", doc.Checks)
	}
	for _, c := range doc.Checks {
		if c.Group != "secrets" && c.Group != "sync" && c.Group != "agents" {
			t.Fatalf("unexpected group outside --only filter: %+v", c)
		}
	}
	if c, ok := findCheck(doc.Checks, "secrets", "~/.config/gh/hosts.yml"); !ok || c.Status != "fail" || c.Condition != "insecure" {
		t.Fatalf("expected expanded optional secret hosts.yml fail/insecure, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "secrets", "git-signing"); !ok || c.Status != "pass" || c.Condition != "healthy" {
		t.Fatalf("expected git-signing pass/healthy, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "sync", "config-sync"); !ok || c.Status != "fail" || c.Condition != "drifted" {
		t.Fatalf("expected security-floor config-sync fail/drifted, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "agents", "context-budget"); !ok || c.Status != "fail" || c.Condition != "exceeded" {
		t.Fatalf("expected context-budget fail/exceeded, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "agents", "trust-hygiene"); !ok || c.Status != "fail" || c.Condition != "insecure" {
		t.Fatalf("expected trust-hygiene fail/insecure for $HOME, got %+v (%v)", c, ok)
	}
}

func TestDoctorTrustHygieneNonLocalForbiddenProjectHint(t *testing.T) {
	home := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(home); err == nil {
		home = resolved
	}
	t.Setenv("HOME", home)
	writeFileMode(t, filepath.Join(home, ".gemini/antigravity-cli/settings.json"), `{"trustedWorkspaces":[]}`, 0o600)
	cloudProj := `{"id":"cloud-bad","name":"Cloud","projectResources":{"resources":[{"folderUri":"file://` + home + `"}]}}`
	writeFileMode(t, filepath.Join(home, ".gemini/config/projects/cloud-bad.json"), cloudProj, 0o600)

	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	err := doctor.Run(t.Context(), s, doctor.Options{Only: []string{"agents"}, AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
	var doc struct {
		Checks []doctor.CheckResult `json:"checks"`
	}
	if uerr := json.Unmarshal(out.Bytes(), &doc); uerr != nil {
		t.Fatal(uerr)
	}
	c, ok := findCheck(doc.Checks, "agents", "trust-hygiene")
	if !ok || c.Status != "fail" || strings.Contains(c.Details, "dot trust prune") || !strings.Contains(c.Details, "non-local") {
		t.Fatalf("unexpected non-local forbidden trust-hygiene result: %+v (%v)", c, ok)
	}
}

func TestDoctorGitSigningMissingAndNonSecuritySyncWarnAndHeadroomDetails(t *testing.T) {
	home := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(home); err == nil {
		home = resolved
	}
	t.Setenv("HOME", home)
	t.Setenv("GOOGLE_WORKSPACE_CLI_CONFIG_DIR", "")
	t.Setenv("SONARQUBE_CLI_KEYCHAIN_FILE", "")
	t.Setenv("MISE_DATA_DIR", filepath.Join(home, ".local/share/mise"))
	t.Setenv("UV_CACHE_DIR", filepath.Join(home, ".cache/uv"))
	t.Setenv("GOMODCACHE", filepath.Join(home, "go/pkg/mod"))
	t.Setenv("GOCACHE", filepath.Join(home, ".cache/go-build"))

	src := filepath.Join(home, "chezmoi-src")
	writeFileMode(t, filepath.Join(src, "configs/pi-settings.json"), `{"target":"~/.pi/agent/settings.json","mode":"0600","managed":{"theme":"fmind"}}`, 0o600)
	writeFileMode(t, filepath.Join(home, ".local/share/mise/installs/node/20.0.0/bin/node"), "bin", 0o700)
	writeFileMode(t, filepath.Join(home, ".gemini/antigravity-cli/brain/s1/note.md"), "hi", 0o600)
	writeFileMode(t, filepath.Join(home, ".gemini/antigravity-cli/brain/s2/note.md"), "hi", 0o600)

	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	s.Runner = &testkit.FakeRunner{
		WhichFn: func(name string) (string, bool) {
			return "/usr/bin/" + name, name == "chezmoi" || name == "git" || name == "mise"
		},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			switch filepath.Base(args[0]) {
			case "chezmoi":
				return runner.CommandResult{Stdout: src + "\n"}, nil
			case "git":
				if slices.Contains(args, "--get-regexp") {
					return runner.CommandResult{Stdout: "gpg.format ssh\ncommit.gpgsign true\nuser.signingkey ~/.ssh/missing_key\n"}, nil
				}
				return runner.CommandResult{}, nil
			case "mise":
				if slices.Contains(args, "--prunable") {
					return runner.CommandResult{Stdout: "node 20.0.0\npython 3.13.0\n"}, nil
				}
				return runner.CommandResult{}, nil
			default:
				return runner.CommandResult{}, nil
			}
		},
	}

	_ = doctor.Run(t.Context(), s, doctor.Options{Only: []string{"secrets", "sync"}, AsJSON: true})
	var doc struct {
		Checks []doctor.CheckResult `json:"checks"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if c, ok := findCheck(doc.Checks, "secrets", "git-signing"); !ok || c.Status != "fail" || c.Condition != "missing" {
		t.Fatalf("expected missing signing key fail/missing, got %+v (%v)", c, ok)
	}
	if c, ok := findCheck(doc.Checks, "sync", "config-sync"); !ok || c.Status != "warn" || c.Condition != "drifted" {
		t.Fatalf("expected non-security config-sync warn/drifted, got %+v (%v)", c, ok)
	}

	out.Reset()
	_ = doctor.Run(t.Context(), s, doctor.Options{Headroom: true, Details: true, AsJSON: true})
	var hd struct {
		Caches []doctor.CacheUsage `json:"caches"`
	}
	if err := json.Unmarshal(out.Bytes(), &hd); err != nil {
		t.Fatal(err)
	}
	var sawPrunable, sawSessions bool
	for _, c := range hd.Caches {
		if c.Name == "mise-installs" && c.Details == "2 prunable" {
			sawPrunable = true
		}
		if c.Name == "agy-data" && c.Details == "2 sessions" {
			sawSessions = true
		}
	}
	if !sawPrunable || !sawSessions {
		t.Fatalf("expected mise-installs prunable and agy-data sessions details in %+v", hd.Caches)
	}
}

func TestDoctorBFCredentialsDir(t *testing.T) {
	home := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(home); err == nil {
		home = resolved
	}
	t.Setenv("HOME", home)
	t.Setenv("GOOGLE_WORKSPACE_CLI_CONFIG_DIR", "")
	t.Setenv("SONARQUBE_CLI_KEYCHAIN_FILE", "")

	bfDir := filepath.Join(home, ".config/bf/credentials")
	if err := os.MkdirAll(filepath.Join(bfDir, "nested"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(bfDir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFileMode(t, filepath.Join(bfDir, "good.json"), "{}\n", 0o600)

	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home

	// 0700 directory with 0600 file and nested subdir passes.
	_ = doctor.Run(t.Context(), s, doctor.Options{Only: []string{"secrets"}, AsJSON: true})
	var doc struct {
		Checks []doctor.CheckResult `json:"checks"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if c, ok := findCheck(doc.Checks, "secrets", "~/.config/bf/credentials"); !ok || c.Status != "pass" {
		t.Fatalf("expected bf/credentials pass, got %+v (%v)", c, ok)
	}

	// Add 0644 file: fails without --fix, repairs to 0600 with --fix.
	writeFileMode(t, filepath.Join(bfDir, "loose.json"), "{}\n", 0o644)
	out.Reset()
	_ = doctor.Run(t.Context(), s, doctor.Options{Only: []string{"secrets"}, AsJSON: true})
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if c, ok := findCheck(doc.Checks, "secrets", "~/.config/bf/credentials"); !ok || c.Status != "fail" || !strings.Contains(c.Details, "loose.json") {
		t.Fatalf("expected bf/credentials fail for loose.json, got %+v (%v)", c, ok)
	}

	out.Reset()
	_ = doctor.Run(t.Context(), s, doctor.Options{Only: []string{"secrets"}, Fix: true, AsJSON: true})
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if c, ok := findCheck(doc.Checks, "secrets", "~/.config/bf/credentials"); !ok || c.Status != "pass" || !strings.Contains(c.Details, "repaired") {
		t.Fatalf("expected bf/credentials repaired pass, got %+v (%v)", c, ok)
	}
}

func TestDoctorOnlyAuthProbesWithoutDeep(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", "")
	t.Setenv("CLOUDSDK_AUTH_CREDENTIAL_FILE_OVERRIDE", "")
	t.Setenv("CLOUDSDK_AUTH_ACCESS_TOKEN", "")
	var out, errBuf bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &errBuf)
	s.Home = home
	var mu sync.Mutex
	var probed []string
	s.Runner = &testkit.FakeRunner{
		WhichFn: func(name string) (string, bool) {
			return "/usr/bin/" + name, name == "gh" || name == "gcloud" || name == "gws"
		},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			base := filepath.Base(args[0])
			mu.Lock()
			probed = append(probed, base)
			mu.Unlock()
			switch base {
			case "gh":
				return runner.CommandResult{Stdout: `{"hosts":{"github.com":[{"active":true,"state":"success","scopes":"repo"}]}}`}, nil
			case "gcloud":
				return runner.CommandResult{Stdout: "ya29.token\n"}, nil
			case "gws":
				return runner.CommandResult{Stdout: `{"auth_method":"none","token_valid":false}`}, nil
			default:
				return runner.CommandResult{}, nil
			}
		},
	}
	err := doctor.Run(t.Context(), s, doctor.Options{Only: []string{"auth"}, AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("doctor --only auth --json expected SilentExitError(1), got %v", err)
	}
	var doc struct {
		Passed bool                 `json:"passed"`
		Checks []doctor.CheckResult `json:"checks"`
	}
	if uerr := json.Unmarshal(out.Bytes(), &doc); uerr != nil {
		t.Fatalf("decode doctor json: %v\n%s", uerr, out.String())
	}
	if doc.Passed || len(doc.Checks) == 0 || len(probed) == 0 {
		t.Fatalf("expected live auth probes with passed=false, got probed=%v doc=%+v", probed, doc)
	}
	for _, c := range doc.Checks {
		if c.Group != "auth" || c.Name == "authentication" || c.Status == "skip" {
			t.Fatalf("unexpected skipped/non-auth check for --only auth: %+v", c)
		}
	}

	out.Reset()
	errBuf.Reset()
	_ = doctor.Run(t.Context(), s, doctor.Options{Only: []string{"auth"}})
	if !strings.Contains(out.String(), "auth") || strings.Contains(out.String(), "use --deep to probe providers") {
		t.Fatalf("unexpected doctor --only auth text: %q", out.String())
	}
}

func TestDoctorChezmoiSourceSingleProbeAndEnvOverride(t *testing.T) {
	home := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(home); err == nil {
		home = resolved
	}
	src := filepath.Join(home, "chezmoi-src")
	writeFileMode(t, filepath.Join(src, "configs/pi-settings.json"), `{"target":"~/.pi/agent/settings.json","mode":"0600","managed":{"theme":"fmind"}}`, 0o600)
	writeFileMode(t, filepath.Join(home, ".pi/agent/settings.json"), `{"theme":"fmind"}`, 0o600)

	// Unset CHEZMOI_SOURCE_DIR: sync + install together invoke `chezmoi source-path` exactly once.
	t.Setenv("CHEZMOI_SOURCE_DIR", "")
	probes := 0
	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	s.Runner = &testkit.FakeRunner{
		WhichFn: func(name string) (string, bool) { return "/usr/bin/" + name, name == "chezmoi" },
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if len(args) == 2 && args[0] == "chezmoi" && args[1] == "source-path" {
				probes++
				return runner.CommandResult{Stdout: src + "\n"}, nil
			}
			return runner.CommandResult{}, nil
		},
	}
	if err := doctor.Run(t.Context(), s, doctor.Options{Only: []string{"sync", "install"}, AsJSON: true}); err != nil {
		t.Fatalf("doctor --only sync,install failed: %v", err)
	}
	if probes != 1 {
		t.Fatalf("expected 1 chezmoi source-path probe, got %d", probes)
	}

	// CHEZMOI_SOURCE_DIR overrides chezmoi source-path without invoking chezmoi.
	envSrc := filepath.Join(home, "env-src")
	writeFileMode(t, filepath.Join(envSrc, "configs/pi-settings.json"), `{"target":"~/.pi/agent/settings.json","mode":"0600","managed":{"theme":"other"}}`, 0o600)
	t.Setenv("CHEZMOI_SOURCE_DIR", envSrc)
	probes = 0
	out.Reset()
	if err := doctor.Run(t.Context(), s, doctor.Options{Only: []string{"sync", "install"}, AsJSON: true}); err != nil {
		t.Fatalf("doctor with CHEZMOI_SOURCE_DIR failed: %v", err)
	}
	if probes != 0 {
		t.Fatalf("expected 0 chezmoi source-path probes with CHEZMOI_SOURCE_DIR set, got %d", probes)
	}
	var doc struct {
		Checks []doctor.CheckResult `json:"checks"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if c, ok := findCheck(doc.Checks, "sync", "config-sync"); !ok || c.Status != "warn" || c.Condition != "drifted" {
		t.Fatalf("expected config-sync warn/drifted from CHEZMOI_SOURCE_DIR, got %+v (%v)", c, ok)
	}
}
