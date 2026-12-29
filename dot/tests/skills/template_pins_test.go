package skills_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"

	"github.com/fmind/dot/dot/internal/jsonc"
	"github.com/fmind/dot/dot/internal/repocheck"
	"github.com/fmind/dot/dot/internal/testkit"
)

var (
	pinInstallMiseRe   = regexp.MustCompile(`(?m)^MINIMUM_MISE_VERSION="([0-9.]+)"$`)
	pinTomlMinVerRe    = regexp.MustCompile(`(?m)^(min_version\s*=\s*")([^"]+)(")$`)
	pinTomlGoLineRe    = regexp.MustCompile(`^(go\s*=\s*")([^"]+)(")(.*)$`)
	pinTomlPyLineRe    = regexp.MustCompile(`^(python\s*=\s*")([^"]+)(")(.*)$`)
	pinTomlPyPIPyRe    = regexp.MustCompile(`^("pypi:[^"]+"\s*=\s*\{[^}\n]*\bpython\s*=\s*")([^"]+)(".*)$`)
	pinGoModDirRe      = regexp.MustCompile(`(?m)^(go\s+)(\d+\.\d+)(?:\.\d+)?(\s*)$`)
	pinPyScriptReqRe   = regexp.MustCompile(`(?m)^(# requires-python = ">=\s*)(\d+\.\d+)(".*)$`)
	pinTomlPyVerLineRe = regexp.MustCompile(`^(python-version\s*=\s*")([^"]+)(")(.*)$`)
	pinTomlSectionRe   = regexp.MustCompile(`^\s*\[([^\]]+)\]\s*$`)
	pinWfStepStartRe   = regexp.MustCompile(`^\s*-\s+`)
	pinWfActionSHARe   = regexp.MustCompile(`^[0-9a-f]{40}$`)
	pinWfMiseMinVerRe  = regexp.MustCompile(`^(\s+min_version:\s*")([^"]+)(")\s*$`)
	pinWfGcloudVerRe   = regexp.MustCompile(`^(\s+version:\s*)([0-9]+\.[0-9]+\.[0-9]+)\s*$`)
	pinWfDeployGcloud  = regexp.MustCompile(`^(\s+gcloud_version:\s*)([0-9]+\.[0-9]+\.[0-9]+)\s*$`)
	pinDfPyInstallRe   = regexp.MustCompile(`(uv python install )([0-9]+\.[0-9]+\.[0-9]+)`)
	pinDfUVDigestRe    = regexp.MustCompile(`(ghcr\.io/astral-sh/uv:)([0-9]+\.[0-9]+\.[0-9]+)(@sha256:[0-9a-f]{64})`)
	pinDfGoDigestRe    = regexp.MustCompile(`(golang:)([0-9]+\.[0-9]+)(-[^\s@]+@sha256:[0-9a-f]{64})`)
)

func checkTOMLSectionPin(text, section string, re *regexp.Regexp, want string, requireOne bool, label string, drifts *[]string) {
	curSection := ""
	matched := 0
	for line := range strings.SplitSeq(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if hdr := pinTomlSectionRe.FindStringSubmatch(trimmed); hdr != nil {
			curSection = strings.TrimSpace(hdr[1])
			continue
		}
		if curSection != section {
			continue
		}
		m := re.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		matched++
		if m[2] != want {
			*drifts = append(*drifts, fmt.Sprintf("%s: got %q != %q", label, m[2], want))
		}
	}
	if requireOne && matched != 1 {
		*drifts = append(*drifts, fmt.Sprintf("%s: expected 1 pin in [%s], found %d", label, section, matched))
	}
}

func checkSingleRegexPin(text string, re *regexp.Regexp, want, label string, drifts *[]string) {
	matches := re.FindAllStringSubmatch(text, -1)
	if len(matches) != 1 {
		*drifts = append(*drifts, fmt.Sprintf("%s: expected 1 pin, found %d", label, len(matches)))
		return
	}
	if matches[0][2] != want {
		*drifts = append(*drifts, fmt.Sprintf("%s: got %q != %q", label, matches[0][2], want))
	}
}

