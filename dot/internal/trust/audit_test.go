package trust_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/trust"
)

func TestTrustAuditListAndPrune(t *testing.T) {
	home := fsx.EvalReal(t.TempDir())
	t.Setenv("HOME", home)

	validDir := filepath.Join(home, "proj")
	missingDir := filepath.Join(home, "gone")
	extTempDir := fsx.EvalReal(t.TempDir())

	for _, d := range []string{
		validDir,
		filepath.Join(home, ".gemini/antigravity-cli"),
		filepath.Join(home, ".copilot"),
		filepath.Join(home, ".pi/agent"),
	} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	agyJSON, err := json.Marshal(map[string]any{
		"trustedWorkspaces": []string{validDir, home, missingDir, extTempDir},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".gemini/antigravity-cli/settings.json"), agyJSON, 0o600); err != nil {
		t.Fatal(err)
	}
	const copilotHeader = "// User settings belong in settings.json.\n// This file is managed automatically.\n"
	copilotJSON, err := json.Marshal(map[string]any{
		"trustedFolders": []string{validDir, missingDir},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".copilot/config.json"), append([]byte(copilotHeader), copilotJSON...), 0o600); err != nil {
		t.Fatal(err)
	}
	piJSON, err := json.Marshal(map[string]bool{
		validDir:   true,
		extTempDir: true,
		"rel/path": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".pi/agent/trust.json"), piJSON, 0o600); err != nil {
		t.Fatal(err)
	}

	audit, err := trust.Audit(home)
	if err != nil {
		t.Fatalf("trust.Audit: %v", err)
	}
	if diff := cmp.Diff([]string{"agy", "copilot", "pi"}, audit.Harnesses); diff != "" {
		t.Fatalf("harnesses mismatch (-want +got):\n%s", diff)
	}
	statusByPath := make(map[string]string, len(audit.Entries))
	for _, e := range audit.Entries {
		statusByPath[e.Path] = e.Status
	}
	wantStatuses := map[string]string{
		validDir:   "ok",
		home:       "forbidden",
		missingDir: "missing",
		extTempDir: "temp",
		"rel/path": "forbidden",
	}
	if diff := cmp.Diff(wantStatuses, statusByPath); diff != "" {
		t.Fatalf("audit statuses mismatch (-want +got):\n%s", diff)
	}

	var out bytes.Buffer
	s := app.New("", true, &out, &bytes.Buffer{})
	s.Home = home

	// list --json reports passed=false and exits 1 when forbidden entries exist.
	out.Reset()
	err = trust.RunList(s, trust.ListOptions{AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("trust list --json expected SilentExitError(1), got %v", err)
	}
	var listDoc struct {
		Mode    string             `json:"mode"`
		Passed  bool               `json:"passed"`
		Entries []trust.AuditEntry `json:"entries"`
	}
	if err := json.Unmarshal(out.Bytes(), &listDoc); err != nil {
		t.Fatalf("decode list json: %v\n%s", err, out.String())
	}
	if listDoc.Mode != "list" || listDoc.Passed || len(listDoc.Entries) != 5 {
		t.Fatalf("unexpected list json: %+v", listDoc)
	}

	// prune --dry-run reports planned removals without touching files.
	out.Reset()
	if err := trust.RunPrune(s, trust.PruneOptions{DryRun: true, AsJSON: true}); err != nil {
		t.Fatalf("trust prune --dry-run: %v", err)
	}
	var pruneDoc struct {
		Mode   string              `json:"mode"`
		Passed bool                `json:"passed"`
		Pruned []trust.PrunedEntry `json:"pruned"`
	}
	if err := json.Unmarshal(out.Bytes(), &pruneDoc); err != nil {
		t.Fatalf("decode prune dry-run json: %v\n%s", err, out.String())
	}
	if pruneDoc.Mode != "dry_run" || !pruneDoc.Passed || len(pruneDoc.Pruned) != 4 {
		t.Fatalf("unexpected prune dry-run json: %+v", pruneDoc)
	}

	// Real prune removes forbidden/missing/temp entries and preserves valid dir.
	out.Reset()
	if err := trust.RunPrune(s, trust.PruneOptions{AsJSON: true}); err != nil {
		t.Fatalf("trust prune: %v", err)
	}

	after, err := trust.Audit(home)
	if err != nil {
		t.Fatalf("trust.Audit after prune: %v", err)
	}
	if len(after.Entries) != 1 || after.Entries[0].Path != validDir || after.Entries[0].Status != "ok" {
		t.Fatalf("unexpected entries after prune: %+v", after.Entries)
	}
	copilotAfter, err := os.ReadFile(filepath.Join(home, ".copilot/config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(copilotAfter), copilotHeader) {
		t.Fatalf("expected Copilot leading comments preserved after prune, got:\n%s", string(copilotAfter))
	}

	out.Reset()
	if err := trust.RunPrune(s, trust.PruneOptions{}); err != nil {
		t.Fatalf("clean prune: %v", err)
	}
	if !strings.Contains(out.String(), "No stale or forbidden trust entries found.") {
		t.Fatalf("unexpected clean prune text: %q", out.String())
	}

	// Clean prune -q --json keeps stable schema keys (harnesses and empty pruned array).
	out.Reset()
	if err := trust.RunPrune(s, trust.PruneOptions{AsJSON: true, Quiet: true}); err != nil {
		t.Fatalf("clean quiet prune json: %v", err)
	}
	var rawPrune map[string]any
	if err := json.Unmarshal(out.Bytes(), &rawPrune); err != nil {
		t.Fatalf("decode clean quiet prune json: %v\n%s", err, out.String())
	}
	if _, ok := rawPrune["harnesses"]; !ok {
		t.Fatalf("clean quiet prune json missing harnesses key: %s", out.String())
	}
	if prunedList, ok := rawPrune["pruned"].([]any); !ok || len(prunedList) != 0 {
		t.Fatalf("clean quiet prune json missing empty pruned array: %s", out.String())
	}

	out.Reset()
	if err := trust.RunList(s, trust.ListOptions{AsJSON: true}); err != nil {
		t.Fatalf("clean list json: %v", err)
	}
	listDoc.Passed = false
	if err := json.Unmarshal(out.Bytes(), &listDoc); err != nil || !listDoc.Passed {
		t.Fatalf("expected passed=true on clean list: err=%v out=%s", err, out.String())
	}

	out.Reset()
	if err := trust.RunList(s, trust.ListOptions{Quiet: true}); err != nil {
		t.Fatalf("clean list quiet: %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("expected empty output on clean list -q, got %q", out.String())
	}
}

func TestTrustPruneRelativeAndEmptyDoNotDeleteCWD(t *testing.T) {
	home := t.TempDir()
	cwdDir := filepath.Join(home, "work")
	if err := os.MkdirAll(cwdDir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(cwdDir)

	agySettings := filepath.Join(home, ".gemini/antigravity-cli/settings.json")
	if err := os.MkdirAll(filepath.Dir(agySettings), 0o700); err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(map[string]any{
		"trustedWorkspaces": []string{cwdDir, "", ".", "rel/path"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(agySettings, payload, 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	s := &app.State{Home: home, Stdout: &out, Stderr: &bytes.Buffer{}}
	if err := trust.RunPrune(s, trust.PruneOptions{AsJSON: true}); err != nil {
		t.Fatalf("trust prune failed: %v", err)
	}
	raw, err := os.ReadFile(agySettings)
	if err != nil {
		t.Fatal(err)
	}
	var updated struct {
		TrustedWorkspaces []string `json:"trustedWorkspaces"`
	}
	if err := json.Unmarshal(raw, &updated); err != nil {
		t.Fatal(err)
	}
	if len(updated.TrustedWorkspaces) != 1 || updated.TrustedWorkspaces[0] != cwdDir {
		t.Fatalf("expected only healthy CWD preserved, got %v", updated.TrustedWorkspaces)
	}
}

func TestTrustPruneMissingEntryUnderSymlinkedAncestor(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	realParent := filepath.Join(root, "private-var")
	linkParent := filepath.Join(root, "var-link")
	home := filepath.Join(realParent, "home")
	validDir := filepath.Join(home, "proj")
	if err := os.MkdirAll(validDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realParent, linkParent); err != nil {
		t.Fatal(err)
	}
	// Missing child stored via symlinked ancestor (like macOS /var/... -> /private/var/...).
	missingViaLink := filepath.Join(linkParent, "home", "deleted-project")

	agySettings := filepath.Join(home, ".gemini/antigravity-cli/settings.json")
	if err := os.MkdirAll(filepath.Dir(agySettings), 0o700); err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(map[string]any{
		"trustedWorkspaces": []string{validDir, missingViaLink},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(agySettings, payload, 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	s := &app.State{Home: home, Stdout: &out, Stderr: &bytes.Buffer{}}
	if err := trust.RunPrune(s, trust.PruneOptions{AsJSON: true}); err != nil {
		t.Fatalf("trust prune failed: %v", err)
	}
	raw, err := os.ReadFile(agySettings)
	if err != nil {
		t.Fatal(err)
	}
	var updated struct {
		TrustedWorkspaces []string `json:"trustedWorkspaces"`
	}
	if err := json.Unmarshal(raw, &updated); err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff([]string{validDir}, updated.TrustedWorkspaces); diff != "" {
		t.Fatalf("missing symlinked-ancestor entry was not pruned (-want +got):\n%s", diff)
	}
}
