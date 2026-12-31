package skills_test

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/fmind/dot/dot/internal/contextbudget"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/repoops"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/testkit"
)

const (
	skillMaxDescription = 180
	skillMaxName        = 64
	skillBudgetHint     = "reduce instructions or discovery without losing task triggers"
)

var (
	skillNameRe             = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	skillFrontmatterAllowed = map[string]struct{}{"description": {}, "name": {}}
	skillResourceDirs       = map[string]struct{}{"assets": {}, "references": {}, "scripts": {}, "templates": {}}
	skillSupagentRefRe      = regexp.MustCompile(`\bfmind-review-[a-z0-9-]+\b`)
	skillFmindDotRepoRe     = regexp.MustCompile(`\bfmind/dot\b`)
	dotCLICmdRe             = regexp.MustCompile(`(?i)(?:^|[\s"'` + "`" + `\[;,|&()])(?:[^\s"'` + "`" + `]*[/\\])?dot["']?(?:\s+(?:-[a-z0-9-]+|--[a-z0-9-]+(?:=[^\s"'` + "`" + `]+)?))*\s+(?:completion|config|context|doctor|privacy|pull|status|trust)\b`)
	dotCLIArgvRe            = regexp.MustCompile(`["']dot["']\s*,\s*["'](?:-[a-z0-9-]+|--[a-z0-9-]+|completion|config|context|doctor|privacy|pull|status|trust)["']`)
)

func skillRelPOSIX(root, p string) string {
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return p
	}
	return filepath.ToSlash(rel)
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
	if r, kind, ok := report.FindUnsafeChar(text); ok {
		return text, true, []string{fmt.Sprintf("%s: unsafe %s character U+%04X", rel, kind, r)}
	}
	return text, true, nil
}

func loadValidSupagentNames(root string) map[string]struct{} {
	found := make(map[string]struct{})
	for _, rel := range []string{"dot_agents/supagents", ".agents/supagents"} {
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := e.Name()
			if strings.HasPrefix(name, "fmind-review-") && strings.HasSuffix(name, ".md") {
				found[strings.TrimSuffix(name, ".md")] = struct{}{}
			}
		}
	}
	return found
}

func checkSkillSupagentRefs(rel, text string, valid map[string]struct{}) []string {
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

func findDotCLIDependency(line string) string {
	if m := dotCLICmdRe.FindString(line); m != "" {
		return strings.TrimSpace(m)
	}
	if m := dotCLIArgvRe.FindString(line); m != "" {
		return strings.TrimSpace(m)
	}
	return skillFmindDotRepoRe.FindString(line)
}

func checkSkillPortableNoDotDep(rel, content string) []string {
	var findings []string
	for idx, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		if match := findDotCLIDependency(line); match != "" {
			findings = append(findings, fmt.Sprintf("%s: line %d: portable template or script must not depend on workstation-only dot CLI (%q)", rel, idx+1, match))
		}
	}
	return findings
}

func checkSkillGuides(root, skill, body string) []string {
	dir := filepath.Dir(skill)
	paths, _ := repoops.ListSkillGuides(dir)
	var findings []string
	var indexEntries []repoops.GuideEntry
	seen := make(map[string]struct{})
	for _, p := range paths {
		rel := skillRelPOSIX(root, p)
		text, ok, readErrs := skillReadUTF8(p, rel, "cannot read")
		findings = append(findings, readErrs...)
		if !ok || len(readErrs) > 0 {
			continue
		}
		fm, _, err := repoops.ParseFrontmatterFields(text, rel)
		if err != nil {
			findings = append(findings, err.Error())
			continue
		}
		if !fm.NameOK || !fm.DescOK {
			findings = append(findings, rel+": guide frontmatter requires non-empty name and description")
			continue
		}
		if _, dup := seen[fm.Name]; dup {
			findings = append(findings, fmt.Sprintf("%s: duplicate guide %q", skillRelPOSIX(root, skill), fm.Name))
		}
		seen[fm.Name] = struct{}{}
		indexEntries = append(indexEntries, repoops.GuideEntry{Path: p, Name: fm.Name, Description: fm.Description})
	}
	relSkill := skillRelPOSIX(root, skill)
	hasStart := strings.Contains(body, repoops.GuideStartMarker)
	hasEnd := strings.Contains(body, repoops.GuideEndMarker)
	if repoops.HasBadGuideMarkers(body) {
		findings = append(findings, fmt.Sprintf("%s: malformed or inverted %s / %s markers", relSkill, repoops.GuideStartMarker, repoops.GuideEndMarker))
	} else if len(indexEntries) > 0 || hasStart {
		if !strings.Contains(body, repoops.RenderGuideIndex(dir, indexEntries)) {
			hint := fmt.Sprintf("add %s and %s markers for the guide index", repoops.GuideStartMarker, repoops.GuideEndMarker)
			if hasStart && hasEnd {
				hint = "stale guide index; run mise run format"
			}
			findings = append(findings, relSkill+": "+hint)
		}
	}
	return findings
}

