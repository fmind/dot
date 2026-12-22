package contextbudget

import (
	"bytes"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
)

// MaxInputBytes caps any measured instruction, skill, or subagent file at 1 MiB.
const MaxInputBytes = 1 << 20

const maxFrontmatterDepth = 64

var frontmatterFenceRe = regexp.MustCompile(`^---[ \t]*$`)

// Entry represents one measured AGENTS.md, skill, or subagent file.
type Entry struct {
	Scope                    string `json:"scope"`
	Kind                     string `json:"kind"`
	Name                     string `json:"name"`
	Path                     string `json:"path"`
	Characters               int    `json:"characters"`
	DiscoveryCharacters      int    `json:"discovery_characters"`
	EstimatedTokens          int    `json:"estimated_tokens"`
	DiscoveryEstimatedTokens int    `json:"discovery_estimated_tokens"`
}

// DuplicateItem lists one colliding skill or subagent name and all paths sharing it.
type DuplicateItem struct {
	Name  string   `json:"name"`
	Paths []string `json:"paths"`
}

// EstimatedTokens estimates token count using a 4-characters-per-token ceiling.
func EstimatedTokens(characters int) int {
	return (characters + 3) / 4
}

func makeEntry(scope, kind, name, p string, chars, discoveryChars int) Entry {
	return Entry{
		Scope:                    scope,
		Kind:                     kind,
		Name:                     name,
		Path:                     p,
		Characters:               chars,
		DiscoveryCharacters:      discoveryChars,
		EstimatedTokens:          EstimatedTokens(chars),
		DiscoveryEstimatedTokens: EstimatedTokens(discoveryChars),
	}
}

// ReadContextInput reads a bounded regular UTF-8 file up to MaxInputBytes.
func ReadContextInput(p string) (string, error) {
	info, err := os.Stat(p)
	if err != nil || !info.Mode().IsRegular() {
		return "", errs.New(errs.CodeRuntime, "context input is not a regular file: "+p+"; repair the file or link")
	}
	f, err := os.Open(p)
	if err != nil {
		return "", errs.New(errs.CodeRuntime, "cannot read context input: "+p+"; check its link, permissions, and UTF-8 encoding")
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, MaxInputBytes+1))
	if err != nil {
		return "", errs.New(errs.CodeRuntime, "cannot read context input: "+p+"; check its link, permissions, and UTF-8 encoding")
	}
	if len(data) > MaxInputBytes {
		return "", errs.New(errs.CodeRuntime, "context input exceeds 1 MiB: "+p+"; split it before measuring")
	}
	if !utf8.Valid(data) {
		return "", errs.New(errs.CodeRuntime, "cannot read context input: "+p+"; check its link, permissions, and UTF-8 encoding")
	}
	return string(data), nil
}

// ParseFrontmatter parses strict YAML frontmatter bounded by --- lines, rejecting duplicate keys and deep nesting.
func ParseFrontmatter(text, label string) (map[string]any, string, error) {
	clean := strings.TrimPrefix(text, "\ufeff")
	clean = strings.ReplaceAll(clean, "\r\n", "\n")
	lines := strings.Split(clean, "\n")
	if len(lines) == 0 || !frontmatterFenceRe.MatchString(lines[0]) {
		return nil, "", errs.New(errs.CodeRuntime, label+": frontmatter must be bounded by --- lines")
	}
	closing := -1
	for i := 1; i < len(lines); i++ {
		if frontmatterFenceRe.MatchString(lines[i]) {
			closing = i
			break
		}
	}
	if closing == -1 {
		return nil, "", errs.New(errs.CodeRuntime, label+": frontmatter must be bounded by --- lines")
	}
	raw := strings.Join(lines[1:closing], "\n")
	body := strings.Join(lines[closing+1:], "\n")
	if exceedsNesting(raw, maxFrontmatterDepth) {
		return nil, "", errs.New(errs.CodeRuntime, label+": invalid frontmatter; repair its YAML")
	}
	dec := yaml.NewDecoder(bytes.NewReader([]byte(raw)))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		return nil, "", errs.New(errs.CodeRuntime, label+": invalid frontmatter; repair its YAML")
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, "", errs.New(errs.CodeRuntime, label+": frontmatter must be a string-keyed mapping")
	}
	root := doc.Content[0]
	if yamlNodeDepth(root, 1) > maxFrontmatterDepth {
		return nil, "", errs.New(errs.CodeRuntime, label+": invalid frontmatter; repair its YAML")
	}
	if err := config.CheckDuplicateKeys(root, nil); err != nil {
		return nil, "", errs.New(errs.CodeRuntime, label+": invalid frontmatter; repair its YAML")
	}
	var meta map[string]any
	if err := root.Decode(&meta); err != nil || meta == nil {
		return nil, "", errs.New(errs.CodeRuntime, label+": invalid frontmatter; repair its YAML")
	}
	return meta, body, nil
}

