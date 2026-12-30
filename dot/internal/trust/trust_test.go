package trust_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
	"github.com/fmind/dot/dot/internal/trust"
)

func TestGitHubOwnerValidation(t *testing.T) {
	t.Parallel()

	cases := []struct {
		origin string
		want   string
		ok     bool
	}{
		{"https://github.com/fmind/dot.git", "fmind", true},
		{"ssh://git@github.com:22/fmind/dot.git", "fmind", true},
		{"git@github.com:fmind/dot.git", "fmind", true},
		{"https://github.com:8443/fmind/dot.git", "", false},
		{"https://evil.com/fmind/dot.git", "", false},
		{"https://" + "user:pass" + "@github.com/fmind/dot.git", "", false},
		{"https://a@b@github.com/fmind/dot.git", "", false},
		{"https://github.com/%66mind/dot.git", "", false},
		{"https://github.com/fmind/dot.git%00", "", false},
		{"https://github.com.evil.com/fmind/dot.git", "", false},
		{"https://sub.github.com/fmind/dot.git", "", false},
		{"ssh://git@github.com:2222/fmind/dot.git", "", false},
		{"git@github.com:fmind/dot.git?x=1", "", false},
		{"git@github.com:fmind/dot.git#frag", "", false},
		{"git@" + "evil.com:fmind/dot.git", "", false},
	}
	for _, tc := range cases {
		got, ok := trust.GitHubOwner(tc.origin)
		if ok != tc.ok || got != tc.want {
			t.Fatalf("GitHubOwner(%q) = (%q, %v), want (%q, %v)", tc.origin, got, ok, tc.want, tc.ok)
		}
	}
}

