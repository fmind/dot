package policy

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/fsx"
)

// SecretKind distinguishes single secret files from secret directories.
type SecretKind int

const (
	// SecretFile represents a regular credential or key file (expected mode 0600).
	SecretFile SecretKind = iota
	// SecretDir represents a directory containing credentials or private keys (expected mode 0700).
	SecretDir
)

// SecretSpec describes one workstation secret path shared by agent deny policy and `dot doctor`.
type SecretSpec struct {
	Path        string
	Kind        SecretKind
	DenyAgent   bool
	DoctorCheck bool
	NoRecurse   bool
	MatchFile   string
}

// DoctorSecretTarget describes one resolved file or directory path for `dot doctor` permission checks.
type DoctorSecretTarget struct {
	Label     string
	Path      string
	Recurse   bool
	MatchFile string
}

var dotenvDenyPaths = []string{
	".env",
	".env.local",
	".env.production",
	".env.production.local",
}

// WorkstationSecrets is the canonical catalog of pure-secret and mixed-config credential paths.
// Mixed config/metadata files keep DenyAgent false so agents stay usable while `dot doctor` still checks permissions.
var WorkstationSecrets = []SecretSpec{
	{Path: "~/.aws/credentials", Kind: SecretFile, DenyAgent: true, DoctorCheck: true},
	{Path: "~/.cache/huggingface/stored_tokens", Kind: SecretFile, DenyAgent: true, DoctorCheck: true},
	{Path: "~/.cache/huggingface/token", Kind: SecretFile, DenyAgent: true, DoctorCheck: true},
	{Path: "~/.config/antigravity/plugin-secrets.json", Kind: SecretFile, DenyAgent: true, DoctorCheck: true},
	{Path: "~/.config/bf/credentials", Kind: SecretDir, DenyAgent: true, DoctorCheck: true},
	{Path: "~/.config/chezmoi/key.txt", Kind: SecretFile, DenyAgent: true, DoctorCheck: true},
	{Path: "~/.config/configstore/firebase-tools.json", Kind: SecretFile, DenyAgent: true, DoctorCheck: true},
	{Path: "~/.config/dot/secrets", Kind: SecretDir, DenyAgent: true, DoctorCheck: true, NoRecurse: true},
	{Path: "~/.config/gcloud/access_tokens.db", Kind: SecretFile, DenyAgent: true, DoctorCheck: true},
	{Path: "~/.config/gcloud/application_default_credentials.json", Kind: SecretFile, DenyAgent: true, DoctorCheck: true},
	{Path: "~/.config/gcloud/credentials.db", Kind: SecretFile, DenyAgent: true, DoctorCheck: true},
	{Path: "~/.config/gcloud/legacy_credentials", Kind: SecretDir, DenyAgent: true, DoctorCheck: true},
	{Path: "~/.config/gh/hosts.yml", Kind: SecretFile, DenyAgent: false, DoctorCheck: true},
	{Path: "~/.config/gws", Kind: SecretDir, DenyAgent: true},
	{Path: "~/.config/pup", Kind: SecretDir, DenyAgent: false, DoctorCheck: true},
	{Path: "~/.databrickscfg", Kind: SecretFile, DenyAgent: false, DoctorCheck: true},
	{Path: "~/.docker/config.json", Kind: SecretFile, DenyAgent: false, DoctorCheck: true},
	{Path: "~/.gemini/antigravity-cli/antigravity-oauth-token", Kind: SecretFile, DenyAgent: true, DoctorCheck: true},
	{Path: "~/.gemini/antigravity/mcp_oauth_tokens.json", Kind: SecretFile, DenyAgent: true, DoctorCheck: true},
	{Path: "~/.gemini/oauth_creds.json", Kind: SecretFile, DenyAgent: true, DoctorCheck: true},
	{Path: "~/.git-credentials", Kind: SecretFile, DenyAgent: true, DoctorCheck: true},
	{Path: "~/.gnupg/private-keys-v1.d", Kind: SecretDir, DenyAgent: true, DoctorCheck: true, NoRecurse: true},
	{Path: "~/.kube/config", Kind: SecretFile, DenyAgent: false, DoctorCheck: true},
	{Path: "~/.my.cnf", Kind: SecretFile, DenyAgent: false, DoctorCheck: true},
	{Path: "~/.netrc", Kind: SecretFile, DenyAgent: true, DoctorCheck: true},
	{Path: "~/.npmrc", Kind: SecretFile, DenyAgent: false, DoctorCheck: true},
	{Path: "~/.pgpass", Kind: SecretFile, DenyAgent: true, DoctorCheck: true},
	{Path: "~/.pi/agent/auth.json", Kind: SecretFile, DenyAgent: true, DoctorCheck: true},
	{Path: "~/.pi/agent/mcp-auth.json", Kind: SecretFile, DenyAgent: true, DoctorCheck: true},
	{Path: "~/.private.fish", Kind: SecretFile, DenyAgent: true, DoctorCheck: true},
	{Path: "~/.pypirc", Kind: SecretFile, DenyAgent: false, DoctorCheck: true},
	{Path: "~/.sonar/sonarqube-cli", Kind: SecretDir, DenyAgent: false, DoctorCheck: true, NoRecurse: true, MatchFile: "tokens.json"},
	{Path: "~/.sonar/sonarqube-cli/tokens.json", Kind: SecretFile, DenyAgent: true, DoctorCheck: false},
	{Path: "~/.ssh/id_ecdsa", Kind: SecretFile, DenyAgent: true, DoctorCheck: true},
	{Path: "~/.ssh/id_ed25519", Kind: SecretFile, DenyAgent: true, DoctorCheck: true},
	{Path: "~/.ssh/id_ed25519_signing", Kind: SecretFile, DenyAgent: true, DoctorCheck: false},
	{Path: "~/.ssh/id_rsa", Kind: SecretFile, DenyAgent: true, DoctorCheck: true},
	{Path: "~/.terraform.d/credentials.tfrc.json", Kind: SecretFile, DenyAgent: true, DoctorCheck: true},
	{Path: "~/.vault-token", Kind: SecretFile, DenyAgent: true, DoctorCheck: true},
}

