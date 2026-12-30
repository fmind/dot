package skills_test

import (
	"encoding/json/v2"
	"fmt"
	"maps"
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
	pinInstallMiseRe   = regexp.MustCompile(`(?m)^(MINIMUM_MISE_VERSION=")([0-9.]+)(")$`)
	pinTomlGoLineRe    = regexp.MustCompile(`^(go\s*=\s*")([^"]+)(")(.*)$`)
	pinTomlPyLineRe    = regexp.MustCompile(`^(python\s*=\s*")([^"]+)(")(.*)$`)
	pinTomlPyPIPyRe    = regexp.MustCompile(`^("pypi:[^"]+"\s*=\s*\{[^}\n]*\bpython\s*=\s*")([^"]+)(".*)$`)
	pinGoModDirRe      = regexp.MustCompile(`(?m)^(go\s+)(\d+\.\d+)(?:\.\d+)?(\s*)$`)
	pinPyScriptReqRe   = regexp.MustCompile(`(?m)^(# requires-python = ">=\s*)(\d+\.\d+)(".*)$`)
	pinTomlPyVerLineRe = regexp.MustCompile(`^(python-version\s*=\s*")([^"]+)(")(.*)$`)
	pinTomlSectionRe   = regexp.MustCompile(`^\s*\[([^\]]+)\]\s*$`)
	pinWfActionSHARe   = regexp.MustCompile(`^[0-9a-f]{40}$`)
	pinWfMajorTagRe    = regexp.MustCompile(`^v[1-9][0-9]*$`)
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

func readDprintPlugins(t *testing.T, repoRoot *os.Root, rel string) []string {
	t.Helper()
	raw, err := repoRoot.ReadFile(filepath.FromSlash(rel))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	obj, err := jsonc.ParseObject(string(raw), rel, jsonc.FormatJSONC)
	if err != nil {
		t.Fatalf("parse %s: %v", rel, err)
	}
	rawPlugins, ok := obj["plugins"]
	if !ok || rawPlugins.Kind() != '[' {
		t.Fatalf("%s: missing plugins array", rel)
	}
	var out []string
	if err := json.Unmarshal(rawPlugins, &out); err != nil {
		t.Fatalf("%s: non-string entry in plugins array: %v", rel, err)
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
	wantGoMinor := repoPins.CanonicalGoMinor
	wantPyMinor := repoPins.CanonicalPythonMinor
	if wantMise == "" || wantGoMinor == "" || wantPyMinor == "" {
		t.Fatalf("incomplete canonical pins: %+v", repoPins)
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
	checkSingleRegexPin(readRel("install.sh"), pinInstallMiseRe, wantMise, "install.sh MINIMUM_MISE_VERSION", &drifts)

	// 2. Repo workflows stay SHA-pinned with min_version; skill templates stay structure-only (@vN, no min_version).
	repoShas := make(map[string]string)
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
					MinVersion        *string `yaml:"min_version"`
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
		isSkillTemplate := strings.HasPrefix(rel, "skills/")
		text := readRel(rel)
		var doc wfDoc
		if yerr := yaml.Unmarshal([]byte(text), &doc); yerr != nil {
			drifts = append(drifts, fmt.Sprintf("%s: invalid YAML: %v", rel, yerr))
			continue
		}
		for jobName, job := range doc.Jobs {
			for i, step := range job.Steps {
				if step.Uses == "" {
					continue
				}
				if isSkillTemplate {
					if _, ref, ok := strings.Cut(step.Uses, "@"); !ok || !pinWfMajorTagRe.MatchString(ref) {
						drifts = append(drifts, fmt.Sprintf("%s:%s:%d: skill workflow must use structure-only major tag (@vN), got %q", rel, jobName, i, step.Uses))
					}
				}
				if after, ok := strings.CutPrefix(step.Uses, "jdx/mise-action@"); ok {
					miseWorkflows[rel] = true
					if step.With.Version != nil {
						drifts = append(drifts, fmt.Sprintf("%s:%s:%d: unexpected version pin on jdx/mise-action", rel, jobName, i))
					}
					if isSkillTemplate {
						if step.With.MinVersion != nil {
							drifts = append(drifts, fmt.Sprintf("%s:%s:%d: skill workflow must omit min_version", rel, jobName, i))
						}
					} else {
						if !pinWfActionSHARe.MatchString(after) {
							drifts = append(drifts, fmt.Sprintf("%s:%s:%d: invalid jdx/mise-action SHA %q", rel, jobName, i, step.Uses))
							continue
						}
						repoShas[after] = rel
						if step.With.MinVersion == nil {
							drifts = append(drifts, rel+": jdx/mise-action step missing min_version")
						} else if *step.With.MinVersion != wantMise {
							drifts = append(drifts, fmt.Sprintf("%s: jdx/mise-action min_version %q differs from %q", rel, *step.With.MinVersion, wantMise))
						}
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
		}
	}
	if len(repoShas) > 1 {
		drifts = append(drifts, "multiple repo jdx/mise-action SHAs: "+strings.Join(slices.Sorted(maps.Keys(repoShas)), ", "))
	}
	for _, reqWF := range []string{".github/workflows/cd.yml", ".github/workflows/ci.yml", ".github/workflows/security.yml"} {
		if !miseWorkflows[reqWF] {
			drifts = append(drifts, reqWF+": missing jdx/mise-action step")
		}
	}

	// 3. Language runtime pins across repo configs and standalone script starter.
	checkTOMLSectionPin(readRel("ty.toml"), "environment", pinTomlPyVerLineRe, wantPyMinor, true, "ty.toml environment.python-version", &drifts)
	checkTOMLSectionPin(readRel("mise.toml"), "tools", pinTomlPyPIPyRe, wantPyMinor, false, "mise.toml pypi python pin", &drifts)
	globalMise := readRel("dot_config/mise/config.toml")
	checkTOMLSectionPin(globalMise, "tools", pinTomlGoLineRe, wantGoMinor, true, "dot_config/mise/config.toml tools.go", &drifts)
	checkTOMLSectionPin(globalMise, "tools", pinTomlPyLineRe, wantPyMinor, true, "dot_config/mise/config.toml tools.python", &drifts)
	checkTOMLSectionPin(globalMise, "tools", pinTomlPyPIPyRe, wantPyMinor, false, "dot_config/mise/config.toml pypi python pin", &drifts)
	checkSingleRegexPin(readRel("dot/go.mod"), pinGoModDirRe, wantGoMinor, "dot/go.mod go", &drifts)
	checkSingleRegexPin(readRel("skills/python/templates/script.py"), pinPyScriptReqRe, wantPyMinor, "script.py requires-python", &drifts)

	// 4. Skill templates stay durable (latest selectors, empty dprint plugins, non-digest Dockerfiles).
	checkTOMLSectionPin(readRel("skills/go/templates/mise.toml"), "tools", pinTomlGoLineRe, "latest", true, "go starter tools.go", &drifts)
	checkTOMLSectionPin(readRel("skills/go/templates/mise-lean.toml"), "tools", pinTomlGoLineRe, "latest", true, "go-lean starter tools.go", &drifts)
	checkTOMLSectionPin(readRel("skills/python/templates/mise.toml"), "tools", pinTomlPyLineRe, "latest", true, "python starter tools.python", &drifts)
	checkTOMLSectionPin(readRel("skills/docs/templates/site/mise.toml"), "tools", pinTomlPyLineRe, "latest", true, "docs starter tools.python", &drifts)

	if plugins := readDprintPlugins(t, repoRoot, "skills/mise/templates/dprint.jsonc.template"); len(plugins) != 0 {
		drifts = append(drifts, fmt.Sprintf("skills/mise/templates/dprint.jsonc.template: expected empty plugins [] (populated via dprint config add), got %v", plugins))
	}
	for _, dfRel := range []string{"skills/infra/templates/Dockerfile.go", "skills/infra/templates/Dockerfile.python"} {
		for line := range strings.SplitSeq(readRel(dfRel), "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(strings.ToUpper(trimmed), "FROM ") && strings.Contains(trimmed, "@sha256:") {
				drifts = append(drifts, dfRel+": structure-only Dockerfile FROM must not hardcode @sha256: digests: "+trimmed)
			}
		}
	}

	if len(drifts) > 0 {
		t.Fatalf("template pins out of sync:\n%s", strings.Join(drifts, "\n"))
	}
}
