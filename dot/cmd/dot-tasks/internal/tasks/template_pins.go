package tasks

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

	"github.com/pelletier/go-toml/v2"

	"github.com/fmind/dot/dot/internal/fsx"
)

var (
	starterMiseTemplates = []string{
		"skills/mise/templates/repo-core.toml",
		"skills/python/references/foundation/templates/mise.toml",
		"skills/go/references/foundation/templates/mise.toml",
		"skills/infra/references/opentofu/templates/mise.toml",
		"skills/docs/references/site/templates/mise.toml",
	}
	cloudRunDeployTemplates = []string{
		"skills/gcloud/references/cloud-run/templates/deploy.yml",
		"skills/gcloud/references/cloud-run/templates/deploy-go.yml",
	}
	dockerfilePyTemplate = "skills/infra/references/containerize/templates/Dockerfile"

	installMiseVerRe   = regexp.MustCompile(`(?m)^MINIMUM_MISE_VERSION="([0-9.]+)"$`)
	tomlMinVerLineRe   = regexp.MustCompile(`(?m)^(min_version\s*=\s*")([^"]+)(")$`)
	wfStepStartRe      = regexp.MustCompile(`^\s*-\s+`)
	wfMiseMinVerLineRe = regexp.MustCompile(`^(\s+min_version:\s*")([^"]+)(")\s*$`)
	wfGcloudVerLineRe  = regexp.MustCompile(`^(\s+version:\s*)([0-9]+\.[0-9]+\.[0-9]+)\s*$`)
	wfDeployGcloudRe   = regexp.MustCompile(`^(\s+gcloud_version:\s*)([0-9]+\.[0-9]+\.[0-9]+)\s*$`)
	dfPythonInstallRe  = regexp.MustCompile(`(uv python install )([0-9]+\.[0-9]+\.[0-9]+)`)
	dfUVDigestPinRe    = regexp.MustCompile(`(ghcr\.io/astral-sh/uv:)([0-9]+\.[0-9]+\.[0-9]+)(@sha256:[0-9a-f]{64})`)
)

type canonicalPins struct {
	mise   string
	gcloud string
	python string
	uv     string
}

func readSingleLockedToolVersion(lock map[string]any, name string) (string, error) {
	tools, _ := lock["tools"].(map[string]any)
	entries, ok := tools[name].([]any)
	if !ok || len(entries) != 1 {
		return "", fmt.Errorf("dot_config/mise/mise.lock: expected exactly 1 entry for tool %q", name)
	}
	entry, ok := entries[0].(map[string]any)
	if !ok {
		return "", fmt.Errorf("dot_config/mise/mise.lock: invalid entry for tool %q", name)
	}
	ver, ok := entry["version"].(string)
	if !ok || strings.TrimSpace(ver) == "" {
		return "", fmt.Errorf("dot_config/mise/mise.lock: missing version for tool %q", name)
	}
	return ver, nil
}

func loadCanonicalPins(repoRoot *os.Root) (canonicalPins, error) {
	var pins canonicalPins
	miseBytes, err := repoRoot.ReadFile("mise.toml")
	if err != nil {
		return pins, fmt.Errorf("read mise.toml: %w", err)
	}
	var miseCfg map[string]any
	if err := toml.Unmarshal(miseBytes, &miseCfg); err != nil {
		return pins, fmt.Errorf("parse mise.toml: %w", err)
	}
	miseVer, ok := miseCfg["min_version"].(string)
	if !ok || strings.TrimSpace(miseVer) == "" {
		return pins, errors.New("mise.toml: missing min_version")
	}
	pins.mise = miseVer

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
	var lock map[string]any
	if err := toml.Unmarshal(lockBytes, &lock); err != nil {
		return pins, fmt.Errorf("parse dot_config/mise/mise.lock: %w", err)
	}
	if pins.gcloud, err = readSingleLockedToolVersion(lock, "gcloud"); err != nil {
		return pins, err
	}
	if pins.python, err = readSingleLockedToolVersion(lock, "python"); err != nil {
		return pins, err
	}
	if pins.uv, err = readSingleLockedToolVersion(lock, "uv"); err != nil {
		return pins, err
	}
	return pins, nil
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
		if slices.Contains(strings.Split(rel, "/"), "templates") {
			paths = append(paths, rel)
		}
		return nil
	})
	slices.Sort(paths)
	return slices.Compact(paths)
}

func syncWorkflowStepPins(text, actionPrefix string, lineRe *regexp.Regexp, want string) (updated string, drifts, missing int, seen bool) {
	lines := strings.Split(text, "\n")
	inStep := false
	matchedCurrent := false
	for i, line := range lines {
		if wfStepStartRe.MatchString(line) {
			if inStep && !matchedCurrent {
				missing++
			}
			inStep = false
			matchedCurrent = false
		}
		if strings.Contains(line, actionPrefix) {
			if inStep && !matchedCurrent {
				missing++
			}
			inStep = true
			matchedCurrent = false
			seen = true
			continue
		}
		if !inStep {
			continue
		}
		if m := lineRe.FindStringSubmatchIndex(line); m != nil {
			got := line[m[4]:m[5]]
			if got != want {
				lines[i] = line[:m[4]] + want + line[m[5]:]
				drifts++
			}
			matchedCurrent = true
			inStep = false
		}
	}
	if inStep && !matchedCurrent {
		missing++
	}
	return strings.Join(lines, "\n"), drifts, missing, seen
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

func checkWorkflowTemplates(repoRoot *os.Root, root string, pins canonicalPins, sync bool, drifts, updated *[]string) error {
	for _, rel := range discoverWorkflowFiles(root) {
		orig, mode, err := inspectTemplateFile(repoRoot, rel)
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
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

// RunTemplatePins verifies or syncs template versions against canonical repo pins.
// Digest-pinned container images (such as uv in Dockerfile) are reported without rewriting tags.
func RunTemplatePins(root string, sync bool, stdout, stderr io.Writer) error {
	repoRoot, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer func() { _ = repoRoot.Close() }()

	pins, err := loadCanonicalPins(repoRoot)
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
	if err := checkDockerfileTemplates(repoRoot, root, pins, sync, &drifts, &updated, &reminders); err != nil {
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
