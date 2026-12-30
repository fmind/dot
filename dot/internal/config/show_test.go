package config_test

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/policy"
	"github.com/fmind/dot/dot/internal/report"
)

func TestWriteReportDefaultsAndFile(t *testing.T) {
	t.Parallel()
	home := t.TempDir()

	res, err := config.LoadInHome("", home)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := config.WriteReport(res, &out, home, report.ColorNever, true, false); err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Path      string   `json:"path"`
		Source    string   `json:"source"`
		Overrides []string `json:"overrides"`
		Config    struct {
			Auth struct {
				Login     []string `json:"login"`
				Workspace struct {
					ExtraScopes []string `json:"extra_scopes"`
				} `json:"workspace"`
				GitHub any `json:"github"`
				GCP    any `json:"gcp"`
			} `json:"auth"`
			Pull struct {
				Directories []string `json:"directories"`
			} `json:"pull"`
			Trust struct {
				GitHubOwners []string `json:"github_owners"`
				AgyProjects  []string `json:"agy_projects"`
			} `json:"trust"`
			Privacy struct {
				AllowedTokens []string `json:"allowed_tokens"`
			} `json:"privacy"`
			Review config.ReviewConfig `json:"review"`
		} `json:"config"`
		Policy struct {
			Auth struct {
				Workspace struct {
					BundledScopes   []string `json:"bundled_scopes"`
					EffectiveScopes []string `json:"effective_scopes"`
				} `json:"workspace"`
				GitHub struct {
					Host         string   `json:"host"`
					Scopes       []string `json:"scopes"`
					RemoveScopes []string `json:"remove_scopes"`
				} `json:"github"`
				GCP struct {
					ADCScopes []string `json:"adc_scopes"`
				} `json:"gcp"`
			} `json:"auth"`
		} `json:"policy"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out.String())
	}
	if doc.Source != "defaults" || doc.Path == "" {
		t.Fatalf("unexpected doc header: %+v", doc)
	}
	if doc.Overrides == nil || len(doc.Overrides) != 0 {
		t.Fatalf("expected empty non-nil overrides, got %#v", doc.Overrides)
	}
	if doc.Config.Auth.GitHub != nil || doc.Config.Auth.GCP != nil {
		t.Fatalf("read-only policy leaked into config.auth: %s", out.String())
	}
	if diff := cmp.Diff([]string{"github", "gcp", "workspace"}, doc.Config.Auth.Login); diff != "" {
		t.Fatalf("config.auth.login diff:\n%s", diff)
	}
	if diff := cmp.Diff([]string{"~/fmind"}, doc.Config.Pull.Directories); diff != "" {
		t.Fatalf("config.pull.directories diff:\n%s", diff)
	}
	if diff := cmp.Diff(config.ReviewConfig{Harness: "agy", Model: "gemini-helium", Effort: "medium", Timeout: "20m"}, doc.Config.Review); diff != "" {
		t.Fatalf("config.review diff:\n%s", diff)
	}
	if doc.Policy.Auth.GitHub.Host != policy.GitHubHost || len(doc.Policy.Auth.GitHub.Scopes) != len(policy.GitHubScopes) {
		t.Fatalf("unexpected policy.auth.github: %+v", doc.Policy.Auth.GitHub)
	}
	if len(doc.Policy.Auth.GCP.ADCScopes) != len(policy.GCPADCScopes) {
		t.Fatalf("unexpected policy.auth.gcp: %+v", doc.Policy.Auth.GCP)
	}
	if len(doc.Policy.Auth.Workspace.BundledScopes) != len(policy.WorkspaceScopes) || len(doc.Policy.Auth.Workspace.EffectiveScopes) != len(policy.WorkspaceScopes) {
		t.Fatalf("unexpected policy.auth.workspace: %+v", doc.Policy.Auth.Workspace)
	}

	cfgPath := filepath.Join(home, "custom.yaml")
	if err := os.WriteFile(cfgPath, []byte("auth:\n  workspace:\n    extra_scopes: [analytics.readonly]\npull:\n  directories: [~/code]\nprivacy:\n  allowed_tokens: [publicname]\nreview:\n  model: gemini-neon-high\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	res2, err := config.LoadInHome(cfgPath, home)
	if err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := config.WriteReport(res2, &out, home, report.ColorNever, true, false); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Source != "file" || doc.Path != cfgPath {
		t.Fatalf("unexpected file doc header: %+v", doc)
	}
	if diff := cmp.Diff([]string{"auth.workspace.extra_scopes", "privacy.allowed_tokens", "pull.directories", "review.model"}, doc.Overrides); diff != "" {
		t.Fatalf("overrides diff:\n%s", diff)
	}
	if diff := cmp.Diff([]string{"analytics.readonly"}, doc.Config.Auth.Workspace.ExtraScopes); diff != "" {
		t.Fatalf("extra_scopes diff:\n%s", diff)
	}
	if doc.Config.Review.Model != "gemini-neon-high" || doc.Config.Review.Effort != "" {
		t.Fatalf("unexpected review override: %+v", doc.Config.Review)
	}
	if len(doc.Policy.Auth.Workspace.EffectiveScopes) != len(policy.WorkspaceScopes)+1 {
		t.Fatalf("expected effective_scopes to include extra scope, got %d", len(doc.Policy.Auth.Workspace.EffectiveScopes))
	}

	out.Reset()
	if err := config.WriteReport(res2, &out, "", report.ColorNever, false, false); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	for _, want := range []string{
		cfgPath,
		"SETTING",
		"SOURCE",
		"POLICY (READ-ONLY)",
		"auth.workspace.extra_scopes",
		"analytics.readonly",
		"~/code",
		"publicname",
		"review.model",
		"gemini-neon-high",
		"none (from model)",
		"file",
		"default",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("text output missing %q:\n%s", want, text)
		}
	}
	// Quiet omits policy catalog in both JSON and text, and columns are ordered SETTING | SOURCE | VALUE.
	sIdx, srcIdx, vIdx := strings.Index(text, "SETTING"), strings.Index(text, "SOURCE"), strings.Index(text, "VALUE")
	if sIdx < 0 || srcIdx <= sIdx || vIdx <= srcIdx {
		t.Fatalf("expected SETTING | SOURCE | VALUE column order:\n%s", text)
	}
	out.Reset()
	if err := config.WriteReport(res2, &out, home, report.ColorNever, true, true); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), `"policy"`) {
		t.Fatalf("quiet JSON must omit policy: %s", out.String())
	}
	out.Reset()
	if err := config.WriteReport(res2, &out, home, report.ColorNever, false, true); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "POLICY (READ-ONLY)") {
		t.Fatalf("quiet text must omit policy table:\n%s", out.String())
	}
}