func TestTrustDryRunCheckAndApply(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	folder := filepath.Join(home, "proj")
	for _, d := range []string{
		folder,
		filepath.Join(home, ".gemini/antigravity-cli"),
		filepath.Join(home, ".copilot"),
		filepath.Join(home, ".pi/agent"),
	} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, ".copilot/config.json"), []byte("// header\n{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home

	if _, ok := errors.AsType[*errs.UsageError](trust.RunCheck(t.Context(), s, trust.CheckOptions{Targets: []string{"all"}})); !ok {
		t.Fatal("expected usage error for --check all")
	}

	err := trust.RunCheck(t.Context(), s, trust.CheckOptions{Targets: []string{folder}})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}

	out.Reset()
	err = trust.RunCheck(t.Context(), s, trust.CheckOptions{Targets: []string{folder}, AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1) for check --json, got %v", err)
	}
	var trustDoc struct {
		Mode      string   `json:"mode"`
		Passed    bool     `json:"passed"`
		Harnesses []string `json:"harnesses"`
		Folders   []struct {
			Path      string   `json:"path"`
			Status    string   `json:"status"`
			Harnesses []string `json:"harnesses"`
			Missing   []string `json:"missing"`
		} `json:"folders"`
	}
	if uerr := json.Unmarshal(out.Bytes(), &trustDoc); uerr != nil {
		t.Fatalf("decode trust check json: %v\n%s", uerr, out.String())
	}
	if trustDoc.Mode != "check" || trustDoc.Passed || len(trustDoc.Harnesses) != 3 || len(trustDoc.Folders) != 1 || len(trustDoc.Folders[0].Missing) != 3 {
		t.Fatalf("unexpected trust check json: %+v", trustDoc)
	}

	out.Reset()
	if err := trust.RunApply(t.Context(), s, trust.ApplyOptions{Targets: []string{folder}, DryRun: true, AsJSON: true}); err != nil {
		t.Fatal(err)
	}
	if uerr := json.Unmarshal(out.Bytes(), &trustDoc); uerr != nil || trustDoc.Mode != "dry_run" || !trustDoc.Passed || len(trustDoc.Folders) != 1 || trustDoc.Folders[0].Status != "would_trust" {
		t.Fatalf("unexpected trust dry-run json: %v %+v", uerr, trustDoc)
	}

	out.Reset()
	if err := trust.RunApply(t.Context(), s, trust.ApplyOptions{Targets: []string{folder}, DryRun: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "would trust in ") {
		t.Fatalf("unexpected dry-run output: %s", out.String())
	}

	out.Reset()
	if err := trust.RunApply(t.Context(), s, trust.ApplyOptions{Targets: []string{folder}, AsJSON: true}); err != nil {
		t.Fatal(err)
	}
	if uerr := json.Unmarshal(out.Bytes(), &trustDoc); uerr != nil || trustDoc.Mode != "apply" || !trustDoc.Passed || trustDoc.Folders[0].Status != "trusted" {
		t.Fatalf("unexpected trust apply json: %v %+v", uerr, trustDoc)
	}
	out.Reset()
	if err := trust.RunApply(t.Context(), s, trust.ApplyOptions{Targets: []string{folder}, AsJSON: true, Quiet: true}); err != nil {
		t.Fatal(err)
	}
	if uerr := json.Unmarshal(out.Bytes(), &trustDoc); uerr != nil || len(trustDoc.Folders) != 0 {
		t.Fatalf("expected quiet trust apply json to omit already_trusted: %v %+v", uerr, trustDoc)
	}
	copilotData, _ := os.ReadFile(filepath.Join(home, ".copilot/config.json"))
	if !strings.HasPrefix(string(copilotData), "// header\n") {
		t.Fatalf("copilot header comment lost:\n%s", copilotData)
	}
	if err := trust.RunCheck(t.Context(), s, trust.CheckOptions{Targets: []string{folder}}); err != nil {
		t.Fatalf("expected check pass after trust apply, got %v", err)
	}

	// Empty `all` mode succeeds cleanly, and trusting $HOME itself is refused.
	out.Reset()
	if err := trust.RunApply(t.Context(), s, trust.ApplyOptions{Targets: []string{"all"}, DryRun: true}); err != nil {
		t.Fatalf("dry-run all failed: %v", err)
	}
	if err := trust.RunApply(t.Context(), s, trust.ApplyOptions{Targets: []string{home}}); err == nil || !strings.Contains(err.Error(), "home directory") {
		t.Fatalf("expected runtime refusal trusting $HOME, got %v", err)
	}
}

