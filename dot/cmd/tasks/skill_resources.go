package main

import (
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/fmind/dot/dot/internal/contextbudget"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
)

const (
	markdownTokenLimit = 1500
	routerTokenLimit   = 1000
	skillTokenLimit    = 1200
	maxProseLineChars  = 220
)

var (
	resourceDirs              = map[string]struct{}{"assets": {}, "references": {}, "scripts": {}, "templates": {}}
	supagentRefRe             = regexp.MustCompile(`\bfmind-review-[a-z0-9-]+\b`)
	taskGuidesHeading         = regexp.MustCompile(`(?m)^## Task guides\b`)
	fenceRe                   = regexp.MustCompile(`^\s*(` + "`{3,}" + `|~{3,})`)
	mdLinkRe                  = regexp.MustCompile(`!?\[(?:[^\[\]]|\[[^\]]*\])*\]\(\s*(?:<([^>\n]+)>|([^)\s]+))`)
	mdRefDefRe                = regexp.MustCompile(`^\s{0,3}\[([^\]\n]+)\]:\s*(?:<([^>\n]+)>|([^\s]+))`)
	mdLinkTargetStripRe       = regexp.MustCompile(`\]\((?:<[^>\n]+>|[^)\n]*)\)`)
	bareURLRe                 = regexp.MustCompile(`https?://\S+`)
	ipv4Re                    = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`)
	volatileVersionRe         = regexp.MustCompile(`(?i)(?:==\s*\d+\.\d+(?:\.\d+)?|@\d+\.\d+(?:\.\d+)?|\b(?:gemini|claude|gpt)-\d[\w.-]*|\$\d+(?:\.\d+)?\s*/\s*(?:1?[km]|gb|mo|hr|month|hour|token)\b|\bv?\d+\.\d+\.\d+\b)`)
	volatileRuntimeMinorRe    = regexp.MustCompile(`(?i)\b(?:python|go|node)\s+\d+\.\d+\b`)
	allowedSemverConventionRe = regexp.MustCompile(`^v(?:0\.1\.0|[1-9]\d*\.0\.0)$`)
)

type fenceTracker struct {
	char   byte
	length int
}

// consume returns true when line is a fence marker or sits inside an open fenced block.
func (f *fenceTracker) consume(line string) bool {
	if m := fenceRe.FindStringSubmatchIndex(line); m != nil {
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

func isFrontmatterDelimiter(line string) bool {
	return strings.TrimRight(line, " \t") == "---"
}

func hasVolatileVersion(text string) bool {
	if volatileRuntimeMinorRe.MatchString(text) {
		return true
	}
	for _, match := range volatileVersionRe.FindAllString(text, -1) {
		if !allowedSemverConventionRe.MatchString(match) {
			return true
		}
	}
	return false
}

func relativePOSIX(root, p string) string {
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return p
	}
	return filepath.ToSlash(rel)
}

func checkUnsafeUnicode(text, rel string) []string {
	if r, kind, ok := report.FindUnsafeChar(text); ok {
		label := "bidirectional or invisible Unicode"
		if kind == "ascii_control" || kind == "c1_control" {
			label = "unsafe control character"
		}
		return []string{fmt.Sprintf("%s: %s U+%04X", rel, label, r)}
	}
	return nil
}

func readUTF8(p, rel, verb string) (string, bool, []string) {
	data, err := fsx.ReadRootFile(filepath.Dir(p), filepath.Base(p))
	if err != nil {
		return "", false, []string{fmt.Sprintf("%s: %s: %v", rel, verb, err)}
	}
	if !utf8.Valid(data) {
		return "", false, []string{rel + ": is not UTF-8"}
	}
	text := string(data)
	if errsOut := checkUnsafeUnicode(text, rel); len(errsOut) > 0 {
		return text, true, errsOut
	}
	return text, true, nil
}

func stripInlineCode(line string) string {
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

func documentTargets(content string) []string {
	var targets []string
	var fences fenceTracker
	for line := range strings.SplitSeq(content, "\n") {
		if fences.consume(line) {
			continue
		}
		if ref := mdRefDefRe.FindStringSubmatch(line); ref != nil {
			if ref[2] != "" {
				targets = append(targets, ref[2])
			} else {
				targets = append(targets, ref[3])
			}
			continue
		}
		cleaned := stripInlineCode(line)
		for _, lm := range mdLinkRe.FindAllStringSubmatch(cleaned, -1) {
			if lm[1] != "" {
				targets = append(targets, lm[1])
			} else {
				targets = append(targets, lm[2])
			}
		}
	}
	return targets
}

func isPathBoundChar(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') ||
		b == '_' || b == '.' || b == '+' || b == '-' || b == '/'
}

func containsRelPathRef(docText, relStr string) bool {
	pos := 0
	for {
		idx := strings.Index(docText[pos:], relStr)
		if idx < 0 {
			return false
		}
		start := pos + idx
		end := start + len(relStr)
		leftOK := start == 0 || !isPathBoundChar(docText[start-1])
		if !leftOK && start >= 2 && docText[start-2] == '.' && docText[start-1] == '/' {
			leftOK = start == 2 || !isPathBoundChar(docText[start-3])
		}
		rightOK := end == len(docText) || !isPathBoundChar(docText[end])
		if leftOK && rightOK {
			return true
		}
		pos = start + 1
	}
}

func resolveLinkedPaths(doc string, targets []string) map[string]struct{} {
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

func isTemplateDoc(skillDir, res string) bool {
	if filepath.Ext(res) != ".md" {
		return false
	}
	relPkg := relativePOSIX(skillDir, res)
	parts := strings.Split(relPkg, "/")
	return slices.Contains(parts[:max(0, len(parts)-1)], "templates")
}

func resourceIsLinked(doc, docText, res, resolved string, linked map[string]struct{}) bool {
	if _, hit := linked[resolved]; hit {
		return true
	}
	relStr, err := filepath.Rel(filepath.Dir(doc), res)
	return err == nil && containsRelPathRef(docText, filepath.ToSlash(relStr))
}

func reachableResources(skill string, texts map[string]string, resources map[string]struct{}, skillTargets []string) map[string]struct{} {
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
			targets = documentTargets(docText)
		}
		linked := resolveLinkedPaths(doc, targets)
		for res := range resources {
			if _, ok := reached[res]; ok || !resourceIsLinked(doc, docText, res, resolvedRes[res], linked) {
				continue
			}
			reached[res] = struct{}{}
			if _, hasText := texts[res]; hasText && filepath.Ext(res) == ".md" && !isTemplateDoc(skillDir, res) {
				pending = append(pending, res)
			}
		}
	}
	return reached
}

func supagentNames(root string) map[string]struct{} {
	found := make(map[string]struct{})
	hasDir := false
	for _, rel := range []string{"dot_agents/supagents", ".agents/supagents"} {
		d := filepath.Join(root, filepath.FromSlash(rel))
		if !isDir(d) {
			continue
		}
		hasDir = true
		if entries, err := os.ReadDir(d); err == nil {
			for _, e := range entries {
				name := e.Name()
				if strings.HasPrefix(name, "fmind-review-") && strings.HasSuffix(name, ".md") && isFile(filepath.Join(d, name)) {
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

func supagentRefFindings(rel, text string, valid map[string]struct{}) []string {
	if valid == nil {
		return nil
	}
	seen := make(map[string]struct{})
	var unknown []string
	for _, name := range supagentRefRe.FindAllString(text, -1) {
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
	var out []string
	for _, name := range unknown {
		out = append(out, fmt.Sprintf("%s: unknown reviewer supagent reference %q", rel, name))
	}
	return out
}

func tokenCeilingFindings(rel, text string, limit int, label string) []string {
	tokens := contextbudget.EstimatedTokens(utf8.RuneCountInString(text))
	if tokens >= limit {
		return []string{fmt.Sprintf("%s: %s contains %s estimated tokens; must be below %s", rel, label, report.FormatInt(tokens), report.FormatInt(limit))}
	}
	return nil
}

func markNonEmptyAncestors(dir, entryPath string, nonEmptyDirs map[string]struct{}) {
	prefix := dir + string(filepath.Separator)
	for ancestor := filepath.Dir(entryPath); ancestor != dir && strings.HasPrefix(ancestor, prefix); ancestor = filepath.Dir(ancestor) {
		nonEmptyDirs[ancestor] = struct{}{}
	}
}

func emptyResourceDirFindings(root string, allDirs, nonEmptyDirs map[string]struct{}) []string {
	var emptyDirs []string
	for d := range allDirs {
		if _, has := nonEmptyDirs[d]; !has {
			emptyDirs = append(emptyDirs, relativePOSIX(root, d))
		}
	}
	slices.Sort(emptyDirs)
	out := make([]string, 0, len(emptyDirs))
	for _, rel := range emptyDirs {
		out = append(out, rel+": empty directory is not allowed in skill package")
	}
	return out
}

func resourceFindings(root, skill, skillBody string, skillTargets []string, guidePaths, validSupagents map[string]struct{}) []string {
	dir := filepath.Dir(skill)
	relSkill := relativePOSIX(root, skill)
	texts := map[string]string{skill: skillBody}
	resources := make(map[string]struct{})
	allDirs := make(map[string]struct{})
	nonEmptyDirs := make(map[string]struct{})
	var findings []string

	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			findings = append(findings, fmt.Sprintf("%s: cannot inspect resource: %v", relativePOSIX(root, p), err))
			return nil
		}
		if p == skill {
			return nil
		}
		lowerName := strings.ToLower(d.Name())
		if d.Name() == "__pycache__" || strings.HasSuffix(lowerName, ".pyc") || strings.HasSuffix(lowerName, ".pyo") {
			findings = append(findings, relativePOSIX(root, p)+": compiled Python bytecode or __pycache__ is not allowed in skill package")
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() && p != dir {
			allDirs[p] = struct{}{}
		} else if p != dir {
			markNonEmptyAncestors(dir, p, nonEmptyDirs)
		}
		entryFindings, ok := validateResourceEntry(root, dir, relSkill, p, texts, guidePaths, validSupagents)
		findings = append(findings, entryFindings...)
		if ok {
			resources[p] = struct{}{}
		}
		return nil
	})

	findings = append(findings, emptyResourceDirFindings(root, allDirs, nonEmptyDirs)...)
	reached := reachableResources(skill, texts, resources, skillTargets)
	var unreachable []string
	for p := range resources {
		if _, ok := reached[p]; ok {
			continue
		}
		unreachable = append(unreachable, relativePOSIX(root, p))
	}
	slices.Sort(unreachable)
	for _, rel := range unreachable {
		findings = append(findings, rel+": resource is not reachable from SKILL.md")
	}
	return findings
}

func validateResourceEntry(root, dir, relSkill, p string, texts map[string]string, guidePaths, validSupagents map[string]struct{}) ([]string, bool) {
	relPkg := relativePOSIX(dir, p)
	rel := relativePOSIX(root, p)
	parts := strings.Split(relPkg, "/")
	parentParts := parts[:len(parts)-1]
	info, lerr := os.Lstat(p)
	if lerr != nil {
		return []string{fmt.Sprintf("%s: cannot inspect resource: %v", rel, lerr)}, false
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return []string{fmt.Sprintf("%s: symbolic link %q is not allowed", relSkill, relPkg)}, false
	}
	if info.IsDir() {
		return nil, false
	}
	first := parts[0]
	if _, ok := resourceDirs[first]; !ok {
		return []string{rel + ": unsupported package path; use a standard resource directory"}, false
	}
	if !info.Mode().IsRegular() {
		return []string{fmt.Sprintf("%s: non-regular resource %q is not allowed", relSkill, relPkg)}, false
	}
	var findings []string
	if first == "references" && len(parentParts) > 1 && slices.Contains(parentParts[1:], "references") {
		findings = append(findings, rel+": nested references/ directory is forbidden; keep sibling files flat under references/<guide>/")
	}
	if filepath.Base(p) == "SKILL.md" {
		findings = append(findings, rel+": nested SKILL.md enters host discovery; use a guide instead")
	}
	if info.Mode().Perm()&0o111 != 0 && !slices.Contains(parentParts, "scripts") {
		findings = append(findings, fmt.Sprintf("%s: executable outside scripts/ at %q", relSkill, relPkg))
	}
	if first == "assets" {
		return findings, true
	}
	text, ok, readErrs := readUTF8(p, rel, "cannot read resource")
	findings = append(findings, readErrs...)
	if !ok {
		return findings, true
	}
	texts[p] = text
	if first == "references" && filepath.Ext(p) == ".md" && !slices.Contains(parentParts, "templates") {
		findings = append(findings, validateMarkdownReference(rel, p, text, guidePaths, validSupagents)...)
	}
	return findings, true
}

func volatileBodyVersionFindings(rel, content string) []string {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	start := 0
	if len(lines) > 0 && isFrontmatterDelimiter(lines[0]) {
		for i := 1; i < len(lines); i++ {
			if isFrontmatterDelimiter(lines[i]) {
				start = i + 1
				break
			}
		}
	}
	var findings []string
	var fences fenceTracker
	for idx := start; idx < len(lines); idx++ {
		line := lines[idx]
		if fences.consume(line) {
			continue
		}
		cleaned := mdLinkTargetStripRe.ReplaceAllString(line, "]()")
		cleaned = bareURLRe.ReplaceAllString(cleaned, "")
		cleaned = ipv4Re.ReplaceAllString(cleaned, "")
		for _, match := range volatileVersionRe.FindAllString(cleaned, -1) {
			if allowedSemverConventionRe.MatchString(match) {
				continue
			}
			findings = append(findings, fmt.Sprintf("%s: line %d: avoid volatile version, model ID, or price pin %q in skill prose", rel, idx+1, match))
		}
	}
	return findings
}

func lineDensityFindings(rel, rawText string) []string {
	var findings []string
	var fences fenceTracker
	inFrontmatter := false
	for idx, line := range strings.Split(strings.ReplaceAll(rawText, "\r\n", "\n"), "\n") {
		if idx == 0 && isFrontmatterDelimiter(line) {
			inFrontmatter = true
			continue
		}
		if inFrontmatter {
			if isFrontmatterDelimiter(line) {
				inFrontmatter = false
			}
			continue
		}
		trimmed := strings.TrimSpace(line)
		if fences.consume(line) || strings.HasPrefix(trimmed, "|") || strings.HasPrefix(trimmed, "<!--") {
			continue
		}
		visible := mdLinkTargetStripRe.ReplaceAllString(line, "]")
		if n := utf8.RuneCountInString(visible); n > maxProseLineChars {
			findings = append(findings, fmt.Sprintf("%s: line %d: prose line exceeds %d characters (%d visible); split into shorter single-sentence lines", rel, idx+1, maxProseLineChars, n))
		}
	}
	return findings
}

func validateMarkdownReference(rel, p, text string, guidePaths, validSupagents map[string]struct{}) []string {
	var findings []string
	findings = append(findings, supagentRefFindings(rel, text, validSupagents)...)
	findings = append(findings, lineDensityFindings(rel, text)...)
	findings = append(findings, volatileBodyVersionFindings(rel, text)...)
	findings = append(findings, tokenCeilingFindings(rel, text, markdownTokenLimit, "file")...)
	if taskGuidesHeading.MatchString(text) {
		findings = append(findings, rel+": reserve '## Task guides' for synced SKILL.md indexes; use '## References'")
	}
	if _, isGuide := guidePaths[p]; !isGuide && (strings.HasPrefix(text, "---\n") || strings.HasPrefix(text, "---\r\n")) {
		findings = append(findings, rel+": supporting reference must not include YAML frontmatter; index it as a guide or remove frontmatter")
	}
	return findings
}
