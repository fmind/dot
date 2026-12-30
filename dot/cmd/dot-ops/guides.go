package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/contextbudget"
	"github.com/fmind/dot/dot/internal/fsx"
)

func relPOSIX(base, p string) string {
	rel, err := filepath.Rel(base, p)
	if err != nil {
		return filepath.ToSlash(p)
	}
	return filepath.ToSlash(rel)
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
		if !strings.Contains(rawText, contextbudget.GuideStartMarker) && !strings.Contains(rawText, contextbudget.GuideEndMarker) {
			continue
		}
		if contextbudget.HasBadGuideMarkers(rawText) {
			errs = append(errs, fmt.Sprintf("%s: malformed or inverted %s / %s markers", relSkill, contextbudget.GuideStartMarker, contextbudget.GuideEndMarker))
			continue
		}
		dir := filepath.Dir(skillPath)
		guidePaths, gerr := contextbudget.ListSkillGuides(dir)
		if gerr != nil {
			errs = append(errs, relSkill+": "+gerr.Error())
			continue
		}
		entries := make([]contextbudget.GuideEntry, 0, len(guidePaths))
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
			entries = append(entries, contextbudget.GuideEntry{Path: gp, Name: name, Description: desc})
		}
		if len(metaErrs) > 0 {
			errs = append(errs, metaErrs...)
			continue
		}
		wantBlock := contextbudget.RenderGuideIndex(dir, entries)
		updated, changed := contextbudget.ReplaceGuideBlock(rawText, wantBlock)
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
