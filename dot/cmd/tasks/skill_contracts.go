package main

import (
	"bytes"
	"errors"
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
	"github.com/fmind/dot/dot/internal/fsx"
)

type skillSource struct {
	name    string
	path    string
	rawText string
	body    string
	meta    map[string]any //allow:dynamic-map decodes dynamic SKILL.md YAML frontmatter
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

// discoverSourceSkills scans skills/ and .agents/skills/ under root, rejecting symlinks and orphan directories.
func discoverSourceSkills(root string) ([]skillSource, []string) {
	var skills []skillSource
	var findings []string
	byName := make(map[string]string)
	for _, rel := range []string{"skills", ".agents/skills"} {
		catalog := filepath.Join(root, filepath.FromSlash(rel))
		entries, err := os.ReadDir(catalog)
		if err != nil {
			continue
		}
		for _, e := range entries {
			sk, f := inspectSourceSkill(root, e.Name(), filepath.Join(catalog, e.Name()))
			findings = append(findings, f...)
			if sk != nil {
				if prior, dup := byName[sk.name]; dup {
					findings = append(findings, "duplicate skill name \""+sk.name+"\" in "+relativePOSIX(root, prior)+" and "+relativePOSIX(root, sk.path)+"; "+contextbudget.DuplicateGuidance)
				} else {
					byName[sk.name] = sk.path
				}
				skills = append(skills, *sk)
			}
		}
	}
	slices.SortFunc(skills, func(a, b skillSource) int {
		if c := strings.Compare(a.name, b.name); c != 0 {
			return c
		}
		return strings.Compare(a.path, b.path)
	})
	return skills, findings
}

func inspectSourceSkill(root, name, dir string) (*skillSource, []string) {
	dirInfo, err := os.Lstat(dir)
	if err != nil {
		return nil, nil
	}
	if dirInfo.Mode()&os.ModeSymlink != 0 {
		return nil, []string{relativePOSIX(root, dir) + ": symbolic link is not allowed"}
	}
	if !dirInfo.IsDir() {
		return nil, nil
	}
	skillPath := filepath.Join(dir, "SKILL.md")
	skInfo, sErr := os.Lstat(skillPath)
	if sErr == nil && skInfo.Mode()&os.ModeSymlink != 0 {
		return nil, []string{relativePOSIX(root, skillPath) + ": symbolic link is not allowed"}
	}
	if sErr != nil || !skInfo.Mode().IsRegular() {
		if hasNonCacheFiles(dir) {
			return nil, []string{relativePOSIX(root, dir) + ": skill root has files but no SKILL.md"}
		}
		return nil, nil
	}
	relSkill := relativePOSIX(root, skillPath)
	text, err := contextbudget.ReadContextInput(skillPath)
	if err != nil {
		return &skillSource{name: name, path: skillPath}, []string{relSkill + ": " + err.Error()}
	}
	meta, body, err := contextbudget.ParseFrontmatter(text, relSkill)
	if err != nil {
		return &skillSource{name: name, path: skillPath, rawText: text}, []string{err.Error()}
	}
	return &skillSource{name: name, path: skillPath, rawText: text, body: body, meta: meta}, nil
}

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

func parseSkillFrontmatter(p, root string) (meta map[string]any, body, rawText string, ok bool, findings []string) { //allow:dynamic-map decodes dynamic SKILL.md YAML frontmatter
	rel := relativePOSIX(root, p)
	text, ok, errsOut := readUTF8(p, rel, "cannot read")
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
	refsRoot, err := os.OpenRoot(refs)
	if err != nil {
		return nil
	}
	defer func() { _ = refsRoot.Close() }()
	var guides []string
	_ = fs.WalkDir(refsRoot.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Type()&os.ModeSymlink != 0 || filepath.Ext(p) != ".md" {
			return nil //nolint:nilerr // skip unreadable guide candidates
		}
		parts := strings.Split(p, "/")
		if slices.Contains(parts[:len(parts)-1], "templates") {
			return nil
		}
		data, rerr := refsRoot.ReadFile(filepath.FromSlash(p))
		if rerr != nil {
			return nil //nolint:nilerr // skip unreadable file during discovery
		}
		clean := bytes.ReplaceAll(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), []byte("\r\n"), []byte("\n"))
		hdr, _, _ := bytes.Cut(clean, []byte("\n---"))
		if filepath.Base(p) == "GUIDE.md" || (bytes.HasPrefix(clean, []byte("---\n")) && bytes.Contains(hdr, []byte("\nname:"))) {
			guides = append(guides, filepath.Join(refs, filepath.FromSlash(p)))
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
	meta map[string]any //allow:dynamic-map decodes dynamic SKILL.md YAML frontmatter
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
			lines = append(lines, fmt.Sprintf("- [%v](%s): %v", e.meta["name"], relativePOSIX(dir, e.path), e.meta["description"]))
		}
	}
	lines = append(lines, "", guideEnd)
	return strings.Join(lines, "\n")
}

