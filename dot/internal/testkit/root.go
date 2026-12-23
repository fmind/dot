package testkit

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/fmind/dot/dot/internal/tasks"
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
		repoRootVal, errRepoRoot = tasks.FindRoot()
	})
	if errRepoRoot != nil {
		tb.Fatalf("tasks.FindRoot: %v", errRepoRoot)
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
	path := filepath.Join(RepoRoot(tb), "mise.toml")
	data, err := os.ReadFile(path) //nolint:gosec // G304: reads repository root mise.toml in test harness.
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
