package config

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/policy"
	"github.com/fmind/dot/dot/internal/report"
)

type workspacePolicyView struct {
	BundledScopes   []string `json:"bundled_scopes"`
	EffectiveScopes []string `json:"effective_scopes"`
}

type githubView struct {
	Host            string   `json:"host"`
	Scopes          []string `json:"scopes"`
	ForbiddenScopes []string `json:"forbidden_scopes"`
}

type gcpView struct {
	ADCScopes []string `json:"adc_scopes"`
}

type authPolicyView struct {
	Workspace workspacePolicyView `json:"workspace"`
	GitHub    githubView          `json:"github"`
	GCP       gcpView             `json:"gcp"`
}

type policyView struct {
	Auth authPolicyView `json:"auth"`
}

type reportDoc struct {
	Path      string      `json:"path"`
	Source    string      `json:"source"`
	Overrides []string    `json:"overrides"`
	Config    Config      `json:"config"`
	Policy    *policyView `json:"policy,omitempty"`
}

func buildReport(res LoadResult) reportDoc {
	source := "defaults"
	if res.Exists {
		source = "file"
	}
	cfg := res.Config.Clone()
	overrides := slices.Sorted(maps.Keys(res.Overrides))
	return reportDoc{
		Path:      res.Path,
		Source:    source,
		Overrides: overrides,
		Config:    cfg,
		Policy: &policyView{
			Auth: authPolicyView{
				Workspace: workspacePolicyView{
					BundledScopes:   slices.Clone(policy.WorkspaceScopes),
					EffectiveScopes: cfg.Auth.Workspace.Scopes(),
				},
				GitHub: githubView{
					Host:            policy.GitHubHost,
					Scopes:          slices.Clone(policy.GitHubScopes),
					ForbiddenScopes: slices.Sorted(maps.Keys(policy.GitHubForbiddenScopes)),
				},
				GCP: gcpView{
					ADCScopes: slices.Clone(policy.GCPADCScopes),
				},
			},
		},
	}
}

func originLabel(overrides map[string]bool, key string) string {
	if overrides[key] {
		return "file"
	}
	return "default"
}

func formatReviewModel(model string) string {
	if model == "" {
		return "harness default"
	}
	return model
}

func formatReviewEffort(model, effort string) string {
	if effort != "" {
		return effort
	}
	if model != "" && HasModelEffortSuffix(model) {
		return "none (from model)"
	}
	return "harness default"
}

// WriteReport prints the effective editable configuration and read-only policy catalogs with an explicit color mode.
func WriteReport(res LoadResult, w io.Writer, home string, colorMode report.ColorMode, asJSON, quiet bool) error {
	doc := buildReport(res)
	if quiet {
		doc.Policy = nil
	}
	if asJSON {
		return report.WriteJSON(w, doc)
	}
	srcLabel := "built-in defaults"
	srcOrigin := "default"
	if res.Exists {
		srcLabel = report.DisplayPathInHome(res.Path, home)
		srcOrigin = "file"
	}
	settingRows := [][]string{
		{"source", srcOrigin, srcLabel},
		{"auth.login", originLabel(res.Overrides, "auth.login"), strings.Join(doc.Config.Auth.Login, ", ")},
		{"auth.workspace.extra_scopes", originLabel(res.Overrides, "auth.workspace.extra_scopes"), formatList(doc.Config.Auth.Workspace.ExtraScopes)},
		{"pull.directories", originLabel(res.Overrides, "pull.directories"), strings.Join(doc.Config.Pull.Directories, ", ")},
		{"trust.github_owners", originLabel(res.Overrides, "trust.github_owners"), strings.Join(doc.Config.Trust.GitHubOwners, ", ")},
		{"trust.agy_projects", originLabel(res.Overrides, "trust.agy_projects"), strings.Join(doc.Config.Trust.AgyProjects, ", ")},
		{"privacy.allowed_tokens", originLabel(res.Overrides, "privacy.allowed_tokens"), formatList(doc.Config.Privacy.AllowedTokens)},
		{"privacy.deny_tokens", originLabel(res.Overrides, "privacy.deny_tokens"), formatList(doc.Config.Privacy.DenyTokens)},
		{"privacy.allowed_email_domains", originLabel(res.Overrides, "privacy.allowed_email_domains"), formatList(doc.Config.Privacy.AllowedEmailDomains)},
		{"review.harness", originLabel(res.Overrides, "review.harness"), doc.Config.Review.Harness},
		{"review.model", originLabel(res.Overrides, "review.model"), formatReviewModel(doc.Config.Review.Model)},
		{"review.effort", originLabel(res.Overrides, "review.effort"), formatReviewEffort(doc.Config.Review.Model, doc.Config.Review.Effort)},
		{"review.timeout", originLabel(res.Overrides, "review.timeout"), doc.Config.Review.Timeout},
	}
	if err := report.WriteTable(w, []string{"SETTING", "SOURCE", "VALUE"}, settingRows, report.TableOptions{
		ColorMode: colorMode,
		CellStyle: func(_, col int, cell string) string {
			switch col {
			case 0:
				return "bold"
			case 1:
				if cell == "file" {
					return "accent"
				}
				return "dim"
			default:
				return ""
			}
		},
	}); err != nil {
		return err
	}
	if quiet || doc.Policy == nil {
		return nil
	}
	if _, err := io.WriteString(w, "\n"); err != nil {
		return err
	}
	wsPolicy := doc.Policy.Auth.Workspace
	ghPolicy := doc.Policy.Auth.GitHub
	policyRows := [][]string{
		{"auth.workspace.scopes", fmt.Sprintf("%d effective (%d bundled, %d extra)", len(wsPolicy.EffectiveScopes), len(wsPolicy.BundledScopes), len(doc.Config.Auth.Workspace.ExtraScopes))},
		{"auth.github.scopes", fmt.Sprintf("%d required, %d forbidden (%s)", len(ghPolicy.Scopes), len(ghPolicy.ForbiddenScopes), ghPolicy.Host)},
		{"auth.gcp.adc_scopes", fmt.Sprintf("%d configured", len(doc.Policy.Auth.GCP.ADCScopes))},
	}
	return report.WriteTable(w, []string{"POLICY (READ-ONLY)", "VALUE"}, policyRows, report.TableOptions{
		ColorMode: colorMode,
		CellStyle: func(_, col int, _ string) string {
			if col == 0 {
				return "bold"
			}
			return "dim"
		},
	})
}

func formatList(items []string) string {
	if len(items) == 0 {
		return "none"
	}
	return fmt.Sprintf("%d (%s)", len(items), strings.Join(items, ", "))
}
