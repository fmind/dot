package workstation_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v4"

	"github.com/fmind/dot/dot/internal/testkit"
)

const bootstrapTimeout = 60 * time.Second

type bootstrapCall struct {
	Tool        string   `json:"tool"`
	Args        []string `json:"args"`
	IgnoredMise *string  `json:"ignored_mise"`
}

func fakeBootstrapToolScript(py string) string {
	return fmt.Sprintf(`#!%s
import json
import os
from pathlib import Path
import sys

tool = Path(sys.argv[0]).name
args = sys.argv[1:]
with Path(os.environ["BOOTSTRAP_LOG"]).open("a", encoding="utf-8") as stream:
    stream.write(json.dumps({"tool": tool, "args": args, "ignored_mise": os.environ.get("MISE_IGNORED_CONFIG_PATHS")}) + "\n")

if tool == "git" and len(args) >= 3 and args[0] == "clone":
    Path(args[2]).mkdir(parents=True)
elif tool == "mise" and "which" in args and args[-1] == "chezmoi":
    print(os.environ["FAKE_CHEZMOI_BIN"])
elif tool == "curl" and "FAKE_MISE_STOCK" in os.environ:
    dest = args[args.index("-o") + 1]
    url = args[-1]
    Path(f"{os.environ['BOOTSTRAP_LOG']}.requested").write_text(url, encoding="utf-8")
    if os.environ.get("FAKE_MISE_TRUNCATED"):
        Path(dest).write_bytes(b"#!/bin/sh\n# partial")
        raise SystemExit(18)
    payload = b"echo tampered\n" if os.environ.get("FAKE_MISE_TAMPERED") else b"#!/bin/sh\nexit 0\n"
    Path(dest).write_bytes(payload)
elif tool == "curl":
    raise SystemExit(99)
`, py)
}

type bootstrapFixture struct {
	home   string
	binDir string
	stock  string
	log    string
	source string
	env    []string
}

func newBootstrapFixture(tb testing.TB, miseInstalled, chezmoiInstalled bool) *bootstrapFixture {
	tb.Helper()
	tmp := tb.TempDir()
	home := filepath.Join(tmp, "home")
	binDir := filepath.Join(tmp, "bin")
	stock := filepath.Join(tmp, "stock")
	log := filepath.Join(tmp, "calls.jsonl")
	source := filepath.Join(home, ".local", "share", "chezmoi")
	py := testkit.RequireNativeBinary(tb, "python3")
	script := fakeBootstrapToolScript(py)
	for _, name := range []string{"chezmoi", "curl", "git", "mise"} {
		inBin := (miseInstalled || name != "mise") && (chezmoiInstalled || name != "chezmoi")
		dir := stock
		if inBin {
			dir = binDir
		}
		testkit.WriteExecutable(tb, filepath.Join(dir, name), script, 0o755)
	}
	env := []string{
		"BOOTSTRAP_LOG=" + log,
		"HOME=" + home,
		"LANG=C.UTF-8",
		"PATH=" + binDir + string(os.PathListSeparator) + "/usr/bin" + string(os.PathListSeparator) + "/bin",
		"SKIP_GIT_PULL=true",
	}
	if !miseInstalled {
		env = append(env, "FAKE_MISE_STOCK="+filepath.Join(stock, "mise"))
	}
	if !chezmoiInstalled {
		env = append(env, "FAKE_CHEZMOI_BIN="+filepath.Join(stock, "chezmoi"))
	}
	return &bootstrapFixture{
		home:   home,
		binDir: binDir,
		stock:  stock,
		log:    log,
		source: source,
		env:    env,
	}
}

func (f *bootstrapFixture) run(tb testing.TB, script string) testkit.Result {
	tb.Helper()
	if script == "" {
		script = filepath.Join(testkit.RepoRoot(tb), "install.sh")
	}
	bash := testkit.RequireNativeBinary(tb, "bash")
	return testkit.Run(tb, testkit.RunOpts{Env: f.env, Timeout: bootstrapTimeout}, bash, script)
}

func (f *bootstrapFixture) calls(tb testing.TB) []bootstrapCall {
	tb.Helper()
	data, err := os.ReadFile(f.log)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		tb.Fatal(err)
	}
	var out []bootstrapCall
	for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		if line == "" {
			continue
		}
		var c bootstrapCall
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			tb.Fatalf("decode call log line %q: %v", line, err)
		}
		out = append(out, c)
	}
	return out
}

