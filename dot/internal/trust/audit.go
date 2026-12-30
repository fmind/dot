package trust

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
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
	resolved := fsx.EvalRealAncestor(raw)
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

func auditOneProjectFile(registry, fileName, home string, forbidden map[string]struct{}) (AuditProject, error) {
	p := filepath.Join(registry, fileName)
	text, err := readTrustText(p)
	if err != nil {
		return AuditProject{}, err
	}
	doc, err := parseAgyProjectDoc(p, text)
	if err != nil {
		return AuditProject{}, err
	}
	folders := extractAgyProjectFolders(doc)
	folderList := slices.Sorted(maps.Keys(folders))
	primary, status := classifyProjectFolders(folderList, home, forbidden)
	isLocal := strings.HasPrefix(fileName, "local-")
	if isLocal && len(folderList) == 0 {
		status = "invalid"
	}
	return AuditProject{
		ID:     doc.ID,
		Name:   doc.Name,
		Path:   primary,
		File:   fileName,
		Local:  isLocal,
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
			return f, "forbidden"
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
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []AuditProject{}, nil
		}
		return nil, err
	}
	if !info.IsDir() {
		return []AuditProject{}, nil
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
		key = fsx.EvalRealAncestor(raw)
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
	for _, store := range d.stores {
		items, err := store.readEntries(home)
		if err != nil {
			return nil, err
		}
		for _, raw := range items {
			recordHarnessEntry(byPath, raw, store.name, classifyTrustPath(raw, home, forbidden))
		}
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
	if d.hasAgy {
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

func executeList(s *app.State, home string, opts ListOptions) error {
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
