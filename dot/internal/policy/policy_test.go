package policy_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/fmind/dot/dot/internal/policy"
)

func hasTargetPath(targets []policy.DoctorSecretTarget, want string) bool {
	return slices.ContainsFunc(targets, func(t policy.DoctorSecretTarget) bool {
		return t.Path == want
	})
}

func TestResolveDoctorSecretsHonorsEnvOnlyForRealHome(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	otherHome := t.TempDir()
	xdgCfg := filepath.Join(home, "custom-cfg")
	xdgCache := filepath.Join(home, "custom-cache")
	gcloudDir := filepath.Join(home, "custom-gcloud")
	ghDir := filepath.Join(home, "custom-gh")
	gwsDir := filepath.Join(home, "custom-gws")
	adcFile := filepath.Join(home, "adc.json")
	fnoxKey := filepath.Join(home, "age.txt")

	for _, dir := range []string{
		filepath.Join(home, ".config", "gws"),
		filepath.Join(home, ".config", "gws-client"),
		filepath.Join(xdgCfg, "gws-xdg"),
		filepath.Join(home, ".ssh"),
	} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"id_ed25519_signing", "id_ed25519_signing_work", "id_ed25519_signing_work.pub"} {
		if err := os.WriteFile(filepath.Join(home, ".ssh", name), []byte("k"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	env := map[string]string{
		"HOME":                            home,
		"XDG_CONFIG_HOME":                 xdgCfg,
		"XDG_CACHE_HOME":                  xdgCache,
		"CLOUDSDK_CONFIG":                 gcloudDir,
		"GH_CONFIG_DIR":                   ghDir,
		"GOOGLE_WORKSPACE_CLI_CONFIG_DIR": gwsDir,
		"GOOGLE_APPLICATION_CREDENTIALS":  adcFile,
		"FNOX_AGE_KEY_FILE":               fnoxKey,
	}
	getenv := func(k string) string { return env[k] }

	files := policy.ResolveDoctorSecretFiles(home, getenv)
	for _, want := range []string{
		filepath.Join(home, ".config", "gh", "hosts.yml"),
		filepath.Join(xdgCfg, "gh", "hosts.yml"),
		filepath.Join(ghDir, "hosts.yml"),
		filepath.Join(gcloudDir, "credentials.db"),
		filepath.Join(xdgCache, "huggingface", "token"),
		adcFile,
		fnoxKey,
	} {
		if !hasTargetPath(files, want) {
			t.Fatalf("ResolveDoctorSecretFiles missing %s", want)
		}
	}

	dirs := policy.ResolveDoctorSecretDirs(home, getenv)
	for _, want := range []string{
		filepath.Join(home, ".config", "fnox"),
		filepath.Join(xdgCfg, "fnox"),
		filepath.Join(gcloudDir, "legacy_credentials"),
	} {
		if !hasTargetPath(dirs, want) {
			t.Fatalf("ResolveDoctorSecretDirs missing %s", want)
		}
	}

	gwsDirs := policy.ResolveDoctorGWSDirs(home, getenv)
	for _, want := range []string{
		filepath.Join(home, ".config", "gws"),
		filepath.Join(home, ".config", "gws-client"),
		filepath.Join(xdgCfg, "gws-xdg"),
		gwsDir,
	} {
		if !hasTargetPath(gwsDirs, want) {
			t.Fatalf("ResolveDoctorGWSDirs missing %s", want)
		}
	}

	keys := policy.ResolveDoctorSigningKeys(home)
	if len(keys) != 2 || keys[0].Label != "~/.ssh/id_ed25519_signing" || keys[1].Label != "~/.ssh/id_ed25519_signing_work" {
		t.Fatalf("unexpected signing keys: %+v", keys)
	}

	// Non-matching fake home must ignore host env overrides.
	otherFiles := policy.ResolveDoctorSecretFiles(otherHome, getenv)
	if hasTargetPath(otherFiles, adcFile) || hasTargetPath(otherFiles, fnoxKey) || hasTargetPath(otherFiles, filepath.Join(ghDir, "hosts.yml")) {
		t.Fatalf("fake home leaked host env overrides into secret files: %+v", otherFiles)
	}
	otherGWS := policy.ResolveDoctorGWSDirs(otherHome, getenv)
	if hasTargetPath(otherGWS, gwsDir) || hasTargetPath(otherGWS, filepath.Join(xdgCfg, "gws-xdg")) {
		t.Fatalf("fake home leaked host env overrides into GWS dirs: %+v", otherGWS)
	}
}
