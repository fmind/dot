package trust

import (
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

// AuditReport summarizes trusted folders for a home directory.
type AuditReport struct {
	Harnesses []string     `json:"harnesses"`
	Entries   []AuditEntry `json:"entries"`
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

// Audit inspects installed agent harnesses without modifying files.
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
		}, nil
	}
	entries, err := collectHarnessEntries(realHome, d, forbiddenSet(realHome))
	if err != nil {
		return AuditReport{}, err
	}
	return AuditReport{
		Harnesses: harnesses,
		Entries:   entries,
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
	if opts.AsJSON {
		if err := report.WriteJSON(s.Stdout, struct {
			Mode      string       `json:"mode"`
			Passed    bool         `json:"passed"`
			Harnesses []string     `json:"harnesses"`
			Entries   []AuditEntry `json:"entries"`
		}{
			Mode:      "list",
			Passed:    passed,
			Harnesses: audit.Harnesses,
			Entries:   entries,
		}); err != nil {
			return err
		}
	} else if err := writeAuditListText(s, home, entries, opts.Quiet); err != nil {
		return err
	}
	if !passed {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}
