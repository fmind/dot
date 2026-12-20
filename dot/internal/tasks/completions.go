package tasks

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/state"
)

const (
	completionTimeout     = 60 * time.Second
	completionConcurrency = 8
	completionsPathRel    = "~/.config/fish/completions"
)

var (
	plainCompletions   = []string{"colima", "copilot", "databricks", "genie", "golangci-lint", "limactl", "trivy", "yq"}
	completionPackages = map[string]string{"ya": "yazi", "yazi": "yazi"}
	completionEnv      = map[string]string{"hf": "_HF_COMPLETE=fish_source"}
	completionCommands = map[string][]string{
		"ast-grep":    {"ast-grep", "completions", "fish"},
		"doggo":       {"doggo", "completions", "fish"},
		"dprint":      {"dprint", "completions", "fish"},
		"rg":          {"rg", "--generate", "complete-fish"},
		"xh":          {"xh", "--generate", "complete-fish"},
		"atuin":       {"atuin", "gen-completions", "--shell", "fish"},
		"bat":         {"bat", "--completion", "fish"},
		"fd":          {"fd", "--gen-completions", "fish"},
		"tree-sitter": {"tree-sitter", "complete", "--shell", "fish"},
		"ty":          {"ty", "generate-shell-completion", "fish"},
		"usage":       {"usage", "--completions", "fish"},
	}
)

// CompletionTools lists all CLI tools managed by `completions`.
func CompletionTools() []string {
	seen := make(map[string]struct{})
	for _, t := range plainCompletions {
		seen[t] = struct{}{}
	}
	for t := range completionPackages {
		seen[t] = struct{}{}
	}
	for t := range completionEnv {
		seen[t] = struct{}{}
	}
	for t := range completionCommands {
		seen[t] = struct{}{}
	}
	out := make([]string, 0, len(seen))
	for t := range seen {
		out = append(out, t)
	}
	slices.Sort(out)
	return out
}

