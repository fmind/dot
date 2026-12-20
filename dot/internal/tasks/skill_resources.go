package tasks

import (
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/fmind/dot/dot/internal/contextbudget"
	"github.com/fmind/dot/dot/internal/report"
)

// Token ceilings enforced by skill contract checks.
const (
	MarkdownTokenLimit = 1500
	RouterTokenLimit   = 1000
	SkillTokenLimit    = 1200
)

var (
	resourceDirs      = map[string]struct{}{"assets": {}, "references": {}, "scripts": {}, "templates": {}}
	supagentRefRe     = regexp.MustCompile(`\bfmind-review-[a-z0-9-]+\b`)
	taskGuidesHeading = regexp.MustCompile(`(?m)^## Task guides\b`)
	fenceRe           = regexp.MustCompile(`^\s*(` + "`{3,}" + `|~{3,})`)
	mdLinkRe          = regexp.MustCompile(`!?\[(?:[^\[\]]|\[[^\]]*\])*\]\(\s*(?:<([^>\n]+)>|([^)\s]+))`)
	mdRefDefRe        = regexp.MustCompile(`^\s{0,3}\[([^\]\n]+)\]:\s*(?:<([^>\n]+)>|([^\s]+))`)
	pyImportRe        = regexp.MustCompile(`^\s*import\s+([A-Za-z0-9_.,\s]+?)(?:\s+#.*)?$`)
	pyFromImportRe    = regexp.MustCompile(`^\s*from\s+([A-Za-z0-9_.]+)\s+import\b`)
	pyDisableBytecode = regexp.MustCompile(`^\s*sys\.dont_write_bytecode\s*=\s*True\b`)
)

// RelativePOSIX returns p relative to root using forward slashes.
func RelativePOSIX(root, p string) string {
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return p
	}
	return filepath.ToSlash(rel)
}

func isUnsafeChar(r rune) bool {
	if unicode.Is(unicode.Cc, r) && r != '\n' && r != '\r' && r != '\t' {
		return true
	}
	if unicode.Is(unicode.Cf, r) {
		return true
	}
	return (r >= 0xFE00 && r <= 0xFE0F) || (r >= 0xE0100 && r <= 0xE01EF)
}

// ReadUTF8 reads a UTF-8 file and flags unsafe control or invisible/bidi Unicode characters.
func ReadUTF8(p, rel, verb string) (string, bool, []string) {
	// #nosec G304 -- validating repository skill files.
	data, err := os.ReadFile(p)
	if err != nil {
		return "", false, []string{fmt.Sprintf("%s: %s: %v", rel, verb, err)}
	}
	if !utf8.Valid(data) {
		return "", false, []string{rel + ": is not UTF-8"}
	}
	text := string(data)
	for _, r := range text {
		if isUnsafeChar(r) {
			kind := "bidirectional or invisible Unicode"
			if unicode.Is(unicode.Cc, r) {
				kind = "unsafe control character"
			}
			return text, true, []string{fmt.Sprintf("%s: %s U+%04X", rel, kind, r)}
		}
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

// DocumentTargets extracts inline and reference-style Markdown link/image targets outside fenced and inline code.
func DocumentTargets(content string) []string {
	var targets []string
	var fenceChar byte
	fenceLen := 0
	for line := range strings.SplitSeq(content, "\n") {
		if m := fenceRe.FindStringSubmatchIndex(line); m != nil {
			marker := line[m[2]:m[3]]
			if fenceLen == 0 {
				fenceChar, fenceLen = marker[0], len(marker)
				continue
			}
			if marker[0] == fenceChar && len(marker) >= fenceLen && strings.TrimSpace(line[m[1]:]) == "" {
				fenceLen = 0
				continue
			}
		}
		if fenceLen > 0 {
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
			targets = DocumentTargets(docText)
		}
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
		for res := range resources {
			if _, ok := reached[res]; ok {
				continue
			}
			hit := false
			if _, ok := linked[resolvedRes[res]]; ok {
				hit = true
			} else if relStr, err := filepath.Rel(filepath.Dir(doc), res); err == nil {
				if containsRelPathRef(docText, filepath.ToSlash(relStr)) {
					hit = true
				}
			}
			if !hit {
				continue
			}
			reached[res] = struct{}{}
			if _, hasText := texts[res]; hasText && filepath.Ext(res) == ".md" {
				relPkg := RelativePOSIX(skillDir, res)
				parts := strings.Split(relPkg, "/")
				if !slices.Contains(parts[:max(0, len(parts)-1)], "templates") {
					pending = append(pending, res)
				}
			}
		}
	}
	return reached
}

func scriptBytecodeFindings(rel, p, text string) []string {
	entries, err := os.ReadDir(filepath.Dir(p))
	if err != nil {
		return nil
	}
	siblings := make(map[string]struct{})
	self := filepath.Base(p)
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".py") || name == self || name == "__init__.py" {
			continue
		}
		siblings[strings.TrimSuffix(name, ".py")] = struct{}{}
	}
	if len(siblings) == 0 {
		return nil
	}
	firstSiblingLine := 0
	disabledLine := 0
	inTriple := byte(0)
	for idx, line := range strings.Split(text, "\n") {
		lineNo := idx + 1
		trimmed := strings.TrimSpace(line)
		// Skip simple docstrings/triple-quoted blocks.
		if inTriple != 0 {
			q := strings.Repeat(string(inTriple), 3)
			if strings.Contains(trimmed, q) {
				inTriple = 0
			}
			continue
		}
		if strings.HasPrefix(trimmed, `"""`) || strings.HasPrefix(trimmed, `'''`) {
			q := trimmed[:3]
			if strings.Count(trimmed, q) == 1 {
				inTriple = trimmed[0]
			}
			continue
		}
		if strings.HasPrefix(trimmed, "#") || trimmed == "" {
			continue
		}
		if disabledLine == 0 && pyDisableBytecode.MatchString(line) {
			disabledLine = lineNo
		}
		if firstSiblingLine == 0 {
			if m := pyFromImportRe.FindStringSubmatch(line); m != nil {
				mod, _, _ := strings.Cut(m[1], ".")
				if _, ok := siblings[mod]; ok {
					firstSiblingLine = lineNo
				}
			} else if m := pyImportRe.FindStringSubmatch(line); m != nil {
				for part := range strings.SplitSeq(m[1], ",") {
					mod := strings.Fields(strings.TrimSpace(part))
					if len(mod) > 0 {
						base, _, _ := strings.Cut(mod[0], ".")
						if _, ok := siblings[base]; ok {
							firstSiblingLine = lineNo
							break
						}
					}
				}
			}
		}
	}
	if firstSiblingLine == 0 {
		return nil
	}
	if disabledLine == 0 || disabledLine > firstSiblingLine {
		return []string{rel + ": set sys.dont_write_bytecode = True before importing sibling scripts"}
	}
	return nil
}

