package repocheck

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/contextbudget"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/repo"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/yamlx"
)

const concurrency = 16

var (
	exactVerRe       = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
	goModVerRe       = regexp.MustCompile(`(?m)^go\s+(\d+\.\d+)(?:\.\d+)?\s*$`)
	goVulnToolRe     = regexp.MustCompile(`(?m)(?:^tool\s+golang\.org/x/vuln/cmd/govulncheck\s*$|^\s+golang\.org/x/vuln/cmd/govulncheck\s*$)`)
	goCapslockToolRe = regexp.MustCompile(`(?m)(?:^tool\s+github\.com/google/capslock/cmd/capslock\s*$|^\s+github\.com/google/capslock/cmd/capslock\s*$)`)
	miseUpgradeBad   = regexp.MustCompile(`mise\s+upgrade\s+[^\n]*(?:--bump|--local)\b`)
	legacyRunnerRe   = regexp.MustCompile(`(?m)^\s*runs-on:\s*ubuntu-24\.04\s*(?:#.*)?$`)
	pySpecRe         = regexp.MustCompile(`^(<=|>=|==|<)\s*(\d+\.\d+)(?:\.(?:\d+|\*))?$`)
)

// Options configures `dot check repo`.
type Options struct {
	Paths       []string
	Source      string
	Tier        string
	SkipContext bool
	AsJSON      bool
	Quiet       bool
}

// RepoResult records baseline drift and warnings for one repository.
type RepoResult struct {
	Name     string   `json:"name"`
	Path     string   `json:"path"`
	Stack    string   `json:"stack"`
	Tier     string   `json:"tier"`
	Passed   bool     `json:"passed"`
	Drifts   []string `json:"drifts"`
	Warnings []string `json:"warnings"`
}

// Report is the structured output of `dot check repo`.
type Report struct {
	Source       string       `json:"source"`
	Passed       bool         `json:"passed"`
	Total        int          `json:"total"`
	Drifted      int          `json:"drifted"`
	Repositories []RepoResult `json:"repositories"`
}

func hasFile(rootFS *os.Root, rel string) bool {
	info, err := rootFS.Stat(rel)
	return err == nil && info.Mode().IsRegular()
}

func hasDir(rootFS *os.Root, rel string) bool {
	info, err := rootFS.Stat(rel)
	return err == nil && info.IsDir()
}

const maxRepoCheckFileBytes = 4 << 20

func detectStack(rootFS *os.Root) string {
	var parts []string
	if hasFile(rootFS, "go.mod") {
		parts = append(parts, "go")
	}
	if hasFile(rootFS, "pyproject.toml") {
		parts = append(parts, "python")
	}
	if hasDir(rootFS, "infra") || hasFile(rootFS, "versions.tf") || hasFile(rootFS, ".tflint.hcl") {
		parts = append(parts, "tofu")
	}
	if hasFile(rootFS, "package.json") {
		parts = append(parts, "js")
	}
	if len(parts) == 0 && hasFile(rootFS, "mise.toml") {
		return "mise"
	}
	if len(parts) == 0 {
		return "minimal"
	}
	return strings.Join(parts, ",")
}

type miseToolSpec struct {
	Version string
}

func toMiseToolSpecs(raw map[string]any) map[string]miseToolSpec { //allow:dynamic-map go-toml/v2 lacks RawMessage for polymorphic string-or-table [tools]
	out := make(map[string]miseToolSpec, len(raw))
	for name, val := range raw {
		switch v := val.(type) {
		case string:
			out[name] = miseToolSpec{Version: strings.TrimSpace(v)}
		case map[string]any: //allow:dynamic-map go-toml/v2 lacks RawMessage for polymorphic string-or-table [tools]
			if s, ok := v["version"].(string); ok {
				out[name] = miseToolSpec{Version: strings.TrimSpace(s)}
			} else {
				out[name] = miseToolSpec{}
			}
		}
	}
	return out
}

func splitSemverCorePre(v string) (core, pre string) {
	v, _, _ = strings.Cut(strings.TrimPrefix(strings.TrimSpace(v), "v"), "+")
	core, pre, _ = strings.Cut(v, "-")
	return core, pre
}

