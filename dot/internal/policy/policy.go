// Package policy defines workstation authentication scopes, deny-path floors, and doctor tool catalogs.
package policy

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/fsx"
)

const gwsAuth = "https://www.googleapis.com/auth/"

// GitHubHost is the default GitHub hostname managed by `dot login github`.
const GitHubHost = "github.com"

// GitHubScopes lists the required GitHub CLI OAuth scopes.
var GitHubScopes = []string{
	"gist",
	"notifications",
	"project",
	"read:audit_log",
	"read:discussion",
	"read:enterprise",
	"read:gpg_key",
	"read:org",
	"read:packages",
	"read:public_key",
	"read:ssh_signing_key",
	"read:user",
	"repo",
	"user:email",
	"workflow",
}

// GitHubRemoveScopes lists GitHub scopes reconciled away on default login.
var GitHubRemoveScopes = []string{
	"admin:enterprise",
	"admin:gpg_key",
	"admin:org",
	"admin:org_hook",
	"admin:public_key",
	"admin:ssh_signing_key",
	"codespace",
	"delete:packages",
	"delete_repo",
	"manage_billing:enterprise",
	"manage_runners:enterprise",
	"write:gpg_key",
	"write:org",
	"write:packages",
	"write:public_key",
	"write:ssh_signing_key",
}

// GitHubForbiddenScopes lists GitHub scopes blocked by security policy.
var GitHubForbiddenScopes = map[string]struct{}{
	"admin:enterprise":          {},
	"manage_billing:enterprise": {},
	"manage_runners:enterprise": {},
}

// GitHubImpliedScopes maps a GitHub OAuth scope to the scopes it implicitly grants.
var GitHubImpliedScopes = map[string][]string{
	"repo": {
		"repo:status",
		"repo_deployment",
		"public_repo",
		"repo:invite",
		"security_events",
		"admin:repo_hook",
		"write:repo_hook",
		"read:repo_hook",
	},
	"public_repo":           {"admin:repo_hook", "write:repo_hook", "read:repo_hook"},
	"admin:repo_hook":       {"write:repo_hook", "read:repo_hook"},
	"write:repo_hook":       {"read:repo_hook"},
	"admin:org":             {"write:org", "read:org"},
	"write:org":             {"read:org"},
	"admin:public_key":      {"write:public_key", "read:public_key"},
	"write:public_key":      {"read:public_key"},
	"admin:gpg_key":         {"write:gpg_key", "read:gpg_key"},
	"write:gpg_key":         {"read:gpg_key"},
	"admin:ssh_signing_key": {"write:ssh_signing_key", "read:ssh_signing_key"},
	"write:ssh_signing_key": {"read:ssh_signing_key"},
	"user":                  {"read:user", "user:email", "user:follow"},
	"project":               {"read:project"},
	"write:packages":        {"read:packages"},
	"write:discussion":      {"read:discussion"},
	"admin:enterprise":      {"manage_runners:enterprise", "manage_billing:enterprise", "read:enterprise"},
}

var workspaceScopeSuffixes = []string{
	"userinfo.email",
	"userinfo.profile",
	"calendar",
	"chat.customemojis",
	"chat.memberships",
	"chat.memberships.app",
	"chat.messages",
	"chat.messages.reactions",
	"chat.spaces",
	"chat.spaces.create",
	"chat.users.readstate",
	"chat.users.spacesettings",
	"cloudsupport",
	"contacts",
	"contacts.other.readonly",
	"directory.readonly",
	"documents",
	"drive",
	"drive.activity.readonly",
	"forms.body",
	"forms.responses.readonly",
	"gmail.modify",
	"gmail.settings.basic",
	"meetings.conference.media.readonly",
	"meetings.space.created",
	"meetings.space.readonly",
	"meetings.space.settings",
	"presentations",
	"pubsub",
	"script.deployments",
	"script.processes",
	"script.projects",
	"spreadsheets",
	"tasks",
}

// WorkspaceScopes holds the bundled Google Workspace OAuth scopes.
var WorkspaceScopes = buildPrefixedScopes(workspaceScopeSuffixes)

