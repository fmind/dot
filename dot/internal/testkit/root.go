// Package testkit provides isolated test binaries, fake runners, temp environments, and repo-root helpers.
package testkit

import (
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"go.yaml.in/yaml/v4"

	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/repoops"
)

var (
	repoRootOnce sync.Once
	repoRootVal  string
	errRepoRoot  error
)

// RepoRoot returns the repository root directory, cached across the test binary.
func RepoRoot(tb testing.TB) string {
	tb.Helper()
	repoRootOnce.Do(func() {
		repoRootVal, errRepoRoot = repoops.FindRepoRoot()
	})
	if errRepoRoot != nil {
		tb.Fatalf("FindRepoRoot: %v", errRepoRoot)
	}
	return repoRootVal
}

func isWorkflowYAMLFile(root, rel string) bool {
	data, err := fsx.ReadRootFile(root, rel)
	if err != nil {
		return false
	}
	var doc map[string]any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return false
	}
	_, hasJobs := doc["jobs"]
	_, hasOn := doc["on"]
	return hasJobs && hasOn
}

// WorkflowPaths returns repository workflows and discovered skill workflow templates.
func WorkflowPaths(tb testing.TB) []string {
	tb.Helper()
	root := RepoRoot(tb)

	var out []string
	repoWorkflows, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil {
		tb.Fatalf("glob .github/workflows: %v", err)
	}
	slices.Sort(repoWorkflows)
	out = append(out, repoWorkflows...)

	var skillWorkflows []string
	err = filepath.WalkDir(filepath.Join(root, "skills"), func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return walkErr
		}
		ext := filepath.Ext(path)
		if ext != ".yml" && ext != ".yaml" {
			return nil
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			return rerr
		}
		if slices.Contains(strings.Split(filepath.ToSlash(rel), "/"), "templates") && isWorkflowYAMLFile(root, rel) {
			skillWorkflows = append(skillWorkflows, path)
		}
		return nil
	})
	if err != nil {
		tb.Fatalf("discover skill workflow templates: %v", err)
	}
	slices.Sort(skillWorkflows)
	return append(out, skillWorkflows...)
}
