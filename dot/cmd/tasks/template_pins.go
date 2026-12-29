package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/jsonc"
	"github.com/fmind/dot/dot/internal/repocheck"
)

const (
	dockerfilePyTemplate  = "skills/infra/references/containerize/templates/Dockerfile"
	dockerfileGoTemplate  = "skills/infra/references/containerize/templates/Dockerfile.go"
	globalMiseConfigPath  = "dot_config/mise/config.toml"
	goStarterMisePath     = "skills/go/references/foundation/templates/mise.toml"
	goStarterModPath      = "skills/go/references/foundation/templates/go.mod.template"
	pythonStarterMisePath = "skills/python/references/foundation/templates/mise.toml"
	docsStarterMisePath   = "skills/docs/references/site/templates/mise.toml"
	pythonScriptTmplPath  = "skills/python/references/script/templates/script.py"
	dprintTemplatePath    = "skills/mise/templates/dprint.jsonc"
)

var (
	starterMiseTemplates = []string{
		"skills/mise/templates/repo-core.toml",
		pythonStarterMisePath,
		goStarterMisePath,
		"skills/infra/references/opentofu/templates/mise.toml",
		docsStarterMisePath,
	}
	cloudRunDeployTemplates = []string{
		"skills/gcloud/references/cloud-run/templates/deploy.yml",
	}
	requiredMiseActionWorkflows = []string{
		".github/workflows/cd.yml",
		".github/workflows/ci.yml",
		".github/workflows/security.yml",
	}

	installMiseVerRe   = regexp.MustCompile(`(?m)^MINIMUM_MISE_VERSION="([0-9.]+)"$`)
	tomlMinVerLineRe   = regexp.MustCompile(`(?m)^(min_version\s*=\s*")([^"]+)(")$`)
	tomlGoLineRe       = regexp.MustCompile(`^(go\s*=\s*")([^"]+)(")(.*)$`)
	tomlPyLineRe       = regexp.MustCompile(`^(python\s*=\s*")([^"]+)(")(.*)$`)
	tomlPyPIPyPinRe    = regexp.MustCompile(`^("pypi:[^"]+"\s*=\s*\{[^}\n]*\bpython\s*=\s*")([^"]+)(".*)$`)
	goModDirectiveRe   = regexp.MustCompile(`(?m)^(go\s+)(\d+\.\d+)(?:\.\d+)?(\s*)$`)
	pyScriptReqRe      = regexp.MustCompile(`(?m)^(# requires-python = ">=\s*)(\d+\.\d+)(".*)$`)
	tomlPyVerLineRe    = regexp.MustCompile(`^(python-version\s*=\s*")([^"]+)(")(.*)$`)
	tomlSectionHdrRe   = regexp.MustCompile(`^\s*\[([^\]]+)\]\s*$`)
	wfStepStartRe      = regexp.MustCompile(`^\s*-\s+`)
	wfMiseActionSHARe  = regexp.MustCompile(`^[0-9a-f]{40}$`)
	wfMiseMinVerLineRe = regexp.MustCompile(`^(\s+min_version:\s*")([^"]+)(")\s*$`)
	wfGcloudVerLineRe  = regexp.MustCompile(`^(\s+version:\s*)([0-9]+\.[0-9]+\.[0-9]+)\s*$`)
	wfDeployGcloudRe   = regexp.MustCompile(`^(\s+gcloud_version:\s*)([0-9]+\.[0-9]+\.[0-9]+)\s*$`)
	dfPythonInstallRe  = regexp.MustCompile(`(uv python install )([0-9]+\.[0-9]+\.[0-9]+)`)
	dfUVDigestPinRe    = regexp.MustCompile(`(ghcr\.io/astral-sh/uv:)([0-9]+\.[0-9]+\.[0-9]+)(@sha256:[0-9a-f]{64})`)
	dfGoDigestPinRe    = regexp.MustCompile(`(golang:)([0-9]+\.[0-9]+)(-[^\s@]+@sha256:[0-9a-f]{64})`)
	dprintPluginsRe    = regexp.MustCompile(`(?s)"plugins"\s*:\s*\[.*?\]`)
)

