package main

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/contextbudget"
	"github.com/fmind/dot/dot/internal/fsx"
)

const (
	skillGuideStart = "<!-- guides:start -->"
	skillGuideEnd   = "<!-- guides:end -->"
)

type guideEntry struct {
	path        string
	name        string
	description string
}

func relPOSIX(base, p string) string {
	rel, err := filepath.Rel(base, p)
	if err != nil {
		return filepath.ToSlash(p)
	}
	return filepath.ToSlash(rel)
}

func hasBadGuideMarkers(text string) bool {
	starts := strings.Count(text, skillGuideStart)
	ends := strings.Count(text, skillGuideEnd)
	if starts == 0 && ends == 0 {
		return false
	}
	return starts != 1 || ends != 1 || strings.Index(text, skillGuideStart) > strings.Index(text, skillGuideEnd)
}

func replaceSkillGuideBlock(text, block string) (string, bool) {
	before, rest, ok := strings.Cut(text, skillGuideStart)
	if !ok {
		return text, false
	}
	_, after, ok := strings.Cut(rest, skillGuideEnd)
	if !ok {
		return text, false
	}
	updated := before + block + after
	return updated, updated != text
}

func renderSkillGuideIndex(dir string, entries []guideEntry) string {
	lines := make([]string, 0, len(entries)+4)
	lines = append(lines, skillGuideStart, "")
	for _, e := range entries {
		lines = append(lines, fmt.Sprintf("- [%s](%s): %s", e.name, relPOSIX(dir, e.path), e.description))
	}
	lines = append(lines, "", skillGuideEnd)
	return strings.Join(lines, "\n")
}

func parseGuideFrontmatter(text, label string) (name, description string, err error) {
	node, _, err := contextbudget.ParseFrontmatterNode(text, label)
	if err != nil {
		return "", "", err
	}
	var nameOK, descOK bool
	for i := 0; i+1 < len(node.Content); i += 2 {
		kNode, vNode := node.Content[i], node.Content[i+1]
		switch kNode.Value {
		case "name":
			if vNode.Tag == "!!str" && strings.TrimSpace(vNode.Value) != "" {
				name = vNode.Value
				nameOK = true
			}
		case "description":
			if vNode.Tag == "!!str" && strings.TrimSpace(vNode.Value) != "" {
				description = vNode.Value
				descOK = true
			}
		}
	}
	if !nameOK || !descOK {
		return "", "", fmt.Errorf("%s: guide frontmatter requires non-empty name and description", label)
	}
	return name, description, nil
}

func listSkillGuides(dir string) ([]string, error) {
	refs := filepath.Join(dir, "references")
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

func discoverSkillFiles(root string) ([]string, error) {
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

func syncGuides(root string, out io.Writer) error {
	skillPaths, err := discoverSkillFiles(root)
	if err != nil {
		return err
	}
	var errs []string
	for _, skillPath := range skillPaths {
		relSkill := relPOSIX(root, skillPath)
		rawText, rerr := contextbudget.ReadContextInput(skillPath)
		if rerr != nil {
			errs = append(errs, relSkill+": "+rerr.Error())
			continue
		}
		if !strings.Contains(rawText, skillGuideStart) && !strings.Contains(rawText, skillGuideEnd) {
			continue
		}
		if hasBadGuideMarkers(rawText) {
			errs = append(errs, fmt.Sprintf("%s: malformed or inverted %s / %s markers", relSkill, skillGuideStart, skillGuideEnd))
			continue
		}
		dir := filepath.Dir(skillPath)
		guidePaths, gerr := listSkillGuides(dir)
		if gerr != nil {
			errs = append(errs, relSkill+": "+gerr.Error())
			continue
		}
		entries := make([]guideEntry, 0, len(guidePaths))
		var metaErrs []string
		for _, gp := range guidePaths {
			relGuide := relPOSIX(root, gp)
			data, derr := fsx.ReadRootFile(filepath.Dir(gp), filepath.Base(gp))
			if derr != nil {
				metaErrs = append(metaErrs, fmt.Sprintf("%s: %v", relGuide, derr))
				continue
			}
			name, desc, perr := parseGuideFrontmatter(string(data), relGuide)
			if perr != nil {
				metaErrs = append(metaErrs, perr.Error())
				continue
			}
			entries = append(entries, guideEntry{path: gp, name: name, description: desc})
		}
		if len(metaErrs) > 0 {
			errs = append(errs, metaErrs...)
			continue
		}
		wantBlock := renderSkillGuideIndex(dir, entries)
		updated, changed := replaceSkillGuideBlock(rawText, wantBlock)
		if !changed {
			continue
		}
		info, serr := os.Stat(skillPath)
		if serr != nil {
			return fmt.Errorf("stat %s: %w", relSkill, serr)
		}
		if werr := fsx.WriteAtomicFile(skillPath, []byte(updated), info.Mode().Perm()); werr != nil {
			return fmt.Errorf("write %s: %w", relSkill, werr)
		}
		_, _ = fmt.Fprintf(out, "updated %s\n", relSkill)
	}
	if len(errs) > 0 {
		slices.Sort(errs)
		return fmt.Errorf("guide sync failed:\n%s", strings.Join(errs, "\n"))
	}
	return nil
}