// ParseInstallPaths parses `mise ls --current --json` into active package installation paths.
func ParseInstallPaths(raw string) map[string]string {
	var parsed map[string][]struct {
		Active      bool   `json:"active"`
		Installed   bool   `json:"installed"`
		InstallPath string `json:"install_path"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil || parsed == nil {
		return map[string]string{}
	}
	out := make(map[string]string)
	for pkg, entries := range parsed {
		for _, e := range entries {
			if e.Active && e.Installed && e.InstallPath != "" {
				out[pkg] = e.InstallPath
				break
			}
		}
	}
	return out
}

func miseContext(ctx context.Context, s *state.State) (map[string]string, string) {
	if _, ok := s.Runner.Which("mise"); !ok {
		return map[string]string{}, ""
	}
	cmds := [][]string{{"mise", "ls", "--current", "--json"}, {"mise", "bin-paths"}}
	results, err := runner.RunParallel(ctx, 2, cmds, func(c context.Context, cmd []string) (runner.CommandResult, error) {
		res, rerr := s.Runner.Run(c, cmd, runner.RunOptions{Timeout: completionTimeout, Check: false})
		if rerr != nil {
			if c.Err() != nil {
				return runner.CommandResult{}, c.Err()
			}
			return runner.CommandResult{ReturnCode: 1}, nil //nolint:nilerr // treat unavailable optional mise command as empty output
		}
		return res, nil
	})
	if err != nil {
		return map[string]string{}, ""
	}
	installPaths := map[string]string{}
	if results[0].ReturnCode == 0 {
		installPaths = ParseInstallPaths(results[0].Stdout)
	}
	binPath := ""
	if results[1].ReturnCode == 0 {
		binPath = fsx.ParseMiseBinPaths(results[1].Stdout)
	}
	return installPaths, binPath
}

func completionAvailable(s *state.State, tool, miseBinPath string) bool {
	exe, ok := s.Runner.Which(tool)
	if !ok {
		return false
	}
	if miseBin, hasMise := s.Runner.Which("mise"); hasMise && miseBinPath != "" {
		re, _ := filepath.EvalSymlinks(exe)
		rm, _ := filepath.EvalSymlinks(miseBin)
		if re != "" && re == rm {
			_, found := fsx.LookInPath(tool, miseBinPath)
			return found
		}
	}
	return true
}

func generateCompletion(ctx context.Context, s *state.State, tool, workdir string, installPaths map[string]string, miseBinPath string, runEnv map[string]string) (string, bool, error) {
	if !completionAvailable(s, tool, miseBinPath) {
		return "", false, nil
	}
	if pkg, ok := completionPackages[tool]; ok {
		rootPath := installPaths[pkg]
		if rootPath == "" || !filepath.IsAbs(rootPath) || !isDir(rootPath) {
			return "", true, errs.New(errs.CodeRuntime, "mise returned an invalid completion package directory for "+tool)
		}
		var matches []string
		_ = filepath.WalkDir(rootPath, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && d.Name() == tool+".fish" {
				matches = append(matches, p)
			}
			return nil
		})
		if len(matches) != 1 {
			return "", true, errs.New(errs.CodeRuntime, fmt.Sprintf("expected one bundled Fish completion for %s, found %d", tool, len(matches)))
		}
		// #nosec G304 -- reading bundled completion file from mise install directory.
		data, err := os.ReadFile(matches[0])
		if err != nil {
			return "", true, errs.New(errs.CodeRuntime, "bundled Fish completion for "+tool+" is unreadable")
		}
		return string(data), true, nil
	}
	var cmdEnv map[string]string
	if runEnv != nil {
		cmdEnv = make(map[string]string, len(runEnv)+1)
		maps.Copy(cmdEnv, runEnv)
	}
	var cmd []string
	if envPair, ok := completionEnv[tool]; ok {
		k, v, _ := strings.Cut(envPair, "=")
		if cmdEnv == nil {
			cmdEnv = map[string]string{}
		}
		cmdEnv[k] = v
		cmd = []string{tool}
	} else if spec, ok := completionCommands[tool]; ok {
		cmd = spec
	} else {
		cmd = []string{tool, "completion", "fish"}
	}
	cwd := filepath.Join(workdir, tool)
	if err := os.MkdirAll(cwd, 0o755); err != nil { // #nosec G301 -- temporary workdir
		return "", true, err
	}
	res, err := s.Runner.Run(ctx, cmd, runner.RunOptions{Dir: cwd, Env: cmdEnv, Timeout: completionTimeout, Check: true})
	if err != nil {
		return "", true, errs.Wrap(errs.CodeRuntime, "failed to generate completions for "+tool+": "+err.Error(), err)
	}
	if strings.TrimSpace(res.Stdout) == "" {
		return "", true, errs.New(errs.CodeRuntime, "failed to generate completions for "+tool+": empty output")
	}
	return res.Stdout, true, nil
}

func writeValidatedFish(ctx context.Context, s *state.State, target, content string, env map[string]string) error {
	if strings.TrimSpace(content) == "" {
		return errs.New(errs.CodeRuntime, "generated Fish script is empty: "+filepath.Base(target))
	}
	if err := s.RequireTools([][]string{{"fish"}}); err != nil {
		return err
	}
	if _, err := s.Runner.Run(ctx, []string{"fish", "--no-config", "--no-execute"}, runner.RunOptions{
		Input:   content,
		Env:     env,
		Timeout: completionTimeout,
		Check:   true,
	}); err != nil {
		return errs.Wrap(errs.CodeRuntime, "generated Fish script failed syntax validation: "+filepath.Base(target)+": "+err.Error(), err)
	}
	if err := fsx.WriteAtomicFile(target, []byte(content), 0o644); err != nil {
		return errs.Wrap(errs.CodeRuntime, "failed to publish Fish script: "+filepath.Base(target)+": "+err.Error(), err)
	}
	return nil
}

func runCompletionDir(ctx context.Context, s *state.State, dir string) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil { // #nosec G301 -- fish completions dir
		return nil, errs.Wrap(errs.CodeRuntime, "failed to create completions directory: "+err.Error(), err)
	}
	tools := CompletionTools()
	keep := map[string]struct{}{"dot.fish": {}}
	for _, t := range tools {
		keep[t+".fish"] = struct{}{}
	}
	var failures []string
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if !strings.HasSuffix(e.Name(), ".fish") {
				continue
			}
			if _, ok := keep[e.Name()]; ok {
				continue
			}
			full := filepath.Join(dir, e.Name())
			info, err := os.Lstat(full)
			if err == nil && info.Mode().IsRegular() {
				if err := os.Remove(full); err != nil {
					failures = append(failures, fmt.Sprintf("%s: %v", e.Name(), err))
				}
			}
		}
	}
	installPaths, miseBinPath := miseContext(ctx, s)
	var runEnv map[string]string
	if miseBinPath != "" {
		pathVal := strings.TrimRight(miseBinPath+string(os.PathListSeparator)+os.Getenv("PATH"), string(os.PathListSeparator))
		runEnv = map[string]string{"PATH": pathVal}
	}
	_, _ = fmt.Fprintf(s.Stdout, "=> Generating Fish autocompletions for %d tools in %s...\n\n", len(tools), dir)
	workdir, err := os.MkdirTemp("", "dot-completion-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(workdir) }()

	type outcome struct {
		line    string
		failure string
	}
	outcomes, err := runner.RunParallel(ctx, completionConcurrency, tools, func(c context.Context, tool string) (outcome, error) {
		script, available, gerr := generateCompletion(c, s, tool, workdir, installPaths, miseBinPath, runEnv)
		if gerr != nil {
			if c.Err() != nil {
				return outcome{}, c.Err()
			}
			return outcome{line: "  ✗ Failed to generate completions for " + tool, failure: tool + ": " + gerr.Error()}, nil //nolint:nilerr // aggregate per-tool failures
		}
		if !available {
			return outcome{line: "  ○ " + tool + " is not installed or active, skipping"}, nil
		}
		if werr := writeValidatedFish(c, s, filepath.Join(dir, tool+".fish"), script, runEnv); werr != nil {
			if c.Err() != nil {
				return outcome{}, c.Err()
			}
			return outcome{line: "  ✗ Failed to generate completions for " + tool, failure: tool + ": " + werr.Error()}, nil //nolint:nilerr // aggregate per-tool failures
		}
		return outcome{line: "  ✓ Generated completions for " + tool}, nil
	})
	if err != nil {
		return nil, err
	}
	for _, o := range outcomes {
		_, _ = io.WriteString(s.Stdout, o.line+"\n")
		if o.failure != "" {
			failures = append(failures, o.failure)
		}
	}
	return failures, nil
}

// RunCompletions generates or validates Fish completions for tools not built into Fish.
func RunCompletions(ctx context.Context, s *state.State, checkOnly bool) error {
	var failures []string
	var err error
	var success string
	if checkOnly {
		tmp, terr := os.MkdirTemp("", "dot-completion-check-*")
		if terr != nil {
			return terr
		}
		defer func() { _ = os.RemoveAll(tmp) }()
		failures, err = runCompletionDir(ctx, s, filepath.Join(tmp, "completions"))
		success = "Completion check passed; installed scripts were not changed."
	} else {
		dir := config.ExpandPath(completionsPathRel, s.HomeDir())
		failures, err = runCompletionDir(ctx, s, dir)
		success = "\n✓ Completions updated in " + dir
	}
	if err != nil {
		return err
	}
	if len(failures) > 0 {
		return errs.New(errs.CodeRuntime, "completion generation failed: "+strings.Join(failures, "; "))
	}
	_, err = io.WriteString(s.Stdout, success+"\n")
	return err
}
