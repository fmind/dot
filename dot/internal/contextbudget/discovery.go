package contextbudget

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"
	"go.yaml.in/yaml/v4/plugin/aliasdata"
	"go.yaml.in/yaml/v4/plugin/loaderlimits"

	"github.com/fmind/dot/dot/internal/fsx"
)

// MaxInputBytes caps any measured instruction, skill, or subagent file at 1 MiB.
const (
	MaxInputBytes   = 1 << 20
	maxCatalogDirs  = 4096
	maxCatalogFiles = 10000
	maxYAMLDepth    = 64
	maxIncludeDepth = 8
	maxIncludeFiles = 64
)

var (
	frontmatterFenceRe = regexp.MustCompile(`^---[ \t]*$`)
	inlineIncludeRe    = regexp.MustCompile(`@\[[^\]\r\n]+\]\(([^)\s]+)\)`)
	noAliasPlugin      = func() *aliasdata.Plugin {
		p, err := aliasdata.New(aliasdata.WithDisable(true))
		if err != nil {
			panic(err)
		}
		return p
	}()
)

// Entry represents one measured AGENTS.md, skill, or subagent file.
type Entry struct {
	Scope                    string `json:"scope"`
	Kind                     string `json:"kind"`
	Name                     string `json:"name"`
	Path                     string `json:"path"`
	Lines                    int    `json:"lines,omitempty"`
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

func countLines(text string) int {
	if text == "" {
		return 0
	}
	clean := strings.ReplaceAll(text, "\r\n", "\n")
	clean = strings.TrimSuffix(clean, "\n")
	return strings.Count(clean, "\n") + 1
}

func makeEntry(scope, kind, name, p string, lines, chars, discoveryChars int) Entry {
	return Entry{
		Scope:                    scope,
		Kind:                     kind,
		Name:                     name,
		Path:                     p,
		Lines:                    lines,
		Characters:               chars,
		DiscoveryCharacters:      discoveryChars,
		EstimatedTokens:          EstimatedTokens(chars),
		DiscoveryEstimatedTokens: EstimatedTokens(discoveryChars),
	}
}

// ReadContextInput reads a bounded regular UTF-8 file up to MaxInputBytes.
func ReadContextInput(p string) (string, error) {
	data, err := fsx.ReadRegularFollowingSafe(p, "context input", MaxInputBytes)
	if err != nil {
		if errors.Is(err, fsx.ErrTooLarge) {
			return "", errors.New("context input exceeds 1 MiB: " + p + "; split it before measuring")
		}
		if errors.Is(err, fsx.ErrNotRegular) {
			return "", errors.New("context input is not a regular file: " + p + "; repair the file or link")
		}
		return "", errors.New("cannot read context input: " + p + "; check its link, permissions, and UTF-8 encoding")
	}
	if !utf8.Valid(data) {
		return "", errors.New("cannot read context input: " + p + "; check its link, permissions, and UTF-8 encoding")
	}
	return string(data), nil
}

// FrontmatterMeta holds typed common fields parsed from skill or subagent Markdown frontmatter.
type FrontmatterMeta struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}

// ParseFrontmatterNode parses strict YAML frontmatter bounded by --- lines into a MappingNode,
// rejecting duplicate keys, aliases, multi-document streams, and deep nesting.
func ParseFrontmatterNode(text, label string) (*yaml.Node, string, error) {
	clean := strings.TrimPrefix(text, "\ufeff")
	clean = strings.ReplaceAll(clean, "\r\n", "\n")
	lines := strings.Split(clean, "\n")
	if len(lines) == 0 || !frontmatterFenceRe.MatchString(lines[0]) {
		return nil, "", errors.New(label + ": frontmatter must be bounded by --- lines")
	}
	closing := -1
	for i := 1; i < len(lines); i++ {
		if frontmatterFenceRe.MatchString(lines[i]) {
			closing = i
			break
		}
	}
	if closing == -1 {
		return nil, "", errors.New(label + ": frontmatter must be bounded by --- lines")
	}
	raw := strings.Join(lines[1:closing], "\n")
	body := strings.Join(lines[closing+1:], "\n")
	if strings.TrimSpace(raw) == "" {
		return nil, "", errors.New(label + ": frontmatter must be a string-keyed mapping")
	}
	var doc yaml.Node
	err := yaml.Load(
		[]byte(raw),
		&doc,
		yaml.WithPlugin(loaderlimits.New(loaderlimits.DepthValue(maxYAMLDepth))),
		yaml.WithPlugin(noAliasPlugin),
	)
	if err != nil {
		return nil, "", errors.New(label + ": invalid frontmatter; repair its YAML")
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, "", errors.New(label + ": frontmatter must be a string-keyed mapping")
	}
	root := doc.Content[0]
	seen := make(map[string]struct{}, len(root.Content)/2)
	for i := 0; i+1 < len(root.Content); i += 2 {
		k := root.Content[i]
		if k.Kind != yaml.ScalarNode || k.Tag != "!!str" {
			return nil, "", errors.New(label + ": frontmatter must be a string-keyed mapping")
		}
		if _, dup := seen[k.Value]; dup {
			return nil, "", errors.New(label + ": invalid frontmatter; repair its YAML")
		}
		seen[k.Value] = struct{}{}
	}
	return root, body, nil
}