func pinnedMiseVersion(tb testing.TB) string {
	tb.Helper()
	data, err := os.ReadFile(filepath.Join(testkit.RepoRoot(tb), "install.sh"))
	if err != nil {
		tb.Fatal(err)
	}
	re := regexp.MustCompile(`(?m)^MINIMUM_MISE_VERSION="([0-9.]+)"$`)
	m := re.FindStringSubmatch(string(data))
	if m == nil {
		tb.Fatal("MINIMUM_MISE_VERSION not found in install.sh")
	}
	return m[1]
}

func TestFirstInstallAndRerunUseBoundedTaskSequence(t *testing.T) {
	t.Parallel()
	f := newBootstrapFixture(t, true, true)
	first := f.run(t, "")
	second := f.run(t, "")
	if first.ExitCode != 0 {
		t.Fatalf("first install failed (%d): %s%s", first.ExitCode, first.Stdout, first.Stderr)
	}
	if second.ExitCode != 0 {
		t.Fatalf("second install failed (%d): %s%s", second.ExitCode, second.Stdout, second.Stderr)
	}
	want := []bootstrapCall{
		{Tool: "git", Args: []string{"clone", "https://github.com/fmind/dot.git", f.source}},
		{Tool: "mise", Args: []string{"trust", "-y", f.source + "/mise.toml"}},
		{Tool: "chezmoi", Args: []string{"init", "--force", "--source", f.source}},
		{Tool: "mise", Args: []string{"-C", f.source, "run", "install"}},
		{Tool: "mise", Args: []string{"trust", "-y", f.source + "/mise.toml"}},
		{Tool: "chezmoi", Args: []string{"init", "--force", "--source", f.source}},
		{Tool: "mise", Args: []string{"-C", f.source, "run", "install"}},
	}
	got := f.calls(t)
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("calls mismatch (-want +got):\n%s", diff)
	}
	if _, err := os.Stat(filepath.Join(f.home, ".config", "chezmoi", "key.txt")); err == nil {
		t.Fatal("unexpected chezmoi key.txt created")
	}

	f.env = testkit.EnvWithout(f.env, "SKIP_GIT_PULL")
	if err := os.Remove(f.log); err != nil {
		t.Fatal(err)
	}
	third := f.run(t, "")
	if third.ExitCode != 0 {
		t.Fatalf("third install failed (%d): %s%s", third.ExitCode, third.Stdout, third.Stderr)
	}
	wantRerun := []bootstrapCall{
		{Tool: "git", Args: []string{"-C", f.source, "pull", "--ff-only"}},
		{Tool: "mise", Args: []string{"trust", "-y", f.source + "/mise.toml"}},
		{Tool: "chezmoi", Args: []string{"init", "--force", "--source", f.source}},
		{Tool: "mise", Args: []string{"-C", f.source, "run", "install"}},
	}
	got = f.calls(t)
	if diff := cmp.Diff(wantRerun, got); diff != "" {
		t.Fatalf("rerun calls mismatch (-want +got):\n%s", diff)
	}
}

func TestMissingChezmoiUsesLockedRepositoryInstall(t *testing.T) {
	t.Parallel()
	f := newBootstrapFixture(t, true, false)
	res := f.run(t, "")
	if res.ExitCode != 0 {
		t.Fatalf("install failed (%d): %s%s", res.ExitCode, res.Stdout, res.Stderr)
	}
	ignored := filepath.Join(f.home, ".config", "mise")
	want := []bootstrapCall{
		{Tool: "git", Args: []string{"clone", "https://github.com/fmind/dot.git", f.source}},
		{Tool: "mise", Args: []string{"trust", "-y", f.source + "/mise.toml"}},
		{Tool: "mise", Args: []string{"-C", f.source, "--locked", "install", "-y", "chezmoi"}, IgnoredMise: &ignored},
		{Tool: "mise", Args: []string{"-C", f.source, "which", "chezmoi"}, IgnoredMise: &ignored},
		{Tool: "chezmoi", Args: []string{"init", "--force", "--source", f.source}},
		{Tool: "mise", Args: []string{"-C", f.source, "run", "install"}},
	}
	got := f.calls(t)
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("calls mismatch (-want +got):\n%s", diff)
	}
}

