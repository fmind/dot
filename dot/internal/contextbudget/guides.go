package contextbudget

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	// GuideStartMarker opens a generated skill guide index block.
	GuideStartMarker = "<!-- guides:start -->"
	// GuideEndMarker closes a generated skill guide index block.
	GuideEndMarker = "<!-- guides:end -->"
)

// GuideEntry holds one indexed skill task guide's metadata.
type GuideEntry struct {
	Path        string
	Name        string
	Description string
}

// HasBadGuideMarkers reports whether a SKILL.md contains unbalanced or inverted guide markers.
func HasBadGuideMarkers(text string) bool {
	starts := strings.Count(text, GuideStartMarker)
	ends := strings.Count(text, GuideEndMarker)
	if starts == 0 && ends == 0 {
		return false
	}
	return starts != 1 || ends != 1 || strings.Index(text, GuideStartMarker) > strings.Index(text, GuideEndMarker)
}

// ReplaceGuideBlock replaces the content between GuideStartMarker and GuideEndMarker.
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

// RenderGuideIndex formats the generated Markdown guide index block for skillDir.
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

// ListSkillGuides returns sorted absolute paths to indexed guides under skillDir/references.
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
		if filepath.Base(p) == "GUIDE.md" || (bytes.HasPrefix(clean, []byte("---\n")) && bytes.Contains(hdr, []byte("\nname:"))) {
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