// ParseFrontmatterMeta parses strict YAML frontmatter into typed FrontmatterMeta fields.
func ParseFrontmatterMeta(text, label string) (FrontmatterMeta, string, error) {
	root, body, err := ParseFrontmatterNode(text, label)
	if err != nil {
		return FrontmatterMeta{}, "", err
	}
	var meta FrontmatterMeta
	if err := root.Decode(&meta); err != nil {
		return FrontmatterMeta{}, "", errors.New(label + ": invalid frontmatter; repair its YAML")
	}
	return meta, body, nil
}

func skillEntry(p, scope, catalog string) (Entry, error) {
	text, err := ReadContextInput(p)
	if err != nil {
		return Entry{}, err
	}
	meta, _, err := ParseFrontmatterMeta(text, p)
	if err != nil {
		return Entry{}, err
	}
	dirName := filepath.Base(filepath.Dir(p))
	if meta.Name != dirName {
		return Entry{}, errors.New("invalid skill name: " + p + "; match its directory name")
	}
	if strings.TrimSpace(meta.Description) == "" {
		return Entry{}, errors.New("missing skill description: " + p + "; describe its capability and trigger")
	}
	prefix := ".agents/skills"
	if scope == "global" {
		prefix = "~/.agents/skills"
	}
	rel, err := filepath.Rel(catalog, p)
	if err != nil {
		rel = filepath.Base(p)
	}
	indexLine := "- " + meta.Name + ": " + strings.Join(strings.Fields(meta.Description), " ") + " (file: " + prefix + "/" + filepath.ToSlash(rel) + ")\n"
	return makeEntry(scope, "skill", meta.Name, p, countLines(text), utf8.RuneCountInString(text), utf8.RuneCountInString(indexLine)), nil
}