type canonicalPins struct {
	mise    string
	gcloud  string
	python  string
	uv      string
	goMinor string
	pyMinor string
}

func loadCanonicalPins(root string, repoRoot *os.Root) (canonicalPins, error) {
	repoPins, err := repocheck.LoadCanonicalPins(root)
	if err != nil {
		return canonicalPins{}, err
	}
	if repoPins.MinMiseVersion == "" {
		return canonicalPins{}, errors.New("mise.toml: missing min_version")
	}
	pins := canonicalPins{
		mise:    repoPins.MinMiseVersion,
		python:  repoPins.Tools["python"],
		uv:      repoPins.Tools["uv"],
		goMinor: repoPins.CanonicalGoMinor,
		pyMinor: repoPins.CanonicalPythonMinor,
	}
	if pins.python == "" {
		return canonicalPins{}, errors.New("mise.lock: expected exactly 1 entry for tool \"python\"")
	}
	if pins.uv == "" {
		return canonicalPins{}, errors.New("mise.lock: expected exactly 1 entry for tool \"uv\"")
	}
	if pins.goMinor == "" {
		return canonicalPins{}, errors.New("mise.lock: expected exactly 1 entry for tool \"go\"")
	}

	installBytes, err := repoRoot.ReadFile("install.sh")
	if err != nil {
		return pins, fmt.Errorf("read install.sh: %w", err)
	}
	m := installMiseVerRe.FindSubmatch(installBytes)
	if m == nil {
		return pins, errors.New("install.sh: missing MINIMUM_MISE_VERSION")
	}
	if string(m[1]) != pins.mise {
		return pins, fmt.Errorf("install.sh MINIMUM_MISE_VERSION=%q does not match mise.toml min_version=%q", string(m[1]), pins.mise)
	}

	lockBytes, err := repoRoot.ReadFile(filepath.FromSlash("dot_config/mise/mise.lock"))
	if err != nil {
		return pins, fmt.Errorf("read dot_config/mise/mise.lock: %w", err)
	}
	lock, err := repocheck.ParseMiseLock(lockBytes)
	if err != nil {
		return pins, fmt.Errorf("parse dot_config/mise/mise.lock: %w", err)
	}
	pins.gcloud = repocheck.ReadSingleLockedVersion(lock, "gcloud")
	if pins.gcloud == "" {
		return pins, errors.New("dot_config/mise/mise.lock: expected exactly 1 entry for tool \"gcloud\"")
	}
	return pins, nil
}

