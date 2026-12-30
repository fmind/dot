package skills_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

func assertCIGateSteps(tb testing.TB, gate, wfPerms map[string]any) {
	tb.Helper()
	perms := wfPerms
	if p, ok := gate["permissions"].(map[string]any); ok {
		perms = p
	}
	if len(perms) != 1 || perms["contents"] != "read" {
		tb.Fatalf("gate permissions = %v, want {contents: read}", perms)
	}
	steps, _ := gate["steps"].([]any)
	hasAll, hasClean, hasCheckout := false, false, false
	for _, raw := range steps {
		s, _ := raw.(map[string]any)
		if run, ok := s["run"].(string); ok {
			if run == "mise run all" {
				hasAll = true
			}
			if strings.Contains(run, "git status --porcelain") && strings.Contains(run, "git status --short") {
				hasClean = true
			}
		}
		if uses, ok := s["uses"].(string); ok && strings.HasPrefix(uses, "actions/checkout@") {
			hasCheckout = true
			withCfg, _ := s["with"].(map[string]any)
			if _, hasRef := withCfg["ref"]; hasRef {
				tb.Fatal("checkout step must not override ref")
			}
		}
	}
	if !hasAll || !hasClean || !hasCheckout {
		tb.Fatalf("gate missing required steps: all=%v clean=%v checkout=%v", hasAll, hasClean, hasCheckout)
	}
}

func workflowTriggers(wf map[string]any) map[string]any {
	if on, ok := wf["on"].(map[string]any); ok {
		return on
	}
	if on, ok := wf["true"].(map[string]any); ok {
		return on
	}
	return nil
}

func TestCITemplateSupportsReusableNonEditableReleaseGating(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)

	ciPy := testkit.ReadYAMLMap(t, filepath.Join(root, "skills/github/templates/workflows/ci-python.yml"))
	if _, ok := workflowTriggers(ciPy)["workflow_call"]; !ok {
		t.Fatal("ci-python.yml missing workflow_call trigger")
	}
	env, _ := ciPy["env"].(map[string]any)
	if env["MISE_LOCKED"] != "1" || env["UV_LOCKED"] != "1" || env["UV_NO_EDITABLE"] != "1" {
		t.Fatalf("ci-python.yml unexpected env: %v", env)
	}
	jobs, _ := ciPy["jobs"].(map[string]any)
	ciJob, _ := jobs["ci"].(map[string]any)
	ciPerms, _ := ciPy["permissions"].(map[string]any)
	assertCIGateSteps(t, ciJob, ciPerms)

	ciGo := testkit.ReadYAMLMap(t, filepath.Join(root, "skills/github/templates/workflows/ci-go.yml"))
	if _, ok := workflowTriggers(ciGo)["workflow_call"]; !ok {
		t.Fatal("ci-go.yml missing workflow_call trigger")
	}
	goEnv, _ := ciGo["env"].(map[string]any)
	if goEnv["GOTOOLCHAIN"] != "local" || goEnv["MISE_LOCKED"] != "1" {
		t.Fatalf("ci-go.yml unexpected env: %v", goEnv)
	}
	goJobs, _ := ciGo["jobs"].(map[string]any)
	goGate, _ := goJobs["ci"].(map[string]any)
	if goGate["runs-on"] != "ubuntu-26.04" {
		t.Fatalf("ci-go.yml runs-on = %v, want ubuntu-26.04", goGate["runs-on"])
	}
	goPerms, _ := ciGo["permissions"].(map[string]any)
	assertCIGateSteps(t, goGate, goPerms)
	goSteps, _ := goGate["steps"].([]any)
	hasModDownload, foundSetup := false, false
	for _, raw := range goSteps {
		s, _ := raw.(map[string]any)
		if uses, ok := s["uses"].(string); ok && strings.HasPrefix(uses, "jdx/mise-action@") {
			foundSetup = true
			w, _ := s["with"].(map[string]any)
			cache, _ := w["cache"].(bool)
			if _, hasVer := w["version"]; hasVer || w["min_version"] != nil || w["minimum_release_age"] != "2d" || w["install_args"] != "--locked" || !cache {
				t.Fatalf("ci-go.yml bad mise-action: %v", w)
			}
		}
		if run, ok := s["run"].(string); ok {
			if run == "go mod download" {
				hasModDownload = true
			}
			if strings.Contains(run, "mise run vuln") {
				t.Fatalf("ci-go.yml must stay offline (vuln belongs in security.yml): %s", run)
			}
			if strings.Contains(run, "@latest") {
				t.Fatalf("ci-go.yml must not use @latest: %s", run)
			}
		}
	}
	if !foundSetup || !hasModDownload {
		t.Fatalf("ci-go.yml missing setup=%v mod=%v", foundSetup, hasModDownload)
	}
}