func comparePrerelease(a, b string) int {
	if a == b {
		return 0
	}
	if a == "" {
		return 1
	}
	if b == "" {
		return -1
	}
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	for i := range min(len(pa), len(pb)) {
		va, ea := strconv.Atoi(pa[i])
		vb, eb := strconv.Atoi(pb[i])
		switch {
		case ea == nil && eb == nil:
			if c := cmp.Compare(va, vb); c != 0 {
				return c
			}
		case ea == nil:
			return -1
		case eb == nil:
			return 1
		default:
			if c := cmp.Compare(pa[i], pb[i]); c != 0 {
				return c
			}
		}
	}
	return cmp.Compare(len(pa), len(pb))
}

func compareSemver(a, b string) int {
	coreA, preA := splitSemverCorePre(a)
	coreB, preB := splitSemverCorePre(b)
	pa := strings.Split(coreA, ".")
	pb := strings.Split(coreB, ".")
	for i := range min(len(pa), len(pb)) {
		va, ea := strconv.Atoi(pa[i])
		vb, eb := strconv.Atoi(pb[i])
		if ea == nil && eb == nil {
			if c := cmp.Compare(va, vb); c != 0 {
				return c
			}
		} else if c := cmp.Compare(pa[i], pb[i]); c != 0 {
			return c
		}
	}
	if c := cmp.Compare(len(pa), len(pb)); c != 0 {
		return c
	}
	return comparePrerelease(preA, preB)
}

type miseTOMLDoc struct {
	MinVersion string `toml:"min_version"`
	ToolConfig *struct {
		Locked bool `toml:"locked"`
	} `toml:"tool_config"`
	TaskConfig *struct {
		Dir string `toml:"dir"`
	} `toml:"task_config"`
	Settings struct {
		MinimumReleaseAge any `toml:"minimum_release_age"`
	} `toml:"settings"`
	Tasks map[string]any `toml:"tasks"` //allow:dynamic-map mise.toml tasks can be string or table
	Env   struct {
		GoToolchain any `toml:"GOTOOLCHAIN"`
		TrivyConfig any `toml:"TRIVY_CONFIG"`
		Special     *struct {
			File any `toml:"file"`
		} `toml:"_"`
	} `toml:"env"`
	Vars struct {
		GovulncheckVersion string `toml:"govulncheck_version"`
	} `toml:"vars"`
	Tools map[string]any `toml:"tools"` //allow:dynamic-map mise.toml tool specs may be string or inline table
}

type golangciCheckDoc struct {
	Version string `yaml:"version"`
	Linters struct {
		Settings struct {
			Depguard struct {
				Rules struct {
					StdlibModern struct {
						Deny []struct {
							Pkg string `yaml:"pkg"`
						} `yaml:"deny"`
					} `yaml:"stdlib-modern"`
				} `yaml:"rules"`
			} `yaml:"depguard"`
		} `yaml:"settings"`
	} `yaml:"linters"`
}

type pyprojectCheckDoc struct {
	Project *struct {
		RequiresPython string `toml:"requires-python"`
	} `toml:"project"`
}

func loadRepoLock(rootFS *os.Root) (MiseLockDoc, bool, error) {
	raw, err := fsx.ReadRootFileBounded(rootFS, "mise.lock", maxRepoCheckFileBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return MiseLockDoc{}, false, nil
		}
		return MiseLockDoc{}, false, errors.New("mise.lock: unreadable")
	}
	lockDoc, err := ParseMiseLock(raw)
	if err != nil {
		return MiseLockDoc{}, false, errors.New("mise.lock: invalid TOML")
	}
	return lockDoc, true, nil
}

func resolveEffectiveVersion(name, specVer string, lockDoc MiseLockDoc, hasLock bool, res *RepoResult) string {
	if exactVerRe.MatchString(specVer) {
		if hasLock {
			if locked := ReadSingleLockedVersion(lockDoc, name); locked != "" && locked != specVer {
				res.Drifts = append(res.Drifts, fmt.Sprintf("tool %s: mise.toml %s != mise.lock %s", name, specVer, locked))
			}
		}
		return specVer
	}
	if !hasLock {
		return ""
	}
	if locked := ReadSingleLockedVersion(lockDoc, name); locked != "" {
		return locked
	}
	res.Drifts = append(res.Drifts, fmt.Sprintf("tool %s: unpinned %q missing from mise.lock", name, specVer))
	return ""
}