func TestTrustNoHarnessesAndAgyProjects(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	folder := filepath.Join(home, "empty")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home

	if err := trust.RunApply(t.Context(), s, trust.ApplyOptions{Targets: []string{folder}}); err != nil {
		t.Fatalf("apply with no harnesses failed: %v", err)
	}
	if !strings.Contains(out.String(), "No agent harness state found") {
		t.Fatalf("expected no-harness message, got %q", out.String())
	}
	err := trust.RunCheck(t.Context(), s, trust.CheckOptions{Targets: []string{folder}})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected check exit 1 with no harnesses, got %v", err)
	}
	out.Reset()
	err = trust.RunCheck(t.Context(), s, trust.CheckOptions{Targets: []string{folder}, AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected check --json exit 1 with no harnesses, got %v", err)
	}
	var noHarnessDoc struct {
		Mode      string   `json:"mode"`
		Passed    bool     `json:"passed"`
		Harnesses []string `json:"harnesses"`
		Folders   []any    `json:"folders"`
	}
	if uerr := json.Unmarshal(out.Bytes(), &noHarnessDoc); uerr != nil || noHarnessDoc.Passed || noHarnessDoc.Mode != "check" || noHarnessDoc.Harnesses == nil || noHarnessDoc.Folders == nil {
		t.Fatalf("unexpected no-harness check json: %v %+v (%s)", uerr, noHarnessDoc, out.String())
	}
	out.Reset()
	if err := trust.RunApply(t.Context(), s, trust.ApplyOptions{Targets: []string{folder}, AsJSON: true}); err != nil {
		t.Fatalf("apply --json with no harnesses failed: %v", err)
	}
	if uerr := json.Unmarshal(out.Bytes(), &noHarnessDoc); uerr != nil || !noHarnessDoc.Passed || noHarnessDoc.Mode != "apply" {
		t.Fatalf("unexpected no-harness apply json: %v %+v", uerr, noHarnessDoc)
	}

	// Register an allowlisted Git repo in agy project registry.
	projRoot := filepath.Join(home, "fmind")
	repoDir := filepath.Join(projRoot, "demo")
	registry := filepath.Join(home, ".gemini", "config", "projects")
	for _, d := range []string{
		filepath.Join(repoDir, ".git"),
		filepath.Join(home, ".gemini", "antigravity-cli"),
		registry,
	} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	cfgPath := filepath.Join(home, "dot.yaml")
	cfgBody := "pull:\n  directories:\n    - ~/fmind\ntrust:\n  github_owners:\n    - fmind\n  agy_projects:\n    - ~/fmind/*\n"
	if err := os.WriteFile(cfgPath, []byte(cfgBody), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	s2 := app.New(cfgPath, true, strings.NewReader(""), &out, &bytes.Buffer{})
	s2.Home = home
	s2.Runner = &testkit.FakeRunner{
		Bins: map[string]string{},
		RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{Stdout: "https://github.com/fmind/demo.git\n", ReturnCode: 0}, nil
		},
	}
	if err := trust.RunApply(t.Context(), s2, trust.ApplyOptions{Targets: []string{"all"}}); err != nil {
		t.Fatalf("trust all failed: %v", err)
	}
	entries, err := os.ReadDir(registry)
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected 1 registered agy project, got %v (err=%v)", entries, err)
	}
}

func TestPiTrustSymlinkSymmetry(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	realRepo := filepath.Join(home, "real-repo")
	linkRepo := filepath.Join(home, "link-repo")
	if err := os.MkdirAll(realRepo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realRepo, linkRepo); err != nil {
		t.Fatal(err)
	}
	piDir := filepath.Join(home, ".pi", "agent")
	if err := os.MkdirAll(piDir, 0o700); err != nil {
		t.Fatal(err)
	}
	trustFile := filepath.Join(piDir, "trust.json")
	if err := os.WriteFile(trustFile, []byte("{\n  \""+linkRepo+"\": true\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	if err := trust.RunCheck(t.Context(), s, trust.CheckOptions{Targets: []string{linkRepo}}); err != nil {
		t.Fatalf("check failed for trusted symlink path: %v", err)
	}
	out.Reset()
	if err := trust.RunApply(t.Context(), s, trust.ApplyOptions{Targets: []string{linkRepo}, DryRun: true}); err != nil {
		t.Fatalf("dry-run apply failed: %v", err)
	}
	if strings.Contains(out.String(), "would trust in ") {
		t.Fatalf("apply should see symlinked Pi trust entry as already trusted, got:\n%s", out.String())
	}
}

func TestTrustHandlesNullTrustedLists(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	folder := filepath.Join(home, "proj")
	for _, d := range []string{
		folder,
		filepath.Join(home, ".gemini/antigravity-cli"),
		filepath.Join(home, ".copilot"),
	} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, ".gemini/antigravity-cli/settings.json"), []byte(`{"trustedWorkspaces": null}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".copilot/config.json"), []byte(`{"trustedFolders": null}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home

	err := trust.RunCheck(t.Context(), s, trust.CheckOptions{Targets: []string{folder}})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected untrusted exit 1 on null lists, got %v", err)
	}
	if err := trust.RunApply(t.Context(), s, trust.ApplyOptions{Targets: []string{folder}}); err != nil {
		t.Fatalf("expected trust apply to repair null lists, got %v", err)
	}
	if err := trust.RunCheck(t.Context(), s, trust.CheckOptions{Targets: []string{folder}}); err != nil {
		t.Fatalf("expected check pass after repairing null lists, got %v", err)
	}
}