func TestSecurityAndGoreleaserTemplatesPinAndAttest(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)

	sec := testkit.ReadYAMLMap(t, filepath.Join(root, "skills/github/templates/workflows/security.yml"))
	secEnv, _ := sec["env"].(map[string]any)
	if secEnv["GOTOOLCHAIN"] != "local" || secEnv["MISE_LOCKED"] != "1" || secEnv["MISE_LOCKED_VERIFY_PROVENANCE"] != "1" || secEnv["UV_LOCKED"] != "1" {
		t.Fatalf("security.yml unexpected env: %v", secEnv)
	}
	secJobs, _ := sec["jobs"].(map[string]any)
	secScan, _ := secJobs["scan"].(map[string]any)
	secSteps, _ := secScan["steps"].([]any)
	foundSetup, foundSecure, foundHistory := false, false, false
	for _, raw := range secSteps {
		s, _ := raw.(map[string]any)
		if uses, ok := s["uses"].(string); ok && strings.HasPrefix(uses, "jdx/mise-action@") {
			foundSetup = true
			w, _ := s["with"].(map[string]any)
			cache, hasCache := w["cache"].(bool)
			if _, hasVer := w["version"]; hasVer || w["min_version"] != nil || w["minimum_release_age"] != "2d" || w["install_args"] != "--locked" || !hasCache || cache {
				t.Fatalf("security.yml bad mise-action: %v", w)
			}
		}
		if run, ok := s["run"].(string); ok {
			if strings.Contains(run, "--include=history,merges,commit-messages,tag-messages") {
				foundHistory = true
			}
			if run == "mise run secure" {
				foundSecure = true
				sEnv, _ := s["env"].(map[string]any)
				if sEnv["GH_TOKEN"] == nil || sEnv["GITHUB_TOKEN"] == nil {
					t.Fatalf("security.yml secure step must pass both GH_TOKEN and GITHUB_TOKEN: %v", sEnv)
				}
			}
			if strings.Contains(run, "@latest") {
				t.Fatalf("security.yml must not use @latest: %s", run)
			}
		}
	}
	if !foundSetup || !foundSecure || !foundHistory {
		t.Fatalf("security.yml missing setup=%v secure=%v history=%v", foundSetup, foundSecure, foundHistory)
	}

	cdGo := testkit.ReadYAMLMap(t, filepath.Join(root, "skills/github/templates/workflows/cd-goreleaser.yml"))
	if env, _ := cdGo["env"].(map[string]any); env["GOTOOLCHAIN"] != "local" || env["MISE_LOCKED_VERIFY_PROVENANCE"] != "1" {
		t.Fatalf("cd-goreleaser.yml bad env: %v", env)
	}
	relJobs, _ := cdGo["jobs"].(map[string]any)
	rel, _ := relJobs["release"].(map[string]any)
	perms, _ := rel["permissions"].(map[string]any)
	if perms["attestations"] != "write" || perms["artifact-metadata"] != "write" || perms["id-token"] != "write" {
		t.Fatalf("cd-goreleaser.yml bad perms: %v", perms)
	}
	relSteps, _ := rel["steps"].([]any)
	uploadIdx, attestIdx, publishIdx, proxyIdx := -1, -1, -1, -1
	for i, raw := range relSteps {
		s, _ := raw.(map[string]any)
		run, _ := s["run"].(string)
		uses, _ := s["uses"].(string)
		if strings.HasPrefix(uses, "jdx/mise-action@") {
			w, _ := s["with"].(map[string]any)
			cache, hasCache := w["cache"].(bool)
			if _, hasVer := w["version"]; hasVer || w["min_version"] != nil || w["minimum_release_age"] != "2d" || w["install_args"] != "--locked -- gh go goreleaser" || !hasCache || cache {
				t.Fatalf("cd-goreleaser.yml bad mise-action: %v", w)
			}
		}
		if strings.Contains(run, "goreleaser release") && strings.Contains(run, "--draft") {
			uploadIdx = i
		}
		if strings.HasPrefix(uses, "actions/attest@") {
			w, _ := s["with"].(map[string]any)
			if w["subject-checksums"] == "dist/checksums.txt" {
				attestIdx = i
			}
		}
		if strings.Contains(run, "gh release edit") && strings.Contains(run, "--draft=false") && strings.Contains(run, "--verify-tag") {
			publishIdx = i
		}
		if env, ok := s["env"].(map[string]any); ok && env["GOPROXY"] == "https://proxy.golang.org" && strings.Contains(run, "go list -m") {
			if _, hasTag := env["TAG"]; hasTag {
				proxyIdx = i
			}
		}
	}
	if uploadIdx < 0 || attestIdx <= uploadIdx || publishIdx <= attestIdx || proxyIdx <= publishIdx {
		t.Fatalf("cd-goreleaser.yml bad ordering: upload=%d attest=%d publish=%d proxy=%d", uploadIdx, attestIdx, publishIdx, proxyIdx)
	}
}