func TestMissingMiseIsInstalledAtTestedVersion(t *testing.T) {
	t.Parallel()
	f := newBootstrapFixture(t, false, true)
	f.env = testkit.EnvWith(f.env, "FAKE_MISE_TAMPERED=1")
	bad := f.run(t, "")
	if bad.ExitCode == 0 || !strings.Contains(bad.Stderr, "checksum mismatch") {
		t.Fatalf("expected checksum mismatch failure, got exit %d stderr=%q", bad.ExitCode, bad.Stderr)
	}
	if _, err := os.Stat(filepath.Join(f.home, ".local/bin/mise")); err == nil {
		t.Fatal("tampered mise must not be installed")
	}

	f.env = testkit.EnvWithout(f.env, "FAKE_MISE_TAMPERED")
	_ = os.Remove(f.log)

	ver := pinnedMiseVersion(t)
	metaFile := filepath.Join(t.TempDir(), "installer.env")
	installerPayload := fmt.Appendf(nil,
		"#!/bin/sh\nset -eu\nprintf '%%s\\n%%s\\n' \"${MISE_VERSION:-}\" \"${MISE_INSTALL_PATH:-}\" > %q\nmkdir -p \"$(dirname \"$MISE_INSTALL_PATH\")\"\ncp %q \"$MISE_INSTALL_PATH\"\nchmod 0755 \"$MISE_INSTALL_PATH\"\n",
		metaFile,
		filepath.Join(f.stock, "mise"),
	)
	sum := sha256.Sum256(installerPayload)
	expectedSHA := hex.EncodeToString(sum[:])

	installerBytes, err := os.ReadFile(filepath.Join(testkit.RepoRoot(t), "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	shaRe := regexp.MustCompile(`(?m)^(MISE_INSTALLER_SHA256=")[0-9a-f]{64}"$`)
	if !shaRe.Match(installerBytes) {
		t.Fatal("MISE_INSTALLER_SHA256 not found in install.sh")
	}
	patched := filepath.Join(t.TempDir(), "install.sh")
	patchedContent := shaRe.ReplaceAllString(string(installerBytes), `${1}`+expectedSHA+`"`)
	if err := os.WriteFile(patched, []byte(patchedContent), 0o755); err != nil {
		t.Fatal(err)
	}

	installerFile := filepath.Join(t.TempDir(), "mise-install.sh")
	if err := os.WriteFile(installerFile, installerPayload, 0o600); err != nil {
		t.Fatal(err)
	}
	py := testkit.RequireNativeBinary(t, "python3")
	curlScript := fmt.Sprintf("#!%s\nimport json, os, sys\nfrom pathlib import Path\nargs = sys.argv[1:]\nwith Path(os.environ['BOOTSTRAP_LOG']).open('a', encoding='utf-8') as stream:\n    stream.write(json.dumps({'tool': 'curl', 'args': args, 'ignored_mise': None}) + '\\n')\nPath(os.environ['BOOTSTRAP_LOG'] + '.requested').write_text(args[-1])\nPath(args[args.index('-o') + 1]).write_bytes(Path(%q).read_bytes())\n", py, installerFile)
	testkit.WriteExecutable(t, filepath.Join(f.binDir, "curl"), curlScript, 0o755)

	res := f.run(t, patched)
	if res.ExitCode != 0 {
		t.Fatalf("install with valid installer failed (%d): %s%s", res.ExitCode, res.Stdout, res.Stderr)
	}
	reqBytes, err := os.ReadFile(f.log + ".requested")
	if err != nil {
		t.Fatal(err)
	}
	wantURL := fmt.Sprintf("https://github.com/jdx/mise/releases/download/v%s/install.sh", ver)
	if strings.TrimSpace(string(reqBytes)) != wantURL {
		t.Fatalf("requested URL = %q, want %q", strings.TrimSpace(string(reqBytes)), wantURL)
	}
	metaBytes, err := os.ReadFile(metaFile)
	if err != nil {
		t.Fatalf("installer did not record invocation: %v", err)
	}
	wantMeta := fmt.Sprintf("v%s\n%s\n", ver, filepath.Join(f.home, ".local/bin/mise"))
	if string(metaBytes) != wantMeta {
		t.Fatalf("installer env mismatch: got %q, want %q", string(metaBytes), wantMeta)
	}
	if info, err := os.Stat(filepath.Join(f.home, ".local/bin/mise")); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("expected installed mise binary: %v", err)
	}
	calls := f.calls(t)
	if len(calls) == 0 || calls[0].Tool != "curl" {
		t.Fatalf("expected curl call first, got %+v", calls)
	}
	if idx := slices.Index(calls[0].Args, "-o"); idx >= 0 && idx+1 < len(calls[0].Args) {
		if _, err := os.Stat(calls[0].Args[idx+1]); err == nil {
			t.Fatalf("temporary installer was not cleaned up: %s", calls[0].Args[idx+1])
		}
	}
}

