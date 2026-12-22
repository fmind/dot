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
	namePattern                  = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	volatileFrontmatterVersionRe = regexp.MustCompile(`(?i)(?:==\s*\d|@\d+\.\d+|\bv?\d+\.\d+\.\d+\b|\b(?:python|go|node)\s+\d+\.\d+\b)`)
	frontmatterFields            = map[string]struct{}{"description": {}, "name": {}}
)

type discoveredSkill struct {
	name string
	path string
}

func hasNonCacheFiles(dir string) bool {
	hasFiles := false
	_ = filepath.WalkDir(dir, func(_ string, de fs.DirEntry, err error) error {
		if err != nil || de.IsDir() {
			return nil //nolint:nilerr // ignore unreadable children during orphan scan
		}
		if de.Type()&os.ModeSymlink != 0 || (!strings.HasSuffix(de.Name(), ".pyc") && !strings.HasSuffix(de.Name(), ".pyo")) {
			hasFiles = true
		}
		return nil
	})
	return hasFiles
}

func inspectSkillCandidate(root, name, dir string, byName map[string]string) (*discoveredSkill, string) {
	skill := filepath.Join(dir, "SKILL.md")
	if isSymlink(dir) || (isDir(dir) && isSymlink(skill)) {
		target := dir
		if !isSymlink(dir) {
			target = skill
		}
		return nil, RelativePOSIX(root, target) + ": symbolic link is not allowed"
	}
	if !isDir(dir) {
		return nil, ""
	}
	if !isFile(skill) {
		if hasNonCacheFiles(dir) {
			return nil, RelativePOSIX(root, dir) + ": skill root has files but no SKILL.md"
		}
		return nil, ""
	}
	var finding string
	if prior, dup := byName[name]; dup {
		finding = fmt.Sprintf("duplicate skill directory %q in %s and %s; %s", name, RelativePOSIX(root, prior), RelativePOSIX(root, skill), contextbudget.DuplicateGuidance)
	} else {
		byName[name] = skill
	}
	return &discoveredSkill{name: name, path: skill}, finding
}

func discoverSkills(root string) ([]discoveredSkill, []string) {
	var skills []discoveredSkill
	byName := make(map[string]string)
	var findings []string
	for _, rel := range []string{"skills", ".agents/skills"} {
		catalog := filepath.Join(root, filepath.FromSlash(rel))
		entries, err := os.ReadDir(catalog)
		if !isDir(catalog) || err != nil {
			continue
		}
		for _, e := range entries {
			sk, finding := inspectSkillCandidate(root, e.Name(), filepath.Join(catalog, e.Name()), byName)
			if finding != "" {
				findings = append(findings, finding)
			}
			if sk != nil {
				skills = append(skills, *sk)
			}
		}
	}
	return skills, findings
}

func parseSkillFrontmatter(p, root string) (meta map[string]any, body, rawText string, ok bool, findings []string) {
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
		//nolint:gosec // G122: symlink entries are skipped above; reads repo skill guide metadata.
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

func singleGuideFindings(root, skill, relSkill, parentName string, targets []string, e guideEntry, names map[string]struct{}) []string {
	var findings []string
	rel := RelativePOSIX(root, e.path)
	name := strings.TrimSuffix(filepath.Base(e.path), filepath.Ext(e.path))
	if filepath.Base(e.path) == "GUIDE.md" {
		name = filepath.Base(filepath.Dir(e.path))
		if isSingleFileGuideDir(filepath.Dir(e.path)) {
			findings = append(findings, fmt.Sprintf("%s: single-file guide directory must be flattened to references/%s.md", rel, name))
		}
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
	} else if volatileFrontmatterVersionRe.MatchString(desc) {
		findings = append(findings, rel+": avoid volatile version pins in frontmatter description")
	}
	relToSkill := RelativePOSIX(filepath.Dir(skill), e.path)
	if !slices.Contains(targets, relToSkill) {
		findings = append(findings, rel+": guide needs a direct link from SKILL.md")
	}
	return findings
}

func isSingleFileGuideDir(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		name := e.Name()
		if name == "GUIDE.md" || name == "__pycache__" || strings.HasSuffix(name, ".pyc") || strings.HasSuffix(name, ".pyo") {
			continue
		}
		return false
	}
	return true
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
		findings = append(findings, singleGuideFindings(root, skill, relSkill, parentName, targets, e, names)...)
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
	} else if volatileFrontmatterVersionRe.MatchString(desc) {
		findings = append(findings, rel+": avoid volatile version pins in frontmatter description")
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
	findings = append(findings, supagentSourceFindings(absRoot, validSupagents)...)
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

type pendingGuideUpdate struct {
	path    string
	content string
	mode    os.FileMode
	rel     string
}

func planGuideUpdate(root string, sk discoveredSkill) (*pendingGuideUpdate, []string) {
	rel := RelativePOSIX(root, sk.path)
	data, err := os.ReadFile(sk.path)
	if err != nil || !utf8.Valid(data) {
		return nil, []string{rel + ": cannot read UTF-8 text"}
	}
	info, err := os.Lstat(sk.path)
	if err != nil {
		return nil, []string{rel + ": cannot stat file"}
	}
	text := string(data)
	if badMarkers(text) {
		return nil, []string{fmt.Sprintf("%s: malformed or inverted %s / %s markers", rel, guideStart, guideEnd)}
	}
	if !strings.Contains(text, guideStart) {
		return nil, nil
	}
	entries, eErrs := collectGuideEntries(filepath.Dir(sk.path), root)
	for _, e := range entries {
		if e.meta == nil {
			continue
		}
		gRel := RelativePOSIX(root, e.path)
		name, okName := e.meta["name"].(string)
		if !okName || strings.TrimSpace(name) == "" {
			eErrs = append(eErrs, gRel+": guide frontmatter requires a non-empty string name")
		}
		desc, okDesc := e.meta["description"].(string)
		if !okDesc || strings.TrimSpace(desc) == "" {
			eErrs = append(eErrs, gRel+": guide frontmatter requires a non-empty string description")
		}
	}
	if len(eErrs) > 0 {
		return nil, eErrs
	}
	index := renderGuideIndex(filepath.Dir(sk.path), entries)
	before, _, _ := strings.Cut(text, guideStart)
	_, after, _ := strings.Cut(text, guideEnd)
	updated := before + index + after
	if updated == text {
		return nil, nil
	}
	return &pendingGuideUpdate{path: sk.path, content: updated, mode: info.Mode().Perm(), rel: rel}, nil
}

func syncGuideIndexes(root string, stderr io.Writer) error {
	discovered, errList := discoverSkills(root)
	var updates []pendingGuideUpdate
	for _, sk := range discovered {
		upd, errsOut := planGuideUpdate(root, sk)
		errList = append(errList, errsOut...)
		if upd != nil {
			updates = append(updates, *upd)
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

// RunSkillContracts validates skills or refreshes guide indexes when sync is true.
func RunSkillContracts(root string, sync bool, stdout, stderr io.Writer) error {
	if sync {
		return syncGuideIndexes(root, stderr)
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