func subagentEntry(p, scope string) (Entry, error) {
	text, err := ReadContextInput(p)
	if err != nil {
		return Entry{}, err
	}
	meta, _, err := ParseFrontmatterMeta(text, p)
	if err != nil {
		return Entry{}, err
	}
	stem := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
	if meta.Name != stem {
		return Entry{}, errors.New("invalid subagent name: " + p + "; match its file stem")
	}
	if strings.TrimSpace(meta.Description) == "" {
		return Entry{}, errors.New("missing subagent description: " + p + "; describe its role and scope")
	}
	indexLine := "- " + meta.Name + ": " + strings.Join(strings.Fields(meta.Description), " ") + "\n"
	return makeEntry(scope, "subagent", meta.Name, p, countLines(text), utf8.RuneCountInString(text), utf8.RuneCountInString(indexLine)), nil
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
func WalkCatalog(ctx context.Context, root, label string, skipDirs map[string]struct{}, skipUnderscore, includeHidden bool) ([]string, error) {
	if !pathExistsOrSymlink(root) {
		return nil, nil
	}
	if !isDirFollowing(root) {
		return nil, errors.New("invalid " + label + " directory: " + root + "; repair or remove the broken link")
	}
	var out []string
	pending := []walkTask{{dir: root, ancestors: map[string]struct{}{}}}
	dirsVisited := 0
	for len(pending) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		task := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		dirsVisited++
		dirs, files, err := scanCatalogDir(task, label, skipDirs, skipUnderscore, includeHidden)
		if err != nil {
			return nil, err
		}
		if dirsVisited+len(pending)+len(dirs) > maxCatalogDirs {
			return nil, errors.New(label + " catalog exceeds maximum directory traversal limit; check for symlink fan-out")
		}
		if len(out)+len(files) > maxCatalogFiles {
			return nil, errors.New(label + " catalog exceeds maximum file count limit; narrow the directory")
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
		return nil, nil, errors.New("cannot inspect " + label + " directory: " + task.dir + "; check its permissions")
	}
	if _, seen := task.ancestors[resolved]; seen {
		return nil, nil, errors.New("cyclic " + label + " directory: " + task.dir + "; remove the recursive link")
	}
	children, err := os.ReadDir(task.dir)
	if err != nil {
		return nil, nil, errors.New("cannot inspect " + label + " directory: " + task.dir + "; check its permissions")
	}
	nextAncestors := maps.Clone(task.ancestors)
	nextAncestors[resolved] = struct{}{}

	var dirs []walkTask
	var files []string
	for _, child := range children {
		name := child.Name()
		if _, skip := skipDirs[name]; (!includeHidden && strings.HasPrefix(name, ".")) || skip {
			continue
		}
		full := filepath.Join(task.dir, name)
		if child.Type()&fs.ModeSymlink != 0 {
			if _, err := os.Stat(full); err != nil {
				return nil, nil, errors.New("broken " + label + " link: " + full + "; repair or remove the retired link")
			}
		}
		if skipUnderscore && strings.HasPrefix(name, "_") {
			continue
		}
		isDir := child.Type().IsDir()
		if child.Type()&fs.ModeSymlink != 0 {
			isDir = isDirFollowing(full)
		}
		if isDir {
			dirs = append(dirs, walkTask{dir: full, ancestors: nextAncestors})
		} else {
			files = append(files, full)
		}
	}
	return dirs, files, nil
}

func stripInlineCode(line string) string {
	if !strings.Contains(line, "`") {
		return line
	}
	var b strings.Builder
	b.Grow(len(line))
	for i := 0; i < len(line); {
		if line[i] != '`' {
			b.WriteByte(line[i])
			i++
			continue
		}
		j := i
		for j < len(line) && line[j] == '`' {
			j++
		}
		fenceLen := j - i
		closed := -1
		for k := j; k < len(line); {
			if line[k] != '`' {
				k++
				continue
			}
			m := k
			for m < len(line) && line[m] == '`' {
				m++
			}
			if m-k == fenceLen {
				closed = m
				break
			}
			k = m
		}
		if closed == -1 {
			b.WriteString(line[i:j])
			i = j
			continue
		}
		i = closed
	}
	return b.String()
}

func parseFenceMarker(line string) (byte, int, bool) {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 || len(trimmed) < 3 {
		return 0, 0, false
	}
	ch := trimmed[0]
	if ch != '`' && ch != '~' {
		return 0, 0, false
	}
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, false
	}
	if ch == '`' && strings.Contains(trimmed[n:], "`") {
		return 0, 0, false
	}
	return ch, n, true
}

func extractInlineIncludes(text string) []string {
	var targets []string
	var fenceChar byte
	fenceLen := 0
	clean := strings.ReplaceAll(text, "\r\n", "\n")
	for line := range strings.SplitSeq(clean, "\n") {
		if fenceChar != 0 {
			trimmed := strings.TrimLeft(line, " ")
			if len(line)-len(trimmed) <= 3 {
				n := 0
				for n < len(trimmed) && trimmed[n] == fenceChar {
					n++
				}
				if n >= fenceLen && strings.TrimSpace(trimmed[n:]) == "" {
					fenceChar = 0
					fenceLen = 0
				}
			}
			continue
		}
		if ch, n, ok := parseFenceMarker(line); ok {
			fenceChar = ch
			fenceLen = n
			continue
		}
		for _, m := range inlineIncludeRe.FindAllStringSubmatch(stripInlineCode(line), -1) {
			target := strings.TrimSpace(m[1])
			if target == "" || strings.Contains(target, "://") || strings.HasPrefix(strings.ToLower(target), "mailto:") {
				continue
			}
			targets = append(targets, target)
		}
	}
	return targets
}

func isHomeRelative(target string) bool {
	return target == "~" || strings.HasPrefix(target, "~/")
}

func resolveIncludePath(parentPath, target, home string) string {
	if isHomeRelative(target) {
		return filepath.Clean(fsx.ExpandPath(target, home))
	}
	if filepath.IsAbs(target) {
		return filepath.Clean(target)
	}
	return filepath.Clean(filepath.Join(filepath.Dir(parentPath), target))
}

