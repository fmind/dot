package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type templatePinFixture struct {
	miseVer     string
	installVer  string
	gcloudVer   string
	goVer       string
	pyVer       string
	uvVer       string
	wfMiseVer   string
	wfGcloudVer string
	dfPyVer     string
	dfGoMinor   string
	tmplGoMinor string
	tmplPyMinor string
}

func buildTemplatePinFixture(t *testing.T, fx templatePinFixture) string {
	t.Helper()
	root := t.TempDir()
	writeSkillFile(t, filepath.Join(root, "mise.toml"),
		"min_version = \""+fx.miseVer+"\"\n"+
			"[tools]\n"+
			"\"pypi:pytest\" = { version = \"latest\", python = \""+fx.tmplPyMinor+"\" }\n")
	writeSkillFile(t, filepath.Join(root, "ty.toml"),
		"[environment]\npython-version = \""+fx.tmplPyMinor+"\"\n")
	writeSkillFile(t, filepath.Join(root, "install.sh"),
		"#!/usr/bin/env bash\nMINIMUM_MISE_VERSION=\""+fx.installVer+"\"\n")
	writeSkillFile(t, filepath.Join(root, "mise.lock"),
		"[tools]\n"+
			"[[tools.go]]\nversion = \""+fx.goVer+"\"\n"+
			"[[tools.python]]\nversion = \""+fx.pyVer+"\"\n"+
			"[[tools.uv]]\nversion = \""+fx.uvVer+"\"\n")
	writeSkillFile(t, filepath.Join(root, "dot_config/mise/mise.lock"),
		"[tools]\n"+
			"[[tools.gcloud]]\nversion = \""+fx.gcloudVer+"\"\n")
	writeSkillFile(t, filepath.Join(root, "dot_config/mise/config.toml"),
		"[tools]\ngo = \""+fx.tmplGoMinor+"\" # Scratch Go prototyping\npython = \""+fx.tmplPyMinor+"\"\n[other]\ngo = \"0.1\"\n")
	writeSkillFile(t, filepath.Join(root, "dot/go.mod"), "module example.com/dot\n\ngo "+fx.tmplGoMinor+"\n")
	writeSkillFile(t, filepath.Join(root, "skills/go/references/foundation/templates/go.mod.template"), "module <import>\n\ngo "+fx.tmplGoMinor+"\n")
	writeSkillFile(t, filepath.Join(root, "skills/python/references/script/templates/script.py"), "# /// script\n# requires-python = \">="+fx.tmplPyMinor+"\"\n")
	for _, rel := range []string{
		"skills/mise/templates/repo-core.toml",
		"skills/python/references/foundation/templates/mise.toml",
		"skills/go/references/foundation/templates/mise.toml",
		"skills/infra/references/opentofu/templates/mise.toml",
		"skills/docs/references/site/templates/mise.toml",
	} {
		content := "min_version = \"" + fx.wfMiseVer + "\"\n"
		switch rel {
		case "skills/go/references/foundation/templates/mise.toml":
			content += "[tools]\ngo = \"" + fx.tmplGoMinor + "\"\n"
		case "skills/python/references/foundation/templates/mise.toml", "skills/docs/references/site/templates/mise.toml":
			content += "[tools]\npython = \"" + fx.tmplPyMinor + "\"\n"
		}
		writeSkillFile(t, filepath.Join(root, rel), content)
	}
	wfBase := "jobs:\n  ci:\n    steps:\n      - uses: jdx/mise-action@0000000000000000000000000000000000000000 # v1\n        with:\n          minimum_release_age: \"2d\"\n          min_version: \"" + fx.wfMiseVer + "\"\n"
	writeSkillFile(t, filepath.Join(root, ".github/workflows/cd.yml"), wfBase)
	writeSkillFile(t, filepath.Join(root, ".github/workflows/ci.yml"), wfBase)
	writeSkillFile(t, filepath.Join(root, ".github/workflows/security.yml"), wfBase)
	deployWF := wfBase +
		"      - name: Install the pinned Cloud SDK\n" +
		"        uses: google-github-actions/setup-gcloud@0000000000000000000000000000000000000000 # v3\n" +
		"        with:\n" +
		"          version: " + fx.wfGcloudVer + "\n" +
		"      - name: Deploy\n" +
		"        uses: google-github-actions/deploy-cloudrun@0000000000000000000000000000000000000000 # v3\n" +
		"        with:\n" +
		"          gcloud_version: " + fx.wfGcloudVer + "\n"
	writeSkillFile(t, filepath.Join(root, "skills/gcloud/references/cloud-run/templates/deploy.yml"), deployWF)
	writeSkillFile(t, filepath.Join(root, "skills/infra/references/containerize/templates/Dockerfile"),
		"FROM debian:trixie-slim\n"+
			"COPY --from=ghcr.io/astral-sh/uv:0.14.0@sha256:"+strings.Repeat("a", 64)+" /uv /bin/\n"+
			"RUN uv python install "+fx.dfPyVer+"\n")
	writeSkillFile(t, filepath.Join(root, "skills/infra/references/containerize/templates/Dockerfile.go"),
		"FROM --platform=$BUILDPLATFORM golang:"+fx.dfGoMinor+"-trixie@sha256:"+strings.Repeat("b", 64)+" AS build\n")
	dprintCfg := "{\n  \"plugins\": [\n    \"npm:@dprint/json@0.28.3@abc\"\n  ]\n}\n"
	writeSkillFile(t, filepath.Join(root, "dprint.jsonc"), dprintCfg)
	writeSkillFile(t, filepath.Join(root, "skills/mise/templates/dprint.jsonc"), dprintCfg)
	return root
}

