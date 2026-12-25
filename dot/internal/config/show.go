package config

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/report"
)

type workspacePolicyView struct {
	BundledScopes   []string `json:"bundled_scopes"`
	EffectiveScopes []string `json:"effective_scopes"`
}

type githubView struct {
	Host         string   `json:"host"`
	Scopes       []string `json:"scopes"`
	RemoveScopes []string `json:"remove_scopes"`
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
	Path      string     `json:"path"`
	Source    string     `json:"source"`
	Overrides []string   `json:"overrides"`
	Config    Config     `json:"config"`
	Policy    policyView `json:"policy"`
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return slices.Clone(in)
}

func buildReport(res LoadResult) reportDoc {
	source := "defaults"
	if res.Exists {
		source = "file"
	}
	cfg := res.Config.Clone()
	cfg.Auth.Login = nonNilStrings(cfg.Auth.Login)
	cfg.Auth.Workspace.ExtraScopes = nonNilStrings(cfg.Auth.Workspace.ExtraScopes)
	cfg.Pull.Directories = nonNilStrings(cfg.Pull.Directories)
	cfg.Trust.GitHubOwners = nonNilStrings(cfg.Trust.GitHubOwners)
	cfg.Trust.AgyProjects = nonNilStrings(cfg.Trust.AgyProjects)
	cfg.Privacy.AllowedTokens = nonNilStrings(cfg.Privacy.AllowedTokens)
	overrides := slices.Sorted(maps.Keys(res.Overrides))
	if overrides == nil {
		overrides = []string{}
	}
	return reportDoc{
		Path:      res.Path,
		Source:    source,
		Overrides: overrides,
		Config:    cfg,
		Policy: policyView{
			Auth: authPolicyView{
				Workspace: workspacePolicyView{
					BundledScopes:   nonNilStrings(WorkspaceScopes),
					EffectiveScopes: cfg.Auth.Workspace.Scopes(),
				},
				GitHub: githubView{
					Host:         GitHubHost,
					Scopes:       nonNilStrings(GitHubScopes),
					RemoveScopes: nonNilStrings(GitHubRemoveScopes),
				},
				GCP: gcpView{
					ADCScopes: nonNilStrings(GCPADCScopes),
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

func formatReviewEffort(effort string) string {
	if effort == "" {
		return "none (from model)"
	}
	return effort
}

// WriteReport prints the effective editable configuration and read-only policy catalogs.
func WriteReport(res LoadResult, w io.Writer, home string, noColor, asJSON bool) error {
	mode := report.ColorAuto
	if noColor {
		mode = report.ColorNever
	}
	return WriteReportWithColor(res, w, home, mode, asJSON)
}

// WriteReportWithColor prints the effective editable configuration and read-only policy catalogs with an explicit color mode.
func WriteReportWithColor(res LoadResult, w io.Writer, home string, colorMode report.ColorMode, asJSON bool) error {
	doc := buildReport(res)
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
		{"source", srcLabel, srcOrigin},
		{"auth.login", strings.Join(doc.Config.Auth.Login, ", "), originLabel(res.Overrides, "auth.login")},
		{"auth.workspace.extra_scopes", formatList(doc.Config.Auth.Workspace.ExtraScopes), originLabel(res.Overrides, "auth.workspace.extra_scopes")},
		{"pull.directories", strings.Join(doc.Config.Pull.Directories, ", "), originLabel(res.Overrides, "pull.directories")},
		{"trust.github_owners", strings.Join(doc.Config.Trust.GitHubOwners, ", "), originLabel(res.Overrides, "trust.github_owners")},
		{"trust.agy_projects", strings.Join(doc.Config.Trust.AgyProjects, ", "), originLabel(res.Overrides, "trust.agy_projects")},
		{"privacy.allowed_tokens", formatList(doc.Config.Privacy.AllowedTokens), originLabel(res.Overrides, "privacy.allowed_tokens")},
		{"review.model", doc.Config.Review.Model, originLabel(res.Overrides, "review.model")},
		{"review.effort", formatReviewEffort(doc.Config.Review.Effort), originLabel(res.Overrides, "review.effort")},
		{"review.timeout", doc.Config.Review.Timeout, originLabel(res.Overrides, "review.timeout")},
	}
	if err := report.WriteTable(w, []string{"SETTING", "VALUE", "SOURCE"}, settingRows, report.TableOptions{
		ColorMode: colorMode,
		CellStyle: func(_, col int, cell string) string {
			switch col {
			case 0:
				return "bold"
			case 2:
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
	if _, err := io.WriteString(w, "\n"); err != nil {
		return err
	}
	wsPolicy := doc.Policy.Auth.Workspace
	ghPolicy := doc.Policy.Auth.GitHub
	policyRows := [][]string{
		{"auth.workspace.scopes", fmt.Sprintf("%d effective (%d bundled, %d extra)", len(wsPolicy.EffectiveScopes), len(wsPolicy.BundledScopes), len(doc.Config.Auth.Workspace.ExtraScopes))},
		{"auth.github.scopes", fmt.Sprintf("%d required, %d removed (%s)", len(ghPolicy.Scopes), len(ghPolicy.RemoveScopes), ghPolicy.Host)},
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
