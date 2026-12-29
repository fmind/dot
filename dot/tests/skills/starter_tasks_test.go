package skills_test

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/pelletier/go-toml/v2"

	"github.com/fmind/dot/dot/internal/testkit"
)

func TestStarterTaskGraphValidates(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	mise := testkit.RequireNativeBinary(t, "mise")
	for _, starter := range starterNames {
		t.Run(starter, func(t *testing.T) {
			t.Parallel()
			starterPath := filepath.Join(root, starters[starter])
			cfg := readTOMLMap(t, starterPath)
			tasks, _ := cfg["tasks"].(map[string]any)
			chk, _ := tasks["check"].(map[string]any)
			runs, _ := chk["run"].([]any)
			for _, req := range []string{"mise lock --check", "mise tasks validate", "lefthook validate", "arbitre", "betterleaks config check --config .betterleaks.toml"} {
				if !containsStringSlice(runs, req) {
					t.Fatalf("%s missing check command %q", starter, req)
				}
			}
			if !anyStringSlicePrefix(runs, "betterleaks fs .") {
				t.Fatalf("%s missing betterleaks fs .", starter)
			}
			toolsKeys := parseTOMLTopLevelKeys(t, starterPath, "tools")
			if !slices.IsSorted(toolsKeys) {
				t.Fatalf("%s [tools] not sorted: %v", starter, toolsKeys)
			}
			tasksKeys := parseTOMLTopLevelKeys(t, starterPath, "tasks")
			if !slices.IsSorted(tasksKeys) {
				t.Fatalf("%s [tasks] not sorted: %v", starter, tasksKeys)
			}
			if aliases := shortTaskAliases(cfg); len(aliases) > 0 {
				t.Fatalf("%s has short aliases: %v", starter, aliases)
			}
			toolsMap, _ := cfg["tools"].(map[string]any)
			if _, ok := toolsMap["lychee"]; !ok {
				t.Fatalf("%s missing lychee tool", starter)
			}
			if !containsStringSlice(runs, "lychee --offline --include-fragments --no-progress --extensions md .") {
				t.Fatalf("%s missing offline lychee check: %v", starter, runs)
			}
			if starter == "docs" {
				if !containsStringSlice(runs, "typos") {
					t.Fatalf("docs missing typos: %v", runs)
				}
				if _, ok := toolsMap["python"]; !ok {
					t.Fatal("docs starter missing python tool")
				}
			} else if containsStringSlice(runs, "typos") {
				t.Fatalf("%s should not run typos: %v", starter, runs)
			}
			if starter == "go" {
				envMap, _ := cfg["env"].(map[string]any)
				if envMap["GOTOOLCHAIN"] != "local" {
					t.Fatal("go starter must set GOTOOLCHAIN=local")
				}
				for _, req := range []string{"golangci-lint config verify", "go mod tidy -diff", "go mod verify"} {
					if !containsStringSlice(runs, req) {
						t.Fatalf("go starter missing check %q", req)
					}
				}
				installTask, _ := tasks["install"].(map[string]any)
				installRuns, _ := installTask["run"].([]any)
				if !containsStringSlice(installRuns, "go mod download") || containsStringSlice(installRuns, "go mod tidy") {
					t.Fatalf("go starter bad install task: %v", installTask["run"])
				}
				testTask, _ := tasks["test"].(map[string]any)
				if s, _ := testTask["run"].(string); !strings.Contains(s, "-shuffle=on") {
					t.Fatalf("go starter test missing -shuffle=on: %q", s)
				}
				buildTask, _ := tasks["build"].(map[string]any)
				if s, _ := buildTask["run"].(string); !strings.Contains(s, "-trimpath") {
					t.Fatalf("go starter build missing -trimpath: %q", s)
				}
				vulnTask, _ := tasks["vuln"].(map[string]any)
				if s, _ := vulnTask["run"].(string); strings.Contains(s, "@latest") {
					t.Fatalf("go starter vuln must not use @latest: %q", s)
				}
				if _, ok := tasks["caps"]; ok {
					t.Fatal("go starter must not include retired caps task")
				}
			}
			allTask, _ := tasks["all"].(map[string]any)
			allRuns, _ := allTask["run"].([]any)
			if starter == "docs" {
				if allTask["depends"] != nil || len(allRuns) != 2 {
					t.Fatalf("docs tasks.all must stay sequential without depends: %v", allTask)
				}
				r0, _ := allRuns[0].(map[string]any)
				r1, _ := allRuns[1].(map[string]any)
				if r0["task"] != "check" || r1["task"] != "build" {
					t.Fatalf("docs tasks.all run = %v, want [check build]", allRuns)
				}
			} else {
				if diff := cmp.Diff([]any{"check", "test"}, allTask["depends"]); diff != "" {
					t.Fatalf("%s tasks.all depends mismatch (-want +got):\n%s", starter, diff)
				}
				if len(allRuns) != 1 {
					t.Fatalf("%s tasks.all run len = %d, want 1: %v", starter, len(allRuns), allRuns)
				}
				r0, _ := allRuns[0].(map[string]any)
				if r0["task"] != "build" {
					t.Fatalf("%s tasks.all run = %v, want [build]", starter, allRuns)
				}
			}
			tmp := t.TempDir()
			copyFile(t, starterPath, filepath.Join(tmp, "mise.toml"))
			env := []string{
				"PATH=" + filepath.Dir(mise) + string(os.PathListSeparator) + "/usr/bin:/bin",
				"HOME=" + tmp,
				"MISE_CONFIG_DIR=" + filepath.Join(tmp, "config"),
				"MISE_STATE_DIR=" + filepath.Join(tmp, "mise-state"),
				"MISE_TRUSTED_CONFIG_PATHS=" + tmp,
			}
			if res := runStarterCmd(t, tmp, env, "mise", "tasks", "validate"); res.ExitCode != 0 {
				t.Fatalf("%s mise tasks validate failed: %s%s", starter, res.Stdout, res.Stderr)
			}
		})
	}
}

