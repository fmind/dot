package trust

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/jsonc"
	"github.com/fmind/dot/dot/internal/report"
)

// AuditEntry describes one trusted folder entry across installed agent harnesses.
type AuditEntry struct {
	Path      string   `json:"path"`
	Status    string   `json:"status"`
	Harnesses []string `json:"harnesses"`
}

// AuditProject describes one Antigravity Remote Control project definition file.
type AuditProject struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Path   string `json:"path"`
	File   string `json:"file"`
	Local  bool   `json:"local"`
	Status string `json:"status"`
}

// AuditReport summarizes trusted folders and Remote Control projects for a home directory.
type AuditReport struct {
	Harnesses []string       `json:"harnesses"`
	Entries   []AuditEntry   `json:"entries"`
	Projects  []AuditProject `json:"projects"`
}

// PrunedEntry describes one trust entry removed (or planned for removal) by `dot trust prune`.
type PrunedEntry struct {
	Path      string   `json:"path"`
	Reason    string   `json:"reason"`
	Harnesses []string `json:"harnesses"`
}

func tempRoots() []string {
	cands := []string{"/tmp", "/var/tmp", os.TempDir()}
	seen := make(map[string]struct{}, len(cands))
	var out []string
	for _, c := range cands {
		if c == "" {
			continue
		}
		r := fsx.EvalReal(c)
		if _, dup := seen[r]; !dup {
			seen[r] = struct{}{}
			out = append(out, r)
		}
	}
	return out
}

func classifyTrustPath(raw, home string, forbidden map[string]struct{}) string {
	if raw == "" || !filepath.IsAbs(raw) {
		return "forbidden"
	}
	resolved := fsx.EvalReal(raw)
	if _, bad := forbidden[resolved]; bad {
		return "forbidden"
	}
	// Only treat system temp paths as stale/ephemeral when outside home (tests place home under os.TempDir).
	if !fsx.IsWithin(home, resolved) {
		for _, tmpRoot := range tempRoots() {
			if fsx.IsWithin(tmpRoot, resolved) {
				return "temp"
			}
		}
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		return "missing"
	}
	return "ok"
}

func readListEntries(p, key, format string) (entries []string, err error) {
	raw, err := readTrustText(p)
	if err != nil || strings.TrimSpace(raw) == "" {
		return nil, err
	}
	data, err := jsonc.ParseObject(raw, p, format)
	if err != nil {
		return nil, err
	}
	val, exists := data[key]
	if !exists || val == nil {
		return nil, nil
	}
	arr, ok := val.([]any)
	if !ok {
		return nil, errors.New(p + ": " + key + " must be a JSON array")
	}
	for _, item := range arr {
		if s, ok := item.(string); ok {
			entries = append(entries, s)
		}
	}
	return entries, nil
}

