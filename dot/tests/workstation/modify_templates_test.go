package workstation_test

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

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
		".chezmoitemplates/shell-blocks.tmpl",
		"dot/internal/policy/secrets.json",
		"modify_dot_bashrc",
		"modify_dot_profile",
		"modify_dot_zprofile",
		"modify_dot_zshrc",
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

	// Seed existing host files with comments, user keys, overridden defaults, drifted managed keys, and retired keys.
	agyPath := filepath.Join(home, ".gemini/antigravity-cli/settings.json")
	if err := os.MkdirAll(filepath.Dir(agyPath), 0o700); err != nil {
		t.Fatal(err)
	}
	existingAgy := `{
  // host comment
  "allowNonWorkspaceAccess": false,
  "editorMode": "emacs",
  "model": "custom-model",
  "showTips": true,
  "statusLine": "deprecated",
  "trustedWorkspaces": ["/work/demo"]
}
`
	if err := os.WriteFile(agyPath, []byte(existingAgy), 0o644); err != nil {
		t.Fatal(err)
	}
	kbPath := filepath.Join(home, ".gemini/antigravity-cli/keybindings.json")
	if err := os.WriteFile(kbPath, []byte(`{"custom.key":["f9"],"view.toggle_steps":["alt+x"]}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	bashrcPath := filepath.Join(home, ".bashrc")
	if err := os.WriteFile(bashrcPath, []byte("export USER_CUSTOM=1\n"), 0o644); err != nil {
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
	if _, hasRemoved := agy["statusLine"]; hasRemoved {
		t.Fatalf("retired statusLine key survived: %v", agy)
	}
	if tw, _ := agy["trustedWorkspaces"].([]any); len(tw) != 1 || tw[0] != "/work/demo" {
		t.Fatalf("unmanaged trustedWorkspaces lost: %v", agy["trustedWorkspaces"])
	}

	// Verify keybindings removed deprecated key while preserving custom key.
	var kb map[string]any
	kbBytes, err := os.ReadFile(kbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(kbBytes, &kb); err != nil {
		t.Fatal(err)
	}
	if _, hasOld := kb["view.toggle_steps"]; hasOld {
		t.Fatalf("retired view.toggle_steps survived: %v", kb)
	}
	if _, hasCustom := kb["custom.key"]; !hasCustom {
		t.Fatalf("custom.key lost: %v", kb)
	}
	if _, hasManaged := kb["edit.open_editor"]; !hasManaged {
		t.Fatalf("edit.open_editor missing: %v", kb)
	}

	// Verify bashrc placed top block before user line and bottom block after user line.
	bashrcBytes, err := os.ReadFile(bashrcPath)
	if err != nil {
		t.Fatal(err)
	}
	bashrc := string(bashrcBytes)
	topIdx := strings.Index(bashrc, "# chezmoi: mise-bash-path")
	userIdx := strings.Index(bashrc, "export USER_CUSTOM=1")
	botIdx := strings.Index(bashrc, "# chezmoi: mise-bash-integration")
	if topIdx < 0 || userIdx < 0 || botIdx < 0 || topIdx >= userIdx || userIdx >= botIdx {
		t.Fatalf("unexpected bashrc block order (top=%d user=%d bot=%d):\n%s", topIdx, userIdx, botIdx, bashrc)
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

func TestChezmoiStaticAntigravityDenyAndRemoteProject(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	src, cfg, state := stageModifySource(t, root)
	home := testkit.RealTempDir(t)
	for _, d := range []string{
		filepath.Join(home, ".config/gws-personal"),
		filepath.Join(home, ".ssh"),
	} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"id_ed25519_signing_work", "id_ed25519_signing_personal", "id_ed25519_signing_personal.pub"} {
		if err := os.WriteFile(filepath.Join(home, ".ssh", name), []byte("k\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// Ephemeral credential env vars must NOT be baked into managed deny lists.
	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + home,
		"GOOGLE_APPLICATION_CREDENTIALS=" + filepath.Join(home, "ephemeral-adc.json"),
		"GOOGLE_WORKSPACE_CLI_CONFIG_DIR=" + filepath.Join(home, "ephemeral-gws"),
	}
	testkit.RunChezmoi(t, src, cfg, "", env,
		"apply", "--force", "--source", src, "--destination", home, "--config", cfg, "--persistent-state", state)

	var agySettings struct {
		Permissions struct {
			Deny []string `json:"deny"`
		} `json:"permissions"`
	}
	rawSettings, err := os.ReadFile(filepath.Join(home, ".gemini/antigravity-cli/settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(rawSettings, &agySettings); err != nil {
		t.Fatal(err)
	}
	var agyRemote struct {
		UserSettings struct {
			GlobalPermissionGrants struct {
				Deny []string `json:"deny"`
			} `json:"globalPermissionGrants"`
		} `json:"userSettings"`
	}
	rawRemote, err := os.ReadFile(filepath.Join(home, ".gemini/config/config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(rawRemote, &agyRemote); err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(agySettings.Permissions.Deny, agyRemote.UserSettings.GlobalPermissionGrants.Deny); diff != "" {
		t.Fatalf("settings.json and config.json deny floors diverged (-settings +config):\n%s", diff)
	}
	deny := agySettings.Permissions.Deny
	for _, wantRule := range []string{
		"read_file(" + filepath.Join(home, ".config/gws-personal") + ")",
		"read_file(" + filepath.Join(home, ".ssh/id_ed25519_signing_work") + ")",
		"read_file(" + filepath.Join(home, ".ssh/id_ed25519_signing_personal") + ")",
	} {
		if !slices.Contains(deny, wantRule) {
			t.Fatalf("missing expected static deny rule %q in %v", wantRule, deny)
		}
	}
	for _, forbid := range []string{"ephemeral-adc.json", "ephemeral-gws", "id_ed25519_signing_personal.pub"} {
		for _, rule := range deny {
			if strings.Contains(rule, forbid) {
				t.Fatalf("unexpected rule %q containing %q", rule, forbid)
			}
		}
	}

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

func TestChezmoiModifyShellBlocksFailClosedOnMalformedMarkers(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	chezmoiBin := testkit.RequireNativeBinary(t, "chezmoi")
	src, cfg, state := stageModifySource(t, root)

	cases := []struct {
		name    string
		content string
		wantErr string
	}{
		{"unclosed", "# chezmoi: mise-bash-integration\necho hi\n", "unclosed managed shell block"},
		{"orphan-end", "echo hi\n# chezmoi: end mise-bash-integration\n", "orphan end marker"},
		{"duplicate", "# chezmoi: mise-bash-integration\na\n# chezmoi: end mise-bash-integration\n# chezmoi: mise-bash-integration\nb\n# chezmoi: end mise-bash-integration\n", "duplicate managed shell block"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			home := testkit.RealTempDir(t)
			profile := filepath.Join(home, ".profile")
			if err := os.WriteFile(profile, []byte(tc.content), 0o644); err != nil {
				t.Fatal(err)
			}
			env := []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}
			res := testkit.Run(t, testkit.RunOpts{Env: env, Timeout: 30 * time.Second},
				chezmoiBin, "apply", "--force", "--source", src, "--destination", home, "--config", cfg, "--persistent-state", state, profile)
			if res.ExitCode == 0 || !strings.Contains(res.Stderr, tc.wantErr) {
				t.Fatalf("expected fail-closed %q, got exit=%d stderr=%q", tc.wantErr, res.ExitCode, res.Stderr)
			}
		})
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
