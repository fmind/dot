package sync_test

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/sync"
)

func mergeRepoSpec(t *testing.T, root, specName, content, osName string) (string, error) {
	t.Helper()
	repoRoot, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	specPath := filepath.Join(repoRoot, "configs", specName)
	rawSpec, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatal(err)
	}
	var meta struct {
		Target string `json:"target"`
	}
	if err := json.Unmarshal(rawSpec, &meta); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "home")
	source := filepath.Join(root, "src-"+specName)
	if err := os.MkdirAll(filepath.Join(source, "configs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "configs", specName), rawSpec, 0o644); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(home, strings.TrimPrefix(meta.Target, "~/"))
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		t.Fatal(err)
	}
	if content != "" {
		if err := os.WriteFile(target, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	} else {
		_ = os.Remove(target)
	}
	if _, err := sync.SyncConfigs(t.Context(), sync.ConfigsOptions{
		Source: source,
		Home:   home,
		OSName: osName,
		Write:  true,
	}); err != nil {
		return "", err
	}
	out, err := os.ReadFile(target)
	if err != nil {
		return content, nil //nolint:nilerr // target unchanged/omitted when spec skipped
	}
	return string(out), nil
}

func TestAllRepoConfigSpecsMergeIdempotentlyAndRejectCorruptJSON(t *testing.T) {
	t.Parallel()

	repoRoot, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(repoRoot, "configs"))
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		count++
		specName := entry.Name()
		t.Run(specName, func(t *testing.T) {
			t.Parallel()
			raw, err := os.ReadFile(filepath.Join(repoRoot, "configs", specName))
			if err != nil {
				t.Fatal(err)
			}
			var meta struct {
				OS string `json:"os"`
			}
			if err := json.Unmarshal(raw, &meta); err != nil {
				t.Fatal(err)
			}
			osName := meta.OS
			if osName == "" {
				osName = "linux"
			}
			root := t.TempDir()
			rendered, err := mergeRepoSpec(t, root, specName, "", osName)
			if err != nil || rendered == "" {
				t.Fatalf("initial merge %s: (%q, %v)", specName, rendered, err)
			}
			var parsed map[string]any
			if err := json.Unmarshal([]byte(rendered), &parsed); err != nil {
				t.Fatalf("rendered invalid JSON for %s: %v\n%s", specName, err, rendered)
			}
			second, err := mergeRepoSpec(t, root, specName, rendered, osName)
			if err != nil || second != rendered {
				t.Fatalf("not idempotent for %s: err=%v\nfirst:\n%s\nsecond:\n%s", specName, err, rendered, second)
			}
			// Preserve unrelated host keys and 64-bit integer precision.
			withHost := strings.TrimSuffix(strings.TrimSpace(rendered), "}") + `,"hostCounter":9007199254740993,"hostCustom":"kept"}`
			merged, err := mergeRepoSpec(t, root, specName, withHost, osName)
			if err != nil {
				t.Fatalf("host-key merge %s: %v", specName, err)
			}
			if !strings.Contains(merged, "9007199254740993") || !strings.Contains(merged, `"kept"`) {
				t.Fatalf("host key or int64 lost for %s:\n%s", specName, merged)
			}
			if _, err := mergeRepoSpec(t, root, specName, `{"unfinished":`, osName); err == nil {
				t.Fatalf("expected error on corrupt JSON for %s", specName)
			}
		})
	}
	if count == 0 {
		t.Fatal("expected repo JSON config specs")
	}
}