func checkMiseTools(tools map[string]miseToolSpec, lockDoc MiseLockDoc, hasLock bool, pins CanonicalPins, res *RepoResult) {
	if len(tools) == 0 {
		return
	}
	names := make([]string, 0, len(tools))
	for k := range tools {
		names = append(names, k)
	}
	slices.Sort(names)
	for _, name := range names {
		want, tracked := pins.Tools[name]
		if !tracked {
			continue
		}
		specVer := tools[name].Version
		ver := resolveEffectiveVersion(name, specVer, lockDoc, hasLock, res)
		if ver == "" || ver == want {
			continue
		}
		if compareSemver(ver, want) > 0 {
			res.Warnings = append(res.Warnings, fmt.Sprintf("tool %s: got %s > canonical %s (ahead of dot lock)", name, ver, want))
		} else {
			res.Drifts = append(res.Drifts, fmt.Sprintf("tool %s: got %s < canonical %s", name, ver, want))
		}
	}
}

func isValidMinReleaseAge(v any) bool {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x) != ""
	case int64:
		return x >= 0
	case uint64:
		return true
	case int:
		return x >= 0
	default:
		return false
	}
}

func checkMiseFile(rootFS *os.Root, hasGoMod bool, pins CanonicalPins, res *RepoResult) {
	raw, err := fsx.ReadRootFileBounded(rootFS, "mise.toml", maxRepoCheckFileBytes)
	if err != nil {
		res.Drifts = append(res.Drifts, "mise.toml: unreadable")
		return
	}
	var doc miseTOMLDoc
	if err := toml.Unmarshal(raw, &doc); err != nil {
		res.Drifts = append(res.Drifts, "mise.toml: invalid TOML")
		return
	}
	if pins.MinMiseVersion != "" && doc.MinVersion != pins.MinMiseVersion {
		res.Drifts = append(res.Drifts, fmt.Sprintf("mise.toml min_version: got %q != canonical %q", doc.MinVersion, pins.MinMiseVersion))
	}
	if doc.ToolConfig == nil || !doc.ToolConfig.Locked {
		res.Drifts = append(res.Drifts, "mise.toml: missing [tool_config] locked = true")
	}
	if doc.TaskConfig == nil || strings.TrimSpace(doc.TaskConfig.Dir) != "{{config_root}}" {
		res.Drifts = append(res.Drifts, `mise.toml: missing [task_config] dir = "{{config_root}}"`)
	}
	if !isValidMinReleaseAge(doc.Settings.MinimumReleaseAge) {
		res.Drifts = append(res.Drifts, "mise.toml: missing [settings] minimum_release_age")
	}
	if hasFile(rootFS, ".github/workflows/security.yml") {
		if _, hasSecure := doc.Tasks["secure"]; !hasSecure {
			res.Drifts = append(res.Drifts, "mise.toml: missing [tasks.secure]")
		}
	}
	checkMiseEnv(hasGoMod, doc, res)
	if miseUpgradeBad.Match(raw) {
		res.Drifts = append(res.Drifts, "mise.toml: avoid 'mise upgrade --bump/--local' under locked mode (use 'dot tool mise upgrade')")
	}
	lockDoc, hasLock, lockErr := loadRepoLock(rootFS)
	if lockErr != nil {
		res.Drifts = append(res.Drifts, lockErr.Error())
	} else if !hasLock {
		res.Drifts = append(res.Drifts, "missing mise.lock")
	}
	checkMiseTools(toMiseToolSpecs(doc.Tools), lockDoc, hasLock, pins, res)
	if pins.GovulncheckVersion != "" {
		if gv := strings.TrimSpace(doc.Vars.GovulncheckVersion); gv != "" && gv != pins.GovulncheckVersion {
			res.Drifts = append(res.Drifts, fmt.Sprintf("vars.govulncheck_version: got %s != canonical %s", gv, pins.GovulncheckVersion))
		}
	}
}

func checkRepoContext(dir, home string, global contextbudget.GlobalScope, globalErr error, res *RepoResult) {
	if globalErr != nil {
		res.Drifts = append(res.Drifts, "local context check failed: "+globalErr.Error())
		return
	}
	ctxRep, err := contextbudget.BuildReportWithGlobal(dir, global, home)
	if err != nil {
		res.Drifts = append(res.Drifts, "local context check failed: "+err.Error())
		return
	}
	if !ctxRep.Passed {
		for _, reason := range ctxRep.FailureReasons("local") {
			if strings.HasPrefix(reason, "context ") || strings.HasPrefix(reason, "subagents ") {
				res.Drifts = append(res.Drifts, "local "+reason)
			} else {
				res.Drifts = append(res.Drifts, reason)
			}
		}
	}
	for _, w := range ctxRep.Warnings {
		if strings.HasPrefix(w, "Local AGENTS.md") {
			res.Warnings = append(res.Warnings, w)
		}
	}
}

