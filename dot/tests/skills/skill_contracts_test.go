package skills_test

import (
	"bytes"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/fmind/dot/dot/internal/contextbudget"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/testkit"
)

const (
	skillMaxDescription = 180
	skillMaxName        = 64
	skillTokenLimit     = 1200
	routerTokenLimit    = 1000
	markdownTokenLimit  = 1500
	maxProseLineChars   = 170
	skillGuideStart     = "<!-- guides:start -->"
	skillGuideEnd       = "<!-- guides:end -->"
	skillBudgetHint     = "reduce instructions or discovery without losing task triggers"
)

var (
	skillNameRe             = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	skillFrontmatterAllowed = map[string]struct{}{"description": {}, "name": {}}
	skillResourceDirs       = map[string]struct{}{"assets": {}, "references": {}, "scripts": {}, "templates": {}}
	skillSupagentRefRe      = regexp.MustCompile(`\bfmind-review-[a-z0-9-]+\b`)
	skillTaskGuidesHeading  = regexp.MustCompile(`(?m)^## Task guides\b`)
	skillFenceRe            = regexp.MustCompile(`^\s*(` + "`{3,}" + `|~{3,})`)
	skillMDLinkRe           = regexp.MustCompile(`!?\[(?:[^\[\]]|\[[^\]]*\])*\]\(\s*(?:<([^>\n]+)>|([^)\s]+))`)
	skillMDRefDefRe         = regexp.MustCompile(`^\s{0,3}\[([^\]\n]+)\]:\s*(?:<([^>\n]+)>|([^\s]+))`)
	skillMDLinkStripRe      = regexp.MustCompile(`\]\((?:<[^>\n]+>|[^)\n]*)\)`)
	skillBareURLRe          = regexp.MustCompile(`https?://\S+`)
	skillIPv4Re             = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`)
	skillVolatileVerRe      = regexp.MustCompile(`(?i)(?:==\s*\d+\.\d+(?:\.\d+)?|@\d+\.\d+(?:\.\d+)?|\b(?:gemini|claude|gpt)-\d[\w.-]*|\$\d+(?:\.\d+)?\s*/\s*(?:1?[km]|gb|mo|hr|month|hour|token)\b|\bv?\d+\.\d+\.\d+\b)`)
	skillVolatileRuntimeRe  = regexp.MustCompile(`(?i)\b(?:python|go|node)\s+\d+\.\d+\b`)
	skillAllowedSemverRe    = regexp.MustCompile(`^v(?:0\.1\.0|[1-9]\d*\.0\.0)$`)
	skillDotCLICmdRe        = regexp.MustCompile(`\bdot\s+(?:--?[a-zA-Z0-9-]+\s+)*(?:check|completion|config|context|doctor|login|privacy|pull|review|secret|status|sync|tool|trust)\b`)
	skillDotCLIArgvRe       = regexp.MustCompile(`["']dot["']\s*,\s*(?:["']--?[a-zA-Z0-9-]+["']\s*,\s*)?["'](?:check|completion|config|context|doctor|login|privacy|pull|review|secret|status|sync|tool|trust)["']`)
	skillDotCLIPathRe       = regexp.MustCompile(`(?:\.local/bin/|cmd/)dot\b|\bfmind/dot\b`)
)

type mdFenceTracker struct {
	char   byte
	length int
}

func (f *mdFenceTracker) consume(line string) bool {
	if m := skillFenceRe.FindStringSubmatchIndex(line); m != nil {
		marker := line[m[2]:m[3]]
		if f.length == 0 {
			f.char, f.length = marker[0], len(marker)
			return true
		}
		if marker[0] == f.char && len(marker) >= f.length && strings.TrimSpace(line[m[1]:]) == "" {
			f.length = 0
			return true
		}
	}
	return f.length > 0
}

type strictFrontmatter struct {
	keys        []string
	name        string
	nameOK      bool
	rawName     string
	description string
	descOK      bool
}

type discoveredSkill struct {
	name    string
	path    string
	rawText string
	body    string
	hasMeta bool
	meta    strictFrontmatter
}

type discoveredGuide struct {
	path    string
	hasMeta bool
	meta    strictFrontmatter
}

func skillRelPOSIX(root, p string) string {
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return p
	}
	return filepath.ToSlash(rel)
}

func skillIsDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

func skillIsFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
}

func skillIsSymlink(p string) bool {
	info, err := os.Lstat(p)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}

func skillCheckUnsafeUnicode(text, rel string) []string {
	if r, kind, ok := report.FindUnsafeChar(text); ok {
		label := "bidirectional or invisible Unicode"
		if kind == "ascii_control" || kind == "c1_control" {
			label = "unsafe control character"
		}
		return []string{fmt.Sprintf("%s: %s U+%04X", rel, label, r)}
	}
	return nil
}

func skillReadUTF8(p, rel, verb string) (string, bool, []string) {
	data, err := fsx.ReadRootFile(filepath.Dir(p), filepath.Base(p))
	if err != nil {
		return "", false, []string{fmt.Sprintf("%s: %s: %v", rel, verb, err)}
	}
	if !utf8.Valid(data) {
		return "", false, []string{rel + ": is not UTF-8"}
	}
	text := string(data)
	if errsOut := skillCheckUnsafeUnicode(text, rel); len(errsOut) > 0 {
		return text, true, errsOut
	}
	return text, true, nil
}

func parseStrictFrontmatter(text, label string) (strictFrontmatter, string, error) {
	node, body, err := contextbudget.ParseFrontmatterNode(text, label)
	if err != nil {
		return strictFrontmatter{}, body, err
	}
	var pm strictFrontmatter
	for i := 0; i+1 < len(node.Content); i += 2 {
		kNode, vNode := node.Content[i], node.Content[i+1]
		key := kNode.Value
		pm.keys = append(pm.keys, key)
		switch key {
		case "name":
			if vNode.Tag == "!!str" {
				pm.name = vNode.Value
				pm.nameOK = true
			}
			pm.rawName = vNode.Value
		case "description":
			if vNode.Tag == "!!str" {
				pm.description = vNode.Value
				pm.descOK = true
			}
		}
	}
	return pm, body, nil
}

func hasSkillVolatileVersion(text string) bool {
	if skillVolatileRuntimeRe.MatchString(text) {
		return true
	}
	for _, match := range skillVolatileVerRe.FindAllString(text, -1) {
		if !skillAllowedSemverRe.MatchString(match) {
			return true
		}
	}
	return false
}

func stripMarkdownInlineCode(line string) string {
	var out strings.Builder
	i := 0
	for i < len(line) {
		if line[i] != '`' {
			out.WriteByte(line[i])
			i++
			continue
		}
		j := i
		for j < len(line) && line[j] == '`' {
			j++
		}
		ticks := line[i:j]
		end := strings.Index(line[j:], ticks)
		if end < 0 {
			out.WriteString(ticks)
			i = j
			continue
		}
		i = j + end + len(ticks)
	}
	return out.String()
}

