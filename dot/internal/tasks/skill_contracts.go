package tasks

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/fmind/dot/dot/internal/contextbudget"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
)

const (
	maxDescription = 180
	maxName        = 64
	guideStart     = "<!-- guides:start -->"
	guideEnd       = "<!-- guides:end -->"
	budgetHint     = "reduce instructions or discovery without losing task triggers"
)

var (
	namePattern       = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	frontmatterFields = map[string]struct{}{"description": {}, "name": {}}
)

type discoveredSkill struct {
	name string
	path string
}

func discoverSkills(root string) ([]discoveredSkill, []string) {
	var skills []discoveredSkill
	byName := make(map[string]string)
	var findings []string
	for _, rel := range []string{"skills", ".agents/skills"} {
		catalog := filepath.Join(root, filepath.FromSlash(rel))
		if !isDir(catalog) {
			continue
		}
		entries, err := os.ReadDir(catalog)
		if err != nil {
			continue
		}
		for _, e := range entries {
			d := filepath.Join(catalog, e.Name())
			skill := filepath.Join(d, "SKILL.md")
			if isSymlink(d) || (isDir(d) && isSymlink(skill)) {
				target := d
				if !isSymlink(d) {
					target = skill
				}
				findings = append(findings, RelativePOSIX(root, target)+": symbolic link is not allowed")
			} else if isDir(d) && !isFile(skill) {
				hasFiles := false
				_ = filepath.WalkDir(d, func(_ string, de fs.DirEntry, err error) error {
					if err != nil || de.IsDir() {
						return nil //nolint:nilerr // ignore unreadable children during orphan scan
					}
					if de.Type()&os.ModeSymlink != 0 || (!strings.HasSuffix(de.Name(), ".pyc") && !strings.HasSuffix(de.Name(), ".pyo")) {
						hasFiles = true
					}
					return nil
				})
				if hasFiles {
					findings = append(findings, RelativePOSIX(root, d)+": skill root has files but no SKILL.md")
				}
			} else if isDir(d) {
				if prior, dup := byName[e.Name()]; dup {
					findings = append(findings, fmt.Sprintf("duplicate skill directory %q in %s and %s; %s", e.Name(), RelativePOSIX(root, prior), RelativePOSIX(root, skill), contextbudget.DuplicateGuidance))
				} else {
					byName[e.Name()] = skill
				}
				skills = append(skills, discoveredSkill{name: e.Name(), path: skill})
			}
		}
	}
	return skills, findings
}

func parseSkillFrontmatter(p, root string) (map[string]any, string, string, bool, []string) {
	rel := RelativePOSIX(root, p)
	text, ok, errsOut := ReadUTF8(p, rel, "cannot read")
	if !ok || len(errsOut) > 0 {
		return nil, text, text, false, errsOut
	}
	meta, body, err := contextbudget.ParseFrontmatter(text, rel)
	if err != nil {
		return nil, text, text, false, []string{err.Error()}
	}
	return meta, body, text, true, nil
}

func listGuides(dir string) []string {
	refs := filepath.Join(dir, "references")
	if isSymlink(refs) || !isDir(refs) {
		return nil
	}
	var guides []string
	_ = filepath.WalkDir(refs, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Type()&os.ModeSymlink != 0 || filepath.Ext(p) != ".md" {
			return nil //nolint:nilerr // skip unreadable guide candidates
		}
		rel := RelativePOSIX(dir, p)
		parts := strings.Split(rel, "/")
		if slices.Contains(parts[:len(parts)-1], "templates") {
			return nil
		}
		// #nosec G304,G122 -- symlink entries are skipped above; reads repo skill guide metadata.
		data, rerr := os.ReadFile(p)
		if rerr != nil {
			return nil //nolint:nilerr // skip unreadable file during discovery
		}
		clean := bytes.ReplaceAll(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), []byte("\r\n"), []byte("\n"))
		hdr, _, _ := bytes.Cut(clean, []byte("\n---"))
		if filepath.Base(p) == "GUIDE.md" || (bytes.HasPrefix(clean, []byte("---\n")) && bytes.Contains(hdr, []byte("\nname:"))) {
			guides = append(guides, p)
		}
		return nil
	})
	slices.Sort(guides)
	return guides
}

