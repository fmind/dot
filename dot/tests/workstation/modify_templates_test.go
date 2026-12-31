package workstation_test

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fmind/dot/dot/internal/testkit"
)

func stageModifySource(tb testing.TB, root string) (src, cfg, state string) {
	tb.Helper()
	tmp := testkit.RealTempDir(tb)
	src = filepath.Join(tmp, "source")
	for _, rel := range []string{
		".chezmoiignore",
		".chezmoitemplates/antigravity-deny.tmpl",
		".chezmoitemplates/json-merge.tmpl",
		"private_dot_copilot/modify_private_settings.json",
		"private_dot_docker/modify_private_config.json",
		"private_dot_gemini/private_antigravity-cli/modify_private_keybindings.json",
		"private_dot_gemini/private_antigravity-cli/modify_private_settings.json",
		"private_dot_gemini/private_config/modify_private_config.json",
		"private_dot_gemini/private_config/projects/create_private_local-chezmoi.json.tmpl",
		"private_dot_pi/private_agent/modify_private_settings.json",
	} {
		testkit.CopyFile(tb, filepath.Join(root, filepath.FromSlash(rel)), filepath.Join(src, filepath.FromSlash(rel)))
	}
	cfg = filepath.Join(tmp, "chezmoi.toml")
	if err := os.WriteFile(cfg, nil, 0o600); err != nil {
		tb.Fatal(err)
	}
	state = filepath.Join(tmp, "state.boltdb")
	return src, cfg, state
}