// AntigravityDenyPaths lists the canonical pure-secret deny floor shared across
// Antigravity settings, Remote Control, and headless `dot review`.
var AntigravityDenyPaths = buildAntigravityDenyPaths()

func buildAntigravityDenyPaths() []string {
	out := make([]string, 0, len(WorkstationSecrets)+len(dotenvDenyPaths))
	for _, spec := range WorkstationSecrets {
		if spec.DenyAgent {
			out = append(out, spec.Path)
		}
	}
	return append(out, dotenvDenyPaths...)
}

func discoverGWSDirs(home string, includeGWSEnv bool, xdgCfg string) []DoctorSecretTarget {
	var out []DoctorSecretTarget
	if home == "" {
		return out
	}
	seen := make(map[string]struct{})
	add := func(label, full string) {
		clean := filepath.Clean(full)
		if _, dup := seen[clean]; dup {
			return
		}
		seen[clean] = struct{}{}
		out = append(out, DoctorSecretTarget{Label: label, Path: clean})
	}
	scanDir := func(dir string, defaultHome bool) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if e.Name() == "gws" || strings.HasPrefix(e.Name(), "gws-") {
				label := ""
				if defaultHome {
					label = "~/.config/" + e.Name()
				}
				add(label, filepath.Join(dir, e.Name()))
			}
		}
	}
	scanDir(filepath.Join(home, ".config"), true)
	if xdgCfg != "" {
		scanDir(xdgCfg, false)
	}
	if includeGWSEnv {
		if gwsEnv := strings.TrimSpace(os.Getenv("GOOGLE_WORKSPACE_CLI_CONFIG_DIR")); gwsEnv != "" {
			add("", fsx.ExpandPath(gwsEnv, home))
		}
	}
	slices.SortFunc(out, func(a, b DoctorSecretTarget) int {
		return strings.Compare(a.Path, b.Path)
	})
	return out
}

// ResolveDoctorGWSDirs returns deduplicated Google Workspace config directories to audit in `dot doctor`,
// expanding GOOGLE_WORKSPACE_CLI_CONFIG_DIR against home and honoring XDG_CONFIG_HOME when home matches the real user home.
func ResolveDoctorGWSDirs(home string) []DoctorSecretTarget {
	effectiveHome, isRealHome := resolveDenyHome(home)
	xdgCfg := customXDGConfigDir(effectiveHome, isRealHome)
	return discoverGWSDirs(effectiveHome, true, xdgCfg)
}

func discoverExtraSigningKeys(home string) []DoctorSecretTarget {
	if home == "" {
		return nil
	}
	sshDir := fsx.ExpandPath("~/.ssh", home)
	entries, err := os.ReadDir(sshDir)
	if err != nil {
		return nil
	}
	var out []DoctorSecretTarget
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, "id_ed25519_signing_") && !strings.HasSuffix(name, ".pub") {
			out = append(out, DoctorSecretTarget{
				Label: "~/.ssh/" + name,
				Path:  filepath.Clean(filepath.Join(sshDir, name)),
			})
		}
	}
	slices.SortFunc(out, func(a, b DoctorSecretTarget) int {
		return strings.Compare(a.Path, b.Path)
	})
	return out
}

// ResolveDoctorSigningKeys returns the primary SSH signing key followed by sorted ~/.ssh/id_ed25519_signing_* private keys.
func ResolveDoctorSigningKeys(home string) []DoctorSecretTarget {
	effectiveHome, _ := resolveDenyHome(home)
	extra := discoverExtraSigningKeys(effectiveHome)
	out := make([]DoctorSecretTarget, 0, 1+len(extra))
	out = append(out, DoctorSecretTarget{
		Label: "~/.ssh/id_ed25519_signing",
		Path:  filepath.Clean(fsx.ExpandPath("~/.ssh/id_ed25519_signing", effectiveHome)),
	})
	return append(out, extra...)
}