func extractMarkdownTargets(content string) []string {
	var targets []string
	var fences mdFenceTracker
	for line := range strings.SplitSeq(content, "\n") {
		if fences.consume(line) {
			continue
		}
		if ref := skillMDRefDefRe.FindStringSubmatch(line); ref != nil {
			if ref[2] != "" {
				targets = append(targets, ref[2])
			} else {
				targets = append(targets, ref[3])
			}
			continue
		}
		cleaned := stripMarkdownInlineCode(line)
		for _, lm := range skillMDLinkRe.FindAllStringSubmatch(cleaned, -1) {
			if lm[1] != "" {
				targets = append(targets, lm[1])
			} else {
				targets = append(targets, lm[2])
			}
		}
	}
	return targets
}

func isSkillPathChar(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') ||
		b == '_' || b == '.' || b == '+' || b == '-' || b == '/'
}

func containsSkillRelRef(docText, relStr string) bool {
	pos := 0
	for {
		idx := strings.Index(docText[pos:], relStr)
		if idx < 0 {
			return false
		}
		start := pos + idx
		end := start + len(relStr)
		leftOK := start == 0 || !isSkillPathChar(docText[start-1])
		if !leftOK && start >= 2 && docText[start-2] == '.' && docText[start-1] == '/' {
			leftOK = start == 2 || !isSkillPathChar(docText[start-3])
		}
		rightOK := end == len(docText) || !isSkillPathChar(docText[end])
		if leftOK && rightOK {
			return true
		}
		pos = start + 1
	}
}