func TestInterruptedMiseDownloadIsNeverExecuted(t *testing.T) {
	t.Parallel()
	f := newBootstrapFixture(t, false, true)
	f.env = testkit.EnvWith(f.env, "FAKE_MISE_TRUNCATED=1")
	res := f.run(t, "")
	if res.ExitCode != 18 {
		t.Fatalf("expected exit 18, got %d: %s%s", res.ExitCode, res.Stdout, res.Stderr)
	}
	if _, err := os.Stat(filepath.Join(f.home, ".local/bin/mise")); err == nil {
		t.Fatal("mise must not exist after truncated download")
	}
	if _, err := os.Stat(f.source); err == nil {
		t.Fatal("source must not exist after truncated download")
	}
	calls := f.calls(t)
	if len(calls) != 1 || calls[0].Tool != "curl" {
		t.Fatalf("expected single curl call, got %+v", calls)
	}
	idx := slices.Index(calls[0].Args, "-o")
	if idx < 0 || idx+1 >= len(calls[0].Args) {
		t.Fatalf("curl missing -o arg: %v", calls[0].Args)
	}
	if _, err := os.Stat(calls[0].Args[idx+1]); err == nil {
		t.Fatalf("truncated archive was not cleaned up: %s", calls[0].Args[idx+1])
	}
}

