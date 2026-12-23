package configsync

import (
	"errors"
	"os"
	"path/filepath"
	"slices"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
)

const (
	hostSkillLink   = ".gemini/config/skills"
	hostSkillTarget = "../../.agents/skills"
)

func planSymlink(specID, link, expected, displayLink, existsErr, foreignErr string) (Result, bool, error) {
	info, err := os.Lstat(link)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Result{
				Spec:   specID,
				Target: link,
				Status: "changed",
				Reason: "link -> " + expected,
				Diff:   "+ symlink " + displayLink + " -> " + expected + "\n",
			}, true, nil
		}
		return Result{}, false, err
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return Result{}, false, errs.New(errs.CodeRuntime, existsErr)
	}
	got, err := os.Readlink(link)
	if err != nil {
		return Result{}, false, err
	}
	if got != expected {
		return Result{}, false, errs.New(errs.CodeRuntime, foreignErr)
	}
	return Result{Spec: specID, Target: link, Status: "ok"}, false, nil
}

type pendingLink struct {
	link           string
	target         string
	privateParents bool
}

func syncSkillLinks(source, home string, write bool) ([]Result, error) {
	skillsRoot := filepath.Join(source, "skills")
	catalog := filepath.Join(home, ".agents", "skills")
	if err := fsx.RejectSymlinkPath(filepath.Dir(catalog), home, "skills catalog"); err != nil {
		return nil, err
	}
	catalogInfo, err := os.Lstat(catalog)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	catalogExists := err == nil
	if catalogExists && (catalogInfo.Mode()&os.ModeSymlink != 0 || !catalogInfo.IsDir()) {
		return nil, errs.New(errs.CodeRuntime, "global skills catalog must be a real directory; resolve its owner before applying")
	}
	skillNames, activeNames, err := discoverActiveSkills(skillsRoot)
	if err != nil {
		return nil, err
	}

	var results []Result
	var pending []pendingLink
	for _, name := range skillNames {
		expected := filepath.Join(skillsRoot, name)
		link := filepath.Join(catalog, name)
		res, create, err := planSymlink(
			"skills/"+name,
			link,
			expected,
			"~/.agents/skills/"+name,
			"skill "+name+" already exists; relocate the conflicting package before applying",
			"skill "+name+" belongs to another source; resolve the name collision before applying",
		)
		if err != nil {
			return nil, err
		}
		results = append(results, res)
		if create {
			pending = append(pending, pendingLink{link: link, target: expected})
		}
	}

	var removals []string
	if catalogExists {
		remResults, remPaths, err := planSkillRemovals(catalog, skillsRoot, activeNames)
		if err != nil {
			return nil, err
		}
		results = append(results, remResults...)
		removals = remPaths
	}

	hostLink := filepath.Join(home, hostSkillLink)
	if err := fsx.RejectSymlinkPath(filepath.Dir(hostLink), home, "host skills directory"); err != nil {
		return nil, err
	}
	hostRes, createHost, err := planSymlink(
		"skills/.gemini",
		hostLink,
		hostSkillTarget,
		"~/"+hostSkillLink,
		"~/"+hostSkillLink+" already exists; move its skills into ~/.agents/skills before applying",
		"~/"+hostSkillLink+" belongs to another source; resolve the collision before applying",
	)
	if err != nil {
		return nil, err
	}
	results = append(results, hostRes)
	if createHost {
		pending = append(pending, pendingLink{link: hostLink, target: hostSkillTarget, privateParents: true})
	}

	if write {
		if err := applySkillChanges(home, pending, removals); err != nil {
			return nil, err
		}
	}
	return results, nil
}

func discoverActiveSkills(skillsRoot string) ([]string, map[string]struct{}, error) {
	entries, err := os.ReadDir(skillsRoot)
	if err != nil {
		return nil, nil, err
	}
	activeNames := make(map[string]struct{})
	var skillNames []string
	for _, e := range entries {
		full := filepath.Join(skillsRoot, e.Name())
		if info, err := os.Stat(full); err == nil && info.IsDir() {
			if sm, err := os.Stat(filepath.Join(full, "SKILL.md")); err == nil && sm.Mode().IsRegular() {
				skillNames = append(skillNames, e.Name())
				activeNames[e.Name()] = struct{}{}
			}
		}
	}
	slices.Sort(skillNames)
	return skillNames, activeNames, nil
}

func planSkillRemovals(catalog, skillsRoot string, activeNames map[string]struct{}) ([]Result, []string, error) {
	catEntries, err := os.ReadDir(catalog)
	if err != nil {
		return nil, nil, err
	}
	var results []Result
	var removals []string
	for _, e := range catEntries {
		name := e.Name()
		if _, active := activeNames[name]; active {
			continue
		}
		full := filepath.Join(catalog, name)
		info, err := os.Lstat(full)
		if err != nil || info.Mode()&os.ModeSymlink == 0 {
			continue
		}
		target, err := os.Readlink(full)
		if err != nil || target != filepath.Join(skillsRoot, name) {
			continue
		}
		if _, err := os.Stat(target); errors.Is(err, os.ErrNotExist) {
			results = append(results, Result{
				Spec:   "skills/" + name,
				Target: full,
				Status: "changed",
				Reason: "removed retired link",
				Diff:   "- symlink ~/.agents/skills/" + name + " -> " + target + "\n",
			})
			removals = append(removals, full)
		}
	}
	return results, removals, nil
}

func applySkillChanges(home string, pending []pendingLink, removals []string) error {
	for _, p := range pending {
		if p.privateParents {
			if err := ensurePrivateParents(filepath.Dir(p.link), home); err != nil {
				return err
			}
		} else if err := os.MkdirAll(filepath.Dir(p.link), 0o755); err != nil { //nolint:gosec // G301: skills catalog dir
			return err
		}
		if err := os.Symlink(p.target, p.link); err != nil {
			return err
		}
	}
	for _, rem := range removals {
		if err := os.Remove(rem); err != nil {
			return err
		}
	}
	return nil
}
