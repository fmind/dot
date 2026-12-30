package doctor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/miseutil"
	"github.com/fmind/dot/dot/internal/runner"
)

const (
	sharedPersona = "~/.agents/AGENTS.md"
	sharedSkills  = "~/.agents/skills"
)

var (
	agentHosts = map[string][2]string{
		"agy":     {"~/.gemini/GEMINI.md", "~/.gemini/config/skills"},
		"copilot": {"~/.copilot/copilot-instructions.md", ""},
		"pi":      {"~/.pi/agent/AGENTS.md", ""},
	}
	agentReviewers = map[string][2]string{
		"agy":     {"~/.gemini/config/agents", "fmind-review-*.md"},
		"copilot": {"~/.copilot/agents", "fmind-review-*.agent.md"},
		"pi":      {"~/.pi/agent/agents", "fmind-review-*.md"},
	}
)

var baseDoctorTools = []string{"agy", "file", "git", "mise"}

func deployedMiseConfigPath(home string, getenv func(string) string) string {
	if fsx.IsRealHomeWith(home, getenv) && getenv != nil {
		if cfg := strings.TrimSpace(getenv("MISE_GLOBAL_CONFIG_FILE")); cfg != "" {
			return fsx.ExpandPath(cfg, home)
		}
		if cfgDir := strings.TrimSpace(getenv("MISE_CONFIG_DIR")); cfgDir != "" {
			return filepath.Join(fsx.ExpandPath(cfgDir, home), "config.toml")
		}
		if xdg := strings.TrimSpace(getenv("XDG_CONFIG_HOME")); xdg != "" && filepath.IsAbs(xdg) {
			return filepath.Join(xdg, "mise", "config.toml")
		}
	}
	return filepath.Join(home, ".config", "mise", "config.toml")
}

func loadMiseTools(home, src string, getenv func(string) string) []string {
	if home != "" {
		cfgPath := deployedMiseConfigPath(home, getenv)
		if raw, err := fsx.ReadRegularFollowingSafe(cfgPath, "mise config", 1<<20); err == nil {
			if fromMise, perr := miseutil.GlobalToolBinaries(raw, runtime.GOOS); perr == nil && len(fromMise) > 0 {
				return fromMise
			}
		}
	}
	if src != "" {
		if raw, err := fsx.ReadRootFile(src, filepath.Join("dot_config", "mise", "config.toml")); err == nil {
			if fromMise, perr := miseutil.GlobalToolBinaries(raw, runtime.GOOS); perr == nil && len(fromMise) > 0 {
				return fromMise
			}
		}
	}
	return nil
}

func resolveDoctorTools(home, src string, getenv func(string) string) []string {
	fromMise := loadMiseTools(home, src, getenv)
	merged := make([]string, 0, len(fromMise)+len(baseDoctorTools))
	merged = append(merged, fromMise...)
	merged = append(merged, baseDoctorTools...)
	slices.Sort(merged)
	return slices.Compact(merged)
}

func probeCmd(ctx context.Context, s *app.State, args []string, timeout time.Duration) (runner.CommandResult, string, error) {
	var res runner.CommandResult
	var err error
	if len(args) > 0 && args[0] == "git" {
		res, err = runner.RunGit(ctx, s.Runner, "", runner.RunOptions{Timeout: timeout, Check: false}, args[1:]...)
	} else {
		res, err = s.Runner.Run(ctx, args, runner.RunOptions{Timeout: timeout, Check: false})
	}
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return res, "", cerr
		}
		if _, isTimeout := errors.AsType[*errs.TimeoutError](err); isTimeout {
			return res, fmt.Sprintf("timed out (%gs)", timeout.Seconds()), nil
		}
		if detail := runner.DiagnosticLine(err.Error(), 160); detail != "" {
			return res, fmt.Sprintf("failed (%s)", detail), nil
		}
		return res, "failed", nil
	}
	return res, "", nil
}

func resolveMiseBinPaths(ctx context.Context, s *app.State, home string) (miseBin, misePath string, err error) {
	p, ok := s.Runner.Which("mise")
	if !ok {
		return "", "", nil
	}
	res, err := s.Runner.Run(ctx, []string{p, "-C", home, "bin-paths"}, runner.RunOptions{
		Dir:      home,
		UnsetEnv: miseutil.ConfigUnsetEnv,
		Timeout:  min(probeTimeoutFor(s), 15*time.Second),
		Check:    false,
	})
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return "", "", cerr
		}
		return "", "", nil
	}
	if res.ReturnCode == 0 {
		misePath = miseutil.ParseBinPaths(res.Stdout)
	}
	return p, misePath, nil
}

func toolVersionArgs(tool string) []string {
	if tool == "go" {
		return []string{"version"}
	}
	return []string{"--version"}
}