func TestEveryCopyOfMiseVersionAgrees(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	pinned := pinnedMiseVersion(t)
	copies := map[string]string{"install.sh": pinned}
	miseActionWorkflows := make(map[string]bool)
	miseActionSHAs := make(map[string]string)
	shaRe := regexp.MustCompile(`^[0-9a-f]{40}$`)

	for _, wf := range testkit.WorkflowPaths(t) {
		rel, err := filepath.Rel(root, wf)
		if err != nil {
			t.Fatal(err)
		}
		rel = filepath.ToSlash(rel)
		data, err := os.ReadFile(wf)
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := yaml.Unmarshal(data, &doc); err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		jobs, _ := doc["jobs"].(map[string]any)
		for name, rawJob := range jobs {
			job, _ := rawJob.(map[string]any)
			steps, _ := job["steps"].([]any)
			for i, rawStep := range steps {
				step, _ := rawStep.(map[string]any)
				uses, _ := step["uses"].(string)
				withCfg, _ := step["with"].(map[string]any)
				if after, ok := strings.CutPrefix(uses, "jdx/mise-action@"); ok {
					if !shaRe.MatchString(after) {
						t.Fatalf("%s:%s:%d invalid SHA: %s", rel, name, i, uses)
					}
					miseActionSHAs[fmt.Sprintf("%s:%s:%d", rel, name, i)] = after
					if _, hasVer := withCfg["version"]; hasVer {
						t.Fatalf("%s:%s:%d unexpected exact version pin", rel, name, i)
					}
					if withCfg["minimum_release_age"] != "2d" {
						t.Fatalf("%s:%s:%d minimum_release_age = %v, want 2d", rel, name, i, withCfg["minimum_release_age"])
					}
					copies[fmt.Sprintf("%s:%s:%d", rel, name, i)] = fmt.Sprint(withCfg["min_version"])
					miseActionWorkflows[rel] = true
				}
			}
		}
	}
	uniqueSHAs := make(map[string]bool)
	for _, sha := range miseActionSHAs {
		uniqueSHAs[sha] = true
	}
	if len(uniqueSHAs) != 1 {
		t.Fatalf("expected single jdx/mise-action SHA, got %v", miseActionSHAs)
	}

	core := readTOMLMap(t, filepath.Join(root, "skills/mise/templates/repo-core.toml"))
	coreSettings, _ := core["settings"].(map[string]any)
	coreTaskCfg, _ := core["task_config"].(map[string]any)
	coreTools, _ := core["tools"].(map[string]any)
	coreSettingsBytes, _ := toml.Marshal(coreSettings)
	coreTaskBytes, _ := toml.Marshal(coreTaskCfg)

	for _, tmpl := range []string{
		"skills/mise/templates/repo-core.toml",
		"skills/python/references/foundation/templates/mise.toml",
		"skills/go/references/foundation/templates/mise.toml",
		"skills/infra/references/opentofu/templates/mise.toml",
		"skills/docs/references/site/templates/mise.toml",
	} {
		cfg := readTOMLMap(t, filepath.Join(root, tmpl))
		copies[tmpl] = fmt.Sprint(cfg["min_version"])
		cfgSettings, _ := cfg["settings"].(map[string]any)
		sb, _ := toml.Marshal(cfgSettings)
		coreCompare := coreSettingsBytes
		if tmpl == "skills/go/references/foundation/templates/mise.toml" {
			gotPlatforms, _ := cfgSettings["lockfile_platforms"].([]any)
			wantPlatforms := []string{"linux-arm64", "linux-x64", "macos-arm64", "windows-x64"}
			if len(gotPlatforms) != len(wantPlatforms) {
				t.Fatalf("%s lockfile_platforms = %v, want %v", tmpl, gotPlatforms, wantPlatforms)
			}
			for i, want := range wantPlatforms {
				if fmt.Sprint(gotPlatforms[i]) != want {
					t.Fatalf("%s lockfile_platforms = %v, want %v", tmpl, gotPlatforms, wantPlatforms)
				}
			}
			filteredCfg := make(map[string]any, len(cfgSettings))
			for k, v := range cfgSettings {
				if k != "lockfile_platforms" {
					filteredCfg[k] = v
				}
			}
			filteredCore := make(map[string]any, len(coreSettings))
			for k, v := range coreSettings {
				if k != "lockfile_platforms" {
					filteredCore[k] = v
				}
			}
			sb, _ = toml.Marshal(filteredCfg)
			coreCompare, _ = toml.Marshal(filteredCore)
		}
		tb, _ := toml.Marshal(cfg["task_config"])
		if !bytes.Equal(sb, coreCompare) {
			t.Fatalf("%s settings differ from repo-core.toml", tmpl)
		}
		if !bytes.Equal(tb, coreTaskBytes) {
			t.Fatalf("%s task_config differs from repo-core.toml", tmpl)
		}
		tools, _ := cfg["tools"].(map[string]any)
		for k := range coreTools {
			if _, ok := tools[k]; !ok {
				t.Fatalf("%s missing core tool %q", tmpl, k)
			}
		}
	}
	copies["mise.toml"] = testkit.CanonicalMiseVersion(t)
	for _, repoWF := range []string{".github/workflows/cd.yml", ".github/workflows/ci.yml", ".github/workflows/security.yml"} {
		if !miseActionWorkflows[repoWF] {
			t.Fatalf("%s not using jdx/mise-action: %v", repoWF, miseActionWorkflows)
		}
	}
	for src, ver := range copies {
		if ver != pinned {
			t.Fatalf("version mismatch: %s = %q, install.sh = %q (all: %v)", src, ver, pinned, copies)
		}
	}

	// Verify .agents/environment.json matches install.sh MINIMUM_MISE_VERSION and MISE_INSTALLER_SHA256.
	installRaw, err := os.ReadFile(filepath.Join(root, "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	shaMatch := regexp.MustCompile(`(?m)^MISE_INSTALLER_SHA256="([0-9a-f]{64})"$`).FindStringSubmatch(string(installRaw))
	if len(shaMatch) < 2 {
		t.Fatal("MISE_INSTALLER_SHA256 not found in install.sh")
	}
	envRaw, err := os.ReadFile(filepath.Join(root, ".agents", "environment.json"))
	if err != nil {
		t.Fatal(err)
	}
	var envDoc struct {
		Install string `json:"install"`
	}
	if err := json.Unmarshal(envRaw, &envDoc); err != nil {
		t.Fatalf("parse .agents/environment.json: %v", err)
	}
	verMatch := regexp.MustCompile(`MISE_VERSION=v([0-9.]+)`).FindStringSubmatch(envDoc.Install)
	if len(verMatch) < 2 || verMatch[1] != pinned {
		t.Fatalf(".agents/environment.json MISE_VERSION = %v, want %q", verMatch, pinned)
	}
	envSHAMatch := regexp.MustCompile(`\b([0-9a-f]{64})\b`).FindStringSubmatch(envDoc.Install)
	if len(envSHAMatch) < 2 || envSHAMatch[1] != shaMatch[1] {
		t.Fatalf(".agents/environment.json sha256 = %v, want %q", envSHAMatch, shaMatch[1])
	}
}

func TestBootstrapHonorsDotRepoURLOverride(t *testing.T) {
	t.Parallel()
	f := newBootstrapFixture(t, true, true)
	overrideURL := "https://example.invalid/fork/dot.git"
	f.env = append(f.env, "DOT_REPO_URL="+overrideURL)
	res := f.run(t, "")
	if res.ExitCode != 0 {
		t.Fatalf("install failed (%d): %s%s", res.ExitCode, res.Stdout, res.Stderr)
	}
	got := f.calls(t)
	if len(got) == 0 {
		t.Fatalf("expected at least one call, got none")
	}
	if got[0].Tool != "git" {
		t.Fatalf("first call tool = %q, want %q", got[0].Tool, "git")
	}
	if diff := cmp.Diff([]string{"clone", overrideURL, f.source}, got[0].Args); diff != "" {
		t.Fatalf("first call args mismatch (-want +got):\n%s", diff)
	}
}
