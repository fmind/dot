package skills_test

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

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
	canonical := testkit.CanonicalMiseVersion(t)

	ci := readYAMLMap(t, filepath.Join(root, "skills/github/references/ci-cd/templates/ci.yml"))
	if _, ok := workflowTriggers(ci)["workflow_call"]; !ok {
		t.Fatal("ci.yml missing workflow_call trigger")
	}
	env, _ := ci["env"].(map[string]any)
	if env["MISE_LOCKED"] != "1" || env["UV_LOCKED"] != "1" || env["UV_NO_EDITABLE"] != "1" {
		t.Fatalf("ci.yml unexpected env: %v", env)
	}
	jobs, _ := ci["jobs"].(map[string]any)
	ciJob, _ := jobs["ci"].(map[string]any)
	ciPerms, _ := ci["permissions"].(map[string]any)
	assertCIGateSteps(t, ciJob, ciPerms)

	ciGo := readYAMLMap(t, filepath.Join(root, "skills/github/references/ci-cd/templates/ci-go.yml"))
	if _, ok := workflowTriggers(ciGo)["workflow_call"]; !ok {
		t.Fatal("ci-go.yml missing workflow_call trigger")
	}
	goEnv, _ := ciGo["env"].(map[string]any)
	if goEnv["GOTOOLCHAIN"] != "local" || goEnv["MISE_LOCKED"] != "1" {
		t.Fatalf("ci-go.yml unexpected env: %v", goEnv)
	}
	goJobs, _ := ciGo["jobs"].(map[string]any)
	goGate, _ := goJobs["ci"].(map[string]any)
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
			if _, hasVer := w["version"]; hasVer || w["min_version"] != canonical || w["minimum_release_age"] != "2d" || w["install_args"] != "${{ matrix.install_args }}" || !cache {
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
	goStrategy, _ := goGate["strategy"].(map[string]any)
	goMatrix, _ := goStrategy["matrix"].(map[string]any)
	goInclude, _ := goMatrix["include"].([]any)
	gotOS := make(map[string]bool)
	for _, raw := range goInclude {
		entry, _ := raw.(map[string]any)
		if osName, ok := entry["os"].(string); ok {
			gotOS[osName] = true
		}
	}
	for _, wantOS := range []string{"ubuntu-26.04", "macos-26", "windows-2025"} {
		if !gotOS[wantOS] {
			t.Fatalf("ci-go.yml matrix missing %s (got %v)", wantOS, gotOS)
		}
	}
}