func TestRootMiseOmitsShortTaskAliases(t *testing.T) {
	t.Parallel()
	cfg := readTOMLMap(t, filepath.Join(testkit.RepoRoot(t), "mise.toml"))
	if aliases := shortTaskAliases(cfg); len(aliases) > 0 {
		t.Fatalf("mise.toml has short aliases: %v", aliases)
	}
}

func TestStarterTOMLTemplatesParseAfterSubstitution(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	repl := map[string]string{
		"<owner>":              "example",
		"<slug>":               "starter-app",
		"<package>":            "starter_app",
		"<description>":        "Starter project",
		"<holder>":             "Fixture Author",
		"<year>":               "2026",
		"<python_major_minor>": "3.15",
		"<audience>":           "engineers",
		"<achieve an outcome>": "ship cleanly",
		"<expected output>":    "0.1.0",
	}
	for _, rel := range []string{
		"skills/python/references/foundation/templates/pyproject.toml.template",
		"skills/docs/references/site/templates/zensical.toml",
	} {
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		for k, v := range repl {
			text = strings.ReplaceAll(text, k, v)
		}
		var parsed map[string]any
		if err := toml.Unmarshal([]byte(text), &parsed); err != nil || len(parsed) == 0 {
			t.Fatalf("%s failed to parse: %v", rel, err)
		}
	}
}