func isGitHubWorkflowFile(p string) bool {
	data, err := os.ReadFile(p) //nolint:gosec // G304: bounded repo YAML discovery
	if err != nil {
		return false
	}
	var doc struct {
		Jobs *map[string]yaml.Node `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return true // Keep invalid YAML in scope so inspectWorkflowMiseActions reports it.
	}
	return doc.Jobs != nil
}

func discoverWorkflowFiles(root string) []string {
	var paths []string
	ghDir := filepath.Join(root, ".github/workflows")
	if entries, err := os.ReadDir(ghDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() && (filepath.Ext(e.Name()) == ".yml" || filepath.Ext(e.Name()) == ".yaml") {
				paths = append(paths, filepath.ToSlash(filepath.Join(".github/workflows", e.Name())))
			}
		}
	}
	skillsDir := filepath.Join(root, "skills")
	_ = filepath.WalkDir(skillsDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil //nolint:nilerr // skip unreadable directories during workflow scan
		}
		ext := filepath.Ext(p)
		if ext != ".yml" && ext != ".yaml" {
			return nil
		}
		rel := relativePOSIX(root, p)
		if slices.Contains(strings.Split(rel, "/"), "templates") && isGitHubWorkflowFile(p) {
			paths = append(paths, rel)
		}
		return nil
	})
	slices.Sort(paths)
	return slices.Compact(paths)
}

type stepPinState struct {
	inStep         bool
	stepIndent     int
	matchedCurrent bool
	drifts         int
	missing        int
	seen           bool
}

func (s *stepPinState) closeStep() {
	if s.inStep && !s.matchedCurrent {
		s.missing++
	}
	s.inStep = false
	s.matchedCurrent = false
}

func (s *stepPinState) processLine(line, actionPrefix string, lineRe *regexp.Regexp, want string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return line, false
	}
	indent := len(line) - len(strings.TrimLeft(line, " "))
	if wfStepStartRe.MatchString(line) && (!s.inStep || indent <= s.stepIndent) {
		s.closeStep()
		s.stepIndent = indent
	}
	if strings.Contains(line, actionPrefix) {
		s.closeStep()
		s.inStep = true
		if wfStepStartRe.MatchString(line) || s.stepIndent < 0 {
			s.stepIndent = indent
		}
		s.seen = true
		return line, false
	}
	if !s.inStep {
		return line, false
	}
	m := lineRe.FindStringSubmatchIndex(line)
	if m == nil {
		return line, false
	}
	s.matchedCurrent = true
	s.inStep = false
	if line[m[4]:m[5]] == want {
		return line, false
	}
	s.drifts++
	return line[:m[4]] + want + line[m[5]:], true
}

func syncWorkflowStepPins(text, actionPrefix string, lineRe *regexp.Regexp, want string) (updated string, drifts, missing int, seen bool) {
	lines := strings.Split(text, "\n")
	state := stepPinState{stepIndent: -1}
	for i, line := range lines {
		if next, changed := state.processLine(line, actionPrefix, lineRe, want); changed {
			lines[i] = next
		}
	}
	state.closeStep()
	return strings.Join(lines, "\n"), state.drifts, state.missing, state.seen
}

func writeTemplateIfChanged(root, rel, updated, original string, mode os.FileMode) error {
	if updated == original {
		return nil
	}
	return fsx.WriteAtomicFile(filepath.Join(root, filepath.FromSlash(rel)), []byte(updated), mode)
}

func inspectTemplateFile(repoRoot *os.Root, rel string) (string, os.FileMode, error) {
	native := filepath.FromSlash(rel)
	info, err := repoRoot.Stat(native)
	if err != nil {
		return "", 0, err
	}
	data, err := repoRoot.ReadFile(native)
	if err != nil {
		return "", 0, err
	}
	return string(data), info.Mode().Perm(), nil
}

func checkStarterMiseTemplates(repoRoot *os.Root, root, wantMise string, sync bool, drifts, updated *[]string) error {
	for _, rel := range starterMiseTemplates {
		orig, mode, err := inspectTemplateFile(repoRoot, rel)
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		m := tomlMinVerLineRe.FindStringSubmatch(orig)
		if m == nil {
			*drifts = append(*drifts, rel+": missing min_version")
			continue
		}
		if m[2] == wantMise {
			continue
		}
		if !sync {
			*drifts = append(*drifts, fmt.Sprintf("%s: min_version %q != %q", rel, m[2], wantMise))
			continue
		}
		next := tomlMinVerLineRe.ReplaceAllString(orig, "${1}"+wantMise+"${3}")
		if err := writeTemplateIfChanged(root, rel, next, orig, mode); err != nil {
			return err
		}
		*updated = append(*updated, rel)
	}
	return nil
}

func checkCloudRunDeployPins(rel, text string, pins canonicalPins, sync bool, drifts *[]string) (string, bool) {
	next, setupCount, setupMissing, hasSetup := syncWorkflowStepPins(text, "google-github-actions/setup-gcloud@", wfGcloudVerLineRe, pins.gcloud)
	next, deployCount, deployMissing, hasDeploy := syncWorkflowStepPins(next, "google-github-actions/deploy-cloudrun@", wfDeployGcloudRe, pins.gcloud)
	if !hasSetup || !hasDeploy {
		*drifts = append(*drifts, rel+": missing setup-gcloud or deploy-cloudrun step")
		return text, false
	}
	if setupMissing > 0 {
		*drifts = append(*drifts, rel+": setup-gcloud step missing version")
	}
	if deployMissing > 0 {
		*drifts = append(*drifts, rel+": deploy-cloudrun step missing gcloud_version")
	}
	if setupCount+deployCount > 0 && !sync {
		*drifts = append(*drifts, fmt.Sprintf("%s: gcloud version differs from %q", rel, pins.gcloud))
	}
	return next, true
}

type workflowDoc struct {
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

func inspectWorkflowMiseActions(rel, text string, shas map[string]string, workflows map[string]bool, drifts *[]string) {
	var doc workflowDoc
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		*drifts = append(*drifts, fmt.Sprintf("%s: invalid YAML: %v", rel, err))
		return
	}
	for name, job := range doc.Jobs {
		for i, step := range job.Steps {
			after, ok := strings.CutPrefix(step.Uses, "jdx/mise-action@")
			if !ok {
				continue
			}
			workflows[rel] = true
			if !wfMiseActionSHARe.MatchString(after) {
				*drifts = append(*drifts, fmt.Sprintf("%s:%s:%d: invalid jdx/mise-action SHA %q", rel, name, i, step.Uses))
				continue
			}
			shas[after] = rel
			if step.With.Version != nil {
				*drifts = append(*drifts, fmt.Sprintf("%s:%s:%d: unexpected exact version pin on jdx/mise-action", rel, name, i))
			}
			if step.With.MinimumReleaseAge != "2d" {
				*drifts = append(*drifts, fmt.Sprintf("%s:%s:%d: jdx/mise-action minimum_release_age = %v, want \"2d\"", rel, name, i, step.With.MinimumReleaseAge))
			}
			if step.With.Cache != nil && !*step.With.Cache {
				if doc.Env["MISE_LOCKED_VERIFY_PROVENANCE"] != "1" && job.Env["MISE_LOCKED_VERIFY_PROVENANCE"] != "1" && step.Env["MISE_LOCKED_VERIFY_PROVENANCE"] != "1" {
					*drifts = append(*drifts, fmt.Sprintf("%s:%s:%d: jdx/mise-action cache: false requires MISE_LOCKED_VERIFY_PROVENANCE=\"1\"", rel, name, i))
				}
			}
		}
	}
}

func validateWorkflowMiseActionSummary(shas map[string]string, miseWorkflows map[string]bool, drifts *[]string) {
	if len(shas) > 1 {
		keys := make([]string, 0, len(shas))
		for k := range shas {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		*drifts = append(*drifts, "workflows use multiple jdx/mise-action SHAs: "+strings.Join(keys, ", "))
	}
	for _, repoWF := range requiredMiseActionWorkflows {
		if !miseWorkflows[repoWF] {
			*drifts = append(*drifts, repoWF+": missing jdx/mise-action step")
		}
	}
}

func checkWorkflowTemplates(repoRoot *os.Root, root string, pins canonicalPins, sync bool, drifts, updated *[]string) error {
	shas := make(map[string]string)
	miseWorkflows := make(map[string]bool)
	for _, rel := range discoverWorkflowFiles(root) {
		orig, mode, err := inspectTemplateFile(repoRoot, rel)
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		inspectWorkflowMiseActions(rel, orig, shas, miseWorkflows, drifts)
		next, miseCount, miseMissing, hasMise := syncWorkflowStepPins(orig, "jdx/mise-action@", wfMiseMinVerLineRe, pins.mise)
		if hasMise && miseMissing > 0 {
			*drifts = append(*drifts, rel+": jdx/mise-action step missing min_version")
		}
		if hasMise && miseCount > 0 && !sync {
			*drifts = append(*drifts, fmt.Sprintf("%s: jdx/mise-action min_version differs from %q", rel, pins.mise))
		}
		if slices.Contains(cloudRunDeployTemplates, rel) {
			var ok bool
			next, ok = checkCloudRunDeployPins(rel, next, pins, sync, drifts)
			if !ok {
				continue
			}
		}
		if sync && next != orig {
			if err := writeTemplateIfChanged(root, rel, next, orig, mode); err != nil {
				return err
			}
			*updated = append(*updated, rel)
		}
	}
	validateWorkflowMiseActionSummary(shas, miseWorkflows, drifts)
	return nil
}

func syncRegexPin(text string, re *regexp.Regexp, want, repl, label string, sync bool, drifts *[]string) (string, bool) {
	matches := re.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		*drifts = append(*drifts, label+": pin not found")
		return text, false
	}
	if len(matches) > 1 {
		*drifts = append(*drifts, fmt.Sprintf("%s: expected 1 pin, found %d", label, len(matches)))
		return text, false
	}
	if matches[0][2] == want {
		return text, false
	}
	if !sync {
		*drifts = append(*drifts, fmt.Sprintf("%s: got %q != %q", label, matches[0][2], want))
		return text, false
	}
	return re.ReplaceAllString(text, repl), true
}

func syncTOMLSectionPins(text, section string, re *regexp.Regexp, want string, requireOne bool, label string, sync bool, drifts *[]string) (string, bool) {
	lines := strings.Split(text, "\n")
	curSection := ""
	matched := 0
	changed := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if hdr := tomlSectionHdrRe.FindStringSubmatch(trimmed); hdr != nil {
			curSection = strings.TrimSpace(hdr[1])
			continue
		}
		if curSection != section {
			continue
		}
		idx := re.FindStringSubmatchIndex(line)
		if idx == nil {
			continue
		}
		matched++
		got := line[idx[4]:idx[5]]
		if got == want {
			continue
		}
		if !sync {
			*drifts = append(*drifts, fmt.Sprintf("%s: got %q != %q", label, got, want))
			continue
		}
		lines[i] = line[:idx[4]] + want + line[idx[5]:]
		changed = true
	}
	if requireOne && matched != 1 {
		*drifts = append(*drifts, fmt.Sprintf("%s: expected 1 pin in [%s], found %d", label, section, matched))
		return text, false
	}
	return strings.Join(lines, "\n"), changed
}

func applyLanguagePinFile(repoRoot *os.Root, root, rel string, sync bool, updated *[]string, mutate func(string) (string, bool)) error {
	orig, mode, err := inspectTemplateFile(repoRoot, rel)
	if err != nil {
		return fmt.Errorf("%s: %w", rel, err)
	}
	next, changed := mutate(orig)
	if !sync || !changed || next == orig {
		return nil
	}
	if err := writeTemplateIfChanged(root, rel, next, orig, mode); err != nil {
		return err
	}
	*updated = append(*updated, rel)
	return nil
}

func checkLanguageAndGovulncheckPins(repoRoot *os.Root, root string, pins canonicalPins, sync bool, drifts, updated, reminders *[]string) error {
	specs := []struct {
		rel string
		fn  func(string) (string, bool)
	}{
		{
			rel: "ty.toml",
			fn: func(s string) (string, bool) {
				return syncTOMLSectionPins(s, "environment", tomlPyVerLineRe, pins.pyMinor, true, "ty.toml environment.python-version", sync, drifts)
			},
		},
		{
			rel: "mise.toml",
			fn: func(s string) (string, bool) {
				return syncTOMLSectionPins(s, "tools", tomlPyPIPyPinRe, pins.pyMinor, false, "mise.toml pypi python pin", sync, drifts)
			},
		},
		{
			rel: globalMiseConfigPath,
			fn: func(s string) (string, bool) {
				s1, c1 := syncTOMLSectionPins(s, "tools", tomlGoLineRe, pins.goMinor, true, globalMiseConfigPath+" tools.go", sync, drifts)
				s2, c2 := syncTOMLSectionPins(s1, "tools", tomlPyLineRe, pins.pyMinor, true, globalMiseConfigPath+" tools.python", sync, drifts)
				s3, c3 := syncTOMLSectionPins(s2, "tools", tomlPyPIPyPinRe, pins.pyMinor, false, globalMiseConfigPath+" pypi python pin", sync, drifts)
				return s3, c1 || c2 || c3
			},
		},
		{
			rel: "dot/go.mod",
			fn: func(s string) (string, bool) {
				return syncRegexPin(s, goModDirectiveRe, pins.goMinor, "${1}"+pins.goMinor+"${3}", "dot/go.mod go", sync, drifts)
			},
		},
		{
			rel: goStarterModPath,
			fn: func(s string) (string, bool) {
				return syncRegexPin(s, goModDirectiveRe, pins.goMinor, "${1}"+pins.goMinor+"${3}", goStarterModPath+" go", sync, drifts)
			},
		},
		{
			rel: goStarterMisePath,
			fn: func(s string) (string, bool) {
				return syncTOMLSectionPins(s, "tools", tomlGoLineRe, pins.goMinor, true, goStarterMisePath+" tools.go", sync, drifts)
			},
		},
		{
			rel: pythonStarterMisePath,
			fn: func(s string) (string, bool) {
				return syncTOMLSectionPins(s, "tools", tomlPyLineRe, pins.pyMinor, true, pythonStarterMisePath+" tools.python", sync, drifts)
			},
		},
		{
			rel: docsStarterMisePath,
			fn: func(s string) (string, bool) {
				return syncTOMLSectionPins(s, "tools", tomlPyLineRe, pins.pyMinor, true, docsStarterMisePath+" tools.python", sync, drifts)
			},
		},
		{
			rel: pythonScriptTmplPath,
			fn: func(s string) (string, bool) {
				return syncRegexPin(s, pyScriptReqRe, pins.pyMinor, "${1}"+pins.pyMinor+"${3}", pythonScriptTmplPath+" requires-python", sync, drifts)
			},
		},
	}
	for _, spec := range specs {
		if err := applyLanguagePinFile(repoRoot, root, spec.rel, sync, updated, spec.fn); err != nil {
			return err
		}
	}
	dfGo, _, err := inspectTemplateFile(repoRoot, dockerfileGoTemplate)
	if err != nil {
		return fmt.Errorf("%s: %w", dockerfileGoTemplate, err)
	}
	m := dfGoDigestPinRe.FindStringSubmatch(dfGo)
	if m == nil {
		*drifts = append(*drifts, dockerfileGoTemplate+": missing digest-pinned golang image")
		return nil
	}
	if m[2] != pins.goMinor {
		msg := fmt.Sprintf("%s: golang tag %q != %q (refresh tag and @sha256: digest together)", dockerfileGoTemplate, m[2], pins.goMinor)
		if sync {
			*reminders = append(*reminders, msg)
		} else {
			*drifts = append(*drifts, msg)
		}
	}
	return nil
}

func checkDockerfilePythonPin(orig, root string, mode os.FileMode, wantPy string, sync bool, drifts, updated *[]string) error {
	pyMatch := dfPythonInstallRe.FindStringSubmatch(orig)
	if pyMatch == nil {
		*drifts = append(*drifts, dockerfilePyTemplate+": missing uv python install pin")
		return nil
	}
	if pyMatch[2] == wantPy {
		return nil
	}
	if !sync {
		*drifts = append(*drifts, fmt.Sprintf("%s: python pin %q != %q", dockerfilePyTemplate, pyMatch[2], wantPy))
		return nil
	}
	next := dfPythonInstallRe.ReplaceAllString(orig, "${1}"+wantPy)
	if err := writeTemplateIfChanged(root, dockerfilePyTemplate, next, orig, mode); err != nil {
		return err
	}
	*updated = append(*updated, dockerfilePyTemplate)
	return nil
}

func checkDockerfileTemplates(repoRoot *os.Root, root string, pins canonicalPins, sync bool, drifts, updated, reminders *[]string) error {
	orig, mode, err := inspectTemplateFile(repoRoot, dockerfilePyTemplate)
	if err != nil {
		return fmt.Errorf("%s: %w", dockerfilePyTemplate, err)
	}
	if err := checkDockerfilePythonPin(orig, root, mode, pins.python, sync, drifts, updated); err != nil {
		return err
	}
	uvMatch := dfUVDigestPinRe.FindStringSubmatch(orig)
	if uvMatch == nil {
		*drifts = append(*drifts, dockerfilePyTemplate+": missing digest-pinned ghcr.io/astral-sh/uv image")
		return nil
	}
	if uvMatch[2] != pins.uv {
		msg := fmt.Sprintf("%s: ghcr.io/astral-sh/uv tag %q != %q (refresh tag and @sha256: digest together)", dockerfilePyTemplate, uvMatch[2], pins.uv)
		if sync {
			*reminders = append(*reminders, msg)
		} else {
			*drifts = append(*drifts, msg)
		}
	}
	return nil
}

func parseDprintPlugins(repoRoot *os.Root, rel string) (string, os.FileMode, []string, error) {
	raw, mode, err := inspectTemplateFile(repoRoot, rel)
	if err != nil {
		return "", 0, nil, fmt.Errorf("%s: %w", rel, err)
	}
	obj, err := jsonc.ParseObject(raw, rel, "jsonc")
	if err != nil {
		return "", 0, nil, err
	}
	items, ok := obj["plugins"].([]any)
	if !ok {
		return "", 0, nil, fmt.Errorf("%s: missing plugins array", rel)
	}
	out := make([]string, 0, len(items))
	for _, it := range items {
		s, ok := it.(string)
		if !ok {
			return "", 0, nil, fmt.Errorf("%s: non-string entry in plugins array", rel)
		}
		out = append(out, s)
	}
	return raw, mode, out, nil
}

func checkDprintTemplatePlugins(repoRoot *os.Root, root string, sync bool, drifts, updated *[]string) error {
	rootRaw, _, wantPlugins, err := parseDprintPlugins(repoRoot, "dprint.jsonc")
	if err != nil {
		return err
	}
	tmplRaw, tmplMode, gotPlugins, err := parseDprintPlugins(repoRoot, dprintTemplatePath)
	if err != nil {
		return err
	}
	if slices.Equal(gotPlugins, wantPlugins) {
		return nil
	}
	if !sync {
		*drifts = append(*drifts, dprintTemplatePath+": plugins differ from dprint.jsonc")
		return nil
	}
	wantBlock := dprintPluginsRe.FindString(rootRaw)
	if wantBlock == "" || !dprintPluginsRe.MatchString(tmplRaw) {
		*drifts = append(*drifts, dprintTemplatePath+": unable to sync plugins block")
		return nil
	}
	next := dprintPluginsRe.ReplaceAllLiteralString(tmplRaw, wantBlock)
	if err := writeTemplateIfChanged(root, dprintTemplatePath, next, tmplRaw, tmplMode); err != nil {
		return err
	}
	*updated = append(*updated, dprintTemplatePath)
	return nil
}

// runTemplatePins verifies or syncs template versions and workflow action invariants against canonical repo pins.
// Digest-pinned container images (uv in Dockerfile, golang in Dockerfile.go) are reported without rewriting tags.
func runTemplatePins(root string, sync bool, stdout, stderr io.Writer) error {
	repoRoot, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer func() { _ = repoRoot.Close() }()

	pins, err := loadCanonicalPins(root, repoRoot)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "error: %s\n", err)
		return err
	}
	var drifts, updated, reminders []string
	if err := checkStarterMiseTemplates(repoRoot, root, pins.mise, sync, &drifts, &updated); err != nil {
		return err
	}
	if err := checkWorkflowTemplates(repoRoot, root, pins, sync, &drifts, &updated); err != nil {
		return err
	}
	if err := checkLanguageAndGovulncheckPins(repoRoot, root, pins, sync, &drifts, &updated, &reminders); err != nil {
		return err
	}
	if err := checkDockerfileTemplates(repoRoot, root, pins, sync, &drifts, &updated, &reminders); err != nil {
		return err
	}
	if err := checkDprintTemplatePlugins(repoRoot, root, sync, &drifts, &updated); err != nil {
		return err
	}
	for _, msg := range reminders {
		_, _ = fmt.Fprintf(stderr, "reminder: %s\n", msg)
	}
	if len(drifts) > 0 {
		for _, d := range drifts {
			_, _ = fmt.Fprintf(stderr, "drift: %s\n", d)
		}
		return errors.New("template pins out of sync")
	}
	if sync {
		if len(updated) == 0 {
			_, err = io.WriteString(stdout, "Template pins up to date.\n")
			return err
		}
		_, err = fmt.Fprintf(stdout, "Synced %d template pin files.\n", len(updated))
		return err
	}
	_, err = io.WriteString(stdout, "Template pins OK.\n")
	return err
}