func resolveSkillLinkedPaths(doc string, targets []string) map[string]struct{} {
	linked := make(map[string]struct{})
	for _, t := range targets {
		u, err := url.Parse(t)
		if err != nil || u.Scheme != "" || u.Host != "" || u.Path == "" {
			continue
		}
		unesc, err := url.PathUnescape(u.Path)
		if err != nil {
			continue
		}
		cand := filepath.Join(filepath.Dir(doc), filepath.FromSlash(unesc))
		if r, err := filepath.EvalSymlinks(cand); err == nil {
			linked[r] = struct{}{}
		} else {
			linked[filepath.Clean(cand)] = struct{}{}
		}
	}
	return linked
}

func isSkillTemplateDoc(skillDir, res string) bool {
	if filepath.Ext(res) != ".md" {
		return false
	}
	parts := strings.Split(skillRelPOSIX(skillDir, res), "/")
	return slices.Contains(parts[:max(0, len(parts)-1)], "templates")
}

func computeReachableSkillResources(skill string, texts map[string]string, resources map[string]struct{}, skillTargets []string) map[string]struct{} {
	skillDir := filepath.Dir(skill)
	resolvedRes := make(map[string]string, len(resources))
	for res := range resources {
		if r, err := filepath.EvalSymlinks(res); err == nil {
			resolvedRes[res] = r
		} else {
			resolvedRes[res] = res
		}
	}
	reached := map[string]struct{}{skill: {}}
	pending := []string{skill}
	for len(pending) > 0 {
		doc := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		docText := texts[doc]
		targets := skillTargets
		if doc != skill {
			targets = extractMarkdownTargets(docText)
		}
		linked := resolveSkillLinkedPaths(doc, targets)
		for res := range resources {
			if _, ok := reached[res]; ok {
				continue
			}
			_, hit := linked[resolvedRes[res]]
			if !hit {
				relStr, err := filepath.Rel(filepath.Dir(doc), res)
				hit = err == nil && containsSkillRelRef(docText, filepath.ToSlash(relStr))
			}
			if !hit {
				continue
			}
			reached[res] = struct{}{}
			if _, hasText := texts[res]; hasText && filepath.Ext(res) == ".md" && !isSkillTemplateDoc(skillDir, res) {
				pending = append(pending, res)
			}
		}
	}
	return reached
}

func loadValidSupagentNames(root string) map[string]struct{} {
	found := make(map[string]struct{})
	hasDir := false
	for _, rel := range []string{"dot_agents/supagents", ".agents/supagents"} {
		d := filepath.Join(root, filepath.FromSlash(rel))
		if !skillIsDir(d) {
			continue
		}
		hasDir = true
		if entries, err := os.ReadDir(d); err == nil {
			for _, e := range entries {
				name := e.Name()
				if strings.HasPrefix(name, "fmind-review-") && strings.HasSuffix(name, ".md") && skillIsFile(filepath.Join(d, name)) {
					found[strings.TrimSuffix(name, ".md")] = struct{}{}
				}
			}
		}
	}
	if !hasDir {
		return nil
	}
	return found
}