// WorkspaceForbiddenScopes lists overly broad or incompatible Workspace scopes.
var WorkspaceForbiddenScopes = map[string]struct{}{
	"https://mail.google.com/":                               {},
	"https://www.googleapis.com/auth/cloud-platform":         {},
	"https://www.googleapis.com/auth/gmail.settings.sharing": {},
}

var gcpADCScopeSuffixes = []string{
	"userinfo.email",
	"cloud-platform",
	"sqlservice.login",
	"bigquery.readonly",
	"logging.read",
	"cloud-platform.read-only",
}

// GCPADCScopes holds the bundled GCP Application Default Credentials scopes.
var GCPADCScopes = buildPrefixedScopes(gcpADCScopeSuffixes)

// GCPLoginMarkers identifies gcloud stderr text indicating missing or expired credentials.
var GCPLoginMarkers = []string{
	"invalid scopes value",
	"invalid_grant",
	"expired or revoked",
	"reauthenticat",
	"to obtain new credentials",
	"gcloud auth login",
	"gcloud auth application-default login",
	"not currently have an active account",
	"no credentialed accounts",
	"default credentials were not found",
	"could not automatically determine credentials",
	"credentials not found",
}

// AntigravityDenyPaths lists the canonical pure-secret deny floor shared across
// Antigravity settings, Remote Control, and headless `dot review`.
// Mixed config/metadata files stay readable; directory entries are narrowed to
// known pure-secret files or private-key directories.
var AntigravityDenyPaths = []string{
	"~/.aws/credentials",
	"~/.cache/huggingface/stored_tokens",
	"~/.cache/huggingface/token",
	"~/.config/antigravity/plugin-secrets.json",
	"~/.config/bf/credentials",
	"~/.config/chezmoi/key.txt",
	"~/.config/configstore/firebase-tools.json",
	"~/.config/dot/secrets",
	"~/.config/gcloud/access_tokens.db",
	"~/.config/gcloud/application_default_credentials.json",
	"~/.config/gcloud/credentials.db",
	"~/.config/gws",
	"~/.gemini/antigravity-cli/antigravity-oauth-token",
	"~/.gemini/antigravity/mcp_oauth_tokens.json",
	"~/.gemini/oauth_creds.json",
	"~/.git-credentials",
	"~/.gnupg/private-keys-v1.d",
	"~/.netrc",
	"~/.pgpass",
	"~/.pi/agent/auth.json",
	"~/.pi/agent/mcp-auth.json",
	"~/.private.fish",
	"~/.sonar/sonarqube-cli/tokens.json",
	"~/.ssh/id_ecdsa",
	"~/.ssh/id_ed25519",
	"~/.ssh/id_ed25519_signing",
	"~/.ssh/id_rsa",
	"~/.terraform.d/credentials.tfrc.json",
	"~/.vault-token",
	".env",
	".env.local",
	".env.production",
	".env.production.local",
}

func customXDGConfigDir(home string, isRealHome bool) string {
	if !isRealHome {
		return ""
	}
	xdgCfg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME"))
	if xdgCfg == "" || !filepath.IsAbs(xdgCfg) {
		return ""
	}
	if fsx.EvalReal(xdgCfg) == fsx.EvalReal(filepath.Join(home, ".config")) {
		return ""
	}
	return filepath.Clean(xdgCfg)
}

func collectExtraGWSRules(home string, isRealHome bool, xdgCfg string) []string {
	var extra []string
	if home == "" {
		return extra
	}
	cfgDir := filepath.Join(home, ".config")
	scanDir := func(dir string) {
		if entries, err := os.ReadDir(dir); err == nil {
			for _, e := range entries {
				if e.Name() == "gws" || strings.HasPrefix(e.Name(), "gws-") {
					extra = append(extra, "read_file("+filepath.Join(dir, e.Name())+")")
				}
			}
		}
	}
	scanDir(cfgDir)
	if xdgCfg != "" {
		scanDir(xdgCfg)
	}
	if isRealHome {
		if gwsEnv := strings.TrimSpace(os.Getenv("GOOGLE_WORKSPACE_CLI_CONFIG_DIR")); gwsEnv != "" {
			extra = append(extra, "read_file("+fsx.ExpandPath(gwsEnv, home)+")")
		}
		if credsEnv := strings.TrimSpace(os.Getenv("GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE")); credsEnv != "" {
			extra = append(extra, "read_file("+fsx.ExpandPath(credsEnv, home)+")")
		}
	}
	slices.Sort(extra)
	return extra
}

