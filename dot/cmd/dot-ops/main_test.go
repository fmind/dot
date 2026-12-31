package main

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestParseSidecarPathsAndReplaceExactLocks(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	stage := filepath.Join(tmp, "stage")
	sidecar := filepath.Join(stage, "locks", "npm-mermaid", "13.0.0")
	if err := os.MkdirAll(sidecar, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sidecar, "package.json"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal([]map[string]any{{
		"root": filepath.Join(stage, "locks"),
		"sidecars": []map[string]any{{
			"path":   sidecar,
			"exists": true,
		}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	rels, err := parseSidecarPaths(raw, stage)
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff([]string{"npm-mermaid/13.0.0"}, rels); diff != "" {
		t.Fatalf("parseSidecarPaths mismatch (-want +got):\n%s", diff)
	}

	// Reject traversal outside locks/.
	badRaw, err := json.Marshal([]map[string]any{{
		"sidecars": []map[string]any{{
			"path":   filepath.Join(stage, "..", "escape"),
			"exists": true,
		}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseSidecarPaths(badRaw, stage); err == nil {
		t.Fatal("expected error for path outside locks/")
	}

	// Replace existing exact_locks and confirm stale version is removed.
	dst := filepath.Join(tmp, "exact_locks")
	stale := filepath.Join(dst, "npm-mermaid", "12.0.0")
	if err := os.MkdirAll(stale, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := replaceExactLocks(filepath.Join(stage, "locks"), dst, rels); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected stale sidecar removed, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "npm-mermaid", "13.0.0", "package.json")); err != nil {
		t.Fatalf("expected new sidecar copied: %v", err)
	}
}

func TestSyncGuidesRewritesStaleIndex(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	skillDir := filepath.Join(root, "skills", "demo")
	refsDir := filepath.Join(skillDir, "references")
	if err := os.MkdirAll(refsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	skillPath := filepath.Join(skillDir, "SKILL.md")
	if err := os.WriteFile(skillPath, []byte("---\nname: demo\ndescription: Demo skill.\n---\n\n<!-- guides:start -->\n\nstale\n\n<!-- guides:end -->\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(refsDir, "alpha.md"), []byte("---\nname: alpha\ndescription: Alpha guide.\n---\n\nBody.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := syncGuides(root, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "updated skills/demo/SKILL.md") {
		t.Fatalf("unexpected stdout: %q", out.String())
	}
	got, err := os.ReadFile(skillPath)
	if err != nil {
		t.Fatal(err)
	}
	wantSub := "<!-- guides:start -->\n\n- [alpha](references/alpha.md): Alpha guide.\n\n<!-- guides:end -->"
	if !strings.Contains(string(got), wantSub) {
		t.Fatalf("synced SKILL.md = %q, want %q", string(got), wantSub)
	}
}
