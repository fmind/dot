package repocheck

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/contextbudget"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/repo"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
)

const (
	concurrency           = 16
	maxRepoCheckFileBytes = 4 << 20
)

// Options configures `dot check`.
type Options struct {
	Paths       []string
	Source      string
	Tier        string
	SkipContext bool
	AsJSON      bool
	Quiet       bool
}

// RepoResult records baseline drift and warnings for one repository.
type RepoResult struct {
	Name     string   `json:"name"`
	Path     string   `json:"path"`
	Stack    string   `json:"stack"`
	Tier     string   `json:"tier"`
	Passed   bool     `json:"passed"`
	Drifts   []string `json:"drifts"`
	Warnings []string `json:"warnings"`
}

// Report is the structured output of `dot check`.
type Report struct {
	Source       string       `json:"source"`
	Passed       bool         `json:"passed"`
	Total        int          `json:"total"`
	Drifted      int          `json:"drifted"`
	Repositories []RepoResult `json:"repositories"`
}

func hasFile(rootFS *os.Root, rel string) bool {
	info, err := rootFS.Stat(rel)
	return err == nil && info.Mode().IsRegular()
}

func hasDir(rootFS *os.Root, rel string) bool {
	info, err := rootFS.Stat(rel)
	return err == nil && info.IsDir()
}

func detectStack(rootFS *os.Root, hasGoMod bool) string {
	var parts []string
	if hasGoMod {
		parts = append(parts, "go")
	}
	if hasFile(rootFS, "pyproject.toml") {
		parts = append(parts, "python")
	}
	if hasDir(rootFS, "infra") || hasFile(rootFS, "versions.tf") || hasFile(rootFS, ".tflint.hcl") {
		parts = append(parts, "tofu")
	}
	if hasFile(rootFS, "package.json") {
		parts = append(parts, "js")
	}
	if len(parts) == 0 && hasFile(rootFS, "mise.toml") {
		return "mise"
	}
	if len(parts) == 0 {
		return "minimal"
	}
	return strings.Join(parts, ",")
}

func detectTier(rootFS *os.Root, hasWf bool, stack, requested string) string {
	if requested == "lean" || requested == "standard" {
		return requested
	}
	if hasWf || hasFile(rootFS, "lefthook.yml") || hasFile(rootFS, "dprint.jsonc") {
		return "standard"
	}
	if stack == "minimal" && !hasFile(rootFS, "mise.toml") {
		return "minimal"
	}
	return "lean"
}

func inspectRepo(ctx context.Context, st *app.State, dir, source, home string, global contextbudget.GlobalScope, globalErr error, pins CanonicalPins, requestedTier string, skipContext bool) RepoResult {
	res := RepoResult{
		Name:     filepath.Base(dir),
		Path:     dir,
		Tier:     requestedTier,
		Passed:   false,
		Drifts:   []string{},
		Warnings: []string{},
	}
	rootFS, err := os.OpenRoot(dir)
	if err != nil {
		res.Drifts = append(res.Drifts, "repository unreadable: "+err.Error())
		return res
	}
	defer func() { _ = rootFS.Close() }()
	goDirs := detectGoDirs(rootFS)
	hasGoMod := len(goDirs) > 0
	stack := detectStack(rootFS, hasGoMod)
	wfNames := listWorkflowFiles(rootFS)
	hasWf := len(wfNames) > 0
	tier := detectTier(rootFS, hasWf, stack, requestedTier)
	res.Stack = stack
	res.Tier = tier
	res.Passed = true
	if tier == "minimal" {
		checkNoDotDependency(rootFS, dir, source, nil, &res)
		if !skipContext {
			checkRepoContext(ctx, dir, home, global, globalErr, &res)
			checkAgentsLayout(rootFS, &res)
		}
		res.Passed = len(res.Drifts) == 0
		return res
	}
	var miseTools map[string]miseToolSpec
	if !hasFile(rootFS, "mise.toml") {
		res.Drifts = append(res.Drifts, "missing mise.toml")
	} else {
		miseTools = checkMiseFile(ctx, rootFS, dir, home, st.Runner, st.Getenv, hasGoMod, pins, &res)
	}
	if tier == "standard" {
		if !hasFile(rootFS, "lefthook.yml") {
			res.Drifts = append(res.Drifts, "missing lefthook.yml")
		}
		if !hasFile(rootFS, "dprint.jsonc") {
			res.Drifts = append(res.Drifts, "missing dprint.jsonc")
		}
	}
	hasBetterleaks := hasFile(rootFS, ".betterleaks.toml")
	if !hasBetterleaks {
		res.Drifts = append(res.Drifts, "missing .betterleaks.toml")
	}
	for _, goDir := range goDirs {
		checkGoModule(ctx, rootFS, goDir, &res)
		checkGoFloor(rootFS, goDir, true, tier == "standard", pins, &res)
	}
	if tier == "standard" && hasWf && !hasFile(rootFS, ".github/arbitre.yaml") {
		res.Drifts = append(res.Drifts, "missing .github/arbitre.yaml")
	}
	checkNoDotDependency(rootFS, dir, source, wfNames, &res)
	checkPythonFloor(rootFS, pins, &res)
	checkTrivyAlignment(rootFS, goDirs, hasBetterleaks, &res)
	checkContainerAlignment(rootFS, miseTools, &res)
	checkProseAlignment(rootFS, tier, stack, &res)
	checkWorkflows(rootFS, wfNames, tier, &res)
	if !skipContext {
		checkRepoContext(ctx, dir, home, global, globalErr, &res)
		checkAgentsLayout(rootFS, &res)
	}
	res.Passed = len(res.Drifts) == 0
	return res
}

