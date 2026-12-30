package skills_test

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v4"

	"github.com/fmind/dot/dot/internal/testkit"
)

const (
	repoCoreMiseTemplate      = "skills/mise/templates/repo-core.toml"
	canonicalLefthookTemplate = "skills/git-delivery/templates/lefthook.yml"
	lefthookGuidePath         = "skills/git-delivery/references/lefthook.md"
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

func parseLefthookDeltaJobs(tb testing.TB, root string) []any {
	tb.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(lefthookGuidePath)))
	if err != nil {
		tb.Fatalf("read %s: %v", lefthookGuidePath, err)
	}
	var out []any
	inYAML := false
	var buf strings.Builder
	for line := range strings.SplitSeq(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if !inYAML {
			if trimmed == "```yaml" {
				inYAML = true
				buf.Reset()
			}
			continue
		}
		if trimmed == "```" {
			inYAML = false
			var jobs []any
			if yerr := yaml.Unmarshal([]byte(buf.String()), &jobs); yerr != nil {
				tb.Fatalf("parse YAML delta block in %s: %v\n%s", lefthookGuidePath, yerr, buf.String())
			}
			out = append(out, jobs...)
			continue
		}
		buf.WriteString(line)
		buf.WriteByte('\n')
	}
	if len(out) == 0 {
		tb.Fatalf("no YAML delta job blocks found in %s", lefthookGuidePath)
	}
	return out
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

func shortTaskAliases(cfg map[string]any) map[string]any {
	found := make(map[string]any)
	tasks, _ := cfg["tasks"].(map[string]any)
	for name, raw := range tasks {
		task, _ := raw.(map[string]any)
		alias, ok := task["alias"]
		if !ok {
			continue
		}
		switch v := alias.(type) {
		case string:
			if len(v) <= 2 {
				found[name] = v
			}
		case []any:
			var short []string
			for _, item := range v {
				if s, ok := item.(string); ok && len(s) <= 2 {
					short = append(short, s)
				}
			}
			if len(short) > 0 {
				found[name] = short
			}
		}
	}
	return found
}

func mustJSON(tb testing.TB, v any) string {
	tb.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		tb.Fatal(err)
	}
	return string(b)
}
