package trust_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"net/url"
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

func fileURI(p string) string {
	u := url.URL{Scheme: "file", Path: p}
	return u.String()
}

func TestTrustAuditListAndPrune(t *testing.T) {
	home := fsx.EvalReal(t.TempDir())
	t.Setenv("HOME", home)

	validDir := filepath.Join(home, "proj")
	missingDir := filepath.Join(home, "gone")
	// Sibling temp dir lives under os.TempDir() outside home so Audit classifies it as "temp".
	extTempDir := fsx.EvalReal(t.TempDir())

	for _, d := range []string{
		validDir,
		filepath.Join(home, ".gemini/antigravity-cli"),
		filepath.Join(home, ".gemini/config/projects"),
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
	copilotJSON, err := json.Marshal(map[string]any{
		"trustedFolders": []string{validDir, missingDir},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".copilot/config.json"), append([]byte("// keep-header\n"), copilotJSON...), 0o600); err != nil {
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

	// Write a valid local project, a dead local project, and a dead cloud (non-local) project.
	localOKFile := filepath.Join(home, ".gemini/config/projects/local-ok.json")
	localDeadFile := filepath.Join(home, ".gemini/config/projects/local-dead.json")
	cloudDeadFile := filepath.Join(home, ".gemini/config/projects/cloud-proj.json")
	writeProj := func(p, id, name, folder string) {
		t.Helper()
		b, merr := json.Marshal(map[string]any{
			"id":   id,
			"name": name,
			"projectResources": map[string]any{
				"resources": []map[string]any{{"folderUri": fileURI(folder)}},
			},
		})
		if merr != nil {
			t.Fatal(merr)
		}
		if werr := os.WriteFile(p, b, 0o600); werr != nil {
			t.Fatal(werr)
		}
	}
	writeProj(localOKFile, "local-ok", "proj", validDir)
	writeProj(localDeadFile, "local-dead", "gone", missingDir)
	writeProj(cloudDeadFile, "cloud-proj", "Cloud", missingDir)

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
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home

	// Usage error combinations.
	for _, bad := range []trust.Options{
		{List: true, Check: true},
		{List: true, Prune: true},
		{List: true, DryRun: true},
		{List: true, Targets: []string{validDir}},
		{Prune: true, Check: true},
		{Prune: true, Targets: []string{validDir}},
	} {
		if _, ok := errors.AsType[*errs.UsageError](trust.Run(t.Context(), s, bad)); !ok {
			t.Fatalf("expected UsageError for %+v", bad)
		}
	}

	// --list --json reports passed=false and exits 1 when forbidden entries exist.
	out.Reset()
	err = trust.Run(t.Context(), s, trust.Options{List: true, AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("trust list --json expected SilentExitError(1), got %v", err)
	}
	var listDoc struct {
		Mode     string               `json:"mode"`
		Passed   bool                 `json:"passed"`
		Entries  []trust.AuditEntry   `json:"entries"`
		Projects []trust.AuditProject `json:"projects"`
	}
	if err := json.Unmarshal(out.Bytes(), &listDoc); err != nil {
		t.Fatalf("decode list json: %v\n%s", err, out.String())
	}
	if listDoc.Mode != "list" || listDoc.Passed || len(listDoc.Entries) != 5 || len(listDoc.Projects) != 3 {
		t.Fatalf("unexpected list json: %+v", listDoc)
	}

	// --prune --dry-run reports planned removals without touching files.
	out.Reset()
	if err := trust.Run(t.Context(), s, trust.Options{Prune: true, DryRun: true, AsJSON: true}); err != nil {
		t.Fatalf("trust prune --dry-run: %v", err)
	}
	if _, err := os.Stat(localDeadFile); err != nil {
		t.Fatalf("dry-run deleted %s: %v", localDeadFile, err)
	}
	var pruneDoc struct {
		Mode           string              `json:"mode"`
		Passed         bool                `json:"passed"`
		Pruned         []trust.PrunedEntry `json:"pruned"`
		PrunedProjects []string            `json:"pruned_projects"`
	}
	if err := json.Unmarshal(out.Bytes(), &pruneDoc); err != nil {
		t.Fatalf("decode prune dry-run json: %v\n%s", err, out.String())
	}
	if pruneDoc.Mode != "dry_run" || !pruneDoc.Passed || len(pruneDoc.Pruned) != 4 || len(pruneDoc.PrunedProjects) != 1 {
		t.Fatalf("unexpected prune dry-run json: %+v", pruneDoc)
	}

	// Real --prune removes forbidden/missing/temp entries and dead local project, keeps valid dir, copilot header, and cloud project.
	out.Reset()
	if err := trust.Run(t.Context(), s, trust.Options{Prune: true, AsJSON: true}); err != nil {
		t.Fatalf("trust prune: %v", err)
	}
	if _, err := os.Stat(localDeadFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected dead local project removed, stat err=%v", err)
	}
	if _, err := os.Stat(localOKFile); err != nil {
		t.Fatalf("valid local project should remain: %v", err)
	}
	if _, err := os.Stat(cloudDeadFile); err != nil {
		t.Fatalf("non-local cloud project must never be pruned: %v", err)
	}
	copilotRaw, _ := os.ReadFile(filepath.Join(home, ".copilot/config.json"))
	if !strings.HasPrefix(string(copilotRaw), "// keep-header\n") {
		t.Fatalf("copilot header comment lost after prune:\n%s", copilotRaw)
	}

	after, err := trust.Audit(home)
	if err != nil {
		t.Fatalf("trust.Audit after prune: %v", err)
	}
	if len(after.Entries) != 1 || after.Entries[0].Path != validDir || after.Entries[0].Status != "ok" {
		t.Fatalf("unexpected entries after prune: %+v", after.Entries)
	}

	// Clean --prune text output.
	out.Reset()
	if err := trust.Run(t.Context(), s, trust.Options{Prune: true}); err != nil {
		t.Fatalf("clean prune: %v", err)
	}
	if !strings.Contains(out.String(), "No stale or forbidden trust entries found.") {
		t.Fatalf("unexpected clean prune text: %q", out.String())
	}

	// Clean --list --json exits 0 with passed=true (missing non-local project is actionable, not forbidden).
	out.Reset()
	if err := trust.Run(t.Context(), s, trust.Options{List: true, AsJSON: true}); err != nil {
		t.Fatalf("clean list json: %v", err)
	}
	listDoc.Passed = false
	if err := json.Unmarshal(out.Bytes(), &listDoc); err != nil || !listDoc.Passed {
		t.Fatalf("expected passed=true on clean list: err=%v out=%s", err, out.String())
	}
	// Once every entry and project is healthy, --list -q stays silent.
	writeProj(cloudDeadFile, "cloud-proj", "Cloud", validDir)
	out.Reset()
	if err := trust.Run(t.Context(), s, trust.Options{List: true, Quiet: true}); err != nil {
		t.Fatalf("clean list quiet: %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("expected empty output on clean list -q, got %q", out.String())
	}

	// Forbidden non-local project is never deleted by --prune and emits a manual remediation warning.
	cloudBadFile := filepath.Join(home, ".gemini/config/projects/cloud-bad.json")
	writeProj(cloudBadFile, "cloud-bad", "Cloud Bad", home)
	out.Reset()
	err = trust.Run(t.Context(), s, trust.Options{Prune: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1) for non-local forbidden project, got %v", err)
	}
	if _, statErr := os.Stat(cloudBadFile); statErr != nil {
		t.Fatalf("non-local forbidden project must not be deleted: %v", statErr)
	}
	if strings.Contains(out.String(), "No stale or forbidden") || !strings.Contains(out.String(), "cloud-bad.json") {
		t.Fatalf("unexpected prune warning for non-local forbidden project: %q", out.String())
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
	s := &app.State{Home: home, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}}
	if err := trust.Run(t.Context(), s, trust.Options{Prune: true, AsJSON: true}); err != nil {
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