func yamlNodeDepth(n *yaml.Node, depth int) int {
	if n == nil || len(n.Content) == 0 {
		return depth
	}
	maxD := depth
	for _, child := range n.Content {
		if d := yamlNodeDepth(child, depth+1); d > maxD {
			maxD = d
		}
	}
	return maxD
}

func exceedsNesting(s string, maxDepth int) bool {
	depth := 0
	for i := range len(s) {
		switch s[i] {
		case '[', '{':
			depth++
			if depth > maxDepth {
				return true
			}
		case ']', '}':
			if depth > 0 {
				depth--
			}
		}
	}
	return false
}

func skillEntry(p, scope, catalog string) (Entry, error) {
	text, err := ReadContextInput(p)
	if err != nil {
		return Entry{}, err
	}
	meta, _, err := ParseFrontmatter(text, p)
	if err != nil {
		return Entry{}, err
	}
	dirName := filepath.Base(filepath.Dir(p))
	name, ok := meta["name"].(string)
	if !ok || name != dirName {
		return Entry{}, errs.New(errs.CodeRuntime, "invalid skill name: "+p+"; match its directory name")
	}
	desc, ok := meta["description"].(string)
	if !ok || strings.TrimSpace(desc) == "" {
		return Entry{}, errs.New(errs.CodeRuntime, "missing skill description: "+p+"; describe its capability and trigger")
	}
	prefix := ".agents/skills"
	if scope == "global" {
		prefix = "~/.agents/skills"
	}
	rel, err := filepath.Rel(catalog, p)
	if err != nil {
		rel = filepath.Base(p)
	}
	indexLine := "- " + name + ": " + strings.Join(strings.Fields(desc), " ") + " (file: " + prefix + "/" + filepath.ToSlash(rel) + ")\n"
	return makeEntry(scope, "skill", name, p, utf8.RuneCountInString(text), utf8.RuneCountInString(indexLine)), nil
}

func subagentEntry(p, scope string) (Entry, error) {
	text, err := ReadContextInput(p)
	if err != nil {
		return Entry{}, err
	}
	meta, _, err := ParseFrontmatter(text, p)
	if err != nil {
		return Entry{}, err
	}
	stem := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
	name, ok := meta["name"].(string)
	if !ok || name != stem {
		return Entry{}, errs.New(errs.CodeRuntime, "invalid subagent name: "+p+"; match its file stem")
	}
	desc, ok := meta["description"].(string)
	if !ok || strings.TrimSpace(desc) == "" {
		return Entry{}, errs.New(errs.CodeRuntime, "missing subagent description: "+p+"; describe its role and scope")
	}
	indexLine := "- " + name + ": " + strings.Join(strings.Fields(desc), " ") + "\n"
	return makeEntry(scope, "subagent", name, p, utf8.RuneCountInString(text), utf8.RuneCountInString(indexLine)), nil
}