func resolveDenyHome(home string) (effectiveHome string, isRealHome bool) {
	realHome, err := os.UserHomeDir()
	effectiveHome = home
	if effectiveHome == "" && err == nil && realHome != "" {
		effectiveHome = realHome
	}
	isRealHome = err == nil && effectiveHome != "" && realHome != "" && fsx.EvalReal(effectiveHome) == fsx.EvalReal(realHome)
	return effectiveHome, isRealHome
}

// ExpandAntigravityDenyRules formats AntigravityDenyPaths as read_file(...) deny rules,
// expanding leading ~/ paths against home and including tenant ~/.config/gws-* directories
// (plus host env-configured XDG/GWS/SonarQube paths when home matches the current user's home).
func ExpandAntigravityDenyRules(home string) []string {
	effectiveHome, isRealHome := resolveDenyHome(home)
	xdgCfg := customXDGConfigDir(effectiveHome, isRealHome)
	extraGWS := collectExtraGWSRules(effectiveHome, isRealHome, xdgCfg)
	extraSonar := ""
	if isRealHome {
		if sonarEnv := strings.TrimSpace(os.Getenv("SONARQUBE_CLI_KEYCHAIN_FILE")); sonarEnv != "" {
			extraSonar = "read_file(" + fsx.ExpandPath(sonarEnv, effectiveHome) + ")"
		}
	}
	rules := make([]string, 0, len(AntigravityDenyPaths)+len(extraGWS)+1)
	seen := make(map[string]struct{}, len(AntigravityDenyPaths)+len(extraGWS)+1)
	add := func(rule string) {
		if _, dup := seen[rule]; dup {
			return
		}
		seen[rule] = struct{}{}
		rules = append(rules, rule)
	}
	for _, p := range AntigravityDenyPaths {
		target := p
		if p == "~" || len(p) >= 2 && p[:2] == "~/" {
			target = fsx.ExpandPath(p, effectiveHome)
		}
		add("read_file(" + target + ")")
		if xdgCfg != "" {
			if rel, ok := strings.CutPrefix(p, "~/.config/"); ok {
				add("read_file(" + filepath.Join(xdgCfg, rel) + ")")
			}
		}
		if p == "~/.config/gws" {
			for _, g := range extraGWS {
				add(g)
			}
		}
		if p == "~/.sonar/sonarqube-cli/tokens.json" && extraSonar != "" {
			add(extraSonar)
		}
	}
	return rules
}

// DoctorTools lists the core workstation, agent, quality, data, and first-party CLIs probed by `dot doctor`.
// Optional/domain cloud CLIs (acli, databricks, genie, hf) stay out of base workstation health probes.
var DoctorTools = []string{
	"agy",
	"ast-grep",
	"betterleaks",
	"bf",
	"chezmoi",
	"copilot",
	"dprint",
	"duckdb",
	"file",
	"fmind",
	"gcloud",
	"gh",
	"git",
	"go",
	"golangci-lint",
	"gws",
	"mise",
	"nvim",
	"pi",
	"python",
	"ruff",
	"supagents",
	"tree-sitter",
	"trivy",
	"ty",
	"typst",
	"uv",
	"vale",
	"witr",
}

func buildPrefixedScopes(suffixes []string) []string {
	out := make([]string, 0, len(suffixes)+1)
	out = append(out, "openid")
	for _, s := range suffixes {
		out = append(out, gwsAuth+s)
	}
	return out
}
