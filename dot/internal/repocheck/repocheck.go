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
)

const concurrency = 16

var (
	exactVerRe = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
	minorVerRe = regexp.MustCompile(`^\d+\.\d+$`)
	goModVerRe = regexp.MustCompile(`(?m)^go\s+(\d+\.\d+)(?:\.\d+)?\s*$`)
	pySpecRe   = regexp.MustCompile(`^(<=|>=|==|<)\s*(\d+\.\d+)(?:\.(?:\d+|\*))?$`)
)

// Options configures `dot check repo`.
type Options struct {
	Paths       []string
	Source      string
	SkipContext bool
	AsJSON      bool
	Quiet       bool
}

// RepoResult records baseline drift and warnings for one repository.
type RepoResult struct {
	Name     string   `json:"name"`
	Path     string   `json:"path"`
	Stack    string   `json:"stack"`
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

func hasFile(dir, rel string) bool {
	info, err := os.Stat(filepath.Join(dir, rel))
	return err == nil && info.Mode().IsRegular()
}

func hasDir(dir, rel string) bool {
	info, err := os.Stat(filepath.Join(dir, rel))
	return err == nil && info.IsDir()
}

func detectStack(dir string) string {
	var parts []string
	if hasFile(dir, "go.mod") {
		parts = append(parts, "go")
	}
	if hasFile(dir, "pyproject.toml") {
		parts = append(parts, "python")
	}
	if hasDir(dir, "infra") || hasFile(dir, "versions.tf") {
		parts = append(parts, "tofu")
	}
	if hasFile(dir, "package.json") {
		parts = append(parts, "js")
	}
	if len(parts) == 0 && hasFile(dir, "mise.toml") {
		return "mise"
	}
	if len(parts) == 0 {
		return "minimal"
	}
	return strings.Join(parts, ",")
}

func toolSpecVersion(val any) string {
	switch v := val.(type) {
	case string:
		return strings.TrimSpace(v)
	case map[string]any:
		if s, ok := v["version"].(string); ok {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func compareSemver(a, b string) int {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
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
	return cmp.Compare(len(pa), len(pb))
}

func loadRepoLock(dir string) (map[string]any, bool, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "mise.lock")) //nolint:gosec // G304: scans user-selected repo mise.lock
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, errors.New("mise.lock: unreadable")
	}
	var lockDoc map[string]any
	if err := toml.Unmarshal(raw, &lockDoc); err != nil {
		return nil, false, errors.New("mise.lock: invalid TOML")
	}
	return lockDoc, true, nil
}

func resolveEffectiveVersion(name, specVer string, lockDoc map[string]any, hasLock bool, res *RepoResult) string {
	if exactVerRe.MatchString(specVer) {
		return specVer
	}
	if !hasLock || (specVer != "latest" && !minorVerRe.MatchString(specVer)) {
		return ""
	}
	if locked := ReadSingleLockedVersion(lockDoc, name); locked != "" {
		return locked
	}
	if specVer == "latest" {
		res.Drifts = append(res.Drifts, fmt.Sprintf("tool %s: unpinned \"latest\" missing from mise.lock", name))
	}
	return ""
}

func checkMiseTools(doc, lockDoc map[string]any, hasLock bool, pins CanonicalPins, res *RepoResult) {
	tools, ok := doc["tools"].(map[string]any)
	if !ok {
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
		specVer := toolSpecVersion(tools[name])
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

func checkMiseFile(dir string, pins CanonicalPins, res *RepoResult) {
	raw, err := os.ReadFile(filepath.Join(dir, "mise.toml")) //nolint:gosec // G304: scans user-selected repo mise.toml
	if err != nil {
		res.Drifts = append(res.Drifts, "mise.toml: unreadable")
		return
	}
	var doc map[string]any
	if err := toml.Unmarshal(raw, &doc); err != nil {
		res.Drifts = append(res.Drifts, "mise.toml: invalid TOML")
		return
	}
	if pins.MinMiseVersion != "" {
		if got, _ := doc["min_version"].(string); got != pins.MinMiseVersion {
			res.Drifts = append(res.Drifts, fmt.Sprintf("mise.toml min_version: got %q != canonical %q", got, pins.MinMiseVersion))
		}
	}
	tc, hasTC := doc["tool_config"].(map[string]any)
	locked, _ := tc["locked"].(bool)
	if !hasTC || !locked {
		res.Drifts = append(res.Drifts, "mise.toml: missing [tool_config] locked = true")
	}
	lockDoc, hasLock, lockErr := loadRepoLock(dir)
	if lockErr != nil {
		res.Drifts = append(res.Drifts, lockErr.Error())
	} else if !hasLock {
		res.Drifts = append(res.Drifts, "missing mise.lock")
	}
	checkMiseTools(doc, lockDoc, hasLock, pins, res)
	if vars, ok := doc["vars"].(map[string]any); ok && pins.GovulncheckVersion != "" {
		if gv, ok := vars["govulncheck_version"].(string); ok && strings.TrimSpace(gv) != pins.GovulncheckVersion {
			res.Drifts = append(res.Drifts, fmt.Sprintf("vars.govulncheck_version: got %s != canonical %s", gv, pins.GovulncheckVersion))
		}
	}
}

func checkRepoContext(dir, source, home string, res *RepoResult) {
	ctxRep, err := contextbudget.BuildReport(dir, "", source, home)
	if err != nil {
		res.Drifts = append(res.Drifts, "local context check failed: "+err.Error())
		return
	}
	if b := ctxRep.Budgets["local"]; !b.Passed {
		res.Drifts = append(res.Drifts, fmt.Sprintf("local context budget exceeded (%d >= %d)", b.EstimatedTokens, b.LimitExclusive))
	}
	if sb := ctxRep.SubagentBudgets["local"]; !sb.Passed {
		res.Drifts = append(res.Drifts, fmt.Sprintf("local subagent budget exceeded (%d >= %d)", sb.EstimatedTokens, sb.LimitExclusive))
	}
	if len(ctxRep.Duplicates) > 0 {
		res.Drifts = append(res.Drifts, fmt.Sprintf("%d duplicate skill(s)", len(ctxRep.Duplicates)))
	}
	if len(ctxRep.DuplicateSubagents) > 0 {
		res.Drifts = append(res.Drifts, fmt.Sprintf("%d duplicate subagent(s)", len(ctxRep.DuplicateSubagents)))
	}
	for _, w := range ctxRep.Warnings {
		if strings.HasPrefix(w, "Local AGENTS.md") {
			res.Warnings = append(res.Warnings, w)
		}
	}
}

func hasWorkflowFiles(dir string) bool {
	entries, err := os.ReadDir(filepath.Join(dir, ".github", "workflows"))
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasSuffix(name, ".yml") || strings.HasSuffix(name, ".yaml") {
			return true
		}
	}
	return false
}

func checkEnvironmentJSON(dir string, pins CanonicalPins, res *RepoResult) {
	if pins.EnvironmentMiseVersion == "" {
		return
	}
	raw, err := os.ReadFile(filepath.Join(dir, ".agents", "environment.json")) //nolint:gosec // G304: scans user-selected repo .agents/environment.json
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return
		}
		res.Drifts = append(res.Drifts, ".agents/environment.json: unreadable")
		return
	}
	ver, sha, ok := parseEnvironmentJSON(raw)
	if !ok {
		res.Drifts = append(res.Drifts, ".agents/environment.json: invalid JSON or missing MISE_VERSION")
		return
	}
	if ver != pins.EnvironmentMiseVersion {
		res.Drifts = append(res.Drifts, fmt.Sprintf(".agents/environment.json MISE_VERSION: got %s != canonical %s", ver, pins.EnvironmentMiseVersion))
	}
	if pins.EnvironmentMiseSHA256 != "" && sha != pins.EnvironmentMiseSHA256 {
		res.Drifts = append(res.Drifts, ".agents/environment.json sha256 != canonical pin")
	}
}

