package tasks_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/cmd/dot-tasks/internal/tasks"
)

func buildTemplatePinFixture(t *testing.T, miseVer, installVer, gcloudVer, pyVer, uvVer, wfMiseVer, wfGcloudVer, dfPyVer string) string {
	t.Helper()
	root := t.TempDir()
	writeSkillFile(t, filepath.Join(root, "mise.toml"), "min_version = \""+miseVer+"\"\n")
	writeSkillFile(t, filepath.Join(root, "install.sh"), "#!/usr/bin/env bash\nMINIMUM_MISE_VERSION=\""+installVer+"\"\n")
	writeSkillFile(t, filepath.Join(root, "dot_config/mise/mise.lock"),
		"[tools]\n"+
			"[[tools.gcloud]]\nversion = \""+gcloudVer+"\"\n"+
			"[[tools.python]]\nversion = \""+pyVer+"\"\n"+
			"[[tools.uv]]\nversion = \""+uvVer+"\"\n")
	for _, rel := range []string{
		"skills/mise/templates/repo-core.toml",
		"skills/python/references/foundation/templates/mise.toml",
		"skills/go/references/foundation/templates/mise.toml",
		"skills/infra/references/opentofu/templates/mise.toml",
		"skills/docs/references/site/templates/mise.toml",
	} {
		writeSkillFile(t, filepath.Join(root, rel), "min_version = \""+wfMiseVer+"\"\n")
	}
	wfBase := "jobs:\n  ci:\n    steps:\n      - uses: jdx/mise-action@0000000000000000000000000000000000000000 # v1\n        with:\n          min_version: \"" + wfMiseVer + "\"\n"
	writeSkillFile(t, filepath.Join(root, ".github/workflows/ci.yml"), wfBase)
	deployWF := wfBase +
		"      - name: Install the pinned Cloud SDK\n" +
		"        uses: google-github-actions/setup-gcloud@0000000000000000000000000000000000000000 # v3\n" +
		"        with:\n" +
		"          # The action installs latest otherwise; keep it equal to gcloud_version below.\n" +
		"          version: " + wfGcloudVer + "\n" +
		"      - name: Deploy\n" +
		"        uses: google-github-actions/deploy-cloudrun@0000000000000000000000000000000000000000 # v3\n" +
		"        with:\n" +
		"          gcloud_version: " + wfGcloudVer + "\n"
	writeSkillFile(t, filepath.Join(root, "skills/gcloud/references/cloud-run/templates/deploy.yml"), deployWF)
	writeSkillFile(t, filepath.Join(root, "skills/gcloud/references/cloud-run/templates/deploy-go.yml"), deployWF)
	writeSkillFile(t, filepath.Join(root, "skills/infra/references/containerize/templates/Dockerfile"),
		"FROM debian:trixie-slim\n"+
			"COPY --from=ghcr.io/astral-sh/uv:0.14.0@sha256:"+strings.Repeat("a", 64)+" /uv /bin/\n"+
			"RUN uv python install "+dfPyVer+"\n")
	return root
}