func TestGoGolangciTemplateVerifiesAndAllowsIdiomaticStructs(t *testing.T) {
	t.Parallel()
	testkit.AcquireHeavy(t)
	root := testkit.RepoRoot(t)
	tmp := t.TempDir()
	gci := testkit.RequireNativeBinary(t, "golangci-lint")
	goBin := testkit.RequireNativeBinary(t, "go")
	env := []string{
		"PATH=" + strings.Join([]string{filepath.Dir(gci), filepath.Dir(goBin), "/usr/bin:/bin"}, string(os.PathListSeparator)),
		"HOME=" + tmp,
	}
	env = testkit.EnvWith(env, goToolCacheEnv(t, tmp)...)

	writeFile(t, tmp, "go.mod", "module example.com/lintprobe\n\ngo 1.27\n")
	cfgBytes, err := os.ReadFile(filepath.Join(root, "skills/go/references/foundation/templates/golangci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(cfgBytes), "<import_path>") {
		t.Fatal("golangci.yml template must not contain <import_path>")
	}
	writeFile(t, tmp, ".golangci.yml", string(cfgBytes))
	writeFile(t, tmp, "probe.go", `// Package lintprobe exercises the Go linter template.
package lintprobe

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
)

// Config holds probe settings.
type Config struct {
	Enabled bool
	Port    int64
	Debug   bool
	Name    string
}

// Parse reads a numeric port into Config.
func Parse(ctx context.Context, logger *slog.Logger, s string) (Config, error) {
	var cfg Config
	if s == "" {
		return cfg, errors.New("empty")
	}
	err := errors.New("outer")
	if n, err := fmt.Sscanf(s, "%d", &cfg.Port); err != nil {
		logger.WarnContext(ctx, "parse failed", "count", n, "error", err)
		return cfg, fmt.Errorf("parse: %w", err)
	}
	_ = err
	cfg.Name = s
	return cfg, nil
}

// NewMux registers routes on an explicit ServeMux without hitting forbidigo.
func NewMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.Handle("GET /raw", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	return mux
}
`)
	writeFile(t, tmp, "internal/priv/priv.go", "package priv\n\nfunc Helper() {}\n")
	writeFile(t, tmp, "nolint.go", "package lintprobe\n\nimport \"os\"\n\n// ReadAllowed verifies audited nolint:gosec comments pass.\nfunc ReadAllowed(path string) ([]byte, error) {\n\t//nolint:gosec // G304: allowed\n\treturn os.ReadFile(path)\n}\n")
	if res := runStarterCmd(t, tmp, env, "golangci-lint", "config", "verify"); res.ExitCode != 0 {
		t.Fatalf("config verify failed: %s%s", res.Stdout, res.Stderr)
	}
	if res := runStarterCmd(t, tmp, env, "golangci-lint", "run", "./..."); res.ExitCode != 0 {
		t.Fatalf("golangci-lint positive run (including nolint:gosec) failed: %s%s", res.Stdout, res.Stderr)
	}

	writeFile(t, tmp, "undoc.go", "package lintprobe\n\nfunc Undoc() {}\n")
	writeFile(t, tmp, "bad.go", "package lintprobe\n\n// Bad triggers indent-error-flow.\nfunc Bad(s string) int {\n\tbadName := 1\n\tif s == \"\" {\n\t\treturn badName\n\t} else {\n\t\treturn 2\n\t}\n}\n")
	writeFile(t, tmp, "nosec.go", "package lintprobe\n\nimport \"os\"\n\n// ReadUnsafe verifies native #nosec comments are ignored.\nfunc ReadUnsafe(path string) ([]byte, error) {\n\t// #nosec G304 -- bypassed\n\treturn os.ReadFile(path)\n}\n")
	writeFile(t, tmp, "depprobe.go", "package lintprobe\n\nimport jsonv1 \"encoding/json\"\n\n// Raw exercises depguard on aliased legacy encoding/json imports.\ntype Raw = jsonv1.RawMessage\n")
	writeFile(t, tmp, "logprobe.go", "package lintprobe\n\nimport (\n\t\"io\"\n\t\"log\"\n)\n\n// LegacyLogger exercises depguard on legacy log imports.\nfunc LegacyLogger() *log.Logger {\n\treturn log.New(io.Discard, \"\", 0)\n}\n")
	writeFile(t, tmp, "forbidprobe.go", `package lintprobe

import (
	"net/http"
	"os"
	"path/filepath"
	"sort"
)

// Pair holds two comparable fields to exercise forbidigo instead of modernize slicessort.
type Pair struct {
	A int
	B int
}

// BadForbid exercises forbidigo rules for http.HandleFunc, filepath.Walk, and sort.Slice.
func BadForbid(dir string, xs []Pair) error {
	http.HandleFunc("/bad", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	sort.Slice(xs, func(i, j int) bool {
		return xs[i].A < xs[j].A || (xs[i].A == xs[j].A && xs[i].B < xs[j].B)
	})
	return filepath.Walk(dir, func(string, os.FileInfo, error) error {
		return nil
	})
}
`)
	writeFile(t, tmp, "sumprobe.go", `package lintprobe

// Event is a sealed variant interface checked by gochecksumtype.
//
//sumtype:decl
type Event interface{ isEvent() }

// StartEvent represents a start event.
type StartEvent struct{}

func (StartEvent) isEvent() {}

// StopEvent represents a stop event.
type StopEvent struct{}

func (StopEvent) isEvent() {}

// HandleEvent omits StopEvent to trigger gochecksumtype.
func HandleEvent(ev Event) int {
	switch ev.(type) {
	case StartEvent:
		return 1
	}
	return 0
}
`)
	negRes := runStarterCmd(t, tmp, env, "golangci-lint", "run", "./...")
	negOut := negRes.Stdout + negRes.Stderr
	if negRes.ExitCode == 0 {
		t.Fatalf("expected batched negative probes to fail:\n%s", negOut)
	}
	hasLine := func(out string, substrs ...string) bool {
		for line := range strings.SplitSeq(out, "\n") {
			matched := true
			for _, sub := range substrs {
				if !strings.Contains(line, sub) {
					matched = false
					break
				}
			}
			if matched {
				return true
			}
		}
		return false
	}
	for _, want := range [][]string{
		{"undoc.go:", "(revive)"},
		{"bad.go:", "(revive)"},
		{"nosec.go:", "(gosec)"},
		{"depprobe.go:", "(depguard)"},
		{"logprobe.go:", "(depguard)"},
		{"forbidprobe.go:", "(forbidigo)", "Avoid net/http globals"},
		{"forbidprobe.go:", "(forbidigo)", "filepath.WalkDir"},
		{"forbidprobe.go:", "(forbidigo)", "generic slices helpers"},
		{"sumprobe.go:", "(gochecksumtype)"},
	} {
		if !hasLine(negOut, want...) {
			t.Fatalf("expected golangci-lint line matching %v in output:\n%s", want, negOut)
		}
	}
}

func TestDocsServeStarterValidatesAndHonorsPortOverride(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	tmp := t.TempDir()
	copyFile(t, filepath.Join(root, starters["docs"]), filepath.Join(tmp, "mise.toml"))
	mise := testkit.RequireNativeBinary(t, "mise")
	py := testkit.RequireNativeBinary(t, "python3")
	binDir := filepath.Join(tmp, "bin")
	testkit.WriteExecutable(t, filepath.Join(binDir, "uv"), fmt.Sprintf("#!%s\nimport json, sys\nfrom pathlib import Path\nPath('uv_args.json').write_text(json.dumps(sys.argv[1:]))\n", py), 0o755)
	env := []string{
		"PATH=" + strings.Join([]string{binDir, filepath.Dir(mise), filepath.Dir(py), "/usr/bin:/bin"}, string(os.PathListSeparator)),
		"HOME=" + tmp,
		"MISE_CONFIG_DIR=" + filepath.Join(tmp, "config"),
		"MISE_STATE_DIR=" + filepath.Join(tmp, "mise-state"),
		"MISE_TRUSTED_CONFIG_PATHS=" + tmp,
	}
	if res := runStarterCmd(t, tmp, env, "mise", "tasks", "validate"); res.ExitCode != 0 {
		t.Fatalf("validate failed: %s%s", res.Stdout, res.Stderr)
	}
	checkServe := func(extra []string, wantAddr string) {
		t.Helper()
		if res := runStarterCmd(t, tmp, testkit.EnvWith(env, extra...), "mise", "run", "serve"); res.ExitCode != 0 {
			t.Fatalf("serve failed: %s%s", res.Stdout, res.Stderr)
		}
		data, _ := os.ReadFile(filepath.Join(tmp, "uv_args.json"))
		var got []string
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatal(err)
		}
		want := []string{"run", "--locked", "zensical", "serve", "-a", wantAddr}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Fatalf("uv args mismatch (-want +got):\n%s", diff)
		}
	}
	checkServe(nil, "127.0.0.1:8000")
	checkServe([]string{"PORT=9123"}, "127.0.0.1:9123")
}