func pathExistsOrSymlink(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func isDirFollowing(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

type walkTask struct {
	dir       string
	ancestors map[string]struct{}
}

// WalkCatalog lists regular files under root while detecting cycles and broken links.
func WalkCatalog(root, label string, skipDirs map[string]struct{}, skipUnderscore, includeHidden bool) ([]string, error) {
	if !pathExistsOrSymlink(root) {
		return nil, nil
	}
	if !isDirFollowing(root) {
		return nil, errs.New(errs.CodeRuntime, "invalid "+label+" directory: "+root+"; repair or remove the broken link")
	}
	var out []string
	pending := []walkTask{{dir: root, ancestors: map[string]struct{}{}}}
	for len(pending) > 0 {
		task := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		dirs, files, err := scanCatalogDir(task, label, skipDirs, skipUnderscore, includeHidden)
		if err != nil {
			return nil, err
		}
		pending = append(pending, dirs...)
		out = append(out, files...)
	}
	slices.Sort(out)
	return out, nil
}

func scanCatalogDir(task walkTask, label string, skipDirs map[string]struct{}, skipUnderscore, includeHidden bool) ([]walkTask, []string, error) {
	resolved, err := filepath.EvalSymlinks(task.dir)
	if err != nil {
		return nil, nil, errs.New(errs.CodeRuntime, "cannot inspect "+label+" directory: "+task.dir+"; check its permissions")
	}
	if _, seen := task.ancestors[resolved]; seen {
		return nil, nil, errs.New(errs.CodeRuntime, "cyclic "+label+" directory: "+task.dir+"; remove the recursive link")
	}
	children, err := os.ReadDir(task.dir)
	if err != nil {
		return nil, nil, errs.New(errs.CodeRuntime, "cannot inspect "+label+" directory: "+task.dir+"; check its permissions")
	}
	nextAncestors := maps.Clone(task.ancestors)
	nextAncestors[resolved] = struct{}{}

	var dirs []walkTask
	var files []string
	for _, child := range children {
		name := child.Name()
		if (!includeHidden && strings.HasPrefix(name, ".")) || containsKey(skipDirs, name) {
			continue
		}
		full := filepath.Join(task.dir, name)
		if child.Type()&fs.ModeSymlink != 0 {
			if _, err := os.Stat(full); err != nil {
				return nil, nil, errs.New(errs.CodeRuntime, "broken "+label+" link: "+full+"; repair or remove the retired link")
			}
		}
		if skipUnderscore && strings.HasPrefix(name, "_") {
			continue
		}
		if isDirFollowing(full) {
			dirs = append(dirs, walkTask{dir: full, ancestors: nextAncestors})
		} else {
			files = append(files, full)
		}
	}
	return dirs, files, nil
}

func containsKey(m map[string]struct{}, k string) bool {
	if len(m) == 0 {
		return false
	}
	_, ok := m[k]
	return ok
}

func scopeEntries(agents, skills, subagents, scope string) ([]Entry, error) {
	entries := []Entry{}
	if agents != "" && pathExistsOrSymlink(agents) {
		text, err := ReadContextInput(agents)
		if err != nil {
			return nil, err
		}
		entries = append(entries, makeEntry(scope, "agents", "AGENTS.md", agents, utf8.RuneCountInString(text), 0))
	}
	skillFiles, err := WalkCatalog(skills, "skill", map[string]struct{}{"synced": {}}, false, false)
	if err != nil {
		return nil, err
	}
	for _, p := range skillFiles {
		if filepath.Base(p) != "SKILL.md" {
			continue
		}
		e, err := skillEntry(p, scope, skills)
		if err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	subFiles, err := WalkCatalog(subagents, "subagent", nil, true, false)
	if err != nil {
		return nil, err
	}
	for _, p := range subFiles {
		if filepath.Ext(p) != ".md" {
			continue
		}
		e, err := subagentEntry(p, scope)
		if err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, nil
}

func dedupeEntries(entries []Entry) []Entry {
	seen := make(map[string]struct{}, len(entries))
	unique := make([]Entry, 0, len(entries))
	for _, e := range entries {
		res, err := filepath.EvalSymlinks(e.Path)
		if err != nil {
			res = e.Path
		}
		if _, ok := seen[res]; !ok {
			seen[res] = struct{}{}
			unique = append(unique, e)
		}
	}
	return unique
}

func duplicateEntries(entries []Entry, kind string) []DuplicateItem {
	displayByLower := make(map[string]string)
	byLower := make(map[string][]string)
	for _, e := range entries {
		if e.Kind != kind {
			continue
		}
		low := strings.ToLower(e.Name)
		if _, ok := displayByLower[low]; !ok {
			displayByLower[low] = e.Name
		}
		byLower[low] = append(byLower[low], e.Path)
	}
	return sortedDuplicates(displayByLower, byLower)
}

func sortedDuplicates(displayByLower map[string]string, byLower map[string][]string) []DuplicateItem {
	out := []DuplicateItem{}
	for low, paths := range byLower {
		if len(paths) > 1 {
			out = append(out, DuplicateItem{Name: displayByLower[low], Paths: paths})
		}
	}
	slices.SortFunc(out, func(a, b DuplicateItem) int {
		return strings.Compare(a.Name, b.Name)
	})
	return out
}

func hostAgentNames(p, root string) ([]string, error) {
	base := filepath.Base(p)
	low := strings.ToLower(base)
	seen := make(map[string]struct{})
	add := func(n string) {
		if n != "" {
			seen[n] = struct{}{}
		}
	}
	switch {
	case strings.HasSuffix(low, ".agent.md"):
		add(base[:len(base)-len(".agent.md")])
	case low == "agent.md" && filepath.Dir(p) != root:
		add(filepath.Base(filepath.Dir(p)))
	default:
		add(strings.TrimSuffix(base, filepath.Ext(base)))
	}
	text, err := ReadContextInput(p)
	if err != nil {
		return nil, err
	}
	clean := strings.ReplaceAll(strings.TrimPrefix(text, "\ufeff"), "\r\n", "\n")
	if first, _, _ := strings.Cut(clean, "\n"); frontmatterFenceRe.MatchString(first) {
		meta, _, err := ParseFrontmatter(text, p)
		if err != nil {
			return nil, err
		}
		if declared, ok := meta["name"].(string); ok && strings.TrimSpace(declared) != "" {
			add(strings.TrimSpace(declared))
		}
	}
	names := make([]string, 0, len(seen))
	for n := range seen {
		names = append(names, n)
	}
	return names, nil
}

func duplicateSubagents(project string, entries []Entry) ([]DuplicateItem, error) {
	manifest := filepath.Join(project, ".agents", "agents.json")
	if pathExistsOrSymlink(manifest) {
		return nil, errs.New(errs.CodeRuntime, manifest+": unsupported project agents.json manifest; inspect or remove it")
	}
	displayByLower := make(map[string]string)
	byLower := make(map[string][]string)
	resolvedByLower := make(map[string]map[string]struct{})
	globalLowers := make(map[string]struct{})
	for _, e := range entries {
		if e.Kind != "subagent" {
			continue
		}
		low := strings.ToLower(e.Name)
		if _, ok := displayByLower[low]; !ok {
			displayByLower[low] = e.Name
		}
		byLower[low] = append(byLower[low], e.Path)
		res, err := filepath.EvalSymlinks(e.Path)
		if err != nil {
			res = e.Path
		}
		if resolvedByLower[low] == nil {
			resolvedByLower[low] = make(map[string]struct{})
		}
		resolvedByLower[low][res] = struct{}{}
		if e.Scope == "global" {
			globalLowers[low] = struct{}{}
		}
	}
	if len(globalLowers) > 0 {
		if err := collectHostAgentDuplicates(project, globalLowers, resolvedByLower, byLower); err != nil {
			return nil, err
		}
	}
	return sortedDuplicates(displayByLower, byLower), nil
}

func collectHostAgentDuplicates(project string, globalLowers map[string]struct{}, resolvedByLower map[string]map[string]struct{}, byLower map[string][]string) error {
	hostDirs := []string{
		filepath.Join(project, ".agents", "agents"),
		filepath.Join(project, ".github", "agents"),
		filepath.Join(project, ".pi", "agents"),
	}
	for _, hostDir := range hostDirs {
		files, err := WalkCatalog(hostDir, "host agent", nil, false, true)
		if err != nil {
			return err
		}
		for _, p := range files {
			if err := recordHostAgentFile(p, hostDir, globalLowers, resolvedByLower, byLower); err != nil {
				return err
			}
		}
	}
	return nil
}

func recordHostAgentFile(p, hostDir string, globalLowers map[string]struct{}, resolvedByLower map[string]map[string]struct{}, byLower map[string][]string) error {
	if strings.ToLower(filepath.Ext(p)) != ".md" {
		return nil
	}
	res, err := filepath.EvalSymlinks(p)
	if err != nil {
		res = p
	}
	names, err := hostAgentNames(p, hostDir)
	if err != nil {
		return err
	}
	matched := make(map[string]struct{})
	for _, n := range names {
		low := strings.ToLower(n)
		if _, ok := globalLowers[low]; ok {
			matched[low] = struct{}{}
		}
	}
	lows := make([]string, 0, len(matched))
	for low := range matched {
		lows = append(lows, low)
	}
	slices.Sort(lows)
	for _, low := range lows {
		if _, seen := resolvedByLower[low][res]; !seen {
			resolvedByLower[low][res] = struct{}{}
			byLower[low] = append(byLower[low], p)
		}
	}
	return nil
}
