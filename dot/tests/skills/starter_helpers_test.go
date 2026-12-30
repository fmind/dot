package skills_test

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v4"

	"github.com/fmind/dot/dot/internal/testkit"
)

const (
	repoCoreMiseTemplate      = "skills/mise/templates/repo-core.toml"
	leanGoMiseTemplate        = "skills/go/templates/mise-lean.toml"
	canonicalLefthookTemplate = "skills/git-delivery/templates/lefthook.yml"
	lefthookGuidePath         = "skills/git-delivery/references/lefthook.md"
)

var starters = map[string]string{
	"python":    "skills/python/templates/mise.toml",
	"go":        "skills/go/templates/mise.toml",
	"terraform": "skills/infra/templates/opentofu/mise.toml",
	"docs":      "skills/docs/templates/site/mise.toml",
}

var starterNames = []string{"docs", "go", "python", "terraform"}

func normalizeRunSlice(v any) []any {
	switch r := v.(type) {
	case []any:
		return slices.Clone(r)
	case string:
		return []any{r}
	case nil:
		return nil
	default:
		return []any{r}
	}
}

func composeStarterMise(tb testing.TB, root, starter string) map[string]any {
	tb.Helper()
	return testkit.ReadTOMLMap(tb, filepath.Join(root, starters[starter]))
}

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

func materializeStarter(tb testing.TB, root, starter, prefix string) []string {
	tb.Helper()
	var cfg map[string]any
	if _, ok := starters[starter]; ok {
		cfg = composeStarterMise(tb, testkit.RepoRoot(tb), starter)
	} else {
		cfg = testkit.ReadTOMLMap(tb, filepath.Join(testkit.RepoRoot(tb), starter))
	}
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
	pathVal := filepath.Dir(mise) + string(os.PathListSeparator) + "/usr/bin:/bin"
	return []string{
		"PATH=" + pathVal,
		"HOME=" + root,
		"MISE_CONFIG_DIR=" + filepath.Join(root, "config"),
		"MISE_STATE_DIR=" + filepath.Join(root, "mise-state"),
		"MISE_TRUSTED_CONFIG_PATHS=" + root,
	}
}

func stubUVToRuff(_ string, args []string) int {
	idx := slices.Index(args, "ruff")
	if idx < 0 {
		_, _ = fmt.Fprintf(os.Stderr, "uv-to-ruff stub: missing ruff arg in %v\n", args)
		return 2
	}
	ruff := os.Getenv("RUFF_BIN")
	if err := syscall.Exec(ruff, append([]string{ruff}, args[idx+1:]...), os.Environ()); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 127
	}
	return 0
}

func routeUVToRuff(tb testing.TB, root string, env []string) []string {
	tb.Helper()
	ruff := testkit.RequireNativeBinary(tb, "ruff")
	binDir := filepath.Join(root, "bin")
	testkit.WriteStub(tb, filepath.Join(binDir, "uv"), "uv-to-ruff")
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
	errGoEnv      error
)

func queryGoEnvVar(goBin string, env []string, key string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, goBin, "env", key)
	cmd.Env = env
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("go env %s: %w", key, err)
	}
	return strings.TrimSpace(string(out)), nil
}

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
		goBin, err := exec.LookPath("go")
		if err != nil {
			errGoEnv = err
			return
		}
		realEnv := testkit.RealHomeEnv(tb)
		cachedGoMod = os.Getenv("GOMODCACHE")
		if cachedGoMod == "" {
			cachedGoMod, errGoEnv = queryGoEnvVar(goBin, realEnv, "GOMODCACHE")
			if errGoEnv != nil {
				return
			}
		}
		cachedGoBuild = os.Getenv("GOCACHE")
		if cachedGoBuild == "" {
			cachedGoBuild, errGoEnv = queryGoEnvVar(goBin, realEnv, "GOCACHE")
		}
	})
	if errGoEnv != nil {
		tb.Fatal(errGoEnv)
	}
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

func starterCommandInvokesDot(cmd string) bool {
	return starterDotCmdRe.MatchString(strings.TrimSpace(cmd))
}

func mustJSON(tb testing.TB, v any) string {
	tb.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		tb.Fatal(err)
	}
	return string(b)
}
