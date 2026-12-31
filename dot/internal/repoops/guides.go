package repoops

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/contextbudget"
)

// Guide index fence markers embedded in SKILL.md files.
const (
	GuideStartMarker = "<!-- guides:start -->"
	GuideEndMarker   = "<!-- guides:end -->"
)

// GuideEntry holds metadata for one indexed task guide under references/.
type GuideEntry struct {
	Path        string
	Name        string
	Description string
}

// FrontmatterFields holds parsed strict YAML frontmatter keys and string values.
type FrontmatterFields struct {
	Keys        []string
	Name        string
	NameOK      bool
	RawName     string
	Description string
	DescOK      bool
}

// ParseFrontmatterFields extracts strict string name and description fields from YAML frontmatter.
func ParseFrontmatterFields(text, label string) (FrontmatterFields, string, error) {
	node, body, err := contextbudget.ParseFrontmatterNode(text, label)
	if err != nil {
		return FrontmatterFields{}, body, err
	}
	var out FrontmatterFields
	for i := 0; i+1 < len(node.Content); i += 2 {
		kNode, vNode := node.Content[i], node.Content[i+1]
		key := kNode.Value
		out.Keys = append(out.Keys, key)
		switch key {
		case "name":
			if vNode.Tag == "!!str" && strings.TrimSpace(vNode.Value) != "" {
				out.Name = vNode.Value
				out.NameOK = true
			}
			out.RawName = vNode.Value
		case "description":
			if vNode.Tag == "!!str" && strings.TrimSpace(vNode.Value) != "" {
				out.Description = vNode.Value
				out.DescOK = true
			}
		}
	}
	return out, body, nil
}

// DiscoverSkillFiles returns sorted SKILL.md paths across skills/ and .agents/skills/ (excluding local-*).
func DiscoverSkillFiles(root string) ([]string, error) {
	var paths []string
	for _, rel := range []string{"skills", ".agents/skills"} {
		catalog := filepath.Join(root, filepath.FromSlash(rel))
		entries, err := os.ReadDir(catalog)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		for _, e := range entries {
			if rel == ".agents/skills" && strings.HasPrefix(e.Name(), "local-") {
				continue
			}
			dir := filepath.Join(catalog, e.Name())
			info, lerr := os.Lstat(dir)
			if lerr != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
				continue
			}
			skillPath := filepath.Join(dir, "SKILL.md")
			skInfo, serr := os.Lstat(skillPath)
			if serr != nil || skInfo.Mode()&os.ModeSymlink != 0 || !skInfo.Mode().IsRegular() {
				continue
			}
			paths = append(paths, skillPath)
		}
	}
	slices.Sort(paths)
	return paths, nil
}

// HasBadGuideMarkers reports whether text has unbalanced or inverted guide fence markers.
func HasBadGuideMarkers(text string) bool {
	starts := strings.Count(text, GuideStartMarker)
	ends := strings.Count(text, GuideEndMarker)
	if starts == 0 && ends == 0 {
		return false
	}
	return starts != 1 || ends != 1 || strings.Index(text, GuideStartMarker) > strings.Index(text, GuideEndMarker)
}

// ReplaceGuideBlock replaces the delimited guide block inside text and reports whether content changed.
func ReplaceGuideBlock(text, block string) (string, bool) {
	before, rest, ok := strings.Cut(text, GuideStartMarker)
	if !ok {
		return text, false
	}
	_, after, ok := strings.Cut(rest, GuideEndMarker)
	if !ok {
		return text, false
	}
	updated := before + block + after
	return updated, updated != text
}

// RenderGuideIndex formats the generated Markdown guide index block relative to skillDir.
func RenderGuideIndex(skillDir string, entries []GuideEntry) string {
	lines := make([]string, 0, len(entries)+4)
	lines = append(lines, GuideStartMarker, "")
	for _, e := range entries {
		rel, err := filepath.Rel(skillDir, e.Path)
		if err != nil {
			rel = e.Path
		}
		lines = append(lines, fmt.Sprintf("- [%s](%s): %s", e.Name, filepath.ToSlash(rel), e.Description))
	}
	lines = append(lines, "", GuideEndMarker)
	return strings.Join(lines, "\n")
}

// ListSkillGuides returns sorted absolute paths to indexed guides under skillDir/references/.
func ListSkillGuides(skillDir string) ([]string, error) {
	refs := filepath.Join(skillDir, "references")
	info, err := os.Lstat(refs)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return nil, nil
	}
	refsRoot, err := os.OpenRoot(refs)
	if err != nil {
		return nil, err
	}
	defer func() { _ = refsRoot.Close() }()

	var guides []string
	walkErr := fs.WalkDir(refsRoot.FS(), ".", func(p string, d fs.DirEntry, werr error) error {
		if werr != nil || d.IsDir() || d.Type()&os.ModeSymlink != 0 || filepath.Ext(p) != ".md" {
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
		if bytes.HasPrefix(clean, []byte("---\n")) && bytes.Contains(hdr, []byte("\nname:")) {
			guides = append(guides, filepath.Join(refs, filepath.FromSlash(p)))
		}
		return nil
	})
	if walkErr != nil {
		return nil, walkErr
	}
	slices.Sort(guides)
	return guides, nil
}
