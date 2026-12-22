//go:build starter

package skills_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fmind/dot/dot/internal/testkit"
)

var defaultPlaceholders = []string{
	"owner",
	"slug",
	"package",
	"import_path",
	"description",
	"holder",
	"year",
	"python_major_minor",
}

func renderTemplate(tb testing.TB, rel string, replacements map[string]string) string {
	tb.Helper()
	data, err := os.ReadFile(filepath.Join(testkit.RepoRoot(tb), rel))
	if err != nil {
		tb.Fatalf("read template %s: %v", rel, err)
	}
	content := string(data)
	for k, v := range replacements {
		content = strings.ReplaceAll(content, k, v)
	}
	re := regexp.MustCompile(`<(` + strings.Join(slices.Clone(defaultPlaceholders), "|") + `)>`)
	if matches := re.FindAllString(content, -1); len(matches) > 0 {
		tb.Fatalf("%s retains placeholders: %v", rel, matches)
	}
	return content
}

func miseTaskCommand(tb testing.TB, project, taskName string) (cmd, extraEnv []string) {
	tb.Helper()
	cfg := readTOMLMap(tb, filepath.Join(project, "mise.toml"))
	tasks, _ := cfg["tasks"].(map[string]any)
	task, _ := tasks[taskName].(map[string]any)
	raw, ok := task["run"].(string)
	if !ok {
		tb.Fatalf("task %q run is not a string: %#v", taskName, task["run"])
	}
	vars, _ := cfg["vars"].(map[string]any)
	for k, v := range vars {
		raw = strings.ReplaceAll(raw, "{{vars."+k+"}}", toStr(v))
	}
	envMap, _ := task["env"].(map[string]any)
	extraEnv = make([]string, 0, len(envMap))
	for k, v := range envMap {
		extraEnv = append(extraEnv, k+"="+toStr(v))
	}
	return splitShellFields(raw), extraEnv
}

func toStr(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func splitShellFields(s string) []string {
	var out []string
	var cur strings.Builder
	var quote byte
	for i := range len(s) {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			} else {
				cur.WriteByte(c)
			}
		case c == '\'' || c == '"':
			quote = c
		case c == ' ' || c == '\t':
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteByte(c)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

func pythonStarterEnv(tb testing.TB, cacheRoot string) []string {
	tb.Helper()
	uvCache := os.Getenv("UV_CACHE_DIR")
	if uvCache == "" {
		uvCache = filepath.Join(cacheRoot, "uv-cache")
	}
	dprintCache := filepath.Join(cacheRoot, "dprint-cache")
	for _, d := range []string{uvCache, dprintCache} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			tb.Fatal(err)
		}
	}
	py := testkit.RequireNativeBinary(tb, "python3")
	env := testkit.EnvWithout(testkit.RealHomeEnv(tb),
		"UV_PROJECT", "UV_LOCKED", "UV_FROZEN", "VIRTUAL_ENV", "COVERAGE_FILE", "FORCE_COLOR", "PYTHON_COLORS",
	)
	return testkit.EnvWith(env,
		"CI=1",
		"NO_COLOR=1",
		"UV_NO_PROGRESS=1",
		"UV_PYTHON="+py,
		"UV_PYTHON_DOWNLOADS=never",
		"UV_CACHE_DIR="+uvCache,
		"DPRINT_CACHE_DIR="+dprintCache,
	)
}

func goStarterEnv(tb testing.TB, cacheRoot string) []string {
	tb.Helper()
	dprintCache := filepath.Join(cacheRoot, "dprint-cache")
	if err := os.MkdirAll(dprintCache, 0o755); err != nil {
		tb.Fatal(err)
	}
	env := testkit.EnvWith(testkit.RealHomeEnv(tb),
		"CI=1",
		"NO_COLOR=1",
		"TZ=UTC",
		"DPRINT_CACHE_DIR="+dprintCache,
	)
	return testkit.EnvWith(env, goToolCacheEnv(tb, cacheRoot)...)
}

func runStarterOK(tb testing.TB, root string, env, extraEnv []string, wantCode int, name string, args ...string) string {
	tb.Helper()
	merged := env
	if len(extraEnv) > 0 {
		merged = testkit.EnvWith(env, extraEnv...)
	}
	res := testkit.Run(tb, testkit.RunOpts{Dir: root, Env: merged, Timeout: 600 * time.Second}, name, args...)
	if res.ExitCode != wantCode {
		tb.Fatalf("%s %v exit %d (want %d):\nstdout:\n%s\nstderr:\n%s", name, args, res.ExitCode, wantCode, res.Stdout, res.Stderr)
	}
	return res.Stdout
}