func TestReleaseTemplatesGatePublishersOnTaggedRevision(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	for _, rel := range []string{
		"skills/github/templates/workflows/cd-goreleaser.yml",
		"skills/gcloud/templates/cloud-run/deploy.yml",
	} {
		t.Run(filepath.Base(rel), func(t *testing.T) {
			t.Parallel()
			wf := testkit.ReadYAMLMap(t, filepath.Join(root, rel))
			jobs, _ := wf["jobs"].(map[string]any)
			wfPerms, _ := wf["permissions"].(map[string]any)
			gateName := "ci"
			gate, ok := jobs[gateName].(map[string]any)
			if !ok {
				t.Fatalf("%s missing reusable ci gate job", rel)
			}
			if gate["uses"] != "$/.github/workflows/ci.yml" {
				t.Fatalf("%s ci gate uses = %v", rel, gate["uses"])
			}
			perms := wfPerms
			if p, ok := gate["permissions"].(map[string]any); ok {
				perms = p
			}
			if len(perms) != 1 || perms["contents"] != "read" {
				t.Fatalf("%s ci gate perms = %v", rel, perms)
			}

			needs := func(name string) []string {
				j, _ := jobs[name].(map[string]any)
				switch v := j["needs"].(type) {
				case string:
					return []string{v}
				case []any:
					out := make([]string, 0, len(v))
					for _, it := range v {
						if s, ok := it.(string); ok {
							out = append(out, s)
						}
					}
					return out
				default:
					return nil
				}
			}
			var reaches func(string, map[string]bool) bool
			reaches = func(name string, seen map[string]bool) bool {
				if seen[name] {
					return false
				}
				seen[name] = true
				for _, p := range needs(name) {
					if p == gateName || reaches(p, seen) {
						return true
					}
				}
				return false
			}
			for name, raw := range jobs {
				if name == gateName {
					continue
				}
				if !reaches(name, make(map[string]bool)) {
					t.Fatalf("%s job %s does not depend on %s", rel, name, gateName)
				}
				j, _ := raw.(map[string]any)
				if cond, _ := j["if"].(string); strings.Contains(cond, "always(") {
					t.Fatalf("%s job %s uses always()", rel, name)
				}
				if cont, _ := j["continue-on-error"].(bool); cont {
					t.Fatalf("%s job %s uses continue-on-error", rel, name)
				}
			}
		})
	}
}

func TestDocsWorkflowContracts(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)

	docs := testkit.ReadYAMLMap(t, filepath.Join(root, "skills/docs/templates/site/docs.yml"))
	docsEnv, _ := docs["env"].(map[string]any)
	if docsEnv["MISE_LOCKED"] != "1" || docsEnv["MISE_LOCKED_VERIFY_PROVENANCE"] != "1" || docsEnv["UV_LOCKED"] != "1" {
		t.Fatalf("docs.yml unexpected env: %v", docsEnv)
	}
	docsJobs, _ := docs["jobs"].(map[string]any)
	docsBuild, _ := docsJobs["build"].(map[string]any)
	docsDeploy, _ := docsJobs["deploy"].(map[string]any)
	if docsDeploy["needs"] != "build" {
		t.Fatalf("docs.yml deploy must need build: %v", docsDeploy)
	}
	bSteps, _ := docsBuild["steps"].([]any)
	var hasClean, hasMalware bool
	for _, raw := range bSteps {
		s, _ := raw.(map[string]any)
		if run, _ := s["run"].(string); strings.Contains(run, "git status --porcelain") {
			hasClean = true
		}
		if sEnv, ok := s["env"].(map[string]any); ok && sEnv["UV_MALWARE_CHECK"] == "1" {
			hasMalware = true
		}
	}
	if !hasClean || !hasMalware {
		t.Fatalf("docs.yml missing clean=%v malware=%v", hasClean, hasMalware)
	}
}

func TestSkillWorkflowTemplatesPassArbitre(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	arbitreBin := testkit.RequireNativeBinary(t, "arbitre")
	var templates []string
	for _, abs := range testkit.WorkflowPaths(t) {
		rel, err := filepath.Rel(root, abs)
		if err != nil {
			t.Fatal(err)
		}
		slash := filepath.ToSlash(rel)
		if strings.HasPrefix(slash, "skills/") {
			templates = append(templates, slash)
		}
	}
	if len(templates) == 0 {
		t.Fatal("expected at least one skill workflow template")
	}
	cfgPath := writeStructureOnlyArbitreConfig(t, root, filepath.Join(t.TempDir(), "arbitre.yaml"))
	args := append([]string{"--config-file", cfgPath}, templates...)
	res := testkit.Run(t, testkit.RunOpts{Dir: root}, arbitreBin, args...)
	if res.ExitCode != 0 {
		t.Fatalf("arbitre on skill workflow templates failed (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
	}
}