func checkSingleTool(ctx context.Context, s *app.State, tool, resolvedMiseBin, misePath, shimsDir string, deep bool) (CheckResult, error) {
	p, ok := s.Runner.Which(tool)
	if !ok {
		return CheckResult{Name: tool, Status: "fail", Details: "command not found", Condition: "missing"}, nil
	}
	if deep && tool != "mise" && resolvedMiseBin != "" && misePath != "" {
		rp, _ := filepath.EvalSymlinks(p)
		isShim := (rp != "" && rp == resolvedMiseBin) || (shimsDir != "" && fsx.IsWithin(shimsDir, fsx.EvalReal(p)))
		if isShim {
			if direct, found := fsx.LookInPath(tool, misePath); found {
				p = direct
			}
		}
	}
	if !deep {
		return CheckResult{Name: tool, Status: "pass", Details: "installed", Path: p, Condition: "healthy"}, nil
	}
	res, errMsg, cerr := probeCmd(ctx, s, append([]string{p}, toolVersionArgs(tool)...), probeTimeoutFor(s))
	if cerr != nil {
		return CheckResult{}, cerr
	}
	if errMsg != "" {
		return CheckResult{Name: tool, Status: "fail", Details: "capability probe " + errMsg, Path: p, Condition: "broken"}, nil
	}
	if res.ReturnCode == 0 {
		return CheckResult{Name: tool, Status: "pass", Details: "capability probe passed", Path: p, Condition: "healthy"}, nil
	}
	suffix := fmt.Sprintf(" (exit %d)", res.ReturnCode)
	if detail := res.Diagnostic(160); detail != "" {
		suffix = fmt.Sprintf(" (exit %d: %s)", res.ReturnCode, detail)
	}
	return CheckResult{Name: tool, Status: "fail", Details: "capability probe failed" + suffix, Path: p, Condition: "broken"}, nil
}

func toolResults(ctx context.Context, s *app.State, home, src string, deep bool) ([]CheckResult, error) {
	tools := resolveDoctorTools(home, src, s.Getenv)
	if !deep {
		out := make([]CheckResult, len(tools))
		for i, tool := range tools {
			out[i], _ = checkSingleTool(ctx, s, tool, "", "", "", false)
		}
		return out, nil
	}
	shimsDir := fsx.EvalReal(miseutil.ShimsDir(home, s.Getenv))
	miseBin, misePath, err := resolveMiseBinPaths(ctx, s, home)
	if err != nil {
		return nil, err
	}
	resolvedMiseBin := ""
	if miseBin != "" {
		resolvedMiseBin, _ = filepath.EvalSymlinks(miseBin)
	}
	return runner.RunParallel(ctx, probeConcurrency(), tools, func(c context.Context, tool string) (CheckResult, error) {
		return checkSingleTool(c, s, tool, resolvedMiseBin, misePath, shimsDir, true)
	})
}

func dockerResults(ctx context.Context, s *app.State) ([]CheckResult, error) {
	p, ok := s.Runner.Which("docker")
	if !ok {
		return []CheckResult{{Name: "docker", Status: "skip", Details: "not installed (optional)", Condition: "skipped"}}, nil
	}
	res, errMsg, cerr := probeCmd(ctx, s, []string{p, "info"}, probeTimeoutFor(s))
	if cerr != nil {
		return nil, cerr
	}
	if errMsg != "" {
		return []CheckResult{{Name: "docker", Status: "fail", Details: "service probe " + errMsg, Path: p, Condition: "broken"}}, nil
	}
	if res.ReturnCode == 0 {
		return []CheckResult{{Name: "docker", Status: "pass", Details: "running", Path: p, Condition: "healthy"}}, nil
	}
	return []CheckResult{{Name: "docker", Status: "warn", Details: "not running", Path: p, Condition: "stopped"}}, nil
}

func sameFile(a, b string) bool {
	ia, errA := os.Stat(a)
	ib, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(ia, ib)
}

func hasGlobMatch(dir, pattern string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if ok, _ := filepath.Match(pattern, e.Name()); ok {
			return true
		}
	}
	return false
}

func hasSkillDir(skillsDir string) bool {
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if info, err := os.Stat(filepath.Join(skillsDir, e.Name(), "SKILL.md")); err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	return false
}

func inspectAgent(home, name string) CheckResult {
	spec := agentHosts[name]
	shared := fsx.ExpandPath(sharedSkills, home)
	personaOK := sameFile(fsx.ExpandPath(spec[0], home), fsx.ExpandPath(sharedPersona, home))
	skillsTarget := spec[1]
	if skillsTarget == "" {
		skillsTarget = sharedSkills
	}
	skillsOK := sameFile(fsx.ExpandPath(skillsTarget, home), shared) && hasSkillDir(shared)
	var problems []string
	if !personaOK {
		problems = append(problems, "persona")
	}
	if !skillsOK {
		problems = append(problems, "skills")
	}
	if rev, ok := agentReviewers[name]; ok {
		if !hasGlobMatch(fsx.ExpandPath(rev[0], home), rev[1]) {
			problems = append(problems, "reviewers")
		}
	}
	if len(problems) > 0 {
		return CheckResult{Name: name, Status: "fail", Details: "discovery broken (" + strings.Join(problems, ",") + "); run chezmoi apply --force", Condition: "broken"}
	}
	return CheckResult{Name: name, Status: "pass", Details: "persona, skills, and reviewers configured", Condition: "healthy"}
}
