package skills_test

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/pelletier/go-toml/v2"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/repocheck"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func TestStarterTaskGraphValidates(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	mise := testkit.RequireNativeBinary(t, "mise")
	for _, starter := range starterNames {
		t.Run(starter, func(t *testing.T) {
			t.Parallel()
			cfg := composeStarterMise(t, root, starter)
			tasks, _ := cfg["tasks"].(map[string]any)
			chk, _ := tasks["check"].(map[string]any)
			runs, _ := chk["run"].([]any)
			chkEnv, _ := chk["env"].(map[string]any)
			if got, _ := chkEnv["BETTERLEAKS_CONFIG"].(string); got != ".betterleaks.toml" {
				t.Fatalf("%s tasks.check env.BETTERLEAKS_CONFIG = %q, want .betterleaks.toml", starter, got)
			}
			for _, req := range []string{"mise lock --check", "mise tasks validate", "lefthook validate", "arbitre", "betterleaks config check"} {
				if !containsStringSlice(runs, req) {
					t.Fatalf("%s missing check command %q", starter, req)
				}
			}
			if !anyStringSlicePrefix(runs, "betterleaks fs .") {
				t.Fatalf("%s missing betterleaks fs .", starter)
			}
			if aliases := shortTaskAliases(cfg); len(aliases) > 0 {
				t.Fatalf("%s has short aliases: %v", starter, aliases)
			}
			toolsMap, _ := cfg["tools"].(map[string]any)
			if _, ok := toolsMap["lychee"]; !ok {
				t.Fatalf("%s missing lychee tool", starter)
			}
			if !containsStringSlice(runs, "lychee --offline .") {
				t.Fatalf("%s missing offline lychee check: %v", starter, runs)
			}
			if starter == "docs" {
				if !containsStringSlice(runs, "typos") {
					t.Fatalf("docs missing typos: %v", runs)
				}
				if !anyStringSlicePrefix(runs, "vale ") {
					t.Fatalf("docs missing vale check: %v", runs)
				}
				if _, ok := toolsMap["vale"]; !ok {
					t.Fatal("docs starter missing vale tool")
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
			testkit.CopyFile(t, filepath.Join(root, starters[starter]), filepath.Join(tmp, "mise.toml"))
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

	t.Run("go-lean", func(t *testing.T) {
		t.Parallel()
		cfg := testkit.ReadTOMLMap(t, filepath.Join(root, leanGoMiseTemplate))
		envMap, _ := cfg["env"].(map[string]any)
		if envMap["GOTOOLCHAIN"] != "local" {
			t.Fatal("go-lean starter must set GOTOOLCHAIN=local")
		}
		tasks, _ := cfg["tasks"].(map[string]any)
		chk, _ := tasks["check"].(map[string]any)
		runs, _ := chk["run"].([]any)
		for _, req := range []string{"golangci-lint config verify", "go mod tidy -diff", "go mod verify", "mise lock --check", "mise tasks validate", "betterleaks config check"} {
			if !containsStringSlice(runs, req) {
				t.Fatalf("go-lean missing check command %q", req)
			}
		}
		tmp := t.TempDir()
		testkit.CopyFile(t, filepath.Join(root, leanGoMiseTemplate), filepath.Join(tmp, "mise.toml"))
		env := []string{
			"PATH=" + filepath.Dir(mise) + string(os.PathListSeparator) + "/usr/bin:/bin",
			"HOME=" + tmp,
			"MISE_CONFIG_DIR=" + filepath.Join(tmp, "config"),
			"MISE_STATE_DIR=" + filepath.Join(tmp, "mise-state"),
			"MISE_TRUSTED_CONFIG_PATHS=" + tmp,
		}
		if res := runStarterCmd(t, tmp, env, "mise", "tasks", "validate"); res.ExitCode != 0 {
			t.Fatalf("go-lean mise tasks validate failed: %s%s", res.Stdout, res.Stderr)
		}
	})
}

func TestRootMiseOmitsShortTaskAliases(t *testing.T) {
	t.Parallel()
	cfg := testkit.ReadTOMLMap(t, filepath.Join(testkit.RepoRoot(t), "mise.toml"))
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
		"skills/mise/templates/lychee.toml",
		"skills/mise/templates/typos.toml",
		"skills/python/templates/pyproject.toml.template",
		"skills/docs/templates/site/zensical.toml",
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
	cfgBytes, err := os.ReadFile(filepath.Join(root, "skills/go/templates/golangci.yml"))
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
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
)

// Token exercises encoding/json/v2 mixed value/pointer custom marshaler receivers.
type Token struct {
	Value string
}

// MarshalJSONTo encodes Token using a value receiver.
func (t Token) MarshalJSONTo(enc *jsontext.Encoder) error {
	return enc.WriteToken(jsontext.String(t.Value))
}

// UnmarshalJSONFrom decodes Token using a pointer receiver.
func (t *Token) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	tok, err := dec.ReadToken()
	if err != nil {
		return err
	}
	t.Value = tok.String()
	return nil
}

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
	writeFile(t, tmp, "depprobe.go", "package lintprobe\n\nimport (\n\tjsonv1 \"encoding/json\"\n\t\"io/ioutil\"\n\t\"math/rand\"\n)\n\n// Raw exercises depguard on aliased legacy encoding/json, io/ioutil, and math/rand imports.\ntype Raw = jsonv1.RawMessage\n\n// LegacyRand uses math/rand and ioutil.Discard.\nfunc LegacyRand() int {\n\t_ = ioutil.Discard\n\treturn rand.Int()\n}\n")
	writeFile(t, tmp, "logprobe.go", "package lintprobe\n\nimport (\n\t\"io\"\n\t\"log\"\n)\n\n// LegacyLogger exercises depguard on legacy log imports.\nfunc LegacyLogger() *log.Logger {\n\treturn log.New(io.Discard, \"\", 0)\n}\n")
	writeFile(t, tmp, "forbidprobe.go", `package lintprobe

import (
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"syscall"
)

// Pair holds two comparable fields to exercise forbidigo instead of modernize slicessort.
type Pair struct {
	A int
	B int
}

// BadForbid exercises forbidigo rules for http.HandleFunc, filepath.Walk, sort.Slice, and signal.Ignore.
func BadForbid(dir string, xs []Pair) error {
	signal.Ignore(syscall.SIGPIPE)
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
		{"depprobe.go:", "(depguard)", "encoding/json"},
		{"depprobe.go:", "(depguard)", "io/ioutil"},
		{"depprobe.go:", "(depguard)", "math/rand"},
		{"logprobe.go:", "(depguard)"},
		{"forbidprobe.go:", "(forbidigo)", "Avoid net/http globals"},
		{"forbidprobe.go:", "(forbidigo)", "filepath.WalkDir"},
		{"forbidprobe.go:", "(forbidigo)", "generic slices helpers"},
		{"forbidprobe.go:", "(forbidigo)", "signal.Notify"},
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
	testkit.CopyFile(t, filepath.Join(root, starters["docs"]), filepath.Join(tmp, "mise.toml"))
	mise := testkit.RequireNativeBinary(t, "mise")
	binDir := filepath.Join(tmp, "bin")
	testkit.WriteArgvRecorder(t, filepath.Join(binDir, "uv"), "uv_args.json", "")
	env := []string{
		"PATH=" + strings.Join([]string{binDir, filepath.Dir(mise), "/usr/bin:/bin"}, string(os.PathListSeparator)),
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
	core := testkit.ReadTOMLMap(t, filepath.Join(root, repoCoreMiseTemplate))
	coreSettings, _ := core["settings"].(map[string]any)
	coreTools, _ := core["tools"].(map[string]any)
	coreTasks, _ := core["tasks"].(map[string]any)

	for _, starter := range starterNames {
		cfg := composeStarterMise(t, root, starter)
		if _, hasMinVer := cfg["min_version"]; hasMinVer {
			t.Fatalf("%s starter must omit min_version for template durability", starter)
		}
		settings, _ := cfg["settings"].(map[string]any)
		for key, wantVal := range coreSettings {
			if diff := cmp.Diff(wantVal, settings[key]); diff != "" {
				t.Fatalf("%s starter settings.%s drifted from repo-core.toml (-want +got):\n%s", starter, key, diff)
			}
		}
		if _, hasTaskCfg := cfg["task_config"].(map[string]any); !hasTaskCfg {
			t.Fatalf("%s starter missing [task_config]", starter)
		}
		toolsMap, _ := cfg["tools"].(map[string]any)
		for tool := range coreTools {
			if _, ok := toolsMap[tool]; !ok {
				t.Fatalf("%s starter missing repo-core.toml tool %q", starter, tool)
			}
		}
		tasks, _ := cfg["tasks"].(map[string]any)
		for name, rawBase := range coreTasks {
			baseTask, _ := rawBase.(map[string]any)
			starterTask, ok := tasks[name].(map[string]any)
			if !ok {
				t.Fatalf("%s starter missing repo-core.toml task %q", starter, name)
			}
			starterCmds := testkit.TaskRunCommands(starterTask)
			for _, baseCmd := range testkit.TaskRunCommands(baseTask) {
				if !slices.Contains(starterCmds, baseCmd) {
					t.Fatalf("%s starter tasks.%s missing repo-core.toml command %q (got %v)", starter, name, baseCmd, starterCmds)
				}
			}
		}
		upg, _ := tasks["upgrade"].(map[string]any)
		for _, raw := range normalizeRunSlice(upg["run"]) {
			cmd, _ := raw.(string)
			if strings.HasPrefix(cmd, "dot ") || strings.HasPrefix(cmd, "mise exec -- ") || strings.Contains(cmd, "mise upgrade") {
				t.Fatalf("%s tasks.upgrade must avoid dot, mise exec --, and mise upgrade: %q", starter, cmd)
			}
		}
		for name, rawTask := range tasks {
			entry, _ := rawTask.(map[string]any)
			for _, cmd := range testkit.TaskRunCommands(entry) {
				if starterCommandInvokesDot(cmd) {
					t.Fatalf("%s tasks.%s must not invoke workstation-only dot CLI: %q", starter, name, cmd)
				}
			}
		}
	}

	leanCfg := testkit.ReadTOMLMap(t, filepath.Join(root, leanGoMiseTemplate))
	if _, hasMinVer := leanCfg["min_version"]; hasMinVer {
		t.Fatal("go-lean starter must omit min_version for template durability")
	}
	leanTasks, _ := leanCfg["tasks"].(map[string]any)
	for name, rawTask := range leanTasks {
		entry, _ := rawTask.(map[string]any)
		for _, cmd := range testkit.TaskRunCommands(entry) {
			if starterCommandInvokesDot(cmd) {
				t.Fatalf("go-lean tasks.%s must not invoke workstation-only dot CLI: %q", name, cmd)
			}
		}
	}
}

func TestStarterLefthookTemplatesShareGuardrailJobs(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	lhPath := filepath.Join(root, canonicalLefthookTemplate)
	cfg := testkit.ReadYAMLMap(t, lhPath)
	pc, _ := cfg["pre-commit"].(map[string]any)
	jobsRaw, _ := pc["jobs"].([]any)
	var hasDprint, hasLeaks bool
	for _, raw := range jobsRaw {
		j, _ := raw.(map[string]any)
		grp, _ := j["group"].(map[string]any)
		subRaw, _ := grp["jobs"].([]any)
		for _, sr := range subRaw {
			sj, _ := sr.(map[string]any)
			run, _ := sj["run"].(string)
			stageFixed, _ := sj["stage_fixed"].(bool)
			if strings.Contains(run, "dprint fmt") && stageFixed {
				hasDprint = true
			}
			if strings.Contains(run, "betterleaks fs") && strings.Contains(run, "--config .betterleaks.toml") && strings.Contains(run, "--redact=100") {
				hasLeaks = true
			}
		}
	}
	if !hasDprint {
		t.Fatal("canonical lefthook pre-commit missing stage_fixed dprint fmt job")
	}
	if !hasLeaks {
		t.Fatal("canonical lefthook pre-commit missing redacted betterleaks job")
	}
	pp, _ := cfg["pre-push"].(map[string]any)
	if piped, _ := pp["piped"].(bool); !piped {
		t.Fatalf("canonical lefthook pre-push must set piped: true: %v", pp)
	}
	ppJobs, _ := pp["jobs"].([]any)
	var ppRuns []string
	for _, raw := range ppJobs {
		if j, ok := raw.(map[string]any); ok {
			if run, ok := j["run"].(string); ok {
				ppRuns = append(ppRuns, run)
			}
		}
	}
	if diff := cmp.Diff([]string{"mise run check", "mise run test"}, ppRuns); diff != "" {
		t.Fatalf("canonical lefthook pre-push runs mismatch (-want +got):\n%s", diff)
	}

	deltas := make(map[string]map[string]any)
	for _, raw := range parseLefthookDeltaJobs(t, root) {
		if j, ok := raw.(map[string]any); ok {
			if name, ok := j["name"].(string); ok {
				deltas[name] = j
			}
		}
	}
	for _, name := range []string{"Go", "OpenTofu", "Shell"} {
		j, ok := deltas[name]
		if !ok {
			t.Fatalf("missing %s delta job in %s", name, lefthookGuidePath)
		}
		if sf, _ := j["stage_fixed"].(bool); !sf {
			t.Fatalf("%s delta job must set stage_fixed: true: %v", name, j)
		}
	}
	shellFT, _ := deltas["Shell"]["file_types"].([]any)
	if diff := cmp.Diff([]any{"text/x-sh", "text/x-shellscript"}, shellFT); diff != "" {
		t.Fatalf("Shell delta file_types mismatch (-want +got):\n%s", diff)
	}
	pyJob, ok := deltas["Python"]
	if !ok {
		t.Fatalf("missing Python delta job in %s", lefthookGuidePath)
	}
	pyGrp, _ := pyJob["group"].(map[string]any)
	pySub, _ := pyGrp["jobs"].([]any)
	if piped, _ := pyGrp["piped"].(bool); !piped || len(pySub) == 0 {
		t.Fatalf("python delta group must set piped: true with subjobs: %v", pyJob)
	}
	for i, raw := range pySub {
		sj, _ := raw.(map[string]any)
		if sf, _ := sj["stage_fixed"].(bool); !sf {
			t.Fatalf("python delta subjob %d must set stage_fixed: true: %v", i, sj)
		}
	}

	lefthook := testkit.RequireNativeBinary(t, "lefthook")
	tmp := t.TempDir()
	testkit.CopyFile(t, lhPath, filepath.Join(tmp, "lefthook.yml"))
	env := testkit.CleanGitEnv(tmp, filepath.Dir(lefthook)+string(os.PathListSeparator)+"/usr/bin:/bin")
	if res := runStarterCmd(t, tmp, env, "git", "init", "-q"); res.ExitCode != 0 {
		t.Fatalf("git init failed: %s", res.Stderr)
	}
	if res := runStarterCmd(t, tmp, env, lefthook, "validate"); res.ExitCode != 0 {
		t.Fatalf("canonical lefthook validate failed: %s%s", res.Stdout, res.Stderr)
	}
}

func TestGoDockerfileStarterPassesTrivyConfig(t *testing.T) {
	t.Parallel()
	testkit.AcquireHeavy(t)
	root := testkit.RepoRoot(t)
	tmp := t.TempDir()
	raw, err := os.ReadFile(filepath.Join(root, "skills/infra/templates/Dockerfile.go"))
	if err != nil {
		t.Fatal(err)
	}
	df := writeFile(t, tmp, "Dockerfile", strings.ReplaceAll(string(raw), "<slug>", "starter-go"))
	trivy := testkit.RequireNativeBinary(t, "trivy")
	cacheDir := sharedTrivyCache
	if cacheDir == "" {
		cacheDir = filepath.Join(tmp, "trivy-cache")
	}
	env := testkit.BaseEnv(t, tmp, "TRIVY_CACHE_DIR="+cacheDir)
	res := testkit.Run(t, testkit.RunOpts{Dir: tmp, Env: env}, trivy,
		"--quiet",
		"--config", filepath.Join(root, "skills/code-security/templates/trivy.yaml"),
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
	testkit.AcquireHeavy(t)
	root := testkit.RepoRoot(t)
	tmp := t.TempDir()
	dfRaw, err := os.ReadFile(filepath.Join(root, "skills/infra/templates/Dockerfile.python"))
	if err != nil {
		t.Fatal(err)
	}
	composeRaw, err := os.ReadFile(filepath.Join(root, "skills/infra/templates/compose.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	df := writeFile(t, tmp, "Dockerfile", strings.ReplaceAll(string(dfRaw), "<slug>", "starter-py"))
	writeFile(t, tmp, "compose.yaml", string(composeRaw))
	trivy := testkit.RequireNativeBinary(t, "trivy")
	cacheDir := sharedTrivyCache
	if cacheDir == "" {
		cacheDir = filepath.Join(tmp, "trivy-cache")
	}
	env := testkit.BaseEnv(t, tmp, "TRIVY_CACHE_DIR="+cacheDir)
	res := testkit.Run(t, testkit.RunOpts{Dir: tmp, Env: env}, trivy,
		"--quiet",
		"--config", filepath.Join(root, "skills/code-security/templates/trivy.yaml"),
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
	raw, err := os.ReadFile(filepath.Join(root, "skills/go/templates/goreleaser.yaml"))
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

	// 1. Validate raw arbitre.yaml + dependabot.yml templates strictly against pinned repo ci.yml.
	strictDir := t.TempDir()
	testkit.CopyFile(t, filepath.Join(root, "skills/github/templates/arbitre.yaml"), filepath.Join(strictDir, "arbitre.yaml"))
	testkit.CopyFile(t, filepath.Join(root, "skills/github/templates/dependabot.yml"), filepath.Join(strictDir, ".github/dependabot.yml"))
	testkit.CopyFile(t, filepath.Join(root, ".github/workflows/ci.yml"), filepath.Join(strictDir, ".github/workflows/ci.yml"))
	gitEnv := testkit.CleanGitEnv(strictDir, filepath.Dir(arbitre)+string(os.PathListSeparator)+"/usr/bin:/bin")
	if res := runStarterCmd(t, strictDir, gitEnv, "git", "init", "-q"); res.ExitCode != 0 {
		t.Fatalf("git init failed: %s", res.Stderr)
	}
	if res := testkit.Run(t, testkit.RunOpts{Dir: strictDir, Env: gitEnv}, arbitre); res.ExitCode != 0 {
		t.Fatalf("arbitre failed on strict config templates (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
	}

	// 2. Validate structure-only Go CI template + dependabot.yml with unpinned-uses disabled.
	tmplDir := t.TempDir()
	cfgPath := writeStructureOnlyArbitreConfig(t, root, filepath.Join(tmplDir, "arbitre.yaml"))
	testkit.CopyFile(t, filepath.Join(root, "skills/github/templates/dependabot.yml"), filepath.Join(tmplDir, ".github/dependabot.yml"))
	testkit.CopyFile(t, filepath.Join(root, "skills/github/templates/workflows/ci-go.yml"), filepath.Join(tmplDir, ".github/workflows/ci.yml"))
	tmplEnv := testkit.CleanGitEnv(tmplDir, filepath.Dir(arbitre)+string(os.PathListSeparator)+"/usr/bin:/bin")
	if res := runStarterCmd(t, tmplDir, tmplEnv, "git", "init", "-q"); res.ExitCode != 0 {
		t.Fatalf("git init failed: %s", res.Stderr)
	}
	if res := testkit.Run(t, testkit.RunOpts{Dir: tmplDir, Env: tmplEnv}, arbitre, "--config-file", cfgPath); res.ExitCode != 0 {
		t.Fatalf("arbitre failed on structure-only templates (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
	}
}

func TestGoStarterTemplateIsolatesAuditTools(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	goTmplMise := testkit.ReadTOMLMap(t, filepath.Join(root, "skills/go/templates/mise.toml"))
	tasks, _ := goTmplMise["tasks"].(map[string]any)
	entry, _ := tasks["vuln"].(map[string]any)
	wantVuln := "go tool -modfile=tools/govulncheck.mod govulncheck ./..."
	if got, _ := entry["run"].(string); got != wantVuln {
		t.Fatalf("go starter tasks.vuln.run = %q, want %q", got, wantVuln)
	}
	upgradeTask, _ := tasks["upgrade"].(map[string]any)
	upgradeRuns := normalizeRunSlice(upgradeTask["run"])
	wantUpgrade := "go get -modfile=tools/govulncheck.mod -u tool"
	if !containsStringSlice(upgradeRuns, wantUpgrade) {
		t.Fatalf("go starter tasks.upgrade missing %q: %v", wantUpgrade, upgradeRuns)
	}
}

func TestStarterTemplatesPassRepocheck(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	pins, err := repocheck.LoadCanonicalPins(root)
	if err != nil {
		t.Fatal(err)
	}
	activateLock := func(raw string) string {
		return strings.Replace(raw, "# [tool_config]\n# locked = true", "[tool_config]\nlocked = true", 1)
	}
	buildLock := func(t *testing.T, miseTOML string) string {
		t.Helper()
		var doc struct {
			Tools map[string]any `toml:"tools"`
		}
		if uerr := toml.Unmarshal([]byte(miseTOML), &doc); uerr != nil {
			t.Fatalf("parse starter mise.toml: %v", uerr)
		}
		var b strings.Builder
		for name := range doc.Tools {
			ver := pins.Tools[name]
			if ver == "" {
				ver = "1.0.0"
			}
			b.WriteString("[[tools." + name + "]]\nversion = \"" + ver + "\"\n\n")
		}
		return b.String()
	}
	const minimalAgents = "# AGENTS.md\n\nStarter repository.\n\n## Principles\n\n- Stay portable.\n\n## Commands\n\n- `mise run all`\n\n## Layout\n\n- `mise.toml`\n"
	copyTpl := func(t *testing.T, dstDir, dstRel, srcRel string) {
		t.Helper()
		testkit.CopyFile(t, filepath.Join(root, filepath.FromSlash(srcRel)), filepath.Join(dstDir, filepath.FromSlash(dstRel)))
	}
	scaffold := func(t *testing.T, name, miseRel string, standard bool) string {
		t.Helper()
		dir := filepath.Join(t.TempDir(), name)
		rawBytes, rerr := os.ReadFile(filepath.Join(root, filepath.FromSlash(miseRel)))
		if rerr != nil {
			t.Fatal(rerr)
		}
		miseText := activateLock(string(rawBytes))
		writeFile(t, dir, "mise.toml", miseText)
		writeFile(t, dir, "mise.lock", buildLock(t, miseText))
		writeFile(t, dir, "AGENTS.md", minimalAgents)
		copyTpl(t, dir, ".betterleaks.toml", "skills/code-security/templates/betterleaks.toml")
		if standard {
			copyTpl(t, dir, "lefthook.yml", canonicalLefthookTemplate)
			copyTpl(t, dir, "dprint.jsonc", "skills/mise/templates/dprint.jsonc.template")
			copyTpl(t, dir, "trivy.yaml", "skills/code-security/templates/trivy.yaml")
			copyTpl(t, dir, ".github/arbitre.yaml", "skills/github/templates/arbitre.yaml")
			copyTpl(t, dir, ".github/workflows/security.yml", "skills/github/templates/workflows/security.yml")
		}
		return dir
	}

	goStd := scaffold(t, "go-standard", starters["go"], true)
	writeFile(t, goStd, "go.mod", "module example.com/starter\n\ngo "+pins.CanonicalGoMinor+"\n")
	writeFile(t, goStd, "tools/govulncheck.mod", "module example.com/starter/tools/govulncheck\n\ngo "+pins.CanonicalGoMinor+"\n\ntool golang.org/x/vuln/cmd/govulncheck\n\nrequire golang.org/x/vuln "+pins.GovulncheckVersion+" // indirect\n")
	copyTpl(t, goStd, ".golangci.yml", "skills/go/templates/golangci.yml")

	goLean := scaffold(t, "go-lean", leanGoMiseTemplate, false)
	writeFile(t, goLean, "go.mod", "module example.com/lean\n\ngo "+pins.CanonicalGoMinor+"\n")
	copyTpl(t, goLean, ".golangci.yml", "skills/go/templates/golangci.yml")

	pyStd := scaffold(t, "python-standard", starters["python"], true)
	pyRaw, err := os.ReadFile(filepath.Join(root, "skills/python/templates/pyproject.toml.template"))
	if err != nil {
		t.Fatal(err)
	}
	pyText := strings.NewReplacer(
		"<slug>", "starter-py",
		"<package>", "starter_py",
		"<description>", "Starter Python package",
		"<python_major_minor>", pins.CanonicalPythonMinor,
	).Replace(string(pyRaw))
	writeFile(t, pyStd, "pyproject.toml", pyText)

	tofuStd := scaffold(t, "opentofu-standard", starters["terraform"], true)
	copyTpl(t, tofuStd, "versions.tf", "skills/infra/templates/opentofu/versions.tf")

	docsStd := scaffold(t, "docs-standard", starters["docs"], true)
	copyTpl(t, docsStd, ".typos.toml", "skills/mise/templates/typos.toml")

	r := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git"},
		RunFn: func(_ []string, opts runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{Stdout: opts.Dir + "\n"}, nil
		},
	}
	var out bytes.Buffer
	st := &app.State{Home: t.TempDir(), Runner: r, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}, NoColor: true}
	if err := repocheck.Run(t.Context(), st, repocheck.Options{
		Paths:       []string{goStd, goLean, pyStd, tofuStd, docsStd},
		Source:      root,
		SkipContext: true,
		AsJSON:      true,
	}); err != nil {
		t.Fatalf("starter templates failed repocheck: %v\n%s", err, out.String())
	}
	var rep repocheck.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("decode repocheck json: %v\n%s", err, out.String())
	}
	if !rep.Passed || rep.Drifted != 0 || rep.Total != 5 {
		t.Fatalf("unexpected starter repocheck summary: %+v", rep)
	}
	for _, item := range rep.Repositories {
		if !item.Passed || len(item.Drifts) > 0 {
			t.Errorf("starter %s drifted: %+v", item.Name, item.Drifts)
		}
	}
}