func badMarkers(text string) bool {
	starts := strings.Count(text, guideStart)
	ends := strings.Count(text, guideEnd)
	if starts == 0 && ends == 0 {
		return false
	}
	return starts != 1 || ends != 1 || strings.Index(text, guideStart) > strings.Index(text, guideEnd)
}

type guideEntry struct {
	path string
	meta map[string]any
}

func collectGuideEntries(dir, root string) ([]guideEntry, []string) {
	paths := listGuides(dir)
	entries := make([]guideEntry, 0, len(paths))
	var errsOut []string
	for _, p := range paths {
		meta, _, _, ok, ferrs := parseSkillFrontmatter(p, root)
		errsOut = append(errsOut, ferrs...)
		if !ok {
			meta = nil
		}
		entries = append(entries, guideEntry{path: p, meta: meta})
	}
	return entries, errsOut
}

func renderGuideIndex(dir string, entries []guideEntry) string {
	lines := []string{guideStart, ""}
	for _, e := range entries {
		if e.meta != nil {
			lines = append(lines, fmt.Sprintf("- [%v](%s): %v", e.meta["name"], RelativePOSIX(dir, e.path), e.meta["description"]))
		}
	}
	lines = append(lines, "", guideEnd)
	return strings.Join(lines, "\n")
}

func guideFindings(root, skill, body string, targets []string, entries []guideEntry, entryErrs []string) []string {
	findings := slices.Clone(entryErrs)
	relSkill := RelativePOSIX(root, skill)
	parentName := filepath.Base(filepath.Dir(skill))
	names := make(map[string]struct{})
	for _, e := range entries {
		if e.meta == nil {
			continue
		}
		rel := RelativePOSIX(root, e.path)
		name := strings.TrimSuffix(filepath.Base(e.path), filepath.Ext(e.path))
		if filepath.Base(e.path) == "GUIDE.md" {
			name = filepath.Base(filepath.Dir(e.path))
		}
		if !namePattern.MatchString(name) || len(name) > maxName {
			findings = append(findings, rel+": invalid guide name")
		}
		if len(e.meta) != 2 || e.meta["name"] == nil || e.meta["description"] == nil {
			findings = append(findings, rel+": first-party guide frontmatter requires only name and description")
		}
		if e.meta["name"] != name {
			findings = append(findings, fmt.Sprintf("%s: guide name must match %q", rel, name))
		}
		if strings.Contains("-"+name+"-", "-"+parentName+"-") {
			findings = append(findings, fmt.Sprintf("%s: guide name %q must not repeat its parent skill", rel, name))
		}
		if _, dup := names[name]; dup {
			findings = append(findings, fmt.Sprintf("%s: duplicate guide %q", relSkill, name))
		}
		names[name] = struct{}{}
		desc, ok := e.meta["description"].(string)
		if !ok || utf8.RuneCountInString(strings.TrimSpace(desc)) < 1 || utf8.RuneCountInString(strings.TrimSpace(desc)) > maxDescription {
			findings = append(findings, fmt.Sprintf("%s: guide description must contain 1-%d characters", rel, maxDescription))
		}
		relToSkill := RelativePOSIX(filepath.Dir(skill), e.path)
		if !slices.Contains(targets, relToSkill) {
			findings = append(findings, rel+": guide needs a direct link from SKILL.md")
		}
	}
	hasStart := strings.Contains(body, guideStart)
	hasEnd := strings.Contains(body, guideEnd)
	if badMarkers(body) {
		findings = append(findings, fmt.Sprintf("%s: malformed or inverted %s / %s markers", relSkill, guideStart, guideEnd))
	} else if len(entries) > 0 || hasStart || strings.Contains(body, "## Task guides") {
		if !strings.Contains(body, renderGuideIndex(filepath.Dir(skill), entries)) {
			hint := fmt.Sprintf("add %s and %s markers for the guide index", guideStart, guideEnd)
			if hasStart && hasEnd {
				hint = "stale guide index; run mise run format:skills"
			}
			findings = append(findings, relSkill+": "+hint)
		}
	}
	return findings
}

