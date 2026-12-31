package skills_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.yaml.in/yaml/v4"

	"github.com/fmind/dot/dot/internal/testkit"
)

const (
	repoCoreMiseTemplate      = "skills/mise/templates/repo-core.toml"
	canonicalLefthookTemplate = "skills/git-delivery/templates/lefthook.yml"
)

func writeStructureOnlyArbitreConfig(tb testing.TB, root, dst string) string {
	tb.Helper()
	raw, err := os.ReadFile(filepath.Join(root, "skills/github/templates/arbitre.yaml"))
	if err != nil {
		tb.Fatalf("read skills/github/templates/arbitre.yaml: %v", err)
	}
	var cfg map[string]any
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		tb.Fatalf("parse skills/github/templates/arbitre.yaml: %v", err)
	}
	rules, _ := cfg["rules"].(map[string]any)
	if rules == nil {
		rules = make(map[string]any)
		cfg["rules"] = rules
	}
	// Skill workflow templates intentionally use major tags (@vN) and are pinned during repo bootstrap.
	rules["unpinned-uses"] = "off"
	encoded, err := yaml.Marshal(cfg)
	if err != nil {
		tb.Fatalf("encode temp arbitre config: %v", err)
	}
	if err := os.WriteFile(dst, encoded, 0o600); err != nil {
		tb.Fatalf("write temp arbitre config: %v", err)
	}
	return dst
}

func writeFile(tb testing.TB, root, rel, content string) string {
	tb.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		tb.Fatalf("mkdir %s: %v", filepath.Dir(p), err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		tb.Fatalf("write %s: %v", p, err)
	}
	return p
}

func runStarterCmd(tb testing.TB, root string, env []string, name string, args ...string) testkit.Result {
	tb.Helper()
	return testkit.Run(tb, testkit.RunOpts{Dir: root, Env: env, Timeout: 120 * time.Second}, name, args...)
}