func listWorkflowFiles(rootFS *os.Root) []string {
	f, err := rootFS.Open(".github/workflows")
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	entries, err := f.ReadDir(-1)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasSuffix(name, ".yml") || strings.HasSuffix(name, ".yaml") {
			names = append(names, name)
		}
	}
	return names
}

func checkMiseEnv(hasGoMod bool, doc miseTOMLDoc, res *RepoResult) {
	if hasGoMod {
		gt, _ := doc.Env.GoToolchain.(string)
		if strings.TrimSpace(gt) != "local" {
			res.Drifts = append(res.Drifts, `mise.toml: missing [env] GOTOOLCHAIN = "local"`)
		}
	}
	if doc.Env.Special != nil && doc.Env.Special.File != nil {
		res.Drifts = append(res.Drifts, "mise.toml: avoid [env] _.file (shadows callers and disables env_cache)")
	}
	if tc, ok := doc.Env.TrivyConfig.(string); ok && strings.TrimSpace(tc) != "" {
		res.Drifts = append(res.Drifts, "mise.toml: avoid [env] TRIVY_CONFIG (leaks into trivy image)")
	}
}

func checkGolangciFile(rootFS *os.Root, res *RepoResult) {
	raw, err := fsx.ReadRootFileBounded(rootFS, ".golangci.yml", maxRepoCheckFileBytes)
	if err != nil {
		res.Drifts = append(res.Drifts, ".golangci.yml: unreadable")
		return
	}
	node, ok, yerr := yamlx.DecodeSingleDocument(raw, ".golangci.yml")
	if yerr != nil {
		res.Drifts = append(res.Drifts, ".golangci.yml: invalid YAML")
		return
	}
	var doc golangciCheckDoc
	if ok {
		if err := node.Decode(&doc); err != nil {
			res.Drifts = append(res.Drifts, ".golangci.yml: invalid YAML")
			return
		}
	}
	if strings.TrimSpace(doc.Version) != "2" {
		res.Drifts = append(res.Drifts, fmt.Sprintf(".golangci.yml: version %q != \"2\"", doc.Version))
	}
	rawDeny := doc.Linters.Settings.Depguard.Rules.StdlibModern.Deny
	denied := make(map[string]bool, len(rawDeny))
	for _, entry := range rawDeny {
		denied[strings.TrimSpace(entry.Pkg)] = true
	}
	for _, want := range []string{"encoding/json$", "math/rand$", "io/ioutil$", "github.com/google/uuid$", "log$"} {
		if !denied[want] {
			res.Drifts = append(res.Drifts, ".golangci.yml: depguard stdlib-modern missing "+want)
		}
	}
}

func checkGoFloor(rootFS *os.Root, hasGoMod bool, pins CanonicalPins, res *RepoResult) {
	if !hasGoMod {
		return
	}
	raw, err := fsx.ReadRootFileBounded(rootFS, "go.mod", maxRepoCheckFileBytes)
	if err != nil {
		res.Drifts = append(res.Drifts, "go.mod: unreadable")
		return
	}
	text := string(raw)
	if pins.CanonicalGoMinor != "" {
		if m := goModVerRe.FindStringSubmatch(text); m != nil {
			got := m[1]
			switch compareSemver(got, pins.CanonicalGoMinor) {
			case -1:
				res.Drifts = append(res.Drifts, fmt.Sprintf("go.mod go %s < canonical %s", got, pins.CanonicalGoMinor))
			case 1:
				res.Warnings = append(res.Warnings, fmt.Sprintf("go.mod go %s > canonical %s (ahead of dot)", got, pins.CanonicalGoMinor))
			}
		}
	}
	if pins.GovulncheckVersion != "" && goVulnToolRe.MatchString(text) {
		res.Drifts = append(res.Drifts, "go.mod: move tool golang.org/x/vuln/cmd/govulncheck to tools/govulncheck.mod")
	}
	if goCapslockToolRe.MatchString(text) {
		res.Drifts = append(res.Drifts, "go.mod: move tool github.com/google/capslock/cmd/capslock to tools/capslock.mod")
	}
	checkIsolatedGoTool(rootFS, "tools/govulncheck.mod", "govulncheck", goToolReqGovulnRe, pins.GovulncheckVersion, res)
	checkIsolatedGoTool(rootFS, "tools/capslock.mod", "capslock", goToolReqCapslockRe, pins.CapslockVersion, res)
}