func readPiEntries(p string) ([]string, error) {
	raw, err := readTrustText(p)
	if err != nil || strings.TrimSpace(raw) == "" {
		return nil, err
	}
	data, err := jsonc.ParseObject(raw, p, "json")
	if err != nil {
		return nil, err
	}
	var out []string
	for k, v := range data {
		if b, ok := v.(bool); ok && b {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out, nil
}

func auditOneProjectFile(registry, fileName, home string, forbidden map[string]struct{}) (AuditProject, error) {
	p := filepath.Join(registry, fileName)
	text, err := readTrustText(p)
	if err != nil {
		return AuditProject{}, err
	}
	data, err := jsonc.ParseObject(text, p, "json")
	if err != nil {
		return AuditProject{}, err
	}
	folders, err := agyProjectFolders(p, text)
	if err != nil {
		return AuditProject{}, err
	}
	id, _ := data["id"].(string)
	name, _ := data["name"].(string)
	folderList := slices.Sorted(func(yield func(string) bool) {
		for f := range folders {
			if !yield(f) {
				return
			}
		}
	})
	primary, status := classifyProjectFolders(folderList, home, forbidden)
	return AuditProject{
		ID:     id,
		Name:   name,
		Path:   primary,
		File:   fileName,
		Local:  strings.HasPrefix(fileName, "local-"),
		Status: status,
	}, nil
}

func classifyProjectFolders(folderList []string, home string, forbidden map[string]struct{}) (primary, status string) {
	status = "ok"
	if len(folderList) == 0 {
		return "", status
	}
	primary = folderList[0]
	for _, f := range folderList {
		st := classifyTrustPath(f, home, forbidden)
		if st == "forbidden" {
			return primary, "forbidden"
		}
		if st != "ok" {
			status = st
		}
	}
	return primary, status
}

func loadAgyProjectAudits(home string, forbidden map[string]struct{}) ([]AuditProject, error) {
	registry := filepath.Join(home, ".gemini", "config", "projects")
	if err := fsx.RejectSymlinkPath(registry, home, "project registry"); err != nil {
		return nil, err
	}
	info, err := os.Stat(registry)
	if err != nil || !info.IsDir() {
		return []AuditProject{}, nil //nolint:nilerr // missing project registry means no projects
	}
	dirEntries, err := os.ReadDir(registry)
	if err != nil {
		return nil, err
	}
	out := make([]AuditProject, 0, len(dirEntries))
	for _, e := range dirEntries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		proj, err := auditOneProjectFile(registry, e.Name(), home, forbidden)
		if err != nil {
			return nil, err
		}
		out = append(out, proj)
	}
	return out, nil
}

func recordHarnessEntry(byPath map[string]*AuditEntry, raw, harness, status string) {
	key := raw
	if filepath.IsAbs(raw) {
		key = filepath.Clean(raw)
	}
	e := byPath[key]
	if e == nil {
		e = &AuditEntry{Path: key, Status: status}
		byPath[key] = e
	}
	if !slices.Contains(e.Harnesses, harness) {
		e.Harnesses = append(e.Harnesses, harness)
	}
}

func collectHarnessEntries(home string, d detectedHarnesses, forbidden map[string]struct{}) ([]AuditEntry, error) {
	byPath := make(map[string]*AuditEntry)
	addAll := func(harness string, items []string) {
		for _, raw := range items {
			recordHarnessEntry(byPath, raw, harness, classifyTrustPath(raw, home, forbidden))
		}
	}
	if d.agy {
		items, err := readListEntries(filepath.Join(home, agySettingsRel), "trustedWorkspaces", "json")
		if err != nil {
			return nil, err
		}
		addAll("agy", items)
	}
	if d.copilot {
		items, err := readListEntries(filepath.Join(home, copilotConfigRel), "trustedFolders", "jsonc")
		if err != nil {
			return nil, err
		}
		addAll("copilot", items)
	}
	if d.pi {
		items, err := readPiEntries(filepath.Join(home, piTrustRel))
		if err != nil {
			return nil, err
		}
		addAll("pi", items)
	}
	entries := make([]AuditEntry, 0, len(byPath))
	for _, e := range byPath {
		slices.Sort(e.Harnesses)
		entries = append(entries, *e)
	}
	slices.SortFunc(entries, func(a, b AuditEntry) int {
		return strings.Compare(a.Path, b.Path)
	})
	return entries, nil
}

// Audit inspects installed agent harnesses and Antigravity projects without modifying files.
func Audit(home string) (AuditReport, error) {
	realHome := fsx.EvalReal(home)
	d, err := detectHarnesses(realHome)
	if err != nil {
		return AuditReport{}, err
	}
	harnesses := d.names
	if harnesses == nil {
		harnesses = []string{}
	}
	if len(harnesses) == 0 {
		return AuditReport{
			Harnesses: harnesses,
			Entries:   []AuditEntry{},
			Projects:  []AuditProject{},
		}, nil
	}
	forbidden := forbiddenSet(realHome)
	entries, err := collectHarnessEntries(realHome, d, forbidden)
	if err != nil {
		return AuditReport{}, err
	}
	projects := []AuditProject{}
	if d.agy {
		projects, err = loadAgyProjectAudits(realHome, forbidden)
		if err != nil {
			return AuditReport{}, err
		}
	}
	return AuditReport{
		Harnesses: harnesses,
		Entries:   entries,
		Projects:  projects,
	}, nil
}

func pruneListFile(p, key, home string, allowComments, write bool, shouldPrune func(string) bool) error {
	raw, err := readTrustText(p)
	if err != nil || strings.TrimSpace(raw) == "" {
		return err
	}
	header := ""
	format := "json"
	if allowComments {
		header = splitCopilotHeader(raw)
		format = "jsonc"
	}
	data, err := jsonc.ParseObject(raw, p, format)
	if err != nil {
		return err
	}
	cur, exists := data[key]
	if !exists || cur == nil {
		return nil
	}
	arr, ok := cur.([]any)
	if !ok {
		return errors.New(p + ": " + key + " must be a JSON array")
	}
	kept := make([]any, 0, len(arr))
	changed := false
	for _, item := range arr {
		if s, ok := item.(string); ok && shouldPrune(s) {
			changed = true
			continue
		}
		kept = append(kept, item)
	}
	if changed && write {
		data[key] = kept
		rendered, err := jsonc.FormatObject(data)
		if err != nil {
			return err
		}
		if err := writeTrustText(p, header+rendered, home, 0, false); err != nil {
			return err
		}
	}
	return nil
}

func prunePiFile(p, home string, write bool, shouldPrune func(string) bool) error {
	raw, err := readTrustText(p)
	if err != nil || strings.TrimSpace(raw) == "" {
		return err
	}
	data, err := jsonc.ParseObject(raw, p, "json")
	if err != nil {
		return err
	}
	changed := false
	for k, v := range data {
		if b, ok := v.(bool); ok && b && shouldPrune(k) {
			delete(data, k)
			changed = true
		}
	}
	if changed && write {
		rendered, err := jsonc.FormatObject(data)
		if err != nil {
			return err
		}
		if err := writeTrustText(p, rendered, home, 0o600, true); err != nil {
			return err
		}
	}
	return nil
}

func runList(s *app.State, home string, opts Options) error {
	audit, err := Audit(home)
	if err != nil {
		return err
	}
	entries := make([]AuditEntry, 0, len(audit.Entries))
	passed := true
	for _, e := range audit.Entries {
		if e.Status == "forbidden" {
			passed = false
		}
		if !opts.Quiet || e.Status != "ok" {
			entries = append(entries, e)
		}
	}
	projects := make([]AuditProject, 0, len(audit.Projects))
	for _, p := range audit.Projects {
		if p.Status == "forbidden" {
			passed = false
		}
		if !opts.Quiet || p.Status != "ok" {
			projects = append(projects, p)
		}
	}
	if opts.AsJSON {
		if err := report.WriteJSON(s.Stdout, struct {
			Mode      string         `json:"mode"`
			Passed    bool           `json:"passed"`
			Harnesses []string       `json:"harnesses"`
			Entries   []AuditEntry   `json:"entries"`
			Projects  []AuditProject `json:"projects"`
		}{
			Mode:      "list",
			Passed:    passed,
			Harnesses: audit.Harnesses,
			Entries:   entries,
			Projects:  projects,
		}); err != nil {
			return err
		}
	} else if err := writeAuditListText(s, home, entries, projects, opts.Quiet); err != nil {
		return err
	}
	if !passed {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}

func auditStatusStyle(status string) string {
	switch status {
	case "ok":
		return "pass"
	case "forbidden":
		return "fail"
	default:
		return "warn"
	}
}

func writeAuditListText(s *app.State, home string, entries []AuditEntry, projects []AuditProject, quiet bool) error {
	if len(entries) == 0 && len(projects) == 0 {
		if quiet {
			return nil
		}
		_, err := io.WriteString(s.Stdout, "No trust entries found.\n")
		return err
	}
	if len(entries) > 0 {
		rows := make([][]string, len(entries))
		for i, e := range entries {
			rows[i] = []string{report.DisplayPathInHome(e.Path, home), e.Status, strings.Join(e.Harnesses, ", ")}
		}
		if err := report.WriteTable(s.Stdout, []string{"PATH", "STATUS", "HARNESSES"}, rows, report.TableOptions{
			ColorMode: s.EffectiveColorMode(),
			CellStyle: func(_, c int, cell string) string {
				if c == 0 {
					return "bold"
				}
				if c == 1 {
					return auditStatusStyle(cell)
				}
				return "dim"
			},
		}); err != nil {
			return err
		}
	}
	if len(projects) == 0 {
		return nil
	}
	if len(entries) > 0 {
		if _, err := io.WriteString(s.Stdout, "\n"); err != nil {
			return err
		}
	}
	rows := make([][]string, len(projects))
	for i, p := range projects {
		rows[i] = []string{p.File, p.Status, report.DisplayPathInHome(p.Path, home)}
	}
	return report.WriteTable(s.Stdout, []string{"PROJECT", "STATUS", "PATH"}, rows, report.TableOptions{
		ColorMode: s.EffectiveColorMode(),
		CellStyle: func(_, c int, cell string) string {
			if c == 0 {
				return "bold"
			}
			if c == 1 {
				return auditStatusStyle(cell)
			}
			return "dim"
		},
	})
}

func removePrunedProjectFiles(home string, files []string) error {
	registry := filepath.Join(home, ".gemini", "config", "projects")
	if err := fsx.RejectSymlinkPath(registry, home, "project registry"); err != nil {
		return err
	}
	dirFD, _, err := fsx.OpenOwnedDir(registry)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	defer func() { _ = unix.Close(dirFD) }()
	for _, file := range files {
		if filepath.Base(file) != file || strings.ContainsAny(file, `/\`) {
			return fmt.Errorf("invalid project filename: %s", file)
		}
		var st unix.Stat_t
		if err := unix.Fstatat(dirFD, file, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return err
		}
		if st.Mode&unix.S_IFMT == unix.S_IFLNK {
			return fmt.Errorf("refusing symlinked project file: %s (%w)", file, fsx.ErrSymlink)
		}
		if st.Mode&unix.S_IFMT != unix.S_IFREG {
			return fmt.Errorf("refusing non-regular project file: %s (%w)", file, fsx.ErrNotRegular)
		}
		if !fsx.IsCurrentUID(st.Uid) {
			return fmt.Errorf("project file %s: %w", file, fsx.ErrOwnership)
		}
		if err := unix.Unlinkat(dirFD, file, 0); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func buildPruneSet(entries []AuditEntry) (pruned []PrunedEntry, shouldPrune func(string) bool) {
	prunePaths := make(map[string]struct{})
	pruned = make([]PrunedEntry, 0)
	for _, e := range entries {
		if e.Status != "ok" {
			pruned = append(pruned, PrunedEntry{Path: e.Path, Reason: e.Status, Harnesses: e.Harnesses})
			prunePaths[e.Path] = struct{}{}
			if filepath.IsAbs(e.Path) {
				prunePaths[fsx.EvalReal(e.Path)] = struct{}{}
			}
		}
	}
	shouldPrune = func(raw string) bool {
		if _, ok := prunePaths[raw]; ok {
			return true
		}
		if !filepath.IsAbs(raw) {
			return false
		}
		_, ok := prunePaths[fsx.EvalReal(raw)]
		return ok
	}
	return pruned, shouldPrune
}

func writePruneJSON(w io.Writer, mode string, passed, quiet bool, harnesses []string, pruned []PrunedEntry, prunedProjects, manualForbidden []string) error {
	if quiet && passed && len(pruned) == 0 && len(prunedProjects) == 0 {
		return report.WriteJSON(w, struct {
			Mode   string `json:"mode"`
			Passed bool   `json:"passed"`
		}{
			Mode:   mode,
			Passed: passed,
		})
	}
	return report.WriteJSON(w, struct {
		Mode            string        `json:"mode"`
		Passed          bool          `json:"passed"`
		Harnesses       []string      `json:"harnesses"`
		Pruned          []PrunedEntry `json:"pruned"`
		PrunedProjects  []string      `json:"pruned_projects"`
		ManualForbidden []string      `json:"manual_forbidden,omitempty"`
	}{
		Mode:            mode,
		Passed:          passed,
		Harnesses:       harnesses,
		Pruned:          pruned,
		PrunedProjects:  prunedProjects,
		ManualForbidden: manualForbidden,
	})
}

func runPrune(s *app.State, home string, opts Options) error {
	audit, err := Audit(home)
	if err != nil {
		return err
	}
	pruned, shouldPrune := buildPruneSet(audit.Entries)
	prunedProjects := make([]string, 0)
	var manualForbidden []string
	for _, p := range audit.Projects {
		if p.Local && p.Status != "ok" {
			prunedProjects = append(prunedProjects, p.File)
		} else if !p.Local && p.Status == "forbidden" {
			manualForbidden = append(manualForbidden, p.File)
		}
	}
	write := !opts.DryRun
	if len(pruned) > 0 {
		if err := applyPruneHarnesses(home, audit.Harnesses, write, shouldPrune); err != nil {
			return err
		}
	}
	if write && len(prunedProjects) > 0 {
		if err := removePrunedProjectFiles(home, prunedProjects); err != nil {
			return err
		}
	}
	mode := "prune"
	if opts.DryRun {
		mode = "dry_run"
	}
	passed := len(manualForbidden) == 0
	if opts.AsJSON {
		if err := writePruneJSON(s.Stdout, mode, passed, opts.Quiet, audit.Harnesses, pruned, prunedProjects, manualForbidden); err != nil {
			return err
		}
	} else if err := writePruneText(s, home, pruned, prunedProjects, manualForbidden, opts.DryRun, opts.Quiet); err != nil {
		return err
	}
	if !passed {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}

func applyPruneHarnesses(home string, harnesses []string, write bool, shouldPrune func(string) bool) error {
	for _, h := range harnesses {
		switch h {
		case "agy":
			if err := pruneListFile(filepath.Join(home, agySettingsRel), "trustedWorkspaces", home, false, write, shouldPrune); err != nil {
				return err
			}
		case "copilot":
			if err := pruneListFile(filepath.Join(home, copilotConfigRel), "trustedFolders", home, true, write, shouldPrune); err != nil {
				return err
			}
		case "pi":
			if err := prunePiFile(filepath.Join(home, piTrustRel), home, write, shouldPrune); err != nil {
				return err
			}
		}
	}
	return nil
}

func writePruneText(s *app.State, home string, pruned []PrunedEntry, prunedProjects, manualForbidden []string, dryRun, quiet bool) error {
	color := s.UseColor(s.Stdout)
	if len(pruned) == 0 && len(prunedProjects) == 0 && len(manualForbidden) == 0 {
		if quiet {
			return nil
		}
		_, err := io.WriteString(s.Stdout, report.Style("✓", "pass", color)+" No stale or forbidden trust entries found.\n")
		return err
	}
	verb := "pruned from "
	projVerb := "pruned project file"
	if dryRun {
		verb = "would prune from "
		projVerb = "would prune project file"
	}
	for _, e := range pruned {
		line := report.Style("-", "warn", color) + " " + report.Style(report.DisplayPathInHome(e.Path, home), "bold", color) + ": " + verb + strings.Join(e.Harnesses, ", ") + " (" + e.Reason + ")\n"
		if _, err := io.WriteString(s.Stdout, line); err != nil {
			return err
		}
	}
	for _, file := range prunedProjects {
		line := report.Style("-", "warn", color) + " " + report.Style(file, "bold", color) + ": " + projVerb + "\n"
		if _, err := io.WriteString(s.Stdout, line); err != nil {
			return err
		}
	}
	for _, file := range manualForbidden {
		line := report.Style("!", "fail", color) + " " + report.Style(file, "bold", color) + ": forbidden non-local project (edit or remove manually in ~/.gemini/config/projects)\n"
		if _, err := io.WriteString(s.Stdout, line); err != nil {
			return err
		}
	}
	return nil
}