func checkSkillSupagentRefs(rel, text string, valid map[string]struct{}) []string {
	if valid == nil {
		return nil
	}
	seen := make(map[string]struct{})
	var unknown []string
	for _, name := range skillSupagentRefRe.FindAllString(text, -1) {
		if _, ok := valid[name]; ok {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		unknown = append(unknown, name)
	}
	slices.Sort(unknown)
	out := make([]string, 0, len(unknown))
	for _, name := range unknown {
		out = append(out, fmt.Sprintf("%s: unknown reviewer supagent reference %q", rel, name))
	}
	return out
}

func checkSkillTokens(rel, text string, limit int, label string) []string {
	tokens := contextbudget.EstimatedTokens(utf8.RuneCountInString(text))
	if tokens >= limit {
		return []string{fmt.Sprintf("%s: %s contains %s estimated tokens; must be below %s", rel, label, report.FormatInt(tokens), report.FormatInt(limit))}
	}
	return nil
}

func checkSkillLineDensity(rel, rawText string) []string {
	var findings []string
	var fences mdFenceTracker
	inFrontmatter := false
	for idx, line := range strings.Split(strings.ReplaceAll(rawText, "\r\n", "\n"), "\n") {
		if idx == 0 && strings.TrimRight(line, " \t") == "---" {
			inFrontmatter = true
			continue
		}
		if inFrontmatter {
			if strings.TrimRight(line, " \t") == "---" {
				inFrontmatter = false
			}
			continue
		}
		trimmed := strings.TrimSpace(line)
		if fences.consume(line) || strings.HasPrefix(trimmed, "|") || strings.HasPrefix(trimmed, "<!--") {
			continue
		}
		visible := skillMDLinkStripRe.ReplaceAllString(line, "]")
		if n := utf8.RuneCountInString(visible); n > maxProseLineChars {
			findings = append(findings, fmt.Sprintf("%s: line %d: prose line exceeds %d characters (%d visible)", rel, idx+1, maxProseLineChars, n))
		}
	}
	return findings
}

func checkSkillVolatileBody(rel, content string) []string {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	start := 0
	if len(lines) > 0 && strings.TrimRight(lines[0], " \t") == "---" {
		for i := 1; i < len(lines); i++ {
			if strings.TrimRight(lines[i], " \t") == "---" {
				start = i + 1
				break
			}
		}
	}
	var findings []string
	var fences mdFenceTracker
	for idx := start; idx < len(lines); idx++ {
		line := lines[idx]
		if fences.consume(line) {
			continue
		}
		cleaned := skillMDLinkStripRe.ReplaceAllString(line, "]()")
		cleaned = skillBareURLRe.ReplaceAllString(cleaned, "")
		cleaned = skillIPv4Re.ReplaceAllString(cleaned, "")
		for _, match := range skillVolatileVerRe.FindAllString(cleaned, -1) {
			if skillAllowedSemverRe.MatchString(match) {
				continue
			}
			findings = append(findings, fmt.Sprintf("%s: line %d: avoid volatile version, model ID, or price pin %q in skill prose", rel, idx+1, match))
		}
	}
	return findings
}

func checkSkillPortableNoDotDep(rel, content string) []string {
	var findings []string
	for idx, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		for _, re := range []*regexp.Regexp{skillDotCLICmdRe, skillDotCLIArgvRe, skillDotCLIPathRe} {
			if match := re.FindString(line); match != "" {
				findings = append(findings, fmt.Sprintf("%s: line %d: portable template or script must not depend on workstation-only dot CLI (%q)", rel, idx+1, match))
				break
			}
		}
	}
	return findings
}