func checkIsolatedGoTool(rootFS *os.Root, rel, label string, re *regexp.Regexp, canonical string, res *RepoResult) {
	raw, err := fsx.ReadRootFileBounded(rootFS, rel, maxRepoCheckFileBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			res.Drifts = append(res.Drifts, fmt.Sprintf("missing %s (isolate %s from root go.mod)", rel, label))
		} else {
			res.Drifts = append(res.Drifts, rel+": unreadable")
		}
		return
	}
	if canonical == "" {
		return
	}
	want := strings.TrimPrefix(canonical, "v")
	m := re.FindSubmatch(raw)
	if m == nil {
		res.Drifts = append(res.Drifts, fmt.Sprintf("%s: missing pinned %s requirement", rel, label))
		return
	}
	got := strings.TrimPrefix(string(m[1]), "v")
	switch compareSemver(got, want) {
	case -1:
		res.Drifts = append(res.Drifts, fmt.Sprintf("%s %s %s < canonical %s", rel, label, got, want))
	case 1:
		res.Warnings = append(res.Warnings, fmt.Sprintf("%s %s %s > canonical %s (ahead of dot)", rel, label, got, want))
	}
}

func checkWorkflows(rootFS *os.Root, wfNames []string, tier string, res *RepoResult) {
	for _, name := range wfNames {
		raw, rerr := fsx.ReadRootFileBounded(rootFS, filepath.Join(".github", "workflows", name), maxRepoCheckFileBytes)
		if rerr != nil {
			res.Drifts = append(res.Drifts, fmt.Sprintf(".github/workflows/%s: unreadable", name))
			continue
		}
		if legacyRunnerRe.Match(raw) {
			res.Warnings = append(res.Warnings, fmt.Sprintf(".github/workflows/%s: uses legacy runner ubuntu-24.04", name))
		}
	}
	if tier == "standard" && len(wfNames) > 0 && !hasFile(rootFS, ".github/workflows/security.yml") {
		res.Drifts = append(res.Drifts, "missing .github/workflows/security.yml")
	}
}

func checkPySpec(spec, canonical string, res *RepoResult) {
	m := pySpecRe.FindStringSubmatch(strings.TrimSpace(spec))
	if m == nil {
		return
	}
	op, ver := m[1], m[2]
	c := compareSemver(canonical, ver)
	switch op {
	case "<":
		if c >= 0 {
			res.Drifts = append(res.Drifts, fmt.Sprintf("pyproject.toml requires-python %s excludes canonical %s", spec, canonical))
		}
	case "<=":
		if c > 0 {
			res.Drifts = append(res.Drifts, fmt.Sprintf("pyproject.toml requires-python %s excludes canonical %s", spec, canonical))
		}
	case "==":
		if c != 0 {
			res.Drifts = append(res.Drifts, fmt.Sprintf("pyproject.toml requires-python %s excludes canonical %s", spec, canonical))
		}
	case ">=":
		if c < 0 {
			res.Warnings = append(res.Warnings, fmt.Sprintf("pyproject.toml requires-python %s > canonical %s (ahead of dot)", spec, canonical))
		}
	}
}

func checkPythonFloor(rootFS *os.Root, pins CanonicalPins, res *RepoResult) {
	if pins.CanonicalPythonMinor == "" || !hasFile(rootFS, "pyproject.toml") {
		return
	}
	raw, err := fsx.ReadRootFileBounded(rootFS, "pyproject.toml", maxRepoCheckFileBytes)
	if err != nil {
		res.Drifts = append(res.Drifts, "pyproject.toml: unreadable")
		return
	}
	var doc pyprojectCheckDoc
	if err := toml.Unmarshal(raw, &doc); err != nil {
		res.Drifts = append(res.Drifts, "pyproject.toml: invalid TOML")
		return
	}
	if doc.Project == nil {
		return
	}
	reqPy := doc.Project.RequiresPython
	if strings.TrimSpace(reqPy) == "" {
		res.Drifts = append(res.Drifts, "pyproject.toml: missing project.requires-python")
		return
	}
	for spec := range strings.SplitSeq(reqPy, ",") {
		checkPySpec(spec, pins.CanonicalPythonMinor, res)
	}
}