// SupagentNames collects defined fmind-review-* stems in a checkout, or nil if no supagents dir exists.
func SupagentNames(root string) map[string]struct{} {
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

func resourceFindings(root, skill, skillBody string, skillTargets []string, guidePaths, validSupagents map[string]struct{}) []string {
	dir := filepath.Dir(skill)
	relSkill := RelativePOSIX(root, skill)
	texts := map[string]string{skill: skillBody}
	resources := make(map[string]struct{})
	var findings []string

	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			findings = append(findings, fmt.Sprintf("%s: cannot inspect resource: %v", RelativePOSIX(root, p), err))
			return nil
		}
		if p == skill || d.Name() == "__pycache__" || strings.HasSuffix(d.Name(), ".pyc") || strings.HasSuffix(d.Name(), ".pyo") {
			if d.IsDir() && d.Name() == "__pycache__" {
				return filepath.SkipDir
			}
			return nil
		}
		relPkg := RelativePOSIX(dir, p)
		rel := RelativePOSIX(root, p)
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
		if _, ok := resourceDirs[first]; !ok {
			findings = append(findings, rel+": unsupported package path; use a standard resource directory")
			return nil
		}
		if !info.Mode().IsRegular() {
			findings = append(findings, fmt.Sprintf("%s: non-regular resource %q is not allowed", relSkill, relPkg))
			return nil
		}
		if filepath.Base(p) == "SKILL.md" {
			findings = append(findings, rel+": nested SKILL.md enters host discovery; use a guide instead")
		}
		if info.Mode().Perm()&0o111 != 0 && !slices.Contains(parentParts, "scripts") {
			findings = append(findings, fmt.Sprintf("%s: executable outside scripts/ at %q", relSkill, relPkg))
		}
		resources[p] = struct{}{}
		if first != "assets" {
			text, ok, readErrs := ReadUTF8(p, rel, "cannot read resource")
			findings = append(findings, readErrs...)
			if ok {
				texts[p] = text
				if first == "references" && filepath.Ext(p) == ".md" && !slices.Contains(parentParts, "templates") {
					findings = append(findings, supagentRefFindings(rel, text, validSupagents)...)
					findings = append(findings, tokenCeilingFindings(rel, text, MarkdownTokenLimit, "file")...)
					if taskGuidesHeading.MatchString(text) {
						findings = append(findings, rel+": reserve '## Task guides' for synced SKILL.md indexes; use '## References'")
					}
					if _, isGuide := guidePaths[p]; !isGuide && (strings.HasPrefix(text, "---\n") || strings.HasPrefix(text, "---\r\n")) {
						findings = append(findings, rel+": supporting reference must not include YAML frontmatter; index it as a guide or remove frontmatter")
					}
				} else if slices.Contains(parentParts, "scripts") && !slices.Contains(parentParts, "templates") && filepath.Ext(p) == ".py" {
					findings = append(findings, scriptBytecodeFindings(rel, p, text)...)
				}
			}
		}
		return nil
	})

	reached := reachableResources(skill, texts, resources, skillTargets)
	var unreachable []string
	for p := range resources {
		if _, ok := reached[p]; ok {
			continue
		}
		if filepath.Base(filepath.Dir(p)) == "scripts" && strings.HasPrefix(filepath.Base(p), "_") && filepath.Ext(p) == ".py" {
			continue
		}
		unreachable = append(unreachable, RelativePOSIX(root, p))
	}
	slices.Sort(unreachable)
	for _, rel := range unreachable {
		findings = append(findings, rel+": resource is not reachable from SKILL.md")
	}
	return findings
}
