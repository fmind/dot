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
	"github.com/fmind/dot/dot/internal/repoops"
)

func relPOSIX(base, p string) string {
	rel, err := filepath.Rel(base, p)
	if err != nil {
		return filepath.ToSlash(p)
	}
	return filepath.ToSlash(rel)
}

func syncGuides(root string, out io.Writer) error {
	skillPaths, err := repoops.DiscoverSkillFiles(root)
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
		if !strings.Contains(rawText, repoops.GuideStartMarker) && !strings.Contains(rawText, repoops.GuideEndMarker) {
			continue
		}
		if repoops.HasBadGuideMarkers(rawText) {
			errs = append(errs, fmt.Sprintf("%s: malformed or inverted %s / %s markers", relSkill, repoops.GuideStartMarker, repoops.GuideEndMarker))
			continue
		}
		dir := filepath.Dir(skillPath)
		guidePaths, gerr := repoops.ListSkillGuides(dir)
		if gerr != nil {
			errs = append(errs, relSkill+": "+gerr.Error())
			continue
		}
		entries := make([]repoops.GuideEntry, 0, len(guidePaths))
		var metaErrs []string
		for _, gp := range guidePaths {
			relGuide := relPOSIX(root, gp)
			data, derr := fsx.ReadRootFile(filepath.Dir(gp), filepath.Base(gp))
			if derr != nil {
				metaErrs = append(metaErrs, fmt.Sprintf("%s: %v", relGuide, derr))
				continue
			}
			fm, _, perr := repoops.ParseFrontmatterFields(string(data), relGuide)
			if perr != nil {
				metaErrs = append(metaErrs, perr.Error())
				continue
			}
			if !fm.NameOK || !fm.DescOK {
				metaErrs = append(metaErrs, relGuide+": guide frontmatter requires non-empty name and description")
				continue
			}
			entries = append(entries, repoops.GuideEntry{Path: gp, Name: fm.Name, Description: fm.Description})
		}
		if len(metaErrs) > 0 {
			errs = append(errs, metaErrs...)
			continue
		}
		wantBlock := repoops.RenderGuideIndex(dir, entries)
		updated, changed := repoops.ReplaceGuideBlock(rawText, wantBlock)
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