func checkWorkflowStepPin(text, actionPrefix string, lineRe *regexp.Regexp, want string) (drifts, missing int, seen bool) {
	inStep := false
	stepIndent := -1
	matchedCurrent := false
	closeStep := func() {
		if inStep && !matchedCurrent {
			missing++
		}
		inStep = false
		matchedCurrent = false
	}
	for line := range strings.SplitSeq(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if pinWfStepStartRe.MatchString(line) && (!inStep || indent <= stepIndent) {
			closeStep()
			stepIndent = indent
		}
		if strings.Contains(line, actionPrefix) {
			closeStep()
			inStep = true
			if pinWfStepStartRe.MatchString(line) || stepIndent < 0 {
				stepIndent = indent
			}
			seen = true
			continue
		}
		if !inStep {
			continue
		}
		m := lineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		matchedCurrent = true
		inStep = false
		if m[2] != want {
			drifts++
		}
	}
	closeStep()
	return drifts, missing, seen
}

func readDprintPlugins(t *testing.T, repoRoot *os.Root, rel string) []string {
	t.Helper()
	raw, err := repoRoot.ReadFile(filepath.FromSlash(rel))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	obj, err := jsonc.ParseObject(string(raw), rel, "jsonc")
	if err != nil {
		t.Fatalf("parse %s: %v", rel, err)
	}
	items, ok := obj["plugins"].([]any)
	if !ok {
		t.Fatalf("%s: missing plugins array", rel)
	}
	out := make([]string, 0, len(items))
	for _, it := range items {
		s, ok := it.(string)
		if !ok {
			t.Fatalf("%s: non-string entry in plugins array", rel)
		}
		out = append(out, s)
	}
	return out
}