func singleGuideFindings(root, skill, relSkill, parentName string, targets []string, e guideEntry, names map[string]struct{}) []string {
	var findings []string
	rel := relativePOSIX(root, e.path)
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
	relToSkill := relativePOSIX(filepath.Dir(skill), e.path)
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
	relSkill := relativePOSIX(root, skill)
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
				hint = "stale guide index; run mise run format"
			}
			findings = append(findings, relSkill+": "+hint)
		}
	}
	return findings
}

func skillFindings(root string, sk skillSource, validSupagents map[string]struct{}) []string {
	rel := relativePOSIX(root, sk.path)
	var findings []string
	if sk.rawText != "" {
		findings = append(findings, checkUnsafeUnicode(sk.rawText, rel)...)
	}
	if sk.meta == nil {
		return findings
	}
	meta, body, rawText, p := sk.meta, sk.body, sk.rawText, sk.path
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
	if meta["name"] != sk.name {
		findings = append(findings, fmt.Sprintf("%s: frontmatter name %v must match its directory %q", rel, meta["name"], sk.name))
	}
	if declared == "" || len(declared) > maxName || !namePattern.MatchString(declared) {
		findings = append(findings, fmt.Sprintf("%s: name must be a lowercase hyphenated identifier of at most %d characters", rel, maxName))
	}
	desc, descOK := meta["description"].(string)
	if !descOK || utf8.RuneCountInString(strings.TrimSpace(desc)) < 1 || utf8.RuneCountInString(strings.TrimSpace(desc)) > maxDescription {
		findings = append(findings, fmt.Sprintf("%s: description must contain 1-%d characters", rel, maxDescription))
	} else if volatileFrontmatterVersionRe.MatchString(desc) {
		findings = append(findings, rel+": avoid volatile version pins in frontmatter description")
	}
	findings = append(findings, tokenCeilingFindings(rel, rawText, skillTokenLimit, "SKILL.md")...)
	findings = append(findings, lineDensityFindings(rel, rawText)...)
	findings = append(findings, volatileBodyVersionFindings(rel, rawText)...)
	if strings.Contains(body, guideStart) && strings.Contains(body, guideEnd) && !badMarkers(body) {
		before, _, _ := strings.Cut(rawText, guideStart)
		_, after, _ := strings.Cut(rawText, guideEnd)
		findings = append(findings, tokenCeilingFindings(rel, before+after, routerTokenLimit, "router SKILL.md (excluding guide index)")...)
	}
	findings = append(findings, supagentRefFindings(rel, body, validSupagents)...)
	targets := documentTargets(body)
	entries, entryErrs := collectGuideEntries(filepath.Dir(p), root)
	findings = append(findings, guideFindings(root, p, body, targets, entries, entryErrs)...)
	guidePaths := make(map[string]struct{}, len(entries))
	for _, e := range entries {
		guidePaths[e.path] = struct{}{}
	}
	findings = append(findings, resourceFindings(root, p, body, targets, guidePaths, validSupagents)...)
	return findings
}

// repositorySkillFindings returns blocking catalog, package, and discovery-budget findings.
func repositorySkillFindings(root string) ([]string, int) {
	absRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		absRoot, _ = filepath.Abs(root)
	}
	discovered, findings := discoverSourceSkills(absRoot)
	validSupagents := supagentNames(absRoot)
	for _, sk := range discovered {
		findings = append(findings, skillFindings(absRoot, sk, validSupagents)...)
	}
	for _, rel := range []string{"AGENTS.md", "dot_agents/AGENTS.md"} {
		full := filepath.Join(absRoot, filepath.FromSlash(rel))
		if isFile(full) {
			_, _, errsOut := readUTF8(full, rel, "cannot read")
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
				rels[i] = relativePOSIX(absRoot, p)
			}
			findings = append(findings, fmt.Sprintf("agent context: duplicate skill name %q in %s; %s", dup.Name, strings.Join(rels, ", "), contextbudget.DuplicateGuidance))
		}
		for _, dup := range rep.DuplicateSubagents {
			rels := make([]string, len(dup.Paths))
			for i, p := range dup.Paths {
				rels[i] = relativePOSIX(absRoot, p)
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

func planGuideUpdate(root string, sk skillSource) (*pendingGuideUpdate, []string) {
	rel := relativePOSIX(root, sk.path)
	info, err := os.Lstat(sk.path)
	if err != nil {
		return nil, []string{rel + ": cannot stat file"}
	}
	text := sk.rawText
	if text == "" {
		return nil, nil
	}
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
		gRel := relativePOSIX(root, e.path)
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
	discovered, errList := discoverSourceSkills(root)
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
		return errors.New("skill guide sync failed")
	}
	return nil
}

// runSkillContracts validates skills or refreshes guide indexes when sync is true.
func runSkillContracts(root string, sync bool, stdout, stderr io.Writer) error {
	if sync {
		return syncGuideIndexes(root, stderr)
	}
	findings, count := repositorySkillFindings(root)
	if len(findings) > 0 {
		for _, f := range findings {
			_, _ = io.WriteString(stderr, "error: "+f+"\n")
		}
		return errors.New("skill contract validation failed")
	}
	_, err := fmt.Fprintf(stdout, "Validated %d first-party skills.\n", count)
	return err
}