func TestChezmoiModifyTemplatesMergePreserveAndIdempotence(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	chezmoiBin := testkit.RequireNativeBinary(t, "chezmoi")
	src, cfg, state := stageModifySource(t, root)
	home := testkit.RealTempDir(t)

	// Seed existing host files with comments, user keys, overridden defaults, and drifted managed keys.
	agyPath := filepath.Join(home, ".gemini/antigravity-cli/settings.json")
	if err := os.MkdirAll(filepath.Dir(agyPath), 0o700); err != nil {
		t.Fatal(err)
	}
	existingAgy := `{
  // host comment
  "allowNonWorkspaceAccess": false,
  "editorMode": "emacs",
  "model": "custom-model",
  "permissions": {
    "ask": ["run_command(rm *)"],
    "deny": ["read_file(/user/secret)"]
  },
  "showTips": true,
  "terminalTitle": ["stale"],
  "trustedWorkspaces": ["/work/demo"],
  "voice": {
    "voiceMode": "stale"
  }
}
`
	if err := os.WriteFile(agyPath, []byte(existingAgy), 0o644); err != nil {
		t.Fatal(err)
	}
	remoteCfgPath := filepath.Join(home, ".gemini/config/config.json")
	if err := os.MkdirAll(filepath.Dir(remoteCfgPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(remoteCfgPath, []byte(`{"userSettings":{"artifactReviewMode":"STALE","globalPermissionGrants":{"deny":["read_file(/user/remote)"]}}}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	kbPath := filepath.Join(home, ".gemini/antigravity-cli/keybindings.json")
	if err := os.WriteFile(kbPath, []byte(`{"custom.key":["f9"]}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	env := []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}
	applyArgs := []string{"apply", "--force", "--source", src, "--destination", home, "--config", cfg, "--persistent-state", state}
	testkit.RunChezmoi(t, src, cfg, "", env, applyArgs...)

	// Verify Antigravity settings merge semantics and 0600 mode enforcement.
	info, err := os.Stat(agyPath)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("settings.json mode = %v (err=%v), want 0600", info, err)
	}
	var agy map[string]any
	agyBytes, err := os.ReadFile(agyPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(agyBytes, &agy); err != nil {
		t.Fatal(err)
	}
	allowNonWS, ok := agy["allowNonWorkspaceAccess"].(bool)
	if !ok || allowNonWS || agy["model"] != "custom-model" {
		t.Fatalf("user overrides of defaults lost: %v", agy)
	}
	showTips, ok := agy["showTips"].(bool)
	if agy["editorMode"] != "vim" || !ok || showTips {
		t.Fatalf("managed keys not enforced: %v", agy)
	}
	if tw, _ := agy["trustedWorkspaces"].([]any); len(tw) != 1 || tw[0] != "/work/demo" {
		t.Fatalf("unmanaged trustedWorkspaces lost: %v", agy["trustedWorkspaces"])
	}
	// Verify user-owned permissions.ask survives while managed permissions.deny replaces stale entries.
	perms, _ := agy["permissions"].(map[string]any)
	if askList, _ := perms["ask"].([]any); len(askList) != 1 || askList[0] != "run_command(rm *)" {
		t.Fatalf("user-owned permissions.ask lost: %v", agy["permissions"])
	}
	denyList, _ := perms["deny"].([]any)
	wantDeny := []string{
		"read_file(.env)",
		"read_file(.env.local)",
		"read_file(fnox.local.toml)",
		"read_file(" + filepath.Join(home, ".config/fnox") + ")",
		"read_file(" + filepath.Join(home, ".private.fish") + ")",
		"read_file(" + filepath.Join(home, ".ssh") + ")",
	}
	if len(denyList) != len(wantDeny) {
		t.Fatalf("managed permissions.deny len = %d, want %d: %v", len(denyList), len(wantDeny), denyList)
	}
	for _, want := range wantDeny {
		if !slices.ContainsFunc(denyList, func(v any) bool { return v == want }) {
			t.Fatalf("managed permissions.deny missing %q: %v", want, denyList)
		}
	}
	if slices.ContainsFunc(denyList, func(v any) bool { return v == "read_file(/user/secret)" }) {
		t.Fatalf("stale permissions.deny entry survived managed overwrite: %v", denyList)
	}
	if title, _ := agy["terminalTitle"].([]any); slices.ContainsFunc(title, func(v any) bool { return v == "stale" }) {
		t.Fatalf("stale managed terminalTitle survived merge: %v", agy["terminalTitle"])
	}
	if voice, _ := agy["voice"].(map[string]any); voice["voiceMode"] != "dictation" {
		t.Fatalf("stale nested voice.voiceMode survived merge: %v", agy["voice"])
	}
	remoteBytes, err := os.ReadFile(remoteCfgPath)
	if err != nil {
		t.Fatal(err)
	}
	var remote map[string]any
	if err := json.Unmarshal(remoteBytes, &remote); err != nil {
		t.Fatal(err)
	}
	userSettings, _ := remote["userSettings"].(map[string]any)
	if userSettings["artifactReviewMode"] != "ARTIFACT_REVIEW_MODE_TURBO" {
		t.Fatalf("stale nested remote artifactReviewMode survived merge: %s", string(remoteBytes))
	}
	if !strings.Contains(string(remoteBytes), "read_file("+filepath.Join(home, ".ssh")+")") ||
		strings.Contains(string(remoteBytes), "read_file(/user/remote)") {
		t.Fatalf("remote globalPermissionGrants.deny not synced to managed rules: %s", string(remoteBytes))
	}

	// Verify keybindings preserved custom key while enforcing managed keys.
	var kb map[string]any
	kbBytes, err := os.ReadFile(kbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(kbBytes, &kb); err != nil {
		t.Fatal(err)
	}
	if _, hasCustom := kb["custom.key"]; !hasCustom {
		t.Fatalf("custom.key lost: %v", kb)
	}
	if _, hasManaged := kb["edit.open_editor"]; !hasManaged {
		t.Fatalf("edit.open_editor missing: %v", kb)
	}

	// Verify second pass produces zero diff.
	diffRes := testkit.Run(t, testkit.RunOpts{Env: env, Timeout: 30 * time.Second},
		chezmoiBin, "diff", "--no-pager", "--source", src, "--destination", home, "--config", cfg, "--persistent-state", state)
	if diffRes.ExitCode != 0 || diffRes.Stdout != "" {
		t.Fatalf("second-pass diff non-empty (exit %d):\n%s\n%s", diffRes.ExitCode, diffRes.Stdout, diffRes.Stderr)
	}

	// Verify semantic-equal formatting (unsorted keys) produces zero diff and preserves formatting.
	piPath := filepath.Join(home, ".pi/agent/settings.json")
	piBytes, err := os.ReadFile(piPath)
	if err != nil {
		t.Fatal(err)
	}
	compactPi := strings.ReplaceAll(string(piBytes), "\n  ", "\n    ")
	if err := os.WriteFile(piPath, []byte(compactPi), 0o600); err != nil {
		t.Fatal(err)
	}
	piDiff := testkit.Run(t, testkit.RunOpts{Env: env, Timeout: 30 * time.Second},
		chezmoiBin, "diff", "--no-pager", "--source", src, "--destination", home, "--config", cfg, "--persistent-state", state, piPath)
	if piDiff.ExitCode != 0 || piDiff.Stdout != "" {
		t.Fatalf("semantic-equal formatting triggered diff (exit %d):\n%s", piDiff.ExitCode, piDiff.Stdout)
	}
}

func TestChezmoiStaticRemoteProject(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	src, cfg, state := stageModifySource(t, root)
	home := testkit.RealTempDir(t)
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home}
	testkit.RunChezmoi(t, src, cfg, "", env,
		"apply", "--force", "--source", src, "--destination", home, "--config", cfg, "--persistent-state", state)

	// Verify static Remote Control project seed file (0600, create_-only semantics).
	projPath := filepath.Join(home, ".gemini/config/projects/local-chezmoi.json")
	info, err := os.Stat(projPath)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("local-chezmoi.json mode = %v (err=%v), want 0600", info, err)
	}
	var proj struct {
		ID               string `json:"id"`
		Name             string `json:"name"`
		ProjectResources struct {
			Resources []struct {
				FolderURI string `json:"folderUri"`
			} `json:"resources"`
		} `json:"projectResources"`
	}
	projBytes, err := os.ReadFile(projPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(projBytes, &proj); err != nil {
		t.Fatalf("decode local-chezmoi.json: %v", err)
	}
	wantURI := "file://" + src
	if proj.ID != "local-chezmoi" || proj.Name != "chezmoi" || len(proj.ProjectResources.Resources) != 1 || proj.ProjectResources.Resources[0].FolderURI != wantURI {
		t.Fatalf("unexpected local-chezmoi.json: %+v (want folderUri=%s)", proj, wantURI)
	}
	custom := `{"id":"local-chezmoi","name":"custom"}` + "\n"
	if err := os.WriteFile(projPath, []byte(custom), 0o600); err != nil {
		t.Fatal(err)
	}
	testkit.RunChezmoi(t, src, cfg, "", env,
		"apply", "--force", "--source", src, "--destination", home, "--config", cfg, "--persistent-state", state)
	after, err := os.ReadFile(projPath)
	if err != nil || string(after) != custom {
		t.Fatalf("create_ template overwrote existing project file: got %q (err=%v)", string(after), err)
	}
}

func TestChezmoiDarwinOnlyModifyTargetsIgnoredOnLinux(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	ignoreBytes, err := os.ReadFile(filepath.Join(root, ".chezmoiignore"))
	if err != nil {
		t.Fatal(err)
	}
	linuxIgn := testkit.SplitLines(testkit.RunChezmoi(t, root, "", string(ignoreBytes), testkit.BaseEnv(t, t.TempDir()), "execute-template", "--override-data", `{"chezmoi":{"os":"linux"}}`))
	darwinIgn := testkit.SplitLines(testkit.RunChezmoi(t, root, "", string(ignoreBytes), testkit.BaseEnv(t, t.TempDir()), "execute-template", "--override-data", `{"chezmoi":{"os":"darwin"}}`))
	for _, target := range []string{".docker", ".zprofile", ".zshrc"} {
		if !slices.Contains(linuxIgn, target) {
			t.Fatalf("linux must ignore %s: %v", target, linuxIgn)
		}
		if slices.Contains(darwinIgn, target) {
			t.Fatalf("darwin must not ignore %s: %v", target, darwinIgn)
		}
	}
}