func TestTrustAgyRegistryOriginsAndRefusals(t *testing.T) {
	home := fsx.EvalReal(t.TempDir())
	t.Setenv("HOME", home)
	projRoot := filepath.Join(home, "fmind")
	repoA := filepath.Join(projRoot, "repo-a")
	repoB := filepath.Join(projRoot, "repo-b")
	repoOther := filepath.Join(projRoot, "repo-other")
	repoNoOrigin := filepath.Join(projRoot, "repo-noorigin")
	registry := filepath.Join(home, ".gemini", "config", "projects")
	for _, d := range []string{
		filepath.Join(repoA, ".git"),
		filepath.Join(repoB, ".git"),
		filepath.Join(repoOther, ".git"),
		filepath.Join(repoNoOrigin, ".git"),
		filepath.Join(home, ".gemini", "antigravity-cli"),
		registry,
	} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(registry, "README.txt"), []byte("ignore\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	existingJSON := `{"projectResources":{"resources":[{"gitFolder":{"folderUri":"file://` + repoA + `"}}]}}` + "\n"
	if err := os.WriteFile(filepath.Join(registry, "local-existing.json"), []byte(existingJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(home, "dot.yaml")
	cfgBody := "pull:\n  directories:\n    - ~/fmind\ntrust:\n  github_owners:\n    - fmind\n  agy_projects:\n    - ~/fmind/*\n"
	if err := os.WriteFile(cfgPath, []byte(cfgBody), 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	s := app.New(cfgPath, true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	s.Runner = &testkit.FakeRunner{
		Bins: map[string]string{},
		RunFn: func(_ []string, opts runner.RunOptions) (runner.CommandResult, error) {
			switch opts.Dir {
			case repoA:
				return runner.CommandResult{Stdout: "https://github.com/fmind/repo-a.git\n"}, nil
			case repoB:
				return runner.CommandResult{Stdout: "https://github.com/fmind/repo-b.git\n"}, nil
			case repoOther:
				return runner.CommandResult{Stdout: "https://github.com/other/repo.git\n"}, nil
			default:
				return runner.CommandResult{ReturnCode: 128, Stderr: "no origin"}, nil
			}
		},
	}

	if err := trust.RunApply(t.Context(), s, trust.ApplyOptions{Targets: []string{"all"}}); err != nil {
		t.Fatalf("trust all failed: %v", err)
	}
	if !strings.Contains(out.String(), "skipped (origin is not a github.com repository of trust.github_owners)") {
		t.Fatalf("expected skipped origin notice in output:\n%s", out.String())
	}
	entries, err := os.ReadDir(registry)
	if err != nil {
		t.Fatal(err)
	}
	var jsonCount int
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".json") {
			jsonCount++
		}
	}
	if jsonCount != 2 {
		t.Fatalf("expected 2 json project files (existing repoA + new repoB), got %d (%v)", jsonCount, entries)
	}

	// Malformed JSON in registry fails closed.
	if err := os.WriteFile(filepath.Join(registry, "broken.json"), []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := trust.RunApply(t.Context(), s, trust.ApplyOptions{Targets: []string{"all"}}); err == nil {
		t.Fatal("expected error for malformed registry JSON")
	}

	// Trusting parent of $HOME fails closed.
	if err := trust.RunApply(t.Context(), s, trust.ApplyOptions{Targets: []string{filepath.Dir(home)}}); err == nil || !strings.Contains(err.Error(), "home directory") {
		t.Fatalf("expected refusal trusting parent of HOME, got %v", err)
	}

	// Canceled context during allowedOrigin propagates context.Canceled.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	s.Runner = &testkit.FakeRunner{
		Bins: map[string]string{},
		RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{}, context.Canceled
		},
	}
	if err := trust.RunApply(ctx, s, trust.ApplyOptions{Targets: []string{"all"}}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestTrustCheckReportsMissingAgyProjects(t *testing.T) {
	home := fsx.EvalReal(t.TempDir())
	t.Setenv("HOME", home)
	repoDir := filepath.Join(home, "fmind", "demo")
	registry := filepath.Join(home, ".gemini", "config", "projects")
	agyDir := filepath.Join(home, ".gemini", "antigravity-cli")
	for _, d := range []string{filepath.Join(repoDir, ".git"), registry, agyDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	settings := `{"trustedWorkspaces":["` + repoDir + `"]}` + "\n"
	if err := os.WriteFile(filepath.Join(agyDir, "settings.json"), []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(home, "dot.yaml")
	if err := os.WriteFile(cfgPath, []byte("trust:\n  agy_projects:\n    - ~/fmind/*\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	s := app.New(cfgPath, true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	err := trust.RunCheck(t.Context(), s, trust.CheckOptions{Targets: []string{repoDir}, AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected check exit 1 for unregistered agy project, got %v (out=%s)", err, out.String())
	}
	if !strings.Contains(out.String(), `"missing_projects"`) || !strings.Contains(out.String(), repoDir) {
		t.Fatalf("expected missing_projects containing %s, got %s", repoDir, out.String())
	}

	out.Reset()
	if err := trust.RunApply(t.Context(), s, trust.ApplyOptions{Targets: []string{repoDir}}); err != nil {
		t.Fatalf("trust apply failed: %v", err)
	}
	out.Reset()
	if err := trust.RunCheck(t.Context(), s, trust.CheckOptions{Targets: []string{repoDir}, AsJSON: true}); err != nil {
		t.Fatalf("expected check pass after apply, got %v (out=%s)", err, out.String())
	}
}

func TestTrustTwoPhaseSecondaryGitFolderAndNonBoolPi(t *testing.T) {
	t.Parallel()
	home := fsx.EvalReal(t.TempDir())
	folder := filepath.Join(home, "proj")
	gitFolder := filepath.Join(home, "proj-git")
	registry := filepath.Join(home, ".gemini", "config", "projects")
	for _, d := range []string{
		folder,
		gitFolder,
		registry,
		filepath.Join(home, ".gemini", "antigravity-cli"),
		filepath.Join(home, ".pi", "agent"),
	} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	agyFile := filepath.Join(home, ".gemini", "antigravity-cli", "settings.json")
	if err := os.WriteFile(agyFile, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Non-boolean Pi entry must fail two-phase apply before mutating agy settings.json.
	if err := os.WriteFile(filepath.Join(home, ".pi", "agent", "trust.json"), []byte(`{"/x":"yes"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	if err := trust.RunApply(t.Context(), s, trust.ApplyOptions{Targets: []string{folder}}); err == nil {
		t.Fatal("expected error for non-bool Pi trust entry")
	}
	afterAgy, err := os.ReadFile(agyFile)
	if err != nil || string(afterAgy) != "{}\n" {
		t.Fatalf("two-phase apply mutated agy settings.json on Pi error: %q (%v)", afterAgy, err)
	}

	// Both entry.folderUri and entry.gitFolder.folderUri must be audited, and forbidden secondary path returned as primary.
	bothJSON := `{"id":"local-both","name":"both","projectResources":{"resources":[{"folderUri":"file://` + folder + `","gitFolder":{"folderUri":"file://` + home + `"}}]}}` + "\n"
	if err := os.WriteFile(filepath.Join(registry, "local-both.json"), []byte(bothJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".pi", "agent", "trust.json"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	audit, err := trust.Audit(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(audit.Projects) != 1 || audit.Projects[0].Status != "forbidden" || audit.Projects[0].Path != home {
		t.Fatalf("expected forbidden secondary gitFolder returned as primary, got %+v", audit.Projects)
	}
}