func cleanTemplateFixture() templatePinFixture {
	return templatePinFixture{
		miseVer: "2026.12.12", installVer: "2026.12.12", gcloudVer: "596.0.1",
		goVer: "1.27.5", pyVer: "3.15.3", uvVer: "0.14.0",
		wfMiseVer: "2026.12.12", wfGcloudVer: "596.0.1", dfPyVer: "3.15.3", dfGoMinor: "1.27",
		tmplGoMinor: "1.27", tmplPyMinor: "3.15",
	}
}

func TestTemplatePinsCheckAndSync(t *testing.T) {
	t.Parallel()

	clean := buildTemplatePinFixture(t, cleanTemplateFixture())
	var out, errBuf bytes.Buffer
	if err := runTemplatePins(clean, false, &out, &errBuf); err != nil {
		t.Fatalf("clean check failed: %v stderr=%s", err, errBuf.String())
	}
	if !strings.Contains(out.String(), "Template pins OK.") {
		t.Fatalf("unexpected stdout: %q", out.String())
	}

	driftedFx := cleanTemplateFixture()
	driftedFx.miseVer = "2026.12.20"
	driftedFx.installVer = "2026.12.20"
	driftedFx.gcloudVer = "598.0.0"
	driftedFx.goVer = "1.28.0"
	driftedFx.pyVer = "3.16.1"
	driftedFx.uvVer = "0.15.0"
	drifted := buildTemplatePinFixture(t, driftedFx)
	out.Reset()
	errBuf.Reset()
	if err := runTemplatePins(drifted, false, &out, &errBuf); err == nil {
		t.Fatal("expected check failure on drifted fixture")
	}
	msg := errBuf.String()
	for _, want := range []string{"min_version", "gcloud", "3.16.1", "uv", "golang", "1.28", "3.16", "digest"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("missing %q in drift stderr:\n%s", want, msg)
		}
	}

	out.Reset()
	errBuf.Reset()
	if err := runTemplatePins(drifted, true, &out, &errBuf); err != nil {
		t.Fatalf("sync failed: %v stderr=%s", err, errBuf.String())
	}
	for _, rem := range []string{"ghcr.io/astral-sh/uv", "golang"} {
		if !strings.Contains(errBuf.String(), rem) {
			t.Fatalf("expected digest-safe reminder for %q, got %q", rem, errBuf.String())
		}
	}
	dfBytes, _ := os.ReadFile(filepath.Join(drifted, "skills/infra/references/containerize/templates/Dockerfile"))
	if !strings.Contains(string(dfBytes), "uv python install 3.16.1") || !strings.Contains(string(dfBytes), "ghcr.io/astral-sh/uv:0.14.0@sha256:") {
		t.Fatalf("unexpected Dockerfile after sync:\n%s", dfBytes)
	}
	dfGoBytes, _ := os.ReadFile(filepath.Join(drifted, "skills/infra/references/containerize/templates/Dockerfile.go"))
	if !strings.Contains(string(dfGoBytes), "golang:1.27-trixie@sha256:") {
		t.Fatalf("Dockerfile.go tag must not be rewritten without digest:\n%s", dfGoBytes)
	}
	for _, check := range []struct{ rel, want string }{
		{"dot/go.mod", "go 1.28"},
		{"skills/go/references/foundation/templates/go.mod.template", "go 1.28"},
		{"dot_config/mise/config.toml", `go = "1.28" # Scratch Go prototyping`},
		{"dot_config/mise/config.toml", `python = "3.16"`},
		{"dot_config/mise/config.toml", "[other]\ngo = \"0.1\""},
		{"ty.toml", `python-version = "3.16"`},
		{"mise.toml", `python = "3.16"`},
		{"skills/go/references/foundation/templates/mise.toml", `go = "1.28"`},
		{"skills/python/references/foundation/templates/mise.toml", `python = "3.16"`},
		{"skills/docs/references/site/templates/mise.toml", `python = "3.16"`},
		{"skills/python/references/script/templates/script.py", `# requires-python = ">=3.16"`},
	} {
		data, _ := os.ReadFile(filepath.Join(drifted, check.rel))
		if !strings.Contains(string(data), check.want) {
			t.Fatalf("%s missing %q after sync:\n%s", check.rel, check.want, data)
		}
	}

	out.Reset()
	errBuf.Reset()
	if err := runTemplatePins(clean, true, &out, &errBuf); err != nil || !strings.Contains(out.String(), "Template pins up to date.") {
		t.Fatalf("idempotent sync = (err=%v, out=%q)", err, out.String())
	}

	badWF := buildTemplatePinFixture(t, cleanTemplateFixture())
	writeSkillFile(t, filepath.Join(badWF, ".github/workflows/ci.yml"),
		"jobs:\n  ci:\n    steps:\n      - uses: jdx/mise-action@1111111111111111111111111111111111111111 # v1\n        with:\n          version: \"2026.12.12\"\n          minimum_release_age: \"0d\"\n          min_version: \"2026.12.12\"\n")
	out.Reset()
	errBuf.Reset()
	if err := runTemplatePins(badWF, false, &out, &errBuf); err == nil {
		t.Fatal("expected workflow invariant drift")
	}
	for _, want := range []string{"multiple jdx/mise-action SHAs", "exact version pin", "minimum_release_age"} {
		if !strings.Contains(errBuf.String(), want) {
			t.Fatalf("missing %q in workflow drift stderr:\n%s", want, errBuf.String())
		}
	}

	badInstall := cleanTemplateFixture()
	badInstall.installVer = "2026.12.01"
	out.Reset()
	errBuf.Reset()
	if err := runTemplatePins(buildTemplatePinFixture(t, badInstall), false, &out, &errBuf); err == nil || !strings.Contains(errBuf.String(), "install.sh") {
		t.Fatalf("expected install.sh mismatch error, got err=%v stderr=%q", err, errBuf.String())
	}

	badDprint := buildTemplatePinFixture(t, cleanTemplateFixture())
	writeSkillFile(t, filepath.Join(badDprint, "skills/mise/templates/dprint.jsonc"), "{\n  \"plugins\": [\n    \"npm:@dprint/json@0.27.0@old\"\n  ]\n}\n")
	out.Reset()
	errBuf.Reset()
	if err := runTemplatePins(badDprint, false, &out, &errBuf); err == nil || !strings.Contains(errBuf.String(), "dprint.jsonc: plugins differ") {
		t.Fatalf("expected dprint plugin drift, got err=%v stderr=%q", err, errBuf.String())
	}
	if err := runTemplatePins(badDprint, true, &out, &errBuf); err != nil {
		t.Fatalf("expected dprint plugin sync to succeed: %v %s", err, errBuf.String())
	}
	syncedDprint, _ := os.ReadFile(filepath.Join(badDprint, "skills/mise/templates/dprint.jsonc"))
	if !strings.Contains(string(syncedDprint), "0.28.3@abc") {
		t.Fatalf("expected synced dprint plugins, got:\n%s", syncedDprint)
	}

	noProv := buildTemplatePinFixture(t, cleanTemplateFixture())
	writeSkillFile(t, filepath.Join(noProv, ".github/workflows/cd.yml"),
		"jobs:\n  release:\n    steps:\n      - uses: jdx/mise-action@0000000000000000000000000000000000000000 # v1\n        with:\n          minimum_release_age: \"2d\"\n          min_version: \"2026.12.12\"\n          cache: false\n")
	out.Reset()
	errBuf.Reset()
	if err := runTemplatePins(noProv, false, &out, &errBuf); err == nil || !strings.Contains(errBuf.String(), "MISE_LOCKED_VERIFY_PROVENANCE") {
		t.Fatalf("expected provenance requirement on cache: false, got err=%v stderr=%q", err, errBuf.String())
	}
}
