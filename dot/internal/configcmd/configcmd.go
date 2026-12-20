package configcmd

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/policy"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/state"
)

// Schema is the versioned JSON schema identifier for `dot config --json`.
const Schema = "dot.config/v1"

// Options controls `dot config` output formatting.
type Options struct {
	AsJSON bool
}

type workspaceView struct {
	ExtraScopes []string `json:"extra_scopes"`
	Scopes      []string `json:"scopes"`
}

type githubView struct {
	Host         string   `json:"host"`
	Scopes       []string `json:"scopes"`
	RemoveScopes []string `json:"remove_scopes"`
}

type gcpView struct {
	ADCScopes []string `json:"adc_scopes"`
}

type authView struct {
	Login     []string      `json:"login"`
	Workspace workspaceView `json:"workspace"`
	GitHub    githubView    `json:"github"`
	GCP       gcpView       `json:"gcp"`
}

type configView struct {
	SchemaVersion int                  `json:"schema_version"`
	Auth          authView             `json:"auth"`
	Pull          config.PullConfig    `json:"pull"`
	Trust         config.TrustConfig   `json:"trust"`
	Privacy       config.PrivacyConfig `json:"privacy"`
}

type reportDoc struct {
	Schema string     `json:"schema"`
	Path   string     `json:"path"`
	Source string     `json:"source"`
	Config configView `json:"config"`
}

func buildReport(res config.LoadResult) reportDoc {
	source := "defaults"
	if res.Exists {
		source = "file"
	}
	cfg := res.Config
	extra := cfg.Auth.Workspace.ExtraScopes
	if extra == nil {
		extra = []string{}
	}
	tokens := cfg.Privacy.AllowedTokens
	if tokens == nil {
		tokens = []string{}
	}
	return reportDoc{
		Schema: Schema,
		Path:   res.Path,
		Source: source,
		Config: configView{
			SchemaVersion: cfg.SchemaVersion,
			Auth: authView{
				Login: cfg.Auth.Login,
				Workspace: workspaceView{
					ExtraScopes: extra,
					Scopes:      cfg.Auth.Workspace.Scopes(),
				},
				GitHub: githubView{
					Host:         "github.com",
					Scopes:       policy.GitHubScopes,
					RemoveScopes: policy.GitHubRemoveScopes,
				},
				GCP: gcpView{
					ADCScopes: policy.GCPADCScopes,
				},
			},
			Pull:    cfg.Pull,
			Trust:   cfg.Trust,
			Privacy: config.PrivacyConfig{AllowedTokens: tokens},
		},
	}
}

// Run prints the effective merged configuration in read-only mode.
func Run(s *state.State, opts Options) error {
	res, err := s.LoadResult()
	if err != nil {
		return err
	}
	doc := buildReport(res)
	if opts.AsJSON {
		return report.WriteJSON(s.Stdout, doc)
	}
	srcLabel := "built-in defaults"
	if res.Exists {
		srcLabel = report.DisplayPath(res.Path)
	}
	rows := [][]string{
		{"source", srcLabel},
		{"schema_version", strconv.Itoa(doc.Config.SchemaVersion)},
		{"auth.login", strings.Join(doc.Config.Auth.Login, ", ")},
		{"auth.workspace.scopes", fmt.Sprintf("%d (%d extra)", len(doc.Config.Auth.Workspace.Scopes), len(doc.Config.Auth.Workspace.ExtraScopes))},
		{"auth.github.scopes", fmt.Sprintf("%d required, %d removed", len(doc.Config.Auth.GitHub.Scopes), len(doc.Config.Auth.GitHub.RemoveScopes))},
		{"auth.gcp.adc_scopes", fmt.Sprintf("%d configured", len(doc.Config.Auth.GCP.ADCScopes))},
		{"pull.directories", strings.Join(doc.Config.Pull.Directories, ", ")},
		{"trust.github_owners", strings.Join(doc.Config.Trust.GitHubOwners, ", ")},
		{"trust.agy_projects", strings.Join(doc.Config.Trust.AgyProjects, ", ")},
		{"privacy.allowed_tokens", formatTokens(doc.Config.Privacy.AllowedTokens)},
	}
	return report.WriteTable(s.Stdout, []string{"SETTING", "VALUE"}, rows, report.TableOptions{
		NoColor: s.NoColor,
		CellStyle: func(_, col int, _ string) string {
			if col == 0 {
				return "bold"
			}
			return ""
		},
	})
}

func formatTokens(tokens []string) string {
	if len(tokens) == 0 {
		return "none"
	}
	return fmt.Sprintf("%d (%s)", len(tokens), strings.Join(tokens, ", "))
}
