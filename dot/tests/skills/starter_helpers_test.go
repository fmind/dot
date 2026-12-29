package skills_test

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/fmind/dot/dot/internal/testkit"
)

var starters = map[string]string{
	"python":    "skills/python/references/foundation/templates/mise.toml",
	"go":        "skills/go/references/foundation/templates/mise.toml",
	"terraform": "skills/infra/references/opentofu/templates/mise.toml",
	"docs":      "skills/docs/references/site/templates/mise.toml",
}

var lefthookStarters = map[string]string{
	"python":    "skills/python/references/foundation/templates/lefthook.yml",
	"go":        "skills/go/references/foundation/templates/lefthook.yml",
	"terraform": "skills/infra/references/opentofu/templates/lefthook.yml",
	"docs":      "skills/docs/references/site/templates/lefthook.yml",
}

var starterNames = []string{"docs", "go", "python", "terraform"}

func mustJSON(tb testing.TB, v any) string {
	tb.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		tb.Fatal(err)
	}
	return string(b)
}

func readTOMLMap(tb testing.TB, path string) map[string]any {
	tb.Helper()
	return testkit.ReadTOMLMap(tb, path)
}

func readYAMLMap(tb testing.TB, path string) map[string]any {
	tb.Helper()
	return testkit.ReadYAMLMap(tb, path)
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

func copyFile(tb testing.TB, src, dst string) {
	tb.Helper()
	testkit.CopyFile(tb, src, dst)
}

func parseTOMLTopLevelKeys(tb testing.TB, path, table string) []string {
	tb.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		tb.Fatalf("read %s: %v", path, err)
	}
	target := "[" + table + "]"
	headerRe := regexp.MustCompile(`^\[` + regexp.QuoteMeta(table) + `\.(?:"([^"]+)"|'([^']+)'|([A-Za-z0-9_.:-]+))\]$`)
	var keys []string
	seen := make(map[string]bool)
	inTable := false
	for raw := range strings.SplitSeq(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if line == target {
			inTable = true
			continue
		}
		if strings.HasPrefix(line, "[") {
			inTable = false
			if m := headerRe.FindStringSubmatch(line); m != nil {
				for _, g := range m[1:] {
					if g != "" && !seen[g] {
						seen[g] = true
						keys = append(keys, g)
						break
					}
				}
			}
			continue
		}
		if inTable {
			k, _, ok := strings.Cut(line, "=")
			if ok {
				name := strings.Trim(strings.TrimSpace(k), `"'`)
				if !seen[name] {
					seen[name] = true
					keys = append(keys, name)
				}
			}
		}
	}
	return keys
}

func materializeStarter(tb testing.TB, root, starter, prefix string) []string {
	tb.Helper()
	rel, ok := starters[starter]
	if !ok {
		rel = starter
	}
	cfg := readTOMLMap(tb, filepath.Join(testkit.RepoRoot(tb), rel))
	subset := map[string]any{
		"settings": map[string]any{
			"task": map[string]any{"run_auto_install": false},
		},
	}
	if vars, ok := cfg["vars"]; ok {
		subset["vars"] = vars
	}
	tasksOut := make(map[string]any)
	srcTasks, _ := cfg["tasks"].(map[string]any)
	for name, task := range srcTasks {
		if strings.HasPrefix(name, prefix) {
			tasksOut[name] = task
		}
	}
	subset["tasks"] = tasksOut
	encoded, err := toml.Marshal(subset)
	if err != nil {
		tb.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "mise.toml"), encoded, 0o600); err != nil {
		tb.Fatal(err)
	}
	mise := testkit.RequireNativeBinary(tb, "mise")
	py := testkit.RequireNativeBinary(tb, "python3")
	pathVal := strings.Join([]string{filepath.Dir(mise), filepath.Dir(py), "/usr/bin:/bin"}, string(os.PathListSeparator))
	return []string{
		"PATH=" + pathVal,
		"HOME=" + root,
		"MISE_CONFIG_DIR=" + filepath.Join(root, "config"),
		"MISE_STATE_DIR=" + filepath.Join(root, "mise-state"),
		"MISE_TRUSTED_CONFIG_PATHS=" + root,
	}
}