func skillFindings(root, name, p string, validSupagents map[string]struct{}) []string {
	rel := RelativePOSIX(root, p)
	meta, body, rawText, ok, findings := parseSkillFrontmatter(p, root)
	if !ok || meta == nil {
		return findings
	}
	var unknown []string
	for k := range meta {
		if _, allowed := frontmatterFields[k]; !allowed {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) > 0 {
		slices.Sort(unknown)
		findings = append(findings, rel+": unknown frontmatter fields: "+strings.Join(unknown, ", "))
	}
	declared, _ := meta["name"].(string)
	if meta["name"] != name {
		findings = append(findings, fmt.Sprintf("%s: frontmatter name %v must match its directory %q", rel, meta["name"], name))
	}
	if len(declared) == 0 || len(declared) > maxName || !namePattern.MatchString(declared) {
		findings = append(findings, fmt.Sprintf("%s: name must be a lowercase hyphenated identifier of at most %d characters", rel, maxName))
	}
	desc, descOK := meta["description"].(string)
	if !descOK || utf8.RuneCountInString(strings.TrimSpace(desc)) < 1 || utf8.RuneCountInString(strings.TrimSpace(desc)) > maxDescription {
		findings = append(findings, fmt.Sprintf("%s: description must contain 1-%d characters", rel, maxDescription))
	}
	findings = append(findings, tokenCeilingFindings(rel, rawText, SkillTokenLimit, "SKILL.md")...)
	if strings.Contains(body, guideStart) && strings.Contains(body, guideEnd) && !badMarkers(body) {
		before, _, _ := strings.Cut(rawText, guideStart)
		_, after, _ := strings.Cut(rawText, guideEnd)
		findings = append(findings, tokenCeilingFindings(rel, before+after, RouterTokenLimit, "router SKILL.md (excluding guide index)")...)
	}
	findings = append(findings, supagentRefFindings(rel, body, validSupagents)...)
	targets := DocumentTargets(body)
	entries, entryErrs := collectGuideEntries(filepath.Dir(p), root)
	findings = append(findings, guideFindings(root, p, body, targets, entries, entryErrs)...)
	guidePaths := make(map[string]struct{}, len(entries))
	for _, e := range entries {
		guidePaths[e.path] = struct{}{}
	}
	findings = append(findings, resourceFindings(root, p, body, targets, guidePaths, validSupagents)...)
	return findings
}

// RepositorySkillFindings returns blocking catalog, package, and discovery-budget findings.
func RepositorySkillFindings(root string) ([]string, int) {
	absRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		absRoot, _ = filepath.Abs(root)
	}
	discovered, findings := discoverSkills(absRoot)
	validSupagents := SupagentNames(absRoot)
	slices.SortFunc(discovered, func(a, b discoveredSkill) int { return strings.Compare(a.name, b.name) })
	for _, sk := range discovered {
		findings = append(findings, skillFindings(absRoot, sk.name, sk.path, validSupagents)...)
	}
	for _, rel := range []string{"AGENTS.md", "dot_agents/AGENTS.md"} {
		full := filepath.Join(absRoot, filepath.FromSlash(rel))
		if isFile(full) {
			_, _, errsOut := ReadUTF8(full, rel, "cannot read")
			findings = append(findings, errsOut...)
		}
	}
	rep, rerr := contextbudget.BuildReport(absRoot, "", absRoot, "")
	if rerr != nil {
		findings = append(findings, "agent context: "+rerr.Error())
	} else {
		for _, sc := range []string{"global", "local"} {
			if b := rep.Budgets[sc]; !b.Passed {
				findings = append(findings, fmt.Sprintf("%s AGENTS.md + skill discovery contains %d estimated tokens; must be below %d; %s", sc, b.EstimatedTokens, contextbudget.ContextTokenLimit, budgetHint))
			}
			if b := rep.SubagentBudgets[sc]; !b.Passed {
				findings = append(findings, fmt.Sprintf("%s subagent discovery contains %d estimated tokens; must be below %d; %s", sc, b.EstimatedTokens, contextbudget.SubagentTokenLimit, budgetHint))
			}
		}
		for _, dup := range rep.Duplicates {
			rels := make([]string, len(dup.Paths))
			for i, p := range dup.Paths {
				rels[i] = RelativePOSIX(absRoot, p)
			}
			findings = append(findings, fmt.Sprintf("agent context: duplicate skill name %q in %s; %s", dup.Name, strings.Join(rels, ", "), contextbudget.DuplicateGuidance))
		}
		for _, dup := range rep.DuplicateSubagents {
			rels := make([]string, len(dup.Paths))
			for i, p := range dup.Paths {
				rels[i] = RelativePOSIX(absRoot, p)
			}
			findings = append(findings, fmt.Sprintf("agent context: duplicate subagent name %q in %s; %s", dup.Name, strings.Join(rels, ", "), contextbudget.DuplicateSubagentGuidance))
		}
	}
	slices.Sort(findings)
	return slices.Compact(findings), len(discovered)
}

