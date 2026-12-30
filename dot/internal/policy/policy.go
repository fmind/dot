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

func normalizeGetenv(getenv func(string) string) func(string) string {
	if getenv == nil {
		return os.Getenv
	}
	return getenv
}

func customXDGConfigDir(home string, isRealHome bool, getenv func(string) string) string {
	if !isRealHome {
		return ""
	}
	xdgCfg := strings.TrimSpace(getenv("XDG_CONFIG_HOME"))
	if xdgCfg == "" || !filepath.IsAbs(xdgCfg) {
		return ""
	}
	if fsx.EvalReal(xdgCfg) == fsx.EvalReal(filepath.Join(home, ".config")) {
		return ""
	}
	return filepath.Clean(xdgCfg)
}

func resolveGcloudConfigDir(home string, getenv func(string) string) string {
	raw := strings.TrimSpace(getenv("CLOUDSDK_CONFIG"))
	if raw == "" {
		return ""
	}
	cleaned := filepath.Clean(fsx.ExpandPath(raw, home))
	defGcloudDir := filepath.Clean(filepath.Join(home, ".config", "gcloud"))
	if fsx.EvalReal(cleaned) == fsx.EvalReal(defGcloudDir) {
		return ""
	}
	return cleaned
}

func customXDGCacheDir(home string, isRealHome bool, getenv func(string) string) string {
	if !isRealHome {
		return ""
	}
	xdgCache := strings.TrimSpace(getenv("XDG_CACHE_HOME"))
	if xdgCache == "" || !filepath.IsAbs(xdgCache) {
		return ""
	}
	if fsx.EvalReal(xdgCache) == fsx.EvalReal(filepath.Join(home, ".cache")) {
		return ""
	}
	return filepath.Clean(xdgCache)
}

func customGcloudConfigDir(home string, isRealHome bool, getenv func(string) string) string {
	if !isRealHome {
		return ""
	}
	return resolveGcloudConfigDir(home, getenv)
}

func collectExtraGWSRules(home string, isRealHome bool, xdgCfg string, getenv func(string) string) []string {
	dirs := discoverGWSDirs(home, isRealHome, xdgCfg, getenv)
	extra := make([]string, 0, len(dirs)+1)
	for _, d := range dirs {
		extra = append(extra, "read_file("+d.Path+")")
	}
	if isRealHome {
		if credsEnv := strings.TrimSpace(getenv("GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE")); credsEnv != "" {
			extra = append(extra, "read_file("+fsx.ExpandPath(credsEnv, home)+")")
		}
	}
	slices.Sort(extra)
	return extra
}

func resolveDenyHome(home string, getenv func(string) string) (effectiveHome string, isRealHome bool) {
	effectiveHome = home
	if effectiveHome == "" {
		if getenv != nil {
			effectiveHome = getenv("HOME")
		} else if realHome, err := os.UserHomeDir(); err == nil && realHome != "" {
			effectiveHome = realHome
		}
	}
	return effectiveHome, fsx.IsRealHomeWith(effectiveHome, getenv)
}

func appendDenyVariants(p, effectiveHome, xdgCfg, xdgCache, gcloudCfg, ghCfg, extraSonar string, extraGWS, extraSigning []string, add func(string)) {
	target := p
	if strings.HasPrefix(p, "~/") || p == "~" {
		target = fsx.ExpandPath(p, effectiveHome)
	}
	add("read_file(" + target + ")")
	if xdgCfg != "" {
		if rel, ok := strings.CutPrefix(p, "~/.config/"); ok {
			add("read_file(" + filepath.Join(xdgCfg, rel) + ")")
		}
	}
	if xdgCache != "" {
		if rel, ok := strings.CutPrefix(p, "~/.cache/"); ok {
			add("read_file(" + filepath.Join(xdgCache, rel) + ")")
		}
	}
	if gcloudCfg != "" {
		if rel, ok := strings.CutPrefix(p, "~/.config/gcloud/"); ok {
			add("read_file(" + filepath.Join(gcloudCfg, rel) + ")")
		}
	}
	if ghCfg != "" && p == "~/.config/gh/hosts.yml" {
		add("read_file(" + filepath.Join(ghCfg, "hosts.yml") + ")")
	}
	if p == "~/.config/gws" {
		for _, g := range extraGWS {
			add(g)
		}
	}
	if p == "~/.ssh/id_ed25519_signing" {
		for _, k := range extraSigning {
			add(k)
		}
	}
	if p == "~/.sonar/sonarqube-cli/tokens.json" && extraSonar != "" {
		add(extraSonar)
	}
}

// ExpandAntigravityDenyRules formats AntigravityDenyPaths as read_file(...) deny rules,
// expanding leading ~/ paths against home and including tenant ~/.config/gws-* directories
// (plus env-configured XDG/GCloud/GH/GWS/SonarQube paths via getenv when home matches the real user home).
func ExpandAntigravityDenyRules(home string, getenv func(string) string) []string {
	lookup := normalizeGetenv(getenv)
	effectiveHome, isRealHome := resolveDenyHome(home, getenv)
	xdgCfg := customXDGConfigDir(effectiveHome, isRealHome, lookup)
	xdgCache := customXDGCacheDir(effectiveHome, isRealHome, lookup)
	gcloudCfg := customGcloudConfigDir(effectiveHome, isRealHome, lookup)
	ghCfg := ""
	if isRealHome {
		if raw := strings.TrimSpace(lookup("GH_CONFIG_DIR")); raw != "" {
			ghCfg = filepath.Clean(fsx.ExpandPath(raw, effectiveHome))
		}
	}
	extraGWS := collectExtraGWSRules(effectiveHome, isRealHome, xdgCfg, lookup)
	extraSigningTargets := discoverExtraSigningKeys(effectiveHome)
	extraSigning := make([]string, 0, len(extraSigningTargets))
	for _, k := range extraSigningTargets {
		extraSigning = append(extraSigning, "read_file("+k.Path+")")
	}
	extraSonar := ""
	if isRealHome {
		if sonarEnv := strings.TrimSpace(lookup("SONARQUBE_CLI_KEYCHAIN_FILE")); sonarEnv != "" {
			extraSonar = "read_file(" + fsx.ExpandPath(sonarEnv, effectiveHome) + ")"
		}
	}
	rules := make([]string, 0, len(AntigravityDenyPaths)+len(extraGWS)+len(extraSigning)+6)
	seen := make(map[string]struct{}, len(AntigravityDenyPaths)+len(extraGWS)+len(extraSigning)+6)
	add := func(rule string) {
		if _, dup := seen[rule]; dup {
			return
		}
		seen[rule] = struct{}{}
		rules = append(rules, rule)
	}
	for _, p := range AntigravityDenyPaths {
		appendDenyVariants(p, effectiveHome, xdgCfg, xdgCache, gcloudCfg, ghCfg, extraSonar, extraGWS, extraSigning, add)
	}
	if isRealHome {
		for _, envKey := range []string{"FNOX_AGE_KEY_FILE", "GOOGLE_APPLICATION_CREDENTIALS", "CLOUDSDK_AUTH_CREDENTIAL_FILE_OVERRIDE"} {
			if raw := strings.TrimSpace(lookup(envKey)); raw != "" {
				add("read_file(" + fsx.ExpandPath(raw, effectiveHome) + ")")
			}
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
	"fnox",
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