func TestStarterMatchesRepoCoreGuardrails(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	core := readTOMLMap(t, filepath.Join(root, "skills/mise/templates/repo-core.toml"))
	coreSettings, _ := core["settings"].(map[string]any)
	coreTaskCfg, _ := toml.Marshal(core["task_config"])
	coreTasks, _ := core["tasks"].(map[string]any)
	coreCheck, _ := coreTasks["check"].(map[string]any)
	coreCheckRuns, _ := coreCheck["run"].([]any)
	coreSecure, _ := coreTasks["secure"].(map[string]any)
	coreSecureRuns, _ := coreSecure["run"].([]any)
	coreFmt, _ := coreTasks["format"].(map[string]any)
	coreFmtRun, _ := coreFmt["run"].(string)
	coreUpgrade, _ := coreTasks["upgrade"].(map[string]any)
	coreUpgradeRuns, _ := coreUpgrade["run"].([]any)

	for _, starter := range starterNames {
		cfg := readTOMLMap(t, filepath.Join(root, starters[starter]))
		gotSettings, _ := cfg["settings"].(map[string]any)
		for _, key := range []string{"disable_backends", "lockfile", "locked_require_checksum", "minimum_release_age", "task"} {
			if diff := cmp.Diff(coreSettings[key], gotSettings[key]); diff != "" {
				t.Fatalf("%s settings.%s differs from repo-core.toml (-want +got):\n%s", starter, key, diff)
			}
		}
		gotTaskCfg, _ := toml.Marshal(cfg["task_config"])
		if !bytes.Equal(gotTaskCfg, coreTaskCfg) {
			t.Fatalf("%s task_config differs from repo-core.toml", starter)
		}
		tasks, _ := cfg["tasks"].(map[string]any)
		chk, _ := tasks["check"].(map[string]any)
		chkRuns, _ := chk["run"].([]any)
		for _, raw := range coreCheckRuns {
			if cmd, ok := raw.(string); ok && !containsStringSlice(chkRuns, cmd) {
				t.Fatalf("%s missing repo-core check: %s", starter, cmd)
			}
		}
		sec, _ := tasks["secure"].(map[string]any)
		secRuns, _ := sec["run"].([]any)
		for _, raw := range coreSecureRuns {
			if cmd, ok := raw.(string); ok && !containsStringSlice(secRuns, cmd) {
				t.Fatalf("%s missing repo-core secure: %s", starter, cmd)
			}
		}
		upg, _ := tasks["upgrade"].(map[string]any)
		upgRuns, _ := upg["run"].([]any)
		for _, raw := range coreUpgradeRuns {
			if cmd, ok := raw.(string); ok && !containsStringSlice(upgRuns, cmd) {
				t.Fatalf("%s missing repo-core upgrade: %s", starter, cmd)
			}
		}
		for _, raw := range upgRuns {
			cmd, _ := raw.(string)
			if strings.HasPrefix(cmd, "dot ") || strings.HasPrefix(cmd, "mise exec -- ") || strings.Contains(cmd, "mise upgrade") {
				t.Fatalf("%s tasks.upgrade must avoid dot, mise exec --, and mise upgrade: %q", starter, cmd)
			}
		}
		for name, rawTask := range tasks {
			entry, _ := rawTask.(map[string]any)
			for _, cmd := range starterTaskRunCommands(entry) {
				if starterCommandInvokesDot(cmd) {
					t.Fatalf("%s tasks.%s must not invoke workstation-only dot CLI: %q", starter, name, cmd)
				}
			}
		}
		fmtTask, _ := tasks["format"].(map[string]any)
		switch v := fmtTask["run"].(type) {
		case []any:
			if !containsStringSlice(v, coreFmtRun) {
				t.Fatalf("%s missing repo-core format: %s", starter, coreFmtRun)
			}
		case string:
			if v != coreFmtRun {
				t.Fatalf("%s format = %q, want %q", starter, v, coreFmtRun)
			}
		}
	}
}