// ResolveDoctorSecretDirs returns deduplicated secret directories from WorkstationSecrets for `dot doctor`,
// including CLOUDSDK_CONFIG and XDG_CONFIG_HOME when home matches the real user home.
func ResolveDoctorSecretDirs(home string) []DoctorSecretTarget {
	effectiveHome, isRealHome := resolveDenyHome(home)
	xdgCfg := customXDGConfigDir(effectiveHome, isRealHome)
	defGcloudDir := filepath.Clean(filepath.Join(effectiveHome, ".config", "gcloud"))
	gcloudEnv := ""
	if raw := strings.TrimSpace(os.Getenv("CLOUDSDK_CONFIG")); raw != "" {
		cleaned := filepath.Clean(fsx.ExpandPath(raw, effectiveHome))
		if cleaned != defGcloudDir {
			gcloudEnv = cleaned
		}
	}
	var out []DoctorSecretTarget
	seen := make(map[string]struct{}, len(WorkstationSecrets))
	add := func(label, full string, recurse bool, matchFile string) {
		clean := filepath.Clean(full)
		if _, dup := seen[clean]; dup {
			return
		}
		seen[clean] = struct{}{}
		out = append(out, DoctorSecretTarget{
			Label:     label,
			Path:      clean,
			Recurse:   recurse,
			MatchFile: matchFile,
		})
	}
	for _, spec := range WorkstationSecrets {
		if spec.Kind != SecretDir || !spec.DoctorCheck {
			continue
		}
		recurse := !spec.NoRecurse
		add(spec.Path, fsx.ExpandPath(spec.Path, effectiveHome), recurse, spec.MatchFile)
		if xdgCfg != "" {
			if rel, ok := strings.CutPrefix(spec.Path, "~/.config/"); ok {
				add("", filepath.Join(xdgCfg, rel), recurse, spec.MatchFile)
			}
		}
		if gcloudEnv != "" {
			if rel, ok := strings.CutPrefix(spec.Path, "~/.config/gcloud/"); ok {
				add("", filepath.Join(gcloudEnv, rel), recurse, spec.MatchFile)
			}
		}
	}
	return out
}

// ResolveDoctorSecretFiles returns deduplicated optional secret files for `dot doctor`,
// including CLOUDSDK_CONFIG, GWS, and SonarQube env overrides expanded against home, plus XDG_CONFIG_HOME when home matches the real user home.
func ResolveDoctorSecretFiles(home string) []DoctorSecretTarget {
	effectiveHome, isRealHome := resolveDenyHome(home)
	xdgCfg := customXDGConfigDir(effectiveHome, isRealHome)
	defGcloudDir := filepath.Clean(filepath.Join(effectiveHome, ".config", "gcloud"))
	gcloudEnv := ""
	if raw := strings.TrimSpace(os.Getenv("CLOUDSDK_CONFIG")); raw != "" {
		cleaned := filepath.Clean(fsx.ExpandPath(raw, effectiveHome))
		if cleaned != defGcloudDir {
			gcloudEnv = cleaned
		}
	}
	var out []DoctorSecretTarget
	seen := make(map[string]struct{}, len(WorkstationSecrets))
	add := func(label, full string) {
		clean := filepath.Clean(full)
		if _, dup := seen[clean]; dup {
			return
		}
		seen[clean] = struct{}{}
		out = append(out, DoctorSecretTarget{Label: label, Path: clean})
	}
	for _, spec := range WorkstationSecrets {
		if spec.Kind != SecretFile || !spec.DoctorCheck {
			continue
		}
		add(spec.Path, fsx.ExpandPath(spec.Path, effectiveHome))
		if xdgCfg != "" {
			if rel, ok := strings.CutPrefix(spec.Path, "~/.config/"); ok {
				add("", filepath.Join(xdgCfg, rel))
			}
		}
		if gcloudEnv != "" {
			if rel, ok := strings.CutPrefix(spec.Path, "~/.config/gcloud/"); ok {
				add("", filepath.Join(gcloudEnv, rel))
			}
		}
	}
	if credsEnv := strings.TrimSpace(os.Getenv("GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE")); credsEnv != "" {
		add("", fsx.ExpandPath(credsEnv, effectiveHome))
	}
	if sonarEnv := strings.TrimSpace(os.Getenv("SONARQUBE_CLI_KEYCHAIN_FILE")); sonarEnv != "" {
		defSonar := filepath.Clean(filepath.Join(effectiveHome, ".sonar", "sonarqube-cli", "tokens.json"))
		customSonar := filepath.Clean(fsx.ExpandPath(sonarEnv, effectiveHome))
		if customSonar != defSonar {
			add("", customSonar)
		}
	}
	return out
}