func detectTier(rootFS *os.Root, hasWf bool, stack, requested string) string {
	if requested == "lean" || requested == "standard" {
		return requested
	}
	if hasWf || hasFile(rootFS, "lefthook.yml") || hasFile(rootFS, "dprint.jsonc") {
		return "standard"
	}
	if stack == "minimal" && !hasFile(rootFS, "mise.toml") {
		return "minimal"
	}
	return "lean"
}

func inspectRepo(dir, home string, global contextbudget.GlobalScope, globalErr error, pins CanonicalPins, requestedTier string, skipContext bool) RepoResult {
	res := RepoResult{
		Name:     filepath.Base(dir),
		Path:     dir,
		Tier:     requestedTier,
		Passed:   false,
		Drifts:   []string{},
		Warnings: []string{},
	}
	rootFS, err := os.OpenRoot(dir)
	if err != nil {
		res.Drifts = append(res.Drifts, "repository unreadable: "+err.Error())
		return res
	}
	defer func() { _ = rootFS.Close() }()
	stack := detectStack(rootFS)
	wfNames := listWorkflowFiles(rootFS)
	hasWf := len(wfNames) > 0
	hasGoMod := hasFile(rootFS, "go.mod")
	tier := detectTier(rootFS, hasWf, stack, requestedTier)
	res.Stack = stack
	res.Tier = tier
	res.Passed = true
	if tier == "minimal" {
		if !skipContext {
			checkRepoContext(dir, home, global, globalErr, &res)
		}
		res.Passed = len(res.Drifts) == 0
		return res
	}
	if !hasFile(rootFS, "mise.toml") {
		res.Drifts = append(res.Drifts, "missing mise.toml")
	} else {
		checkMiseFile(rootFS, hasGoMod, pins, &res)
	}
	if tier == "standard" {
		if !hasFile(rootFS, "lefthook.yml") {
			res.Drifts = append(res.Drifts, "missing lefthook.yml")
		}
		if !hasFile(rootFS, "dprint.jsonc") {
			res.Drifts = append(res.Drifts, "missing dprint.jsonc")
		}
	}
	if !hasFile(rootFS, ".betterleaks.toml") && !hasFile(rootFS, "settings/betterleaks.toml") {
		res.Drifts = append(res.Drifts, "missing .betterleaks.toml")
	}
	if hasGoMod {
		if !hasFile(rootFS, ".golangci.yml") {
			res.Drifts = append(res.Drifts, "missing .golangci.yml")
		} else {
			checkGolangciFile(rootFS, &res)
		}
		if violations, derr := CheckDynamicMaps(dir); derr != nil {
			res.Drifts = append(res.Drifts, "dynamic map check failed: "+derr.Error())
		} else if len(violations) > 0 {
			res.Drifts = append(res.Drifts, FormatDynamicMapViolations(violations))
		}
	}
	if tier == "standard" && hasWf && !hasFile(rootFS, ".github/arbitre.yaml") {
		res.Drifts = append(res.Drifts, "missing .github/arbitre.yaml")
	}
	checkGoFloor(rootFS, hasGoMod, pins, &res)
	checkPythonFloor(rootFS, pins, &res)
	checkWorkflows(rootFS, wfNames, tier, &res)
	if !skipContext {
		checkRepoContext(dir, home, global, globalErr, &res)
	}
	res.Passed = len(res.Drifts) == 0
	return res
}

func writeRepoDetails(st *app.State, shown []RepoResult) error {
	color := report.UseColorMode(st.Stdout, st.EffectiveColorMode())
	for _, r := range shown {
		if len(r.Drifts) == 0 && len(r.Warnings) == 0 {
			continue
		}
		if _, err := fmt.Fprintf(st.Stdout, "\n%s\n", report.Style(r.Name, "bold", color)); err != nil {
			return err
		}
		for _, d := range r.Drifts {
			if _, err := fmt.Fprintf(st.Stdout, "  %s %s\n", report.Style("drift:", "fail", color), d); err != nil {
				return err
			}
		}
		for _, w := range r.Warnings {
			if _, err := fmt.Fprintf(st.Stdout, "  %s %s\n", report.Style("warn:", "warn", color), w); err != nil {
				return err
			}
		}
	}
	return nil
}