func TestStarterLefthookTemplatesShareGuardrailJobs(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	for _, starter := range starterNames {
		cfg := readYAMLMap(t, filepath.Join(root, lefthookStarters[starter]))
		outRaw, _ := cfg["output"].([]any)
		var outStrs []string
		for _, v := range outRaw {
			if s, ok := v.(string); ok {
				outStrs = append(outStrs, s)
			}
		}
		if diff := cmp.Diff([]string{"summary", "failure", "execution_out"}, outStrs); diff != "" {
			t.Fatalf("%s output mismatch (-want +got):\n%s", starter, diff)
		}
		pc, _ := cfg["pre-commit"].(map[string]any)
		jobsRaw, _ := pc["jobs"].([]any)
		groups := make(map[string]map[string]any)
		for _, raw := range jobsRaw {
			if j, ok := raw.(map[string]any); ok {
				if name, ok := j["name"].(string); ok {
					groups[name] = j
				}
			}
		}
		if cfg["glob_matcher"] != "doublestar" {
			t.Fatalf("%s glob_matcher = %v, want doublestar", starter, cfg["glob_matcher"])
		}
		fmtGrp, _ := groups["format"]["group"].(map[string]any)
		if par, _ := fmtGrp["parallel"].(bool); !par {
			t.Fatalf("%s format group must set parallel: true: %v", starter, groups["format"])
		}
		fmtSubRaw, _ := fmtGrp["jobs"].([]any)
		fmtSub := make(map[string]map[string]any)
		for _, raw := range fmtSubRaw {
			if j, ok := raw.(map[string]any); ok {
				if name, ok := j["name"].(string); ok {
					fmtSub[name] = j
				}
			}
		}
		fmtDocs := fmtSub["docs and configs"]
		stageFixed, _ := fmtDocs["stage_fixed"].(bool)
		if fmtDocs["glob"] != "**/*.{json,jsonc,md,toml,yaml,yml}" || fmtDocs["run"] != "dprint fmt --allow-no-files -- {staged_files}" || !stageFixed {
			t.Fatalf("%s bad docs and configs job: %v", starter, fmtDocs)
		}
		if starter == "python" {
			pyJob := fmtSub["Python"]
			pyGrp, _ := pyJob["group"].(map[string]any)
			pySub, _ := pyGrp["jobs"].([]any)
			piped, _ := pyGrp["piped"].(bool)
			if pyJob["glob"] != "**/*.py" || !piped || len(pySub) != 2 {
				t.Fatalf("python bad Python group: %v", pyJob)
			}
			for i, wantName := range []string{"imports", "code"} {
				sj, _ := pySub[i].(map[string]any)
				sf, _ := sj["stage_fixed"].(bool)
				if sj["name"] != wantName || !sf {
					t.Fatalf("python bad Python subjob %d: %v", i, sj)
				}
			}
		}
		chkGrp, _ := groups["check"]["group"].(map[string]any)
		if par, _ := chkGrp["parallel"].(bool); !par {
			t.Fatalf("%s check group must set parallel: true: %v", starter, groups["check"])
		}
		chkSubRaw, _ := chkGrp["jobs"].([]any)
		chkSub := make(map[string]map[string]any)
		for _, raw := range chkSubRaw {
			if j, ok := raw.(map[string]any); ok {
				if name, ok := j["name"].(string); ok {
					chkSub[name] = j
				}
			}
		}
		leaks := chkSub["leaks"]
		wantLeaks := "betterleaks fs --config .betterleaks.toml -l warn --redact=100 --no-banner -- {staged_files}"
		if leaks["run"] != wantLeaks {
			t.Fatalf("%s bad leaks job: %v", starter, leaks)
		}
		pp, _ := cfg["pre-push"].(map[string]any)
		if piped, _ := pp["piped"].(bool); !piped {
			t.Fatalf("%s pre-push must set piped: true: %v", starter, pp)
		}
		ppJobs, _ := pp["jobs"].([]any)
		if len(ppJobs) != 2 {
			t.Fatalf("%s pre-push jobs len = %d, want 2: %v", starter, len(ppJobs), ppJobs)
		}
		pp0, _ := ppJobs[0].(map[string]any)
		pp1, _ := ppJobs[1].(map[string]any)
		wantSecondName, wantSecondRun := "test", "mise run test"
		if starter == "docs" {
			wantSecondName, wantSecondRun = "build", "mise run build"
		}
		if pp0["name"] != "check" || pp0["run"] != "mise run check" || pp1["name"] != wantSecondName || pp1["run"] != wantSecondRun {
			t.Fatalf("%s bad pre-push jobs: %v", starter, ppJobs)
		}
	}
}

