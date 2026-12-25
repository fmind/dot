// Package testkit provides isolated test binaries, fake runners, temp environments, and repo-root helpers.
package testkit

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/fmind/dot/dot/internal/fsx"
)

var (
	repoRootOnce sync.Once
	repoRootVal  string
	errRepoRoot  error
)

func isRegularFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
}

func findRepoRoot() (string, error) {
	cur, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if isRegularFile(filepath.Join(cur, "mise.toml")) && isRegularFile(filepath.Join(cur, "dot", "go.mod")) {
			return cur, nil
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", errors.New("could not locate repository root (missing mise.toml and dot/go.mod)")
		}
		cur = parent
	}
}

// RepoRoot returns the repository root directory, cached across the test binary.
func RepoRoot(tb testing.TB) string {
	tb.Helper()
	repoRootOnce.Do(func() {
		repoRootVal, errRepoRoot = findRepoRoot()
	})
	if errRepoRoot != nil {
		tb.Fatalf("findRepoRoot: %v", errRepoRoot)
	}
	return repoRootVal
}

type miseRootConfig struct {
	MinVersion string `toml:"min_version"`
	Vars       struct {
		WorkflowTemplates string `toml:"workflow_templates"`
	} `toml:"vars"`
}

func readMiseRootConfig(tb testing.TB) miseRootConfig {
	tb.Helper()
	data, err := fsx.ReadRootFile(RepoRoot(tb), "mise.toml")
	if err != nil {
		tb.Fatalf("read mise.toml: %v", err)
	}
	var cfg miseRootConfig
	if err := toml.Unmarshal(data, &cfg); err != nil {
		tb.Fatalf("parse mise.toml: %v", err)
	}
	return cfg
}

// CanonicalMiseVersion returns the pinned min_version from root mise.toml.
func CanonicalMiseVersion(tb testing.TB) string {
	tb.Helper()
	version := readMiseRootConfig(tb).MinVersion
	if version == "" {
		tb.Fatal("mise.toml missing min_version")
	}
	return version
}

// WorkflowPaths returns repository workflows and shipped workflow templates derived from mise.toml.
func WorkflowPaths(tb testing.TB) []string {
	tb.Helper()
	root := RepoRoot(tb)
	cfg := readMiseRootConfig(tb)

	var out []string
	repoWorkflows, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil {
		tb.Fatalf("glob .github/workflows: %v", err)
	}
	slices.Sort(repoWorkflows)
	out = append(out, repoWorkflows...)

	for pattern := range strings.FieldsSeq(cfg.Vars.WorkflowTemplates) {
		matches, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil {
			tb.Fatalf("glob workflow template %q: %v", pattern, err)
		}
		slices.Sort(matches)
		out = append(out, matches...)
	}
	return out
}
