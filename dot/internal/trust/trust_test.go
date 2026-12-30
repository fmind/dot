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

	if err := trust.RunApply(t.Context(), s, trust.ApplyOptions{Targets: []string{home}}); err == nil || !strings.Contains(err.Error(), "home directory") {
		t.Fatalf("expected runtime refusal trusting $HOME, got %v", err)
	}
}

func TestTrustNoHarnessesAndAllowlistOrigins(t *testing.T) {
	home := fsx.EvalReal(t.TempDir())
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

	// `trust all` trusts allowlisted GitHub owners and skips others.
	projRoot := filepath.Join(home, "fmind")
	repoOK := filepath.Join(projRoot, "repo-ok")
	repoOther := filepath.Join(projRoot, "repo-other")
	for _, d := range []string{
		filepath.Join(repoOK, ".git"),
		filepath.Join(repoOther, ".git"),
		filepath.Join(home, ".gemini", "antigravity-cli"),
	} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	cfgPath := filepath.Join(home, "dot.yaml")
	if err := os.WriteFile(cfgPath, []byte("pull:\n  directories: [~/fmind]\ntrust:\n  github_owners: [fmind]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	s2 := app.New(cfgPath, true, strings.NewReader(""), &out, &bytes.Buffer{})
	s2.Home = home
	s2.Runner = &testkit.FakeRunner{
		RunFn: func(_ []string, opts runner.RunOptions) (runner.CommandResult, error) {
			if opts.Dir == repoOK {
				return runner.CommandResult{Stdout: "https://github.com/fmind/repo-ok.git\n"}, nil
			}
			return runner.CommandResult{Stdout: "https://github.com/other/repo.git\n"}, nil
		},
	}
	if err := trust.RunApply(t.Context(), s2, trust.ApplyOptions{Targets: []string{"all"}}); err != nil {
		t.Fatalf("trust all failed: %v", err)
	}
	if !strings.Contains(out.String(), "skipped (origin is not a github.com repository of trust.github_owners)") {
		t.Fatalf("expected skipped origin notice:\n%s", out.String())
	}
	if err := trust.RunApply(t.Context(), s2, trust.ApplyOptions{Targets: []string{filepath.Dir(home)}}); err == nil || !strings.Contains(err.Error(), "home directory") {
		t.Fatalf("expected refusal trusting parent of HOME, got %v", err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	s2.Runner = &testkit.FakeRunner{
		RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{}, context.Canceled
		},
	}
	if err := trust.RunApply(ctx, s2, trust.ApplyOptions{Targets: []string{"all"}}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestPiTrustSymlinkSymmetryAndNullLists(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	realRepo := filepath.Join(home, "real-repo")
	linkRepo := filepath.Join(home, "link-repo")
	for _, d := range []string{
		realRepo,
		filepath.Join(home, ".gemini/antigravity-cli"),
		filepath.Join(home, ".copilot"),
		filepath.Join(home, ".pi/agent"),
	} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(realRepo, linkRepo); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".pi/agent/trust.json"), []byte("{\n  \""+linkRepo+"\": true\n}\n"), 0o600); err != nil {
		t.Fatal(err)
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

	if err := trust.RunApply(t.Context(), s, trust.ApplyOptions{Targets: []string{linkRepo}}); err != nil {
		t.Fatalf("trust apply failed: %v", err)
	}
	if err := trust.RunCheck(t.Context(), s, trust.CheckOptions{Targets: []string{linkRepo}}); err != nil {
		t.Fatalf("check failed after apply: %v", err)
	}

	// Two-phase failure leaves agy untouched when Pi trust file is invalid.
	agyFile := filepath.Join(home, ".gemini/antigravity-cli/settings.json")
	if err := os.WriteFile(agyFile, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".pi/agent/trust.json"), []byte(`{"/x":"yes"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := trust.RunApply(t.Context(), s, trust.ApplyOptions{Targets: []string{realRepo}}); err == nil {
		t.Fatal("expected error for non-bool Pi trust entry")
	}
	afterAgy, err := os.ReadFile(agyFile)
	if err != nil || string(afterAgy) != "{}\n" {
		t.Fatalf("two-phase apply mutated agy settings.json on Pi error: %q (%v)", afterAgy, err)
	}
}