func TestGoDockerfileStarterPassesTrivyConfig(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	tmp := t.TempDir()
	raw, err := os.ReadFile(filepath.Join(root, "skills/infra/references/containerize/templates/Dockerfile.go"))
	if err != nil {
		t.Fatal(err)
	}
	df := writeFile(t, tmp, "Dockerfile", strings.ReplaceAll(string(raw), "<slug>", "starter-go"))
	trivy := testkit.RequireNativeBinary(t, "trivy")
	env := testkit.BaseEnv(t, tmp, "TRIVY_CACHE_DIR="+filepath.Join(tmp, "trivy-cache"))
	res := testkit.Run(t, testkit.RunOpts{Dir: tmp, Env: env}, trivy,
		"--quiet",
		"--config", filepath.Join(root, "skills/code-security/references/trivy/templates/trivy.yaml"),
		"config",
		"--skip-check-update",
		"--severity", "MEDIUM,HIGH,CRITICAL",
		df,
	)
	if res.ExitCode != 0 {
		t.Fatalf("trivy config failed (exit %d):\nstdout:\n%s\nstderr:\n%s", res.ExitCode, res.Stdout, res.Stderr)
	}
}

func TestPythonDockerfileAndComposePassTrivyConfig(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	tmp := t.TempDir()
	dfRaw, err := os.ReadFile(filepath.Join(root, "skills/infra/references/containerize/templates/Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	composeRaw, err := os.ReadFile(filepath.Join(root, "skills/infra/references/containerize/templates/compose.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	df := writeFile(t, tmp, "Dockerfile", strings.ReplaceAll(string(dfRaw), "<slug>", "starter-py"))
	writeFile(t, tmp, "compose.yaml", string(composeRaw))
	trivy := testkit.RequireNativeBinary(t, "trivy")
	env := testkit.BaseEnv(t, tmp, "TRIVY_CACHE_DIR="+filepath.Join(tmp, "trivy-cache"))
	res := testkit.Run(t, testkit.RunOpts{Dir: tmp, Env: env}, trivy,
		"--quiet",
		"--config", filepath.Join(root, "skills/code-security/references/trivy/templates/trivy.yaml"),
		"config",
		"--skip-check-update",
		"--severity", "MEDIUM,HIGH,CRITICAL",
		tmp,
	)
	if res.ExitCode != 0 {
		t.Fatalf("trivy config failed in %s (exit %d):\nstdout:\n%s\nstderr:\n%s", filepath.Base(df), res.ExitCode, res.Stdout, res.Stderr)
	}
}

func TestGoReleaserTemplatePassesCheck(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	goreleaser := testkit.RequireNativeBinary(t, "goreleaser")
	tmp := t.TempDir()
	raw, err := os.ReadFile(filepath.Join(root, "skills/go/references/release/templates/goreleaser.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	rendered := strings.ReplaceAll(string(raw), "<slug>", "starter-go")
	rendered = strings.ReplaceAll(rendered, "<owner>", "example")
	rendered = strings.ReplaceAll(rendered, "<description>", "Starter Go CLI")
	cfg := writeFile(t, tmp, ".goreleaser.yaml", rendered)
	writeFile(t, tmp, "LICENSE", "MIT\n")
	writeFile(t, tmp, "README.md", "# Starter\n")
	gitEnv := testkit.CleanGitEnv(tmp, filepath.Dir(goreleaser)+string(os.PathListSeparator)+"/usr/bin:/bin")
	if res := runStarterCmd(t, tmp, gitEnv, "git", "init", "-q"); res.ExitCode != 0 {
		t.Fatalf("git init failed: %s", res.Stderr)
	}
	if res := runStarterCmd(t, tmp, gitEnv, "git", "remote", "add", "origin", "https://github.com/example/starter-go.git"); res.ExitCode != 0 {
		t.Fatalf("git remote add failed: %s", res.Stderr)
	}
	res := testkit.Run(t, testkit.RunOpts{Dir: tmp, Env: gitEnv}, goreleaser, "check", "-f", cfg)
	if res.ExitCode != 0 {
		t.Fatalf("goreleaser check failed (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
	}
}

func TestGitHubConfigTemplatesPassArbitre(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	arbitre := testkit.RequireNativeBinary(t, "arbitre")
	tmp := t.TempDir()
	copyFile(t, filepath.Join(root, "skills/github/templates/arbitre.yaml"), filepath.Join(tmp, "arbitre.yaml"))
	copyFile(t, filepath.Join(root, "skills/github/templates/dependabot.yml"), filepath.Join(tmp, ".github/dependabot.yml"))
	copyFile(t, filepath.Join(root, "skills/github/references/ci-cd/templates/ci.yml"), filepath.Join(tmp, ".github/workflows/ci.yml"))
	gitEnv := testkit.CleanGitEnv(tmp, filepath.Dir(arbitre)+string(os.PathListSeparator)+"/usr/bin:/bin")
	if res := runStarterCmd(t, tmp, gitEnv, "git", "init", "-q"); res.ExitCode != 0 {
		t.Fatalf("git init failed: %s", res.Stderr)
	}
	res := testkit.Run(t, testkit.RunOpts{Dir: tmp, Env: gitEnv}, arbitre)
	if res.ExitCode != 0 {
		t.Fatalf("arbitre failed on templates (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
	}
}