func agentsEntries(ctx context.Context, rootPath, scope, home, confinementDir string, skipHomeRefs bool) ([]Entry, error) {
	canonRoot := fsx.EvalReal(confinementDir)
	seen := make(map[string]struct{})
	var entries []Entry
	var walk func(p, name string, depth int) error
	walk = func(p, name string, depth int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		canon := fsx.EvalRealAncestor(p)
		if !fsx.IsWithin(canonRoot, canon) {
			return errors.New("AGENTS.md include escapes " + scope + " root: " + p)
		}
		if _, ok := seen[canon]; ok {
			return nil
		}
		if depth > maxIncludeDepth {
			return errors.New("AGENTS.md include depth exceeds limit: " + p)
		}
		if len(entries) >= maxIncludeFiles {
			return errors.New("AGENTS.md inline include count exceeds limit: " + p)
		}
		text, err := ReadContextInput(p)
		if err != nil {
			return err
		}
		seen[canon] = struct{}{}
		entries = append(entries, makeEntry(scope, "agents", name, p, countLines(text), utf8.RuneCountInString(text), 0))
		for _, rawTarget := range extractInlineIncludes(text) {
			if isHomeRelative(rawTarget) {
				if skipHomeRefs {
					baseHome := home
					if baseHome == "" {
						baseHome = string(filepath.Separator) + "home"
					}
					globalRoot := filepath.Join(baseHome, ".agents")
					if !fsx.IsWithin(globalRoot, filepath.Clean(fsx.ExpandPath(rawTarget, baseHome))) {
						return errors.New("AGENTS.md include escapes " + scope + " root: " + rawTarget)
					}
					continue
				}
				if scope == "local" {
					return errors.New("local AGENTS.md include must be project-relative: " + rawTarget)
				}
			} else if scope == "local" && filepath.IsAbs(rawTarget) {
				return errors.New("local AGENTS.md include must be project-relative: " + rawTarget)
			}
			resolved := resolveIncludePath(p, rawTarget, home)
			if !fsx.IsWithin(canonRoot, fsx.EvalRealAncestor(resolved)) {
				return errors.New("AGENTS.md include escapes " + scope + " root: " + rawTarget)
			}
			if _, err := os.Lstat(resolved); err != nil {
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				return errors.New("cannot inspect AGENTS.md include: " + resolved + ": " + err.Error())
			}
			if err := walk(resolved, filepath.Base(resolved), depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(rootPath, "AGENTS.md", 0); err != nil {
		return nil, err
	}
	return entries, nil
}

func scopeEntries(ctx context.Context, agents, skills, subagents, scope, home, confinementDir string, skipHomeRefs bool) ([]Entry, error) {
	entries := []Entry{}
	if agents != "" && pathExistsOrSymlink(agents) {
		agentEntries, err := agentsEntries(ctx, agents, scope, home, confinementDir, skipHomeRefs)
		if err != nil {
			return nil, err
		}
		entries = append(entries, agentEntries...)
	}
	skillSkipDirs := map[string]struct{}{
		"synced":     {},
		"assets":     {},
		"references": {},
		"scripts":    {},
		"templates":  {},
	}
	skillFiles, err := WalkCatalog(ctx, skills, "skill", skillSkipDirs, false, false)
	if err != nil {
		return nil, err
	}
	for _, p := range skillFiles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if filepath.Base(p) != "SKILL.md" {
			continue
		}
		e, err := skillEntry(p, scope, skills)
		if err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	subFiles, err := WalkCatalog(ctx, subagents, "subagent", nil, true, false)
	if err != nil {
		return nil, err
	}
	for _, p := range subFiles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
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
		meta, _, err := ParseFrontmatterMeta(text, p)
		if err != nil {
			return nil, err
		}
		if declared := strings.TrimSpace(meta.Name); declared != "" {
			add(declared)
		}
	}
	return slices.Collect(maps.Keys(seen)), nil
}

func duplicateSubagents(ctx context.Context, project string, entries []Entry) ([]DuplicateItem, error) {
	manifest := filepath.Join(project, ".agents", "agents.json")
	if pathExistsOrSymlink(manifest) {
		return nil, errors.New(manifest + ": unsupported project agents.json manifest; inspect or remove it")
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
		if err := collectHostAgentDuplicates(ctx, project, globalLowers, resolvedByLower, byLower); err != nil {
			return nil, err
		}
	}
	return sortedDuplicates(displayByLower, byLower), nil
}

func collectHostAgentDuplicates(ctx context.Context, project string, globalLowers map[string]struct{}, resolvedByLower map[string]map[string]struct{}, byLower map[string][]string) error {
	hostDirs := []string{
		filepath.Join(project, ".agents", "agents"),
		filepath.Join(project, ".github", "agents"),
		filepath.Join(project, ".pi", "agents"),
	}
	for _, hostDir := range hostDirs {
		files, err := WalkCatalog(ctx, hostDir, "host agent", nil, false, true)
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
	for _, low := range slices.Sorted(maps.Keys(matched)) {
		if _, seen := resolvedByLower[low][res]; !seen {
			resolvedByLower[low][res] = struct{}{}
			byLower[low] = append(byLower[low], p)
		}
	}
	return nil
}