func TestHarnessConfigSecurityAndPrivacyInvariants(t *testing.T) {
	t.Parallel()

	t.Run("antigravity-settings", func(t *testing.T) {
		t.Parallel()
		orig := `{"allowNonWorkspaceAccess":false,"permissions":{"allow":["command(git)"]},"statusLine":{"command":"~/.gemini/antigravity-cli/statusline.py","enabled":true,"type":"command"}}`
		out, err := mergeRepoSpec(t, t.TempDir(), "antigravity-settings.json", orig, "linux")
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := json.Unmarshal([]byte(out), &doc); err != nil {
			t.Fatal(err)
		}
		if doc["allowNonWorkspaceAccess"] != false || doc["statusLine"] != nil || doc["title"] != nil {
			t.Fatalf("unexpected antigravity settings: %s", out)
		}
		if !strings.Contains(out, `"context"`) || !strings.Contains(out, `"quota"`) || !strings.Contains(out, `"reset"`) {
			t.Fatalf("missing usageIndicators: %s", out)
		}
	})

	t.Run("antigravity-remote", func(t *testing.T) {
		t.Parallel()
		orig := `{"userSettings":{"cliRemoteControlHostname":"fixture-host","allowAgentAccessNonWorkspaceFiles":false}}`
		out, err := mergeRepoSpec(t, t.TempDir(), "antigravity-remote.json", orig, "linux")
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			UserSettings map[string]any `json:"userSettings"`
		}
		if err := json.Unmarshal([]byte(out), &doc); err != nil {
			t.Fatal(err)
		}
		us := doc.UserSettings
		if us["cliRemoteControlHostname"] != "fixture-host" || us["allowAgentAccessNonWorkspaceFiles"] != false ||
			us["permissionPreset"] != "AGENT_PERMISSION_PRESET_TURBO" || us["globalPermissionGrants"] != nil {
			t.Fatalf("unexpected remote settings: %s", out)
		}
	})

	t.Run("copilot-settings", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		orig := `{/* host note */ "model": "custom", "askUser": true, "autoUpdate": true, "storeTokenPlaintext": true,}`
		rendered, err := mergeRepoSpec(t, root, "copilot-settings.json", orig, "linux")
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := json.Unmarshal([]byte(rendered), &doc); err != nil {
			t.Fatal(err)
		}
		for _, k := range []string{"askUser", "autoUpdate", "storeTokenPlaintext", "remoteExport", "remoteSessions"} {
			if doc[k] != false {
				t.Fatalf("copilot %s = %v, want false", k, doc[k])
			}
		}
		if doc["model"] != "custom" {
			t.Fatalf("copilot model lost: %s", rendered)
		}
		commented := "// host notes\n" + strings.TrimRight(strings.TrimSuffix(strings.TrimRight(rendered, "\n"), "}"), "\n") + ",\n}\n"
		if got, err := mergeRepoSpec(t, root, "copilot-settings.json", commented, "linux"); err != nil || got != commented {
			t.Fatalf("commented JSONC changed: err=%v\ngot:\n%s\nwant:\n%s", err, got, commented)
		}
		if _, err := mergeRepoSpec(t, root, "copilot-settings.json", `{"incomplete": /* unfinished`, "linux"); err == nil {
			t.Fatal("expected unterminated block comment error")
		}
	})

	t.Run("pi-and-docker", func(t *testing.T) {
		t.Parallel()
		piOut, err := mergeRepoSpec(t, t.TempDir(), "pi-settings.json", `{"enableAnalytics":true,"defaultProjectTrust":"always"}`, "linux")
		if err != nil {
			t.Fatal(err)
		}
		var piDoc map[string]any
		if err := json.Unmarshal([]byte(piOut), &piDoc); err != nil {
			t.Fatal(err)
		}
		if piDoc["enableAnalytics"] != false || piDoc["defaultProjectTrust"] != "ask" {
			t.Fatalf("unexpected pi settings: %s", piOut)
		}

		dockerRoot := t.TempDir()
		dockerOut, err := mergeRepoSpec(t, dockerRoot, "docker-config.json", `{"auths":{"https://index.docker.io/v1/":{}},"currentContext":"colima"}`, "darwin")
		if err != nil {
			t.Fatal(err)
		}
		wantPluginDir := filepath.Join(dockerRoot, "home", ".local", "share", "mise", "shims")
		if !strings.Contains(dockerOut, "https://index.docker.io/v1/") || !strings.Contains(dockerOut, wantPluginDir) {
			t.Fatalf("unexpected docker config: %s (want %s)", dockerOut, wantPluginDir)
		}
	})
}