func TestTemplatePinsMatchCanonicalRepoPins(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	repoRoot, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = repoRoot.Close() }()

	repoPins, err := repocheck.LoadCanonicalPins(root)
	if err != nil {
		t.Fatal(err)
	}
	wantMise := repoPins.MinMiseVersion
	wantPy := repoPins.Tools["python"]
	wantUV := repoPins.Tools["uv"]
	wantGoMinor := repoPins.CanonicalGoMinor
	wantPyMinor := repoPins.CanonicalPythonMinor
	if wantMise == "" || wantPy == "" || wantUV == "" || wantGoMinor == "" || wantPyMinor == "" {
		t.Fatalf("incomplete canonical pins: %+v", repoPins)
	}

	globalLockBytes, err := repoRoot.ReadFile(filepath.FromSlash("dot_config/mise/mise.lock"))
	if err != nil {
		t.Fatal(err)
	}
	globalLock, err := repocheck.ParseMiseLock(globalLockBytes)
	if err != nil {
		t.Fatal(err)
	}
	wantGcloud := repocheck.ReadSingleLockedVersion(globalLock, "gcloud")
	if wantGcloud == "" {
		t.Fatal("dot_config/mise/mise.lock: missing single gcloud entry")
	}

	readRel := func(rel string) string {
		t.Helper()
		b, rerr := repoRoot.ReadFile(filepath.FromSlash(rel))
		if rerr != nil {
			t.Fatalf("read %s: %v", rel, rerr)
		}
		return string(b)
	}

	var drifts []string

	// 1. install.sh MINIMUM_MISE_VERSION matches mise.toml min_version.
	if m := pinInstallMiseRe.FindStringSubmatch(readRel("install.sh")); len(m) < 2 || m[1] != wantMise {
		drifts = append(drifts, fmt.Sprintf("install.sh MINIMUM_MISE_VERSION mismatch (want %q)", wantMise))
	}

	// 2. Starter mise.toml templates match min_version.
	for _, rel := range []string{
		"skills/mise/templates/repo-core.toml",
		"skills/python/references/foundation/templates/mise.toml",
		"skills/go/references/foundation/templates/mise.toml",
		"skills/infra/references/opentofu/templates/mise.toml",
		"skills/docs/references/site/templates/mise.toml",
	} {
		checkSingleRegexPin(readRel(rel), pinTomlMinVerRe, wantMise, rel+" min_version", &drifts)
	}

	// 3. Repo and skill workflows pin consistent jdx/mise-action SHA, min_version, release age, and provenance.
	shas := make(map[string]string)
	miseWorkflows := make(map[string]bool)
	type wfDoc struct {
		Env  map[string]string `yaml:"env"`
		Jobs map[string]struct {
			Env   map[string]string `yaml:"env"`
			Steps []struct {
				Uses string            `yaml:"uses"`
				Env  map[string]string `yaml:"env"`
				With struct {
					Version           *string `yaml:"version"`
					MinimumReleaseAge any     `yaml:"minimum_release_age"`
					Cache             *bool   `yaml:"cache"`
				} `yaml:"with"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	for _, absPath := range testkit.WorkflowPaths(t) {
		relPath, rerr := filepath.Rel(root, absPath)
		if rerr != nil {
			t.Fatal(rerr)
		}
		rel := filepath.ToSlash(relPath)
		text := readRel(rel)
		var doc wfDoc
		if yerr := yaml.Unmarshal([]byte(text), &doc); yerr != nil {
			drifts = append(drifts, fmt.Sprintf("%s: invalid YAML: %v", rel, yerr))
			continue
		}
		for jobName, job := range doc.Jobs {
			for i, step := range job.Steps {
				after, ok := strings.CutPrefix(step.Uses, "jdx/mise-action@")
				if !ok {
					continue
				}
				miseWorkflows[rel] = true
				if !pinWfActionSHARe.MatchString(after) {
					drifts = append(drifts, fmt.Sprintf("%s:%s:%d: invalid jdx/mise-action SHA %q", rel, jobName, i, step.Uses))
					continue
				}
				shas[after] = rel
				if step.With.Version != nil {
					drifts = append(drifts, fmt.Sprintf("%s:%s:%d: unexpected version pin on jdx/mise-action", rel, jobName, i))
				}
				if step.With.MinimumReleaseAge != "2d" {
					drifts = append(drifts, fmt.Sprintf("%s:%s:%d: minimum_release_age = %v, want 2d", rel, jobName, i, step.With.MinimumReleaseAge))
				}
				if step.With.Cache != nil && !*step.With.Cache {
					if doc.Env["MISE_LOCKED_VERIFY_PROVENANCE"] != "1" && job.Env["MISE_LOCKED_VERIFY_PROVENANCE"] != "1" && step.Env["MISE_LOCKED_VERIFY_PROVENANCE"] != "1" {
						drifts = append(drifts, fmt.Sprintf("%s:%s:%d: cache: false requires MISE_LOCKED_VERIFY_PROVENANCE=1", rel, jobName, i))
					}
				}
			}
		}
		mc, mm, hasMise := checkWorkflowStepPin(text, "jdx/mise-action@", pinWfMiseMinVerRe, wantMise)
		if hasMise && mm > 0 {
			drifts = append(drifts, rel+": jdx/mise-action step missing min_version")
		}
		if hasMise && mc > 0 {
			drifts = append(drifts, fmt.Sprintf("%s: jdx/mise-action min_version differs from %q", rel, wantMise))
		}
		if rel == "skills/gcloud/references/cloud-run/templates/deploy.yml" {
			sc, sm, hasSetup := checkWorkflowStepPin(text, "google-github-actions/setup-gcloud@", pinWfGcloudVerRe, wantGcloud)
			dc, dm, hasDeploy := checkWorkflowStepPin(text, "google-github-actions/deploy-cloudrun@", pinWfDeployGcloud, wantGcloud)
			if !hasSetup || !hasDeploy {
				drifts = append(drifts, rel+": missing setup-gcloud or deploy-cloudrun step")
			}
			if sm > 0 || dm > 0 {
				drifts = append(drifts, rel+": setup-gcloud or deploy-cloudrun missing version pin")
			}
			if sc+dc > 0 {
				drifts = append(drifts, fmt.Sprintf("%s: gcloud version differs from %q", rel, wantGcloud))
			}
		}
	}
	if len(shas) > 1 {
		keys := make([]string, 0, len(shas))
		for k := range shas {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		drifts = append(drifts, "multiple jdx/mise-action SHAs: "+strings.Join(keys, ", "))
	}
	for _, reqWF := range []string{".github/workflows/cd.yml", ".github/workflows/ci.yml", ".github/workflows/security.yml"} {
		if !miseWorkflows[reqWF] {
			drifts = append(drifts, reqWF+": missing jdx/mise-action step")
		}
	}

	// 4. Language runtime pins across configs and starters.
	checkTOMLSectionPin(readRel("ty.toml"), "environment", pinTomlPyVerLineRe, wantPyMinor, true, "ty.toml environment.python-version", &drifts)
	checkTOMLSectionPin(readRel("mise.toml"), "tools", pinTomlPyPIPyRe, wantPyMinor, false, "mise.toml pypi python pin", &drifts)
	globalMise := readRel("dot_config/mise/config.toml")
	checkTOMLSectionPin(globalMise, "tools", pinTomlGoLineRe, wantGoMinor, true, "dot_config/mise/config.toml tools.go", &drifts)
	checkTOMLSectionPin(globalMise, "tools", pinTomlPyLineRe, wantPyMinor, true, "dot_config/mise/config.toml tools.python", &drifts)
	checkTOMLSectionPin(globalMise, "tools", pinTomlPyPIPyRe, wantPyMinor, false, "dot_config/mise/config.toml pypi python pin", &drifts)
	checkSingleRegexPin(readRel("dot/go.mod"), pinGoModDirRe, wantGoMinor, "dot/go.mod go", &drifts)
	checkSingleRegexPin(readRel("skills/go/references/foundation/templates/go.mod.template"), pinGoModDirRe, wantGoMinor, "go.mod.template go", &drifts)
	checkTOMLSectionPin(readRel("skills/go/references/foundation/templates/mise.toml"), "tools", pinTomlGoLineRe, wantGoMinor, true, "go starter tools.go", &drifts)
	checkTOMLSectionPin(readRel("skills/python/references/foundation/templates/mise.toml"), "tools", pinTomlPyLineRe, wantPyMinor, true, "python starter tools.python", &drifts)
	checkTOMLSectionPin(readRel("skills/docs/references/site/templates/mise.toml"), "tools", pinTomlPyLineRe, wantPyMinor, true, "docs starter tools.python", &drifts)
	checkSingleRegexPin(readRel("skills/python/references/script/templates/script.py"), pinPyScriptReqRe, wantPyMinor, "script.py requires-python", &drifts)

	// 5. Dockerfile templates match python, uv, and golang pins.
	checkSingleRegexPin(readRel("skills/infra/references/containerize/templates/Dockerfile.go"), pinDfGoDigestRe, wantGoMinor, "Dockerfile.go golang tag", &drifts)
	dfPy := readRel("skills/infra/references/containerize/templates/Dockerfile")
	checkSingleRegexPin(dfPy, pinDfPyInstallRe, wantPy, "Dockerfile uv python install", &drifts)
	checkSingleRegexPin(dfPy, pinDfUVDigestRe, wantUV, "Dockerfile ghcr.io/astral-sh/uv tag", &drifts)

	// 6. dprint template plugins match root dprint.jsonc.
	if !slices.Equal(readDprintPlugins(t, repoRoot, "dprint.jsonc"), readDprintPlugins(t, repoRoot, "skills/mise/templates/dprint.jsonc")) {
		drifts = append(drifts, "skills/mise/templates/dprint.jsonc: plugins differ from dprint.jsonc")
	}

	if len(drifts) > 0 {
		t.Fatalf("template pins out of sync:\n%s", strings.Join(drifts, "\n"))
	}
}
