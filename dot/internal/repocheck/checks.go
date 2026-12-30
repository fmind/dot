package repocheck

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/fmind/dot/dot/internal/contextbudget"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/miseutil"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/yamlx"
)

var (
	exactVerRe     = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
	goModVerRe     = regexp.MustCompile(`(?m)^go\s+(\d+\.\d+)(?:\.\d+)?\s*$`)
	goVulnToolRe   = regexp.MustCompile(`(?m)(?:^tool\s+golang\.org/x/vuln/cmd/govulncheck\s*$|^\s+golang\.org/x/vuln/cmd/govulncheck\s*$)`)
	miseUpgradeBad = regexp.MustCompile(`mise\s+upgrade\s+[^\n]*(?:--bump|--local)\b`)
	pySpecRe       = regexp.MustCompile(`^(<=|>=|==|~=|!=|<|>)\s*(\d+(?:\.(?:\d+|\*)){1,2})$`)
)

type miseToolSpec struct {
	Version string
}

func toMiseToolSpecs(raw map[string]any) map[string]miseToolSpec {
	out := make(map[string]miseToolSpec, len(raw))
	for name, val := range raw {
		switch v := val.(type) {
		case string:
			out[name] = miseToolSpec{Version: strings.TrimSpace(v)}
		case map[string]any:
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
	for i := range max(len(pa), len(pb)) {
		sa, sb := "0", "0"
		if i < len(pa) {
			sa = pa[i]
		}
		if i < len(pb) {
			sb = pb[i]
		}
		va, ea := strconv.Atoi(sa)
		vb, eb := strconv.Atoi(sb)
		if ea == nil && eb == nil {
			if c := cmp.Compare(va, vb); c != 0 {
				return c
			}
		} else if c := cmp.Compare(sa, sb); c != 0 {
			return c
		}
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
		Locked            bool `toml:"locked"`
		MinimumReleaseAge any  `toml:"minimum_release_age"`
	} `toml:"settings"`
	Tasks struct {
		Secure any `toml:"secure"`
	} `toml:"tasks"`
	Env struct {
		GoToolchain any `toml:"GOTOOLCHAIN"`
		TrivyConfig any `toml:"TRIVY_CONFIG"`
		Special     *struct {
			File any `toml:"file"`
		} `toml:"_"`
	} `toml:"env"`
	Tools map[string]any `toml:"tools"`
}

type golangciCheckDoc struct {
	Version string `yaml:"version"`
}

type pyprojectCheckDoc struct {
	Project *struct {
		RequiresPython string `toml:"requires-python"`
	} `toml:"project"`
	Tool *struct {
		UV *struct {
			ExcludeNewer any   `toml:"exclude-newer"`
			NoBuild      *bool `toml:"no-build"`
		} `toml:"uv"`
		Ty *struct {
			Analysis *struct {
				RespectTypeIgnoreComments *bool `toml:"respect-type-ignore-comments"`
			} `toml:"analysis"`
		} `toml:"ty"`
	} `toml:"tool"`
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
	for _, name := range slices.Sorted(maps.Keys(tools)) {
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
			res.Warnings = append(res.Warnings, fmt.Sprintf("tool %s: got %s < canonical %s (behind dot lock)", name, ver, want))
		}
	}
}

func hasActiveMiseUpgradeBad(raw []byte) bool {
	for line := range strings.SplitSeq(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if miseUpgradeBad.MatchString(line) {
			return true
		}
	}
	return false
}

// ParseMiseReleaseAgeSeconds parses a mise minimum_release_age TOML value into seconds.
func ParseMiseReleaseAgeSeconds(v any) (secs int64, set, ok bool) {
	if v == nil {
		return 0, false, true
	}
	switch x := v.(type) {
	case int64:
		if x < 0 || x > math.MaxInt64/60 {
			return 0, true, false
		}
		return x * 60, true, true
	case int:
		if x < 0 || int64(x) > math.MaxInt64/60 {
			return 0, true, false
		}
		return int64(x) * 60, true, true
	case uint64:
		if x > math.MaxInt64/60 {
			return 0, true, false
		}
		return int64(x) * 60, true, true
	case string:
		return parseMiseDurationSeconds(strings.TrimSpace(x))
	default:
		return 0, true, false
	}
}

func mulMiseSeconds(n, mult int64) (secs int64, set, ok bool) {
	if n < 0 || n > math.MaxInt64/mult {
		return 0, true, false
	}
	return n * mult, true, true
}

func parseMiseDurationSeconds(s string) (secs int64, set, ok bool) {
	if s == "" {
		return 0, true, false
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return mulMiseSeconds(n, 60)
	}
	unit := s[len(s)-1]
	n, err := strconv.ParseInt(s[:len(s)-1], 10, 64)
	if err != nil || n < 0 {
		return 0, true, false
	}
	switch unit {
	case 's':
		return n, true, true
	case 'm':
		return mulMiseSeconds(n, 60)
	case 'h':
		return mulMiseSeconds(n, 3600)
	case 'd':
		return mulMiseSeconds(n, 86400)
	case 'w':
		return mulMiseSeconds(n, 604800)
	default:
		return 0, true, false
	}
}

func checkMinReleaseAge(v any, res *RepoResult) {
	secs, set, ok := ParseMiseReleaseAgeSeconds(v)
	if !set || !ok {
		res.Drifts = append(res.Drifts, "mise.toml: missing or invalid [settings] minimum_release_age")
		return
	}
	if secs == 0 {
		res.Warnings = append(res.Warnings, "mise.toml: [settings] minimum_release_age is 0 (restore 2d after CVE patch)")
	}
}

func checkMiseLockFresh(ctx context.Context, r runner.Runner, dir, home string, getenv func(string) string, res *RepoResult) {
	if r == nil {
		return
	}
	miseBin, ok := r.Which("mise")
	if !ok {
		return
	}
	globalMiseDir := filepath.Join(home, ".config", "mise")
	if xdg := strings.TrimSpace(getenv("XDG_CONFIG_HOME")); xdg != "" && filepath.IsAbs(xdg) {
		globalMiseDir = filepath.Join(xdg, "mise")
	}
	if cfgDir := strings.TrimSpace(getenv("MISE_CONFIG_DIR")); cfgDir != "" {
		globalMiseDir = cfgDir
	}
	out, err := r.Run(ctx, []string{miseBin, "lock", "--check"}, runner.RunOptions{
		Dir:      dir,
		UnsetEnv: miseutil.ConfigUnsetEnv,
		Env: map[string]string{
			"MISE_IGNORED_CONFIG_PATHS": globalMiseDir,
			"MISE_TRUSTED_CONFIG_PATHS": dir,
		},
		Timeout: 30 * time.Second,
		Check:   false,
	})
	if err != nil {
		if runner.CanceledErr(ctx, err) != nil {
			return
		}
		res.Drifts = append(res.Drifts, "mise.lock: mise lock --check failed ("+runner.DiagnosticLine(err.Error(), 120)+")")
		return
	}
	if out.ReturnCode != 0 {
		detail := out.Diagnostic(140)
		if detail == "" {
			detail = fmt.Sprintf("exit %d", out.ReturnCode)
		}
		res.Drifts = append(res.Drifts, "mise.lock: out of date ("+detail+")")
	}
}

func checkMiseFile(ctx context.Context, rootFS *os.Root, dir, home string, r runner.Runner, getenv func(string) string, hasGoMod bool, pins CanonicalPins, res *RepoResult) map[string]miseToolSpec {
	raw, err := fsx.ReadRootFileBounded(rootFS, "mise.toml", maxRepoCheckFileBytes)
	if err != nil {
		res.Drifts = append(res.Drifts, "mise.toml: unreadable")
		return nil
	}
	var doc miseTOMLDoc
	if err := toml.Unmarshal(raw, &doc); err != nil {
		res.Drifts = append(res.Drifts, "mise.toml: invalid TOML")
		return nil
	}
	if pins.MinMiseVersion != "" {
		if strings.TrimSpace(doc.MinVersion) == "" {
			res.Drifts = append(res.Drifts, "mise.toml: missing min_version")
		} else if doc.MinVersion != pins.MinMiseVersion {
			res.Warnings = append(res.Warnings, fmt.Sprintf("mise.toml min_version: got %q != canonical %q", doc.MinVersion, pins.MinMiseVersion))
		}
	}
	isLocked := doc.Settings.Locked || (doc.ToolConfig != nil && doc.ToolConfig.Locked)
	if !isLocked {
		res.Drifts = append(res.Drifts, "mise.toml: missing locked = true in [tool_config] or [settings]")
	}
	if doc.TaskConfig == nil || strings.TrimSpace(doc.TaskConfig.Dir) != "{{config_root}}" {
		res.Drifts = append(res.Drifts, `mise.toml: missing [task_config] dir = "{{config_root}}"`)
	}
	checkMinReleaseAge(doc.Settings.MinimumReleaseAge, res)
	if hasFile(rootFS, ".github/workflows/security.yml") {
		hasSecure := doc.Tasks.Secure != nil
		if !hasSecure {
			hasSecure = hasMiseSecureTaskFile(rootFS)
		}
		if !hasSecure {
			res.Drifts = append(res.Drifts, "mise.toml: missing [tasks.secure]")
		}
	}
	checkMiseEnv(hasGoMod, doc, res)
	if hasActiveMiseUpgradeBad(raw) {
		res.Drifts = append(res.Drifts, "mise.toml: avoid 'mise upgrade --bump/--local' under locked mode (use 'mise lock --yes <tool>@<version> && mise install --locked')")
	}
	lockDoc, hasLock, lockErr := loadRepoLock(rootFS)
	if lockErr != nil {
		res.Drifts = append(res.Drifts, lockErr.Error())
	} else if !hasLock {
		res.Drifts = append(res.Drifts, "missing mise.lock")
	} else {
		checkMiseLockFresh(ctx, r, dir, home, getenv, res)
	}
	specs := toMiseToolSpecs(doc.Tools)
	checkMiseTools(specs, lockDoc, hasLock, pins, res)
	return specs
}

func checkRepoContext(ctx context.Context, dir, home string, global contextbudget.GlobalScope, globalErr error, res *RepoResult) {
	if globalErr != nil {
		res.Drifts = append(res.Drifts, "local context check failed: "+globalErr.Error())
		return
	}
	ctxRep, err := contextbudget.BuildReportWithGlobal(ctx, dir, global, home)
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

func checkGolangciFile(rootFS *os.Root, rel string, res *RepoResult) {
	raw, err := fsx.ReadRootFileBounded(rootFS, rel, maxRepoCheckFileBytes)
	if err != nil {
		res.Drifts = append(res.Drifts, rel+": unreadable")
		return
	}
	node, ok, yerr := yamlx.DecodeSingleDocument(raw, rel)
	if yerr != nil {
		res.Drifts = append(res.Drifts, rel+": invalid YAML")
		return
	}
	var doc golangciCheckDoc
	if ok {
		if err := node.Decode(&doc); err != nil {
			res.Drifts = append(res.Drifts, rel+": invalid YAML")
			return
		}
	}
	if strings.TrimSpace(doc.Version) != "2" {
		res.Drifts = append(res.Drifts, fmt.Sprintf("%s: version %q != \"2\"", rel, doc.Version))
	}
}

func checkGoFloor(rootFS *os.Root, goDir string, hasGoMod bool, pins CanonicalPins, res *RepoResult) {
	if !hasGoMod {
		return
	}
	goModRel := joinSub(goDir, "go.mod")
	raw, err := fsx.ReadRootFileBounded(rootFS, goModRel, maxRepoCheckFileBytes)
	if err != nil {
		res.Drifts = append(res.Drifts, goModRel+": unreadable")
		return
	}
	text := string(raw)
	if pins.CanonicalGoMinor != "" {
		if m := goModVerRe.FindStringSubmatch(text); m != nil {
			got := m[1]
			switch compareSemver(got, pins.CanonicalGoMinor) {
			case -1:
				res.Drifts = append(res.Drifts, fmt.Sprintf("%s go %s < canonical %s", goModRel, got, pins.CanonicalGoMinor))
			case 1:
				res.Warnings = append(res.Warnings, fmt.Sprintf("%s go %s > canonical %s (ahead of dot)", goModRel, got, pins.CanonicalGoMinor))
			}
		}
	}
	vulnRel := joinSub(goDir, "tools/govulncheck.mod")
	if pins.GovulncheckVersion != "" && goVulnToolRe.MatchString(text) {
		res.Drifts = append(res.Drifts, goModRel+": move tool golang.org/x/vuln/cmd/govulncheck to "+vulnRel)
	}
	checkIsolatedGoTool(rootFS, vulnRel, "govulncheck", goToolReqGovulnRe, pins.GovulncheckVersion, res)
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
		res.Warnings = append(res.Warnings, fmt.Sprintf("%s %s %s < canonical %s (behind dot)", rel, label, got, want))
	case 1:
		res.Warnings = append(res.Warnings, fmt.Sprintf("%s %s %s > canonical %s (ahead of dot)", rel, label, got, want))
	}
}

func checkWorkflows(rootFS *os.Root, wfNames []string, tier string, res *RepoResult) {
	if tier == "standard" && len(wfNames) > 0 && !hasFile(rootFS, ".github/workflows/security.yml") {
		res.Drifts = append(res.Drifts, "missing .github/workflows/security.yml")
	}
}

func pyMajor(ver string) string {
	major, _, _ := strings.Cut(strings.TrimSpace(ver), ".")
	return major
}

func pyWildcardMatches(canon, prefix string) bool {
	if strings.Count(prefix, ".") == 0 {
		return pyMajor(canon) == prefix
	}
	return majorMinor(canon) == majorMinor(prefix)
}

func resolvePySpecCanon(ver, canonMinor, canonVersion string) string {
	if strings.Count(ver, ".") == 2 && canonVersion != "" {
		return canonVersion
	}
	if strings.Count(canonMinor, ".") == 1 && strings.Count(ver, ".") == 2 {
		return canonMinor + ".0"
	}
	return canonMinor
}

func pySpecMatchesEqual(canonFull, ver string, isWildcard bool) bool {
	if isWildcard {
		return pyWildcardMatches(canonFull, ver)
	}
	return compareSemver(canonFull, ver) == 0
}

func checkPySpec(spec, canonMinor, canonVersion string, res *RepoResult) {
	m := pySpecRe.FindStringSubmatch(strings.TrimSpace(spec))
	if m == nil {
		return
	}
	op, rawVer := m[1], m[2]
	isWildcard := strings.HasSuffix(rawVer, ".*")
	ver := strings.TrimSuffix(rawVer, ".*")
	canonFull := resolvePySpecCanon(ver, canonMinor, canonVersion)
	c := compareSemver(canonFull, ver)
	excluded := func() {
		res.Drifts = append(res.Drifts, fmt.Sprintf("pyproject.toml requires-python %s excludes canonical %s", spec, canonFull))
	}
	ahead := func() {
		res.Warnings = append(res.Warnings, fmt.Sprintf("pyproject.toml requires-python %s > canonical %s (ahead of dot)", spec, canonFull))
	}
	switch op {
	case "<":
		if c >= 0 {
			excluded()
		}
	case "<=":
		if c > 0 {
			excluded()
		}
	case "==":
		if !pySpecMatchesEqual(canonFull, ver, isWildcard) {
			excluded()
		}
	case "!=":
		if pySpecMatchesEqual(canonFull, ver, isWildcard) {
			excluded()
		}
	case "~=":
		compatible := pyMajor(canonFull) == pyMajor(ver)
		if strings.Count(ver, ".") >= 2 {
			compatible = compatibleMajorMinor(canonFull, ver)
		}
		if c < 0 || !compatible {
			excluded()
		}
	case ">=":
		if c < 0 {
			ahead()
		}
	case ">":
		if c <= 0 {
			ahead()
		}
	}
}

func compatibleMajorMinor(canon, floor string) bool {
	return majorMinor(canon) == majorMinor(floor)
}

func checkPythonFloor(rootFS *os.Root, pins CanonicalPins, res *RepoResult) {
	if !hasFile(rootFS, "pyproject.toml") {
		if hasFile(rootFS, "ty.toml") {
			checkTyTOML(rootFS, res)
		}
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
	checkPythonToolConfig(rootFS, doc, res)
	if pins.CanonicalPythonMinor == "" || doc.Project == nil {
		return
	}
	reqPy := doc.Project.RequiresPython
	if strings.TrimSpace(reqPy) == "" {
		res.Drifts = append(res.Drifts, "pyproject.toml: missing project.requires-python")
		return
	}
	for spec := range strings.SplitSeq(reqPy, ",") {
		checkPySpec(spec, pins.CanonicalPythonMinor, pins.CanonicalPythonVersion, res)
	}
}

func checkGoModule(_ context.Context, rootFS *os.Root, goDir string, res *RepoResult) {
	gciRel := joinSub(goDir, ".golangci.yml")
	if !hasFile(rootFS, gciRel) {
		res.Drifts = append(res.Drifts, "missing "+gciRel)
	} else {
		checkGolangciFile(rootFS, gciRel, res)
	}
}