func filterTargetRepos(repos []string, source string, paths []string) []string {
	if len(paths) > 0 {
		return repos
	}
	realSource := fsx.EvalReal(source)
	filtered := make([]string, 0, len(repos))
	for _, r := range repos {
		if fsx.EvalReal(r) != realSource {
			filtered = append(filtered, r)
		}
	}
	return filtered
}

// Run audits one or more repositories in parallel against canonical pins and hygiene baselines from a dot source checkout.
func Run(ctx context.Context, st *app.State, opts Options) error {
	tier := strings.TrimSpace(opts.Tier)
	if tier == "" {
		tier = "auto"
	}
	switch tier {
	case "auto", "lean", "standard":
	default:
		return errs.NewUsage(fmt.Sprintf("invalid --tier %q (expected auto, lean, or standard)", opts.Tier))
	}
	home, err := st.ResolveHome()
	if err != nil {
		return err
	}
	source, err := st.ResolveChezmoiSource(ctx, opts.Source, isValidDotSource)
	if err != nil {
		return err
	}
	pins, err := LoadCanonicalPins(source)
	if err != nil {
		return err
	}
	repos, err := repo.FindGitRepositories(ctx, st, opts.Paths)
	if err != nil {
		return err
	}
	repos = filterTargetRepos(repos, source, opts.Paths)
	var globalScope contextbudget.GlobalScope
	var globalErr error
	if !opts.SkipContext && len(repos) > 0 {
		globalScope, globalErr = contextbudget.LoadGlobalScope(ctx, "", source, home)
	}
	results, err := runner.RunParallel(ctx, concurrency, repos, func(c context.Context, dir string) (RepoResult, error) {
		if cerr := c.Err(); cerr != nil {
			return RepoResult{}, cerr
		}
		return inspectRepo(c, st, dir, source, home, globalScope, globalErr, pins, tier, opts.SkipContext), nil
	})
	if err != nil {
		return err
	}
	drifted := 0
	shown := make([]RepoResult, 0, len(results))
	for _, r := range results {
		if !r.Passed {
			drifted++
		}
		if !opts.Quiet || !r.Passed || len(r.Warnings) > 0 {
			shown = append(shown, r)
		}
	}
	rep := Report{
		Source:       source,
		Passed:       drifted == 0,
		Total:        len(results),
		Drifted:      drifted,
		Repositories: shown,
	}
	if opts.AsJSON {
		if err := report.WriteJSON(st.Stdout, rep); err != nil {
			return err
		}
	} else if err := writeRepoReportText(st, shown, opts.Quiet); err != nil {
		return err
	}
	if !rep.Passed {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}