func repoStatusStyle(_, c int, cell string) string {
	switch c {
	case 0:
		return "bold"
	case 3:
		if cell == "PASS" {
			return "pass"
		}
		if cell == "WARN" {
			return "warn"
		}
		return "fail"
	default:
		if cell == "0" {
			return "dim"
		}
		return ""
	}
}

func writeRepoReportText(st *app.State, rep Report, shown []RepoResult, quiet bool) error {
	if quiet && len(shown) == 0 {
		_, err := fmt.Fprintf(st.Stdout, "All %d repositories match baseline.\n", rep.Total)
		return err
	}
	if len(shown) == 0 {
		_, err := io.WriteString(st.Stdout, "No repositories found.\n")
		return err
	}
	rows := make([][]string, len(shown))
	for i, r := range shown {
		status := "PASS"
		if !r.Passed {
			status = "DRIFT"
		} else if len(r.Warnings) > 0 {
			status = "WARN"
		}
		rows[i] = []string{r.Name, r.Stack, r.Tier, status, strconv.Itoa(len(r.Drifts)), strconv.Itoa(len(r.Warnings))}
	}
	if err := report.WriteTable(st.Stdout, []string{"REPO", "STACK", "TIER", "STATUS", "DRIFTS", "WARNINGS"}, rows, report.TableOptions{
		RightCols: []int{4, 5},
		ColorMode: st.EffectiveColorMode(),
		CellStyle: repoStatusStyle,
	}); err != nil {
		return err
	}
	return writeRepoDetails(st, shown)
}

func filterTargetRepos(repos []string, source string, paths []string) []string {
	if len(paths) > 0 {
		return repos
	}
	realSource := fsx.EvalReal(source)
	filtered := make([]string, 0, len(repos))
	for _, r := range repos {
		if fsx.EvalReal(r) != realSource {
			filtered = append(filtered, r)
		}
	}
	return filtered
}

// Run audits one or more repositories in parallel against canonical pins and hygiene baselines from a dot source checkout.
func Run(ctx context.Context, st *app.State, opts Options) error {
	tier := strings.TrimSpace(opts.Tier)
	if tier == "" {
		tier = "auto"
	}
	switch tier {
	case "auto", "lean", "standard":
	default:
		return errs.NewUsage(fmt.Sprintf("invalid --tier %q (expected auto, lean, or standard)", opts.Tier))
	}
	home, err := st.ResolveHome()
	if err != nil {
		return err
	}
	source, err := st.ResolveChezmoiSource(ctx, opts.Source, isValidDotSource)
	if err != nil {
		return err
	}
	pins, err := LoadCanonicalPins(source)
	if err != nil {
		return err
	}
	repos, err := repo.FindGitRepositories(ctx, st, opts.Paths)
	if err != nil {
		return err
	}
	repos = filterTargetRepos(repos, source, opts.Paths)
	var globalScope contextbudget.GlobalScope
	var globalErr error
	if !opts.SkipContext && len(repos) > 0 {
		globalScope, globalErr = contextbudget.LoadGlobalScope("", source, home)
	}
	results, err := runner.RunParallel(ctx, concurrency, repos, func(c context.Context, dir string) (RepoResult, error) {
		if cerr := c.Err(); cerr != nil {
			return RepoResult{}, cerr
		}
		return inspectRepo(dir, home, globalScope, globalErr, pins, tier, opts.SkipContext), nil
	})
	if err != nil {
		return err
	}
	drifted := 0
	shown := make([]RepoResult, 0, len(results))
	for _, r := range results {
		if !r.Passed {
			drifted++
		}
		if !opts.Quiet || !r.Passed || len(r.Warnings) > 0 {
			shown = append(shown, r)
		}
	}
	rep := Report{
		Source:       source,
		Passed:       drifted == 0,
		Total:        len(results),
		Drifted:      drifted,
		Repositories: shown,
	}
	if opts.AsJSON {
		if err := report.WriteJSON(st.Stdout, rep); err != nil {
			return err
		}
	} else if err := writeRepoReportText(st, rep, shown, opts.Quiet); err != nil {
		return err
	}
	if !rep.Passed {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}