func checkGoFloor(dir string, pins CanonicalPins, res *RepoResult) {
	if pins.CanonicalGoMinor == "" || !hasFile(dir, "go.mod") {
		return
	}
	raw, err := os.ReadFile(filepath.Join(dir, "go.mod")) //nolint:gosec // G304: scans user-selected repo go.mod
	if err != nil {
		return
	}
	m := goModVerRe.FindStringSubmatch(string(raw))
	if m == nil {
		return
	}
	got := m[1]
	switch compareSemver(got, pins.CanonicalGoMinor) {
	case -1:
		res.Drifts = append(res.Drifts, fmt.Sprintf("go.mod go %s < canonical %s", got, pins.CanonicalGoMinor))
	case 1:
		res.Warnings = append(res.Warnings, fmt.Sprintf("go.mod go %s > canonical %s (ahead of dot)", got, pins.CanonicalGoMinor))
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

func checkPythonFloor(dir string, pins CanonicalPins, res *RepoResult) {
	if pins.CanonicalPythonMinor == "" || !hasFile(dir, "pyproject.toml") {
		return
	}
	raw, err := os.ReadFile(filepath.Join(dir, "pyproject.toml")) //nolint:gosec // G304: scans user-selected repo pyproject.toml
	if err != nil {
		return
	}
	var doc map[string]any
	if err := toml.Unmarshal(raw, &doc); err != nil {
		return
	}
	proj, ok := doc["project"].(map[string]any)
	if !ok {
		return
	}
	reqPy, _ := proj["requires-python"].(string)
	if strings.TrimSpace(reqPy) == "" {
		res.Drifts = append(res.Drifts, "pyproject.toml: missing project.requires-python")
		return
	}
	for spec := range strings.SplitSeq(reqPy, ",") {
		checkPySpec(spec, pins.CanonicalPythonMinor, res)
	}
}

func inspectRepo(dir, source, home string, pins CanonicalPins, skipContext bool) RepoResult {
	res := RepoResult{
		Name:     filepath.Base(dir),
		Path:     dir,
		Stack:    detectStack(dir),
		Passed:   true,
		Drifts:   []string{},
		Warnings: []string{},
	}
	if !hasFile(dir, "mise.toml") {
		if res.Stack == "minimal" {
			if !skipContext {
				checkRepoContext(dir, source, home, &res)
			}
			res.Passed = len(res.Drifts) == 0
			return res
		}
		res.Drifts = append(res.Drifts, "missing mise.toml")
	} else {
		checkMiseFile(dir, pins, &res)
	}
	if !hasFile(dir, "lefthook.yml") {
		res.Drifts = append(res.Drifts, "missing lefthook.yml")
	}
	if !hasFile(dir, "dprint.jsonc") {
		res.Drifts = append(res.Drifts, "missing dprint.jsonc")
	}
	if !hasFile(dir, ".betterleaks.toml") && !hasFile(dir, "settings/betterleaks.toml") {
		res.Drifts = append(res.Drifts, "missing .betterleaks.toml")
	}
	if hasFile(dir, "go.mod") && !hasFile(dir, ".golangci.yml") {
		res.Drifts = append(res.Drifts, "missing .golangci.yml")
	}
	if hasWorkflowFiles(dir) && !hasFile(dir, ".github/arbitre.yaml") {
		res.Drifts = append(res.Drifts, "missing .github/arbitre.yaml")
	}
	checkEnvironmentJSON(dir, pins, &res)
	checkGoFloor(dir, pins, &res)
	checkPythonFloor(dir, pins, &res)
	if !skipContext {
		checkRepoContext(dir, source, home, &res)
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
	case 2:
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
		rows[i] = []string{r.Name, r.Stack, status, strconv.Itoa(len(r.Drifts)), strconv.Itoa(len(r.Warnings))}
	}
	if err := report.WriteTable(st.Stdout, []string{"REPO", "STACK", "STATUS", "DRIFTS", "WARNINGS"}, rows, report.TableOptions{
		RightCols: []int{3, 4},
		ColorMode: st.EffectiveColorMode(),
		CellStyle: repoStatusStyle,
	}); err != nil {
		return err
	}
	return writeRepoDetails(st, shown)
}

// Run audits one or more repositories in parallel against canonical pins and hygiene baselines from a dot source checkout.
func Run(ctx context.Context, st *app.State, opts Options) error {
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
	if len(opts.Paths) == 0 {
		filtered := make([]string, 0, len(repos))
		for _, r := range repos {
			if fsx.EvalReal(r) != source {
				filtered = append(filtered, r)
			}
		}
		repos = filtered
	}
	results, err := runner.RunParallel(ctx, concurrency, repos, func(_ context.Context, dir string) (RepoResult, error) {
		return inspectRepo(dir, source, home, pins, opts.SkipContext), nil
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