func routeUVToRuff(tb testing.TB, root string, env []string) []string {
	tb.Helper()
	ruff := testkit.RequireNativeBinary(tb, "ruff")
	py := testkit.RequireNativeBinary(tb, "python3")
	binDir := filepath.Join(root, "bin")
	shim := fmt.Sprintf("#!%s\nimport os, sys\nos.execv(os.environ['RUFF_BIN'], [os.environ['RUFF_BIN'], *sys.argv[sys.argv.index('ruff') + 1:]])\n", py)
	testkit.WriteExecutable(tb, filepath.Join(binDir, "uv"), shim, 0o755)
	return testkit.EnvWith(testkit.PrependPath(env, binDir), "RUFF_BIN="+ruff)
}

func runStarterCmd(tb testing.TB, root string, env []string, name string, args ...string) testkit.Result {
	tb.Helper()
	return testkit.Run(tb, testkit.RunOpts{Dir: root, Env: env, Timeout: 120 * time.Second}, name, args...)
}

var (
	goEnvOnce     sync.Once
	cachedGoMod   string
	cachedGoBuild string
)

func goToolCacheEnv(tb testing.TB, cacheRoot string) []string {
	tb.Helper()
	gciCache := sharedGciCache
	if gciCache == "" {
		gciCache = filepath.Join(cacheRoot, "golangci-lint-cache")
		if err := os.MkdirAll(gciCache, 0o755); err != nil {
			tb.Fatal(err)
		}
	}
	goEnvOnce.Do(func() {
		goBin := testkit.RequireNativeBinary(tb, "go")
		realEnv := testkit.RealHomeEnv(tb)
		cachedGoMod = os.Getenv("GOMODCACHE")
		if cachedGoMod == "" {
			res := testkit.Run(tb, testkit.RunOpts{Env: realEnv}, goBin, "env", "GOMODCACHE")
			cachedGoMod = strings.TrimSpace(res.Stdout)
		}
		cachedGoBuild = os.Getenv("GOCACHE")
		if cachedGoBuild == "" {
			res := testkit.Run(tb, testkit.RunOpts{Env: realEnv}, goBin, "env", "GOCACHE")
			cachedGoBuild = strings.TrimSpace(res.Stdout)
		}
	})
	return []string{
		"GOLANGCI_LINT_CACHE=" + gciCache,
		"GOMODCACHE=" + cachedGoMod,
		"GOCACHE=" + cachedGoBuild,
	}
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

func shellSingleQuote(s string) string { return testkit.ShellSingleQuote(s) }

func splitLines(s string) []string { return testkit.SplitLines(s) }

func containsStringSlice(haystack []any, target string) bool {
	return slices.ContainsFunc(haystack, func(v any) bool {
		s, ok := v.(string)
		return ok && s == target
	})
}

func anyStringSlicePrefix(haystack []any, prefix string) bool {
	return slices.ContainsFunc(haystack, func(v any) bool {
		s, ok := v.(string)
		return ok && strings.HasPrefix(s, prefix)
	})
}

var starterDotCmdRe = regexp.MustCompile(`(?:^|[;&|]\s*)dot(?:\s|$)`)

func starterTaskRunCommands(entry map[string]any) []string {
	switch v := entry["run"].(type) {
	case string:
		return []string{v}
	case []any:
		var out []string
		for _, item := range v {
			switch elem := item.(type) {
			case string:
				out = append(out, elem)
			case map[string]any:
				if par, ok := elem["parallel"].([]any); ok {
					for _, p := range par {
						if s, ok := p.(string); ok {
							out = append(out, s)
						}
					}
				}
			}
		}
		return out
	default:
		return nil
	}
}

func starterCommandInvokesDot(cmd string) bool {
	return starterDotCmdRe.MatchString(strings.TrimSpace(cmd))
}