func TestSecurityAndGoreleaserTemplatesPinAndAttest(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	canonical := testkit.CanonicalMiseVersion(t)

	sec := readYAMLMap(t, filepath.Join(root, "skills/github/references/ci-cd/templates/security.yml"))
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
			if _, hasVer := w["version"]; hasVer || w["min_version"] != canonical || w["minimum_release_age"] != "2d" || w["install_args"] != "--locked" || !hasCache || cache {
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

	cdGo := readYAMLMap(t, filepath.Join(root, "skills/github/references/ci-cd/templates/cd-goreleaser.yml"))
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
			if _, hasVer := w["version"]; hasVer || w["min_version"] != canonical || w["minimum_release_age"] != "2d" || w["install_args"] != "--locked -- gh go goreleaser" || !hasCache || cache {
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
	if pubTaps, _ := relJobs["publish-taps"].(map[string]any); pubTaps["if"] != "${{ !contains(github.ref_name, '-') }}" {
		t.Fatalf("cd-goreleaser.yml publish-taps must skip prereleases: %v", pubTaps["if"])
	}

	cdLib := readYAMLMap(t, filepath.Join(root, "skills/github/references/ci-cd/templates/cd-go-lib.yml"))
	libEnv, _ := cdLib["env"].(map[string]any)
	if libEnv["GOTOOLCHAIN"] != "local" || libEnv["MISE_LOCKED"] != "1" {
		t.Fatalf("cd-go-lib.yml bad env: %v", libEnv)
	}
	libJobs, _ := cdLib["jobs"].(map[string]any)
	libRel, _ := libJobs["release"].(map[string]any)
	libSteps, _ := libRel["steps"].([]any)
	hasLibSetup, hasProxy := false, false
	for _, raw := range libSteps {
		s, _ := raw.(map[string]any)
		if uses, ok := s["uses"].(string); ok && strings.HasPrefix(uses, "jdx/mise-action@") {
			w, _ := s["with"].(map[string]any)
			cache, hasCache := w["cache"].(bool)
			hasLibSetup = w["install_args"] == "--locked -- go" && hasCache && !cache
		}
		if env, ok := s["env"].(map[string]any); ok {
			if run, _ := s["run"].(string); env["GOPROXY"] == "https://proxy.golang.org" && strings.Contains(run, "go list -m") {
				_, hasProxy = env["TAG"]
			}
		}
	}
	if !hasLibSetup || !hasProxy {
		t.Fatalf("cd-go-lib.yml missing setup=%v proxy=%v", hasLibSetup, hasProxy)
	}
}

func TestReleaseTemplatesGatePublishersOnTaggedRevision(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	for _, rel := range []string{
		"skills/github/references/ci-cd/templates/cd-pypi.yml",
		"skills/github/references/ci-cd/templates/cd-go-lib.yml",
		"skills/github/references/ci-cd/templates/cd-goreleaser.yml",
		"skills/github/references/ci-cd/templates/cd-container.yml",
		"skills/github/references/ci-cd/templates/cd-pages.yml",
		"skills/gcloud/references/cloud-run/templates/deploy.yml",
	} {
		t.Run(filepath.Base(rel), func(t *testing.T) {
			t.Parallel()
			wf := readYAMLMap(t, filepath.Join(root, rel))
			jobs, _ := wf["jobs"].(map[string]any)
			wfPerms, _ := wf["permissions"].(map[string]any)
			gateName := "validate"
			if gate, ok := jobs["ci"].(map[string]any); ok {
				gateName = "ci"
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
			} else {
				gate, _ := jobs[gateName].(map[string]any)
				assertCIGateSteps(t, gate, wfPerms)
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

func TestContainerReleasePromotesOnlyAfterDigestVerification(t *testing.T) {
	t.Parallel()
	wf := readYAMLMap(t, filepath.Join(testkit.RepoRoot(t), "skills/github/references/ci-cd/templates/cd-container.yml"))
	jobs, _ := wf["jobs"].(map[string]any)
	dep, _ := jobs["deploy-container"].(map[string]any)
	steps, _ := dep["steps"].([]any)
	promoIdx := -1
	for i, raw := range steps {
		s, _ := raw.(map[string]any)
		if uses, _ := s["uses"].(string); strings.HasPrefix(uses, "docker/build-push-action@") {
			w, _ := s["with"].(map[string]any)
			if tags, _ := w["tags"].(string); !strings.HasSuffix(tags, ":candidate-${{ github.sha }}") {
				t.Fatalf("unexpected build tags: %q", tags)
			}
		}
		if s["name"] == "Promote verified image" {
			promoIdx = i
		}
		if cont, _ := s["continue-on-error"].(bool); cont {
			t.Fatalf("step %v has continue-on-error", s["name"])
		}
		if _, hasIf := s["if"]; hasIf {
			t.Fatalf("step %v has if", s["name"])
		}
	}
	for _, req := range []string{
		"Scan every platform",
		"Sign and verify image signature",
		"Attest and verify platform SBOMs",
		"Attest build provenance",
	} {
		idx := -1
		for i, raw := range steps {
			if s, _ := raw.(map[string]any); s["name"] == req {
				idx = i
			}
		}
		if idx < 0 || idx >= promoIdx {
			t.Fatalf("step %q (%d) must precede promotion (%d)", req, idx, promoIdx)
		}
	}
}

func TestRegistryPromotionPreservesDigestAndRejectsInvalidTags(t *testing.T) {
	t.Parallel()
	wf := readYAMLMap(t, filepath.Join(testkit.RepoRoot(t), "skills/github/references/ci-cd/templates/cd-container.yml"))
	jobs, _ := wf["jobs"].(map[string]any)
	dep, _ := jobs["deploy-container"].(map[string]any)
	steps, _ := dep["steps"].([]any)
	promoRun := ""
	for _, raw := range steps {
		if s, _ := raw.(map[string]any); s["name"] == "Promote verified image" {
			promoRun, _ = s["run"].(string)
		}
	}
	py := testkit.RequireNativeBinary(t, "python3")
	cases := []struct {
		releaseTag, latestTag string
		wantOK, wantLatest    bool
	}{
		{"v1.2.3", "v1.2.3", true, true},
		{"v1.2.3-rc.1", "v1.2.3", true, false},
		{"v1.1.0", "v1.2.3", true, false},
		{"v1.2.3\nINJECTED=value", "v1.2.3", false, false},
		{"v1/invalid", "v1.2.3", false, false},
		{"-invalid", "v1.2.3", false, false},
	}
	for _, tc := range cases {
		t.Run(strings.ReplaceAll(strings.ReplaceAll(tc.releaseTag, "\n", "_"), "/", "_"), func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			calls := filepath.Join(tmp, "calls.json")
			testkit.WriteExecutable(t, filepath.Join(tmp, "docker"), fmt.Sprintf("#!%s -IS\nimport json, os, sys\nfrom pathlib import Path\nPath(os.environ['CALLS']).write_text(json.dumps(sys.argv[1:]))\n", py), 0o755)
			image := "ghcr.io/example/project@sha256:" + strings.Repeat("a", 64)
			env := []string{
				"PATH=" + tmp + string(os.PathListSeparator) + "/usr/bin:/bin",
				"CALLS=" + calls,
				"IMAGE=" + image,
				"IMAGE_REPOSITORY=ghcr.io/example/project",
				"RELEASE_TAG=" + tc.releaseTag,
				"LATEST_TAG=" + tc.latestTag,
			}
			res := testkit.Run(t, testkit.RunOpts{Env: env}, "bash", "-e", "-o", "pipefail", "-c", promoRun)
			if !tc.wantOK {
				if res.ExitCode == 0 {
					t.Fatalf("expected failure for %q", tc.releaseTag)
				}
				if _, err := os.Stat(calls); err == nil {
					t.Fatal("docker should not be invoked on invalid tag")
				}
				return
			}
			if res.ExitCode != 0 {
				t.Fatalf("expected success for %q: %s", tc.releaseTag, res.Stderr)
			}
			data, err := os.ReadFile(calls)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			if err := json.Unmarshal(data, &got); err != nil {
				t.Fatal(err)
			}
			want := []string{"buildx", "imagetools", "create", "--prefer-index=false", "--tag", "ghcr.io/example/project:" + tc.releaseTag}
			if tc.wantLatest {
				want = append(want, "--tag", "ghcr.io/example/project:latest")
			}
			want = append(want, image)
			if diff := cmp.Diff(want, got); diff != "" {
				t.Fatalf("docker args mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestEveryPlatformIsVerifiedBeforeIndexPromotion(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	wf := readYAMLMap(t, filepath.Join(root, "skills/github/references/ci-cd/templates/cd-container.yml"))
	jobs, _ := wf["jobs"].(map[string]any)
	job, _ := jobs["deploy-container"].(map[string]any)
	jobEnv, _ := job["env"].(map[string]any)
	platforms, _ := jobEnv["PLATFORMS"].(string)
	steps, _ := job["steps"].([]any)
	start := -1
	for i, raw := range steps {
		if s, _ := raw.(map[string]any); s["name"] == "Resolve platform digests" {
			start = i
			break
		}
	}
	py := testkit.RequireNativeBinary(t, "python3")
	jq := testkit.RequireNativeBinary(t, "jq")

	for _, problem := range []string{
		"none", "variant-canon", "missing-arm64", "missing-platform", "unexpected-platform",
		"duplicate", "invalid-digest", "bad-platforms", "arm64-scan", "arm64-attestation", "older-release",
	} {
		t.Run(problem, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			amd64 := "sha256:" + strings.Repeat("a", 64)
			arm64 := "sha256:" + strings.Repeat("b", 64)
			index := "sha256:" + strings.Repeat("c", 64)
			manifests := []map[string]any{
				{"platform": map[string]any{"os": "linux", "architecture": "amd64"}, "digest": amd64},
				{"platform": map[string]any{"os": "linux", "architecture": "arm64"}, "digest": arm64},
			}
			switch problem {
			case "missing-arm64":
				manifests = manifests[:1]
			case "variant-canon":
				manifests[1]["platform"] = map[string]any{"os": "linux", "architecture": "arm64", "variant": "v8"}
			case "missing-platform":
				delete(manifests[1], "platform")
			case "unexpected-platform":
				manifests[1]["platform"] = map[string]any{"os": "linux", "architecture": "s390x"}
			case "duplicate":
				manifests = append(manifests, manifests[0])
			case "invalid-digest":
				manifests[1]["digest"] = "sha256:bad\nINJECTED=value"
			}
			manifests = append(manifests, map[string]any{
				"platform":    map[string]any{"os": "unknown", "architecture": "unknown"},
				"digest":      index,
				"annotations": map[string]any{"vnd.docker.reference.type": "attestation-manifest"},
			})
			regPath := writeFile(t, tmp, "registry.json", mustJSON(t, map[string]any{"manifests": manifests}))
			shim := fmt.Sprintf(`#!%s -IS
import json, os, sys
from pathlib import Path
name, args = Path(sys.argv[0]).name, sys.argv[1:]
with Path(os.environ["CALLS"]).open("a") as stream:
    stream.write(json.dumps([name, *args]) + "\n")
if name == "docker" and "inspect" in args:
    print(Path(os.environ["REGISTRY"]).read_text())
if name == "trivy" and "--format" not in args and args[-1].endswith(os.environ["ARM64"]) and os.environ["PROBLEM"] == "arm64-scan":
    sys.exit(1)
if name == "trivy" and "--output" in args:
    Path(args[args.index("--output") + 1]).write_text(json.dumps({"subject": args[-1]}))
if name == "cosign" and args[0] == "attest":
    assert json.loads(Path(args[args.index("--predicate") + 1]).read_text())["subject"] == args[-1]
if name == "cosign" and args[0] == "verify-attestation" and args[-1].endswith(os.environ["ARM64"]) and os.environ["PROBLEM"] == "arm64-attestation":
    sys.exit(1)
if name == "gh":
    print("refs/tags/v1.0.0")
    print("refs/tags/v1.2.3")
    if os.environ["PROBLEM"] == "older-release":
        print("refs/tags/v1.10.0")
    print("refs/tags/v2.0.0-rc.1")
`, py)
			for _, name := range []string{"docker", "trivy", "cosign", "gh"} {
				testkit.WriteExecutable(t, filepath.Join(tmp, name), shim, 0o755)
			}
			ghOut := writeFile(t, tmp, "github_output", "")
			callsPath := filepath.Join(tmp, "calls.jsonl")
			runPlatforms := platforms
			if problem == "bad-platforms" {
				runPlatforms = "linux/amd64;evil"
			}
			env := []string{
				"PATH=" + tmp + string(os.PathListSeparator) + filepath.Dir(jq) + string(os.PathListSeparator) + filepath.Dir(py) + string(os.PathListSeparator) + "/usr/bin:/bin",
				"RUNNER_TEMP=" + tmp,
				"GITHUB_OUTPUT=" + ghOut,
				"GITHUB_REPOSITORY=example/project",
				"GH_TOKEN=fixture",
				"CALLS=" + callsPath,
				"REGISTRY=" + regPath,
				"PROBLEM=" + problem,
				"ARM64=" + arm64,
				"IMAGE=ghcr.io/example/project@" + index,
				"IMAGE_REPOSITORY=ghcr.io/example/project",
				"PLATFORMS=" + runPlatforms,
				"IDENTITY=fixture",
				"ISSUER=fixture",
				"RELEASE_TAG=v1.2.3",
			}
			lastCode := 0
			lastErr := ""
			for _, raw := range steps[start:] {
				s, _ := raw.(map[string]any)
				run, ok := s["run"].(string)
				if !ok {
					continue
				}
				res := testkit.Run(t, testkit.RunOpts{Dir: tmp, Env: env}, "bash", "-e", "-o", "pipefail", "-c", run)
				lastCode = res.ExitCode
				lastErr = res.Stderr
				if lastCode != 0 {
					break
				}
				if s["id"] == "latest" {
					outBytes, _ := os.ReadFile(ghOut)
					for _, line := range splitLines(string(outBytes)) {
						if after, ok := strings.CutPrefix(line, "tag="); ok {
							env = testkit.EnvWith(env, "LATEST_TAG="+after)
						}
					}
				}
			}
			wantOK := problem == "none" || problem == "variant-canon" || problem == "older-release"
			if (lastCode == 0) != wantOK {
				t.Fatalf("problem=%s code=%d wantOK=%v stderr=%s", problem, lastCode, wantOK, lastErr)
			}
			callsBytes, _ := os.ReadFile(callsPath)
			var promoted [][]string
			for _, line := range splitLines(string(callsBytes)) {
				if line == "" {
					continue
				}
				var call []string
				if err := json.Unmarshal([]byte(line), &call); err != nil {
					t.Fatal(err)
				}
				if len(call) >= 4 && call[0] == "docker" && call[1] == "buildx" && call[2] == "imagetools" && call[3] == "create" {
					promoted = append(promoted, call)
				}
				if problem == "arm64-scan" && call[0] == "cosign" {
					t.Fatalf("cosign must not run after failed scan: %v", call)
				}
			}
			if (len(promoted) > 0) != wantOK {
				t.Fatalf("problem=%s promoted=%v wantOK=%v", problem, promoted, wantOK)
			}
			if problem == "none" && !slices.Contains(promoted[0], "ghcr.io/example/project:latest") {
				t.Fatalf("expected latest tag in %v", promoted[0])
			}
			if problem == "older-release" && slices.Contains(promoted[0], "ghcr.io/example/project:latest") {
				t.Fatalf("older release must not move latest: %v", promoted[0])
			}
		})
	}
}

func TestDocsAndTofuWorkflowContracts(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)

	docs := readYAMLMap(t, filepath.Join(root, "skills/docs/references/site/templates/docs.yml"))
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

	tofu := readYAMLMap(t, filepath.Join(root, "skills/infra/references/opentofu/templates/tofu.yml"))
	tofuEnv, _ := tofu["env"].(map[string]any)
	if tofuEnv["MISE_LOCKED"] != "1" || tofuEnv["MISE_LOCKED_VERIFY_PROVENANCE"] != "1" {
		t.Fatalf("tofu.yml unexpected env: %v", tofuEnv)
	}
	tofuJobs, _ := tofu["jobs"].(map[string]any)
	plan, _ := tofuJobs["plan"].(map[string]any)
	apply, _ := tofuJobs["apply"].(map[string]any)
	if plan["needs"] != "validate" || apply["needs"] != "plan" {
		t.Fatalf("tofu.yml job chain broken: plan=%v apply=%v", plan["needs"], apply["needs"])
	}
	if apply["environment"] != "production" {
		t.Fatalf("tofu.yml apply must target production environment: %v", apply["environment"])
	}
	applyIf, _ := apply["if"].(string)
	if !strings.Contains(applyIf, "workflow_dispatch") || !strings.Contains(applyIf, "inputs.apply == true") {
		t.Fatalf("tofu.yml apply must require manual workflow_dispatch apply=true: %s", applyIf)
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
	res := testkit.Run(t, testkit.RunOpts{Dir: root}, arbitreBin, templates...)
	if res.ExitCode != 0 {
		t.Fatalf("arbitre on skill workflow templates failed (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
	}
}