// RunSkillContracts validates skills or refreshes guide indexes when sync is true.
func RunSkillContracts(root string, sync bool, stdout, stderr io.Writer) error {
	if sync {
		discovered, errList := discoverSkills(root)
		type pendingUpdate struct {
			path    string
			content string
			mode    os.FileMode
			rel     string
		}
		var updates []pendingUpdate
		for _, sk := range discovered {
			rel := RelativePOSIX(root, sk.path)
			// #nosec G304 -- reading repository SKILL.md for index sync.
			data, err := os.ReadFile(sk.path)
			if err != nil || !utf8.Valid(data) {
				errList = append(errList, rel+": cannot read UTF-8 text")
				continue
			}
			info, err := os.Lstat(sk.path)
			if err != nil {
				errList = append(errList, rel+": cannot stat file")
				continue
			}
			text := string(data)
			if badMarkers(text) {
				errList = append(errList, fmt.Sprintf("%s: malformed or inverted %s / %s markers", rel, guideStart, guideEnd))
				continue
			}
			if !strings.Contains(text, guideStart) {
				continue
			}
			entries, eErrs := collectGuideEntries(filepath.Dir(sk.path), root)
			if len(eErrs) > 0 {
				errList = append(errList, eErrs...)
				continue
			}
			index := renderGuideIndex(filepath.Dir(sk.path), entries)
			before, _, _ := strings.Cut(text, guideStart)
			_, after, _ := strings.Cut(text, guideEnd)
			updated := before + index + after
			if updated != text {
				updates = append(updates, pendingUpdate{path: sk.path, content: updated, mode: info.Mode().Perm(), rel: rel})
			}
		}
		if len(errList) == 0 {
			for _, u := range updates {
				if err := fsx.WriteAtomicFile(u.path, []byte(u.content), u.mode); err != nil {
					errList = append(errList, fmt.Sprintf("%s: cannot write synced file (%v)", u.rel, err))
					break
				}
			}
		}
		if len(errList) > 0 {
			_, _ = io.WriteString(stderr, strings.Join(errList, "\n")+"\n")
			return errs.New(errs.CodeRuntime, "skill guide sync failed")
		}
		return nil
	}
	findings, count := RepositorySkillFindings(root)
	if len(findings) > 0 {
		for _, f := range findings {
			_, _ = io.WriteString(stderr, "error: "+f+"\n")
		}
		return errs.New(errs.CodeRuntime, "skill contract validation failed")
	}
	_, err := fmt.Fprintf(stdout, "Validated %d first-party skills.\n", count)
	return err
}