func checkSkillResources(root, skill string, validSupagents map[string]struct{}) []string {
	var findings []string
	dir := filepath.Dir(skill)
	relSkill := skillRelPOSIX(root, skill)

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
		info, lerr := os.Lstat(p)
		if lerr != nil {
			findings = append(findings, fmt.Sprintf("%s: cannot inspect resource: %v", skillRelPOSIX(root, p), lerr))
			return nil
		}
		relPkg := skillRelPOSIX(dir, p)
		rel := skillRelPOSIX(root, p)
		if info.Mode()&os.ModeSymlink != 0 {
			findings = append(findings, fmt.Sprintf("%s: symbolic link %q is not allowed", relSkill, relPkg))
			return nil
		}
		if info.IsDir() {
			return nil
		}
		parts := strings.Split(relPkg, "/")
		parentParts := parts[:len(parts)-1]
		first := parts[0]
		if _, ok := skillResourceDirs[first]; !ok {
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
		if first == "assets" {
			return nil
		}
		text, ok, readErrs := skillReadUTF8(p, rel, "cannot read resource")
		findings = append(findings, readErrs...)
		if !ok {
			return nil
		}
		if strings.HasPrefix(rel, "skills/") && (slices.Contains(parentParts, "templates") || slices.Contains(parentParts, "scripts")) {
			findings = append(findings, checkSkillPortableNoDotDep(rel, text)...)
		}
		if first == "references" && filepath.Ext(p) == ".md" && !slices.Contains(parentParts, "templates") {
			findings = append(findings, checkSkillSupagentRefs(rel, text, validSupagents)...)
		}
		return nil
	})
	return findings
}

func validateOneSkill(root, skillPath string, validSupagents map[string]struct{}) []string {
	rel := skillRelPOSIX(root, skillPath)
	dirName := filepath.Base(filepath.Dir(skillPath))
	text, ok, findings := skillReadUTF8(skillPath, rel, "cannot read")
	if !ok {
		return findings
	}
	fm, body, err := repoops.ParseFrontmatterFields(text, rel)
	if err != nil {
		return append(findings, err.Error())
	}
	var unknown []string
	for _, k := range fm.Keys {
		if _, allowed := skillFrontmatterAllowed[k]; !allowed {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) > 0 {
		slices.Sort(unknown)
		findings = append(findings, rel+": unknown frontmatter fields: "+strings.Join(unknown, ", "))
	}
	if !fm.NameOK || fm.Name != dirName {
		findings = append(findings, fmt.Sprintf("%s: frontmatter name %q must match its directory %q", rel, fm.RawName, dirName))
	}
	if !fm.NameOK || len(fm.Name) > skillMaxName || !skillNameRe.MatchString(fm.Name) {
		findings = append(findings, fmt.Sprintf("%s: name must be a lowercase hyphenated identifier of at most %d characters", rel, skillMaxName))
	}
	if !fm.DescOK || utf8.RuneCountInString(strings.TrimSpace(fm.Description)) > skillMaxDescription {
		findings = append(findings, fmt.Sprintf("%s: description must contain 1-%d characters", rel, skillMaxDescription))
	}
	findings = append(findings, checkSkillSupagentRefs(rel, body, validSupagents)...)
	findings = append(findings, checkSkillGuides(root, skillPath, body)...)
	findings = append(findings, checkSkillResources(root, skillPath, validSupagents)...)
	return findings
}

func TestSkillContracts(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	absRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		absRoot, _ = filepath.Abs(root)
	}
	skillPaths, err := repoops.DiscoverSkillFiles(absRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(skillPaths) == 0 {
		t.Fatal("expected at least one first-party skill")
	}
	validSupagents := loadValidSupagentNames(absRoot)
	var findings []string
	for _, p := range skillPaths {
		findings = append(findings, validateOneSkill(absRoot, p, validSupagents)...)
	}
	for _, rel := range []string{"AGENTS.md", "dot_agents/AGENTS.md"} {
		full := filepath.Join(absRoot, filepath.FromSlash(rel))
		if info, serr := os.Stat(full); serr == nil && info.Mode().IsRegular() {
			_, _, errsOut := skillReadUTF8(full, rel, "cannot read")
			findings = append(findings, errsOut...)
		}
	}
	rep, rerr := contextbudget.BuildReport(t.Context(), absRoot, absRoot, t.TempDir())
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
		{name: "mise_task_dot_trust", content: `run = ["dot trust all ."]`, wantHit: true},
		{name: "dot_flag_subcommand", content: "dot -q context --check\n", wantHit: true},
		{name: "python_subprocess_argv", content: `subprocess.run(["dot", "privacy", "--staged"])`, wantHit: true},
		{name: "dot_binary_path", content: `"$HOME/.local/bin/dot" doctor`, wantHit: true},
		{name: "dot_repo_module", content: `go run github.com/fmind/dot/dot/cmd/dot status`, wantHit: true},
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