func listSkillGuides(dir string) []string {
	refs := filepath.Join(dir, "references")
	if skillIsSymlink(refs) || !skillIsDir(refs) {
		return nil
	}
	refsRoot, err := os.OpenRoot(refs)
	if err != nil {
		return nil
	}
	defer func() { _ = refsRoot.Close() }()
	var guides []string
	_ = fs.WalkDir(refsRoot.FS(), ".", func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || d.Type()&os.ModeSymlink != 0 || filepath.Ext(p) != ".md" {
			return nil //nolint:nilerr // skip unreadable guide candidates
		}
		parts := strings.Split(p, "/")
		if slices.Contains(parts[:len(parts)-1], "templates") {
			return nil
		}
		data, rerr := refsRoot.ReadFile(filepath.FromSlash(p))
		if rerr != nil {
			return nil //nolint:nilerr // skip unreadable file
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

func hasBadGuideMarkers(text string) bool {
	starts := strings.Count(text, skillGuideStart)
	ends := strings.Count(text, skillGuideEnd)
	if starts == 0 && ends == 0 {
		return false
	}
	return starts != 1 || ends != 1 || strings.Index(text, skillGuideStart) > strings.Index(text, skillGuideEnd)
}

func renderSkillGuideIndex(dir string, entries []discoveredGuide) string {
	lines := []string{skillGuideStart, ""}
	for _, e := range entries {
		if e.hasMeta {
			lines = append(lines, fmt.Sprintf("- [%s](%s): %s", e.meta.name, skillRelPOSIX(dir, e.path), e.meta.description))
		}
	}
	lines = append(lines, "", skillGuideEnd)
	return strings.Join(lines, "\n")
}

func isSingleFileSkillGuideDir(dir string) bool {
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

func checkSkillGuides(root, skill, body string, targets []string) ([]string, map[string]struct{}) {
	dir := filepath.Dir(skill)
	paths := listSkillGuides(dir)
	entries := make([]discoveredGuide, 0, len(paths))
	guidePaths := make(map[string]struct{}, len(paths))
	var findings []string
	for _, p := range paths {
		guidePaths[p] = struct{}{}
		rel := skillRelPOSIX(root, p)
		text, ok, readErrs := skillReadUTF8(p, rel, "cannot read")
		findings = append(findings, readErrs...)
		if !ok || len(readErrs) > 0 {
			entries = append(entries, discoveredGuide{path: p})
			continue
		}
		meta, _, err := parseStrictFrontmatter(text, rel)
		if err != nil {
			findings = append(findings, err.Error())
			entries = append(entries, discoveredGuide{path: p})
			continue
		}
		entries = append(entries, discoveredGuide{path: p, hasMeta: true, meta: meta})
	}
	relSkill := skillRelPOSIX(root, skill)
	parentName := filepath.Base(dir)
	names := make(map[string]struct{})
	for _, e := range entries {
		if !e.hasMeta {
			continue
		}
		rel := skillRelPOSIX(root, e.path)
		relToSkill := skillRelPOSIX(dir, e.path)
		parts := strings.Split(relToSkill, "/")
		name := strings.TrimSuffix(filepath.Base(e.path), filepath.Ext(e.path))
		if filepath.Base(e.path) == "GUIDE.md" {
			if len(parts) != 3 || parts[0] != "references" {
				findings = append(findings, rel+": indexed GUIDE.md must live at references/<name>/GUIDE.md")
			}
			name = filepath.Base(filepath.Dir(e.path))
			if isSingleFileSkillGuideDir(filepath.Dir(e.path)) {
				findings = append(findings, fmt.Sprintf("%s: single-file guide directory must be flattened to references/%s.md", rel, name))
			}
		} else if len(parts) != 2 || parts[0] != "references" {
			findings = append(findings, rel+": indexed guide must live at references/<name>.md or references/<name>/GUIDE.md")
		}
		if !skillNameRe.MatchString(name) || len(name) > skillMaxName {
			findings = append(findings, rel+": invalid guide name")
		}
		if len(e.meta.keys) != 2 || !e.meta.nameOK || !e.meta.descOK {
			findings = append(findings, rel+": first-party guide frontmatter requires only name and description")
		}
		if !e.meta.nameOK || e.meta.name != name {
			findings = append(findings, fmt.Sprintf("%s: guide name must match %q", rel, name))
		}
		if strings.Contains("-"+name+"-", "-"+parentName+"-") {
			findings = append(findings, fmt.Sprintf("%s: guide name %q must not repeat its parent skill", rel, name))
		}
		if _, dup := names[name]; dup {
			findings = append(findings, fmt.Sprintf("%s: duplicate guide %q", relSkill, name))
		}
		names[name] = struct{}{}
		desc := e.meta.description
		if !e.meta.descOK || utf8.RuneCountInString(strings.TrimSpace(desc)) < 1 || utf8.RuneCountInString(strings.TrimSpace(desc)) > skillMaxDescription {
			findings = append(findings, fmt.Sprintf("%s: guide description must contain 1-%d characters", rel, skillMaxDescription))
		} else if hasSkillVolatileVersion(desc) {
			findings = append(findings, rel+": avoid volatile version pins in frontmatter description")
		}
		if !slices.Contains(targets, relToSkill) {
			findings = append(findings, rel+": guide needs a direct link from SKILL.md")
		}
	}
	hasStart := strings.Contains(body, skillGuideStart)
	hasEnd := strings.Contains(body, skillGuideEnd)
	if hasBadGuideMarkers(body) {
		findings = append(findings, fmt.Sprintf("%s: malformed or inverted %s / %s markers", relSkill, skillGuideStart, skillGuideEnd))
	} else if len(entries) > 0 || hasStart || strings.Contains(body, "## Task guides") {
		if !strings.Contains(body, renderSkillGuideIndex(dir, entries)) {
			hint := fmt.Sprintf("add %s and %s markers for the guide index", skillGuideStart, skillGuideEnd)
			if hasStart && hasEnd {
				hint = "stale guide index; run mise run format"
			}
			findings = append(findings, relSkill+": "+hint)
		}
	}
	return findings, guidePaths
}

func checkSkillResources(root, skill, skillBody string, skillTargets []string, guidePaths, validSupagents map[string]struct{}) []string {
	dir := filepath.Dir(skill)
	relSkill := skillRelPOSIX(root, skill)
	texts := map[string]string{skill: skillBody}
	resources := make(map[string]struct{})
	allDirs := make(map[string]struct{})
	nonEmptyDirs := make(map[string]struct{})
	var findings []string

	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			findings = append(findings, fmt.Sprintf("%s: cannot inspect resource: %v", skillRelPOSIX(root, p), err))
			return nil
		}
		if p == skill {
			return nil
		}
		lowerName := strings.ToLower(d.Name())
		if d.Name() == "__pycache__" || strings.HasSuffix(lowerName, ".pyc") || strings.HasSuffix(lowerName, ".pyo") {
			findings = append(findings, skillRelPOSIX(root, p)+": compiled Python bytecode or __pycache__ is not allowed in skill package")
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() && p != dir {
			allDirs[p] = struct{}{}
			return nil
		}
		if p != dir {
			prefix := dir + string(filepath.Separator)
			for ancestor := filepath.Dir(p); ancestor != dir && strings.HasPrefix(ancestor, prefix); ancestor = filepath.Dir(ancestor) {
				nonEmptyDirs[ancestor] = struct{}{}
			}
		}
		relPkg := skillRelPOSIX(dir, p)
		rel := skillRelPOSIX(root, p)
		parts := strings.Split(relPkg, "/")
		parentParts := parts[:len(parts)-1]
		info, lerr := os.Lstat(p)
		if lerr != nil {
			findings = append(findings, fmt.Sprintf("%s: cannot inspect resource: %v", rel, lerr))
			return nil
		}
		if info.Mode()&os.ModeSymlink != 0 {
			findings = append(findings, fmt.Sprintf("%s: symbolic link %q is not allowed", relSkill, relPkg))
			return nil
		}
		if info.IsDir() {
			return nil
		}
		first := parts[0]
		if _, ok := skillResourceDirs[first]; !ok {
			findings = append(findings, rel+": unsupported package path; use a standard resource directory")
			return nil
		}
		if !info.Mode().IsRegular() {
			findings = append(findings, fmt.Sprintf("%s: non-regular resource %q is not allowed", relSkill, relPkg))
			return nil
		}
		if first == "references" && len(parentParts) > 1 && slices.Contains(parentParts[1:], "references") {
			findings = append(findings, rel+": nested references/ directory is forbidden")
		}
		if filepath.Base(p) == "SKILL.md" {
			findings = append(findings, rel+": nested SKILL.md enters host discovery; use a guide instead")
		}
		if info.Mode().Perm()&0o111 != 0 && !slices.Contains(parentParts, "scripts") {
			findings = append(findings, fmt.Sprintf("%s: executable outside scripts/ at %q", relSkill, relPkg))
		}
		resources[p] = struct{}{}
		if first == "assets" {
			return nil
		}
		text, ok, readErrs := skillReadUTF8(p, rel, "cannot read resource")
		findings = append(findings, readErrs...)
		if !ok {
			return nil
		}
		texts[p] = text
		if strings.HasPrefix(rel, "skills/") && (slices.Contains(parentParts, "templates") || slices.Contains(parentParts, "scripts")) {
			findings = append(findings, checkSkillPortableNoDotDep(rel, text)...)
		}
		if first == "references" && filepath.Ext(p) == ".md" && !slices.Contains(parentParts, "templates") {
			findings = append(findings, checkSkillSupagentRefs(rel, text, validSupagents)...)
			findings = append(findings, checkSkillLineDensity(rel, text)...)
			findings = append(findings, checkSkillVolatileBody(rel, text)...)
			findings = append(findings, checkSkillTokens(rel, text, markdownTokenLimit, "file")...)
			if skillTaskGuidesHeading.MatchString(text) {
				findings = append(findings, rel+": reserve '## Task guides' for synced SKILL.md indexes; use '## References'")
			}
			if _, isGuide := guidePaths[p]; !isGuide && (strings.HasPrefix(text, "---\n") || strings.HasPrefix(text, "---\r\n")) {
				findings = append(findings, rel+": supporting reference must not include YAML frontmatter")
			}
		}
		return nil
	})

	for d := range allDirs {
		if _, has := nonEmptyDirs[d]; !has {
			findings = append(findings, skillRelPOSIX(root, d)+": empty directory is not allowed in skill package")
		}
	}
	reached := computeReachableSkillResources(skill, texts, resources, skillTargets)
	for p := range resources {
		if _, ok := reached[p]; !ok {
			findings = append(findings, skillRelPOSIX(root, p)+": resource is not reachable from SKILL.md")
		}
	}
	return findings
}

func discoverRepoSkills(root string) ([]discoveredSkill, []string) {
	var skills []discoveredSkill
	var findings []string
	byName := make(map[string]string)
	for _, rel := range []string{"skills", ".agents/skills"} {
		catalog := filepath.Join(root, filepath.FromSlash(rel))
		entries, err := os.ReadDir(catalog)
		if err != nil {
			continue
		}
		for _, e := range entries {
			dir := filepath.Join(catalog, e.Name())
			info, lerr := os.Lstat(dir)
			if lerr != nil {
				continue
			}
			if info.Mode()&os.ModeSymlink != 0 {
				findings = append(findings, skillRelPOSIX(root, dir)+": symbolic link is not allowed")
				continue
			}
			if !info.IsDir() {
				continue
			}
			skillPath := filepath.Join(dir, "SKILL.md")
			skInfo, sErr := os.Lstat(skillPath)
			if sErr == nil && skInfo.Mode()&os.ModeSymlink != 0 {
				findings = append(findings, skillRelPOSIX(root, skillPath)+": symbolic link is not allowed")
				continue
			}
			if sErr != nil || !skInfo.Mode().IsRegular() {
				hasFiles := false
				_ = filepath.WalkDir(dir, func(_ string, de fs.DirEntry, walkErr error) error {
					if walkErr != nil || de.IsDir() {
						return nil //nolint:nilerr // ignore unreadable children
					}
					if de.Type()&os.ModeSymlink != 0 || (!strings.HasSuffix(de.Name(), ".pyc") && !strings.HasSuffix(de.Name(), ".pyo")) {
						hasFiles = true
					}
					return nil
				})
				if hasFiles {
					findings = append(findings, skillRelPOSIX(root, dir)+": skill root has files but no SKILL.md")
				}
				continue
			}
			relSkill := skillRelPOSIX(root, skillPath)
			text, err := contextbudget.ReadContextInput(skillPath)
			if err != nil {
				findings = append(findings, relSkill+": "+err.Error())
				continue
			}
			meta, body, err := parseStrictFrontmatter(text, relSkill)
			if err != nil {
				findings = append(findings, err.Error())
				continue
			}
			sk := discoveredSkill{name: e.Name(), path: skillPath, rawText: text, body: body, hasMeta: true, meta: meta}
			if prior, dup := byName[sk.name]; dup {
				findings = append(findings, "duplicate skill name \""+sk.name+"\" in "+skillRelPOSIX(root, prior)+" and "+relSkill+"; "+contextbudget.DuplicateGuidance)
			} else {
				byName[sk.name] = sk.path
			}
			skills = append(skills, sk)
		}
	}
	slices.SortFunc(skills, func(a, b discoveredSkill) int { return strings.Compare(a.name, b.name) })
	return skills, findings
}

func validateOneSkill(root string, sk discoveredSkill, validSupagents map[string]struct{}) []string {
	rel := skillRelPOSIX(root, sk.path)
	var findings []string
	findings = append(findings, skillCheckUnsafeUnicode(sk.rawText, rel)...)
	var unknown []string
	for _, k := range sk.meta.keys {
		if _, allowed := skillFrontmatterAllowed[k]; !allowed {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) > 0 {
		slices.Sort(unknown)
		findings = append(findings, rel+": unknown frontmatter fields: "+strings.Join(unknown, ", "))
	}
	if !sk.meta.nameOK || sk.meta.name != sk.name {
		findings = append(findings, fmt.Sprintf("%s: frontmatter name %q must match its directory %q", rel, sk.meta.rawName, sk.name))
	}
	if !sk.meta.nameOK || sk.meta.name == "" || len(sk.meta.name) > skillMaxName || !skillNameRe.MatchString(sk.meta.name) {
		findings = append(findings, fmt.Sprintf("%s: name must be a lowercase hyphenated identifier of at most %d characters", rel, skillMaxName))
	}
	desc := sk.meta.description
	if !sk.meta.descOK || utf8.RuneCountInString(strings.TrimSpace(desc)) < 1 || utf8.RuneCountInString(strings.TrimSpace(desc)) > skillMaxDescription {
		findings = append(findings, fmt.Sprintf("%s: description must contain 1-%d characters", rel, skillMaxDescription))
	} else if hasSkillVolatileVersion(desc) {
		findings = append(findings, rel+": avoid volatile version pins in frontmatter description")
	}
	findings = append(findings, checkSkillTokens(rel, sk.rawText, skillTokenLimit, "SKILL.md")...)
	findings = append(findings, checkSkillLineDensity(rel, sk.rawText)...)
	findings = append(findings, checkSkillVolatileBody(rel, sk.rawText)...)
	if strings.Contains(sk.body, skillGuideStart) && strings.Contains(sk.body, skillGuideEnd) && !hasBadGuideMarkers(sk.body) {
		before, _, _ := strings.Cut(sk.rawText, skillGuideStart)
		_, after, _ := strings.Cut(sk.rawText, skillGuideEnd)
		findings = append(findings, checkSkillTokens(rel, before+after, routerTokenLimit, "router SKILL.md (excluding guide index)")...)
	}
	findings = append(findings, checkSkillSupagentRefs(rel, sk.body, validSupagents)...)
	targets := extractMarkdownTargets(sk.body)
	guideErrs, guidePaths := checkSkillGuides(root, sk.path, sk.body, targets)
	findings = append(findings, guideErrs...)
	findings = append(findings, checkSkillResources(root, sk.path, sk.body, targets, guidePaths, validSupagents)...)
	return findings
}

func TestSkillContracts(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	absRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		absRoot, _ = filepath.Abs(root)
	}
	discovered, findings := discoverRepoSkills(absRoot)
	if len(discovered) == 0 {
		t.Fatal("expected at least one first-party skill")
	}
	validSupagents := loadValidSupagentNames(absRoot)
	for _, sk := range discovered {
		findings = append(findings, validateOneSkill(absRoot, sk, validSupagents)...)
	}
	for _, rel := range []string{"AGENTS.md", "dot_agents/AGENTS.md"} {
		full := filepath.Join(absRoot, filepath.FromSlash(rel))
		if skillIsFile(full) {
			_, _, errsOut := skillReadUTF8(full, rel, "cannot read")
			findings = append(findings, errsOut...)
		}
	}
	rep, rerr := contextbudget.BuildReport(absRoot, "", absRoot, "")
	if rerr != nil {
		findings = append(findings, "agent context: "+rerr.Error())
	} else {
		for _, reason := range rep.FailureReasons("global", "local") {
			if strings.Contains(reason, "context ") || strings.Contains(reason, "subagents ") {
				findings = append(findings, "agent context: "+reason+"; "+skillBudgetHint)
			}
		}
		for _, dup := range rep.Duplicates {
			rels := make([]string, len(dup.Paths))
			for i, p := range dup.Paths {
				rels[i] = skillRelPOSIX(absRoot, p)
			}
			findings = append(findings, fmt.Sprintf("agent context: duplicate skill name %q in %s; %s", dup.Name, strings.Join(rels, ", "), contextbudget.DuplicateGuidance))
		}
		for _, dup := range rep.DuplicateSubagents {
			rels := make([]string, len(dup.Paths))
			for i, p := range dup.Paths {
				rels[i] = skillRelPOSIX(absRoot, p)
			}
			findings = append(findings, fmt.Sprintf("agent context: duplicate subagent name %q in %s; %s", dup.Name, strings.Join(rels, ", "), contextbudget.DuplicateSubagentGuidance))
		}
	}
	slices.Sort(findings)
	findings = slices.Compact(findings)
	if len(findings) > 0 {
		t.Fatalf("skill contract validation failed (%d finding(s)):\n%s", len(findings), strings.Join(findings, "\n"))
	}
}

func TestCheckSkillPortableNoDotDep(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		content string
		wantHit bool
	}{
		{name: "mise_task_dot_tool", content: `run = ["dot tool mise upgrade"]`, wantHit: true},
		{name: "dot_flag_subcommand", content: "dot -q context --check\n", wantHit: true},
		{name: "python_subprocess_argv", content: `subprocess.run(["dot", "privacy", "--staged"])`, wantHit: true},
		{name: "dot_binary_path", content: `"$HOME/.local/bin/dot" doctor`, wantHit: true},
		{name: "dot_repo_module", content: `go run github.com/fmind/dot/dot/cmd/dot check repo`, wantHit: true},
		{name: "prose_word_dot", content: "Draw a red dot at the origin.\n", wantHit: false},
		{name: "python_dot_product", content: "result = np.dot(a, b)\n", wantHit: false},
		{name: "graphviz_extension", content: "graph.dot\n", wantHit: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := checkSkillPortableNoDotDep("skills/example/templates/sample", tc.content)
			if tc.wantHit && len(got) == 0 {
				t.Fatalf("expected dot dependency finding for %q, got none", tc.content)
			}
			if !tc.wantHit && len(got) > 0 {
				t.Fatalf("unexpected finding for %q: %v", tc.content, got)
			}
		})
	}
}
