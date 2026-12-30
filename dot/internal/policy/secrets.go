package policy

import (
	_ "embed"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/fsx"
)

//go:embed secrets.json
var secretsCatalogJSON []byte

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
}

// DoctorSecretTarget describes one resolved file or directory path for `dot doctor` permission checks.
type DoctorSecretTarget struct {
	Label   string
	Path    string
	Recurse bool
}

type rawSecretsCatalog struct {
	DotenvDeny         []string `json:"dotenv_deny"`
	WorkstationSecrets []struct {
		Path        string `json:"path"`
		Kind        string `json:"kind"`
		DenyAgent   bool   `json:"deny_agent"`
		DoctorCheck bool   `json:"doctor_check"`
		NoRecurse   bool   `json:"no_recurse"`
	} `json:"workstation_secrets"`
}

func loadSecretsCatalog() (dotenv []string, secrets []SecretSpec) {
	var raw rawSecretsCatalog
	if err := json.Unmarshal(secretsCatalogJSON, &raw); err != nil {
		panic("policy: invalid embedded secrets.json: " + err.Error())
	}
	secrets = make([]SecretSpec, 0, len(raw.WorkstationSecrets))
	for _, entry := range raw.WorkstationSecrets {
		var kind SecretKind
		switch entry.Kind {
		case "file":
			kind = SecretFile
		case "dir":
			kind = SecretDir
		default:
			panic("policy: unknown secret kind in secrets.json: " + entry.Kind)
		}
		secrets = append(secrets, SecretSpec{
			Path:        entry.Path,
			Kind:        kind,
			DenyAgent:   entry.DenyAgent,
			DoctorCheck: entry.DoctorCheck,
			NoRecurse:   entry.NoRecurse,
		})
	}
	return raw.DotenvDeny, secrets
}

var (
	dotenvDenyPaths, WorkstationSecrets = loadSecretsCatalog()

	// AntigravityDenyPaths lists the canonical pure-secret deny floor shared across
	// Antigravity settings, Remote Control, and headless `dot review`.
	AntigravityDenyPaths = buildAntigravityDenyPaths()
)

func buildAntigravityDenyPaths() []string {
	out := make([]string, 0, len(WorkstationSecrets)+len(dotenvDenyPaths))
	for _, spec := range WorkstationSecrets {
		if spec.DenyAgent {
			out = append(out, spec.Path)
		}
	}
	return append(out, dotenvDenyPaths...)
}

func discoverGWSDirs(home string, includeGWSEnv bool, xdgCfg string, getenv func(string) string) []DoctorSecretTarget {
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
		if gwsEnv := strings.TrimSpace(getenv("GOOGLE_WORKSPACE_CLI_CONFIG_DIR")); gwsEnv != "" {
			add("", fsx.ExpandPath(gwsEnv, home))
		}
	}
	slices.SortFunc(out, func(a, b DoctorSecretTarget) int {
		return strings.Compare(a.Path, b.Path)
	})
	return out
}

// ResolveDoctorGWSDirs returns deduplicated Google Workspace config directories to audit in `dot doctor`,
// honoring GOOGLE_WORKSPACE_CLI_CONFIG_DIR and XDG_CONFIG_HOME only when home matches the real user home.
func ResolveDoctorGWSDirs(home string, getenv func(string) string) []DoctorSecretTarget {
	lookup := normalizeGetenv(getenv)
	effectiveHome, isRealHome := resolveDenyHome(home, getenv)
	xdgCfg := customXDGConfigDir(effectiveHome, isRealHome, lookup)
	return discoverGWSDirs(effectiveHome, isRealHome, xdgCfg, lookup)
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
	effectiveHome, _ := resolveDenyHome(home, nil)
	extra := discoverExtraSigningKeys(effectiveHome)
	out := make([]DoctorSecretTarget, 0, 1+len(extra))
	out = append(out, DoctorSecretTarget{
		Label: "~/.ssh/id_ed25519_signing",
		Path:  filepath.Clean(fsx.ExpandPath("~/.ssh/id_ed25519_signing", effectiveHome)),
	})
	return append(out, extra...)
}

func appendDoctorEnvSecretFiles(effectiveHome string, getenv func(string) string, add func(label, full string, recurse bool)) {
	for _, key := range []string{
		"FNOX_AGE_KEY_FILE",
		"GOOGLE_APPLICATION_CREDENTIALS",
		"CLOUDSDK_AUTH_CREDENTIAL_FILE_OVERRIDE",
		"GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE",
	} {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			add("", fsx.ExpandPath(v, effectiveHome), false)
		}
	}
	if ghDir := strings.TrimSpace(getenv("GH_CONFIG_DIR")); ghDir != "" {
		add("", filepath.Join(fsx.ExpandPath(ghDir, effectiveHome), "hosts.yml"), false)
	}
	if xdgCache := customXDGCacheDir(effectiveHome, true, getenv); xdgCache != "" {
		add("", filepath.Join(xdgCache, "huggingface", "token"), false)
		add("", filepath.Join(xdgCache, "huggingface", "stored_tokens"), false)
	}
}

func resolveDoctorSecrets(home string, kind SecretKind, getenv func(string) string) []DoctorSecretTarget {
	lookup := normalizeGetenv(getenv)
	effectiveHome, isRealHome := resolveDenyHome(home, getenv)
	xdgCfg := customXDGConfigDir(effectiveHome, isRealHome, lookup)
	gcloudEnv := customGcloudConfigDir(effectiveHome, isRealHome, lookup)
	var out []DoctorSecretTarget
	seen := make(map[string]struct{}, len(WorkstationSecrets))
	add := func(label, full string, recurse bool) {
		clean := filepath.Clean(full)
		if _, dup := seen[clean]; dup {
			return
		}
		seen[clean] = struct{}{}
		out = append(out, DoctorSecretTarget{
			Label:   label,
			Path:    clean,
			Recurse: recurse,
		})
	}
	for _, spec := range WorkstationSecrets {
		if spec.Kind != kind || !spec.DoctorCheck {
			continue
		}
		recurse := kind == SecretDir && !spec.NoRecurse
		add(spec.Path, fsx.ExpandPath(spec.Path, effectiveHome), recurse)
		if xdgCfg != "" {
			if rel, ok := strings.CutPrefix(spec.Path, "~/.config/"); ok {
				add("", filepath.Join(xdgCfg, rel), recurse)
			}
		}
		if gcloudEnv != "" {
			if rel, ok := strings.CutPrefix(spec.Path, "~/.config/gcloud/"); ok {
				add("", filepath.Join(gcloudEnv, rel), recurse)
			}
		}
	}
	if kind == SecretFile && isRealHome {
		appendDoctorEnvSecretFiles(effectiveHome, lookup, add)
	}
	return out
}

// ResolveDoctorSecretDirs returns deduplicated secret directories from WorkstationSecrets for `dot doctor`,
// including CLOUDSDK_CONFIG and XDG_CONFIG_HOME when home matches the real user home.
func ResolveDoctorSecretDirs(home string, getenv func(string) string) []DoctorSecretTarget {
	return resolveDoctorSecrets(home, SecretDir, getenv)
}

// ResolveDoctorSecretFiles returns deduplicated optional secret files for `dot doctor`,
// honoring CLOUDSDK_CONFIG, GWS, and XDG_CONFIG_HOME overrides only when home matches the real user home.
func ResolveDoctorSecretFiles(home string, getenv func(string) string) []DoctorSecretTarget {
	return resolveDoctorSecrets(home, SecretFile, getenv)
}