func TestTemplatePinsCheckAndSync(t *testing.T) {
	t.Parallel()

	// Clean fixture passes.
	clean := buildTemplatePinFixture(t, "2026.12.12", "2026.12.12", "596.0.1", "3.15.3", "0.14.0", "2026.12.12", "596.0.1", "3.15.3")
	var out, errBuf bytes.Buffer
	if err := tasks.RunTemplatePins(clean, false, &out, &errBuf); err != nil {
		t.Fatalf("clean check failed: %v stderr=%s", err, errBuf.String())
	}
	if !strings.Contains(out.String(), "Template pins OK.") {
		t.Fatalf("unexpected stdout: %q", out.String())
	}

	// Drifted fixture fails check for all 4 pin classes.
	drifted := buildTemplatePinFixture(t, "2026.12.20", "2026.12.20", "598.0.0", "3.15.4", "0.15.0", "2026.12.12", "596.0.1", "3.15.3")
	out.Reset()
	errBuf.Reset()
	if err := tasks.RunTemplatePins(drifted, false, &out, &errBuf); err == nil {
		t.Fatal("expected check failure on drifted fixture")
	}
	msg := errBuf.String()
	for _, want := range []string{"min_version", "gcloud", "3.15.4", "uv", "digest"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("missing %q in drift stderr:\n%s", want, msg)
		}
	}

	// Sync updates min_version, gcloud, and python, while leaving digest-pinned uv untouched with reminder.
	out.Reset()
	errBuf.Reset()
	if err := tasks.RunTemplatePins(drifted, true, &out, &errBuf); err != nil {
		t.Fatalf("sync failed: %v stderr=%s", err, errBuf.String())
	}
	if !strings.Contains(errBuf.String(), "ghcr.io/astral-sh/uv") || !strings.Contains(errBuf.String(), "digest") {
		t.Fatalf("expected digest-safe reminder on stderr, got %q", errBuf.String())
	}
	dfBytes, _ := os.ReadFile(filepath.Join(drifted, "skills/infra/references/containerize/templates/Dockerfile"))
	df := string(dfBytes)
	if !strings.Contains(df, "uv python install 3.15.4") {
		t.Fatalf("Dockerfile python pin not updated:\n%s", df)
	}
	if !strings.Contains(df, "ghcr.io/astral-sh/uv:0.14.0@sha256:") {
		t.Fatalf("Dockerfile uv tag must not be rewritten without matching digest:\n%s", df)
	}
	for _, rel := range []string{
		"skills/mise/templates/repo-core.toml",
		"skills/gcloud/references/cloud-run/templates/deploy.yml",
		"skills/gcloud/references/cloud-run/templates/deploy-go.yml",
		".github/workflows/ci.yml",
	} {
		data, _ := os.ReadFile(filepath.Join(drifted, rel))
		if !strings.Contains(string(data), "2026.12.20") {
			t.Fatalf("%s missing synced min_version 2026.12.20:\n%s", rel, data)
		}
	}
	deployBytes, _ := os.ReadFile(filepath.Join(drifted, "skills/gcloud/references/cloud-run/templates/deploy.yml"))
	if strings.Count(string(deployBytes), "598.0.0") != 2 {
		t.Fatalf("deploy.yml should update both setup-gcloud version and gcloud_version:\n%s", deployBytes)
	}

	// Second sync is idempotent when uv is aligned.
	synced := buildTemplatePinFixture(t, "2026.12.20", "2026.12.20", "598.0.0", "3.15.4", "0.14.0", "2026.12.20", "598.0.0", "3.15.4")
	out.Reset()
	errBuf.Reset()
	if err := tasks.RunTemplatePins(synced, true, &out, &errBuf); err != nil {
		t.Fatalf("idempotent sync failed: %v", err)
	}
	if !strings.Contains(out.String(), "Template pins up to date.") {
		t.Fatalf("expected up-to-date message, got %q", out.String())
	}

	// install.sh mismatch fails closed even on sync.
	badInstall := buildTemplatePinFixture(t, "2026.12.20", "2026.12.01", "596.0.1", "3.15.3", "0.14.0", "2026.12.20", "596.0.1", "3.15.3")
	out.Reset()
	errBuf.Reset()
	if err := tasks.RunTemplatePins(badInstall, false, &out, &errBuf); err == nil || !strings.Contains(errBuf.String(), "install.sh") {
		t.Fatalf("expected install.sh mismatch error, got err=%v stderr=%q", err, errBuf.String())
	}

	// Missing lock entry fails closed.
	missingLock := buildTemplatePinFixture(t, "2026.12.12", "2026.12.12", "596.0.1", "3.15.3", "0.14.0", "2026.12.12", "596.0.1", "3.15.3")
	writeSkillFile(t, filepath.Join(missingLock, "dot_config/mise/mise.lock"), "[tools]\n")
	if err := tasks.RunTemplatePins(missingLock, false, &out, &errBuf); err == nil {
		t.Fatal("expected error for missing lock entries")
	}

	// Workflow step omitting min_version fails closed.
	missingStepPin := buildTemplatePinFixture(t, "2026.12.12", "2026.12.12", "596.0.1", "3.15.3", "0.14.0", "2026.12.12", "596.0.1", "3.15.3")
	writeSkillFile(t, filepath.Join(missingStepPin, ".github/workflows/ci.yml"),
		"jobs:\n  ci:\n    steps:\n      - uses: jdx/mise-action@0000000000000000000000000000000000000000 # v1\n        with:\n          cache: false\n")
	out.Reset()
	errBuf.Reset()
	if err := tasks.RunTemplatePins(missingStepPin, false, &out, &errBuf); err == nil || !strings.Contains(errBuf.String(), "missing min_version") {
		t.Fatalf("expected missing min_version drift, got err=%v stderr=%q", err, errBuf.String())
	}
}
