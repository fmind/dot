package doctor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/auth"
	"github.com/fmind/dot/dot/internal/buildinfo"
	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/policy"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/state"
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

func probeCmd(ctx context.Context, s *state.State, args []string, timeout time.Duration) (runner.CommandResult, string, error) {
	var unset []string
	if len(args) > 0 && args[0] == "git" {
		unset = runner.LocalGitEnvVars()
	}
	res, err := s.Runner.Run(ctx, args, runner.RunOptions{UnsetEnv: unset, Timeout: timeout, Check: false})
	if err != nil {
		if errors.Is(err, context.Canceled) || ctx.Err() != nil {
			return res, "", context.Canceled
		}
		if _, isTimeout := errors.AsType[*errs.TimeoutError](err); isTimeout {
			return res, fmt.Sprintf("timed out (%gs)", timeout.Seconds()), nil
		}
		return res, "failed", nil
	}
	return res, "", nil
}

func resolveMiseBinPaths(ctx context.Context, s *state.State) (miseBin, misePath string, err error) {
	p, ok := s.Runner.Which("mise")
	if !ok {
		return "", "", nil
	}
	res, errMsg, cerr := probeCmd(ctx, s, []string{p, "bin-paths"}, 15*time.Second)
	if cerr != nil {
		return "", "", cerr
	}
	if errMsg == "" && res.ReturnCode == 0 {
		misePath = fsx.ParseMiseBinPaths(res.Stdout)
	}
	return p, misePath, nil
}

func checkSingleTool(ctx context.Context, s *state.State, tool, miseBin, misePath string, deep bool) (CheckResult, error) {
	p, ok := s.Runner.Which(tool)
	if !ok {
		return CheckResult{Name: tool, Status: "fail", Details: "command not found", Condition: "missing"}, nil
	}
	if deep && tool != "mise" && miseBin != "" && misePath != "" {
		rp, _ := filepath.EvalSymlinks(p)
		rm, _ := filepath.EvalSymlinks(miseBin)
		if rp != "" && rp == rm {
			if direct, found := fsx.LookInPath(tool, misePath); found {
				p = direct
			}
		}
	}
	if !deep {
		return CheckResult{Name: tool, Status: "pass", Details: "installed", Path: p, Condition: "healthy"}, nil
	}
	res, errMsg, cerr := probeCmd(ctx, s, []string{p, "--version"}, probeTimeout)
	if cerr != nil {
		return CheckResult{}, cerr
	}
	if errMsg != "" {
		return CheckResult{Name: tool, Status: "fail", Details: "capability probe " + errMsg, Path: p, Condition: "broken"}, nil
	}
	if res.ReturnCode == 0 {
		return CheckResult{Name: tool, Status: "pass", Details: "capability probe passed", Path: p, Condition: "healthy"}, nil
	}
	detail := runner.DiagnosticLine(res.Stderr, 160)
	if detail == "" {
		detail = runner.DiagnosticLine(res.Stdout, 160)
	}
	suffix := fmt.Sprintf(" (exit %d)", res.ReturnCode)
	if detail != "" {
		suffix = fmt.Sprintf(" (exit %d: %s)", res.ReturnCode, detail)
	}
	return CheckResult{Name: tool, Status: "fail", Details: "capability probe failed" + suffix, Path: p, Condition: "broken"}, nil
}

func toolResults(ctx context.Context, s *state.State, deep bool) ([]CheckResult, error) {
	if !deep {
		out := make([]CheckResult, len(policy.DoctorTools))
		for i, tool := range policy.DoctorTools {
			out[i], _ = checkSingleTool(ctx, s, tool, "", "", false)
		}
		return out, nil
	}
	miseBin, misePath, err := resolveMiseBinPaths(ctx, s)
	if err != nil {
		return nil, err
	}
	return runner.RunParallel(ctx, probeConcurrency, policy.DoctorTools, func(c context.Context, tool string) (CheckResult, error) {
		return checkSingleTool(c, s, tool, miseBin, misePath, true)
	})
}

func authResults(ctx context.Context, s *state.State) ([]CheckResult, error) {
	cfg, err := s.Config()
	if err != nil {
		return []CheckResult{{Name: "authentication", Status: "fail", Details: err.Error(), Condition: "broken"}}, nil //nolint:nilerr // surface auth error as broken doctor check
	}
	type spec struct {
		label   string
		tool    string
		enabled bool
		fn      func(context.Context) (bool, *CheckResult, error)
	}
	specs := []spec{
		{
			label: "gh", tool: "gh", enabled: slices.Contains(cfg.Auth.Login, "github"),
			fn: func(c context.Context) (bool, *CheckResult, error) {
				entry, err := auth.GitHubStatus(c, s)
				if err != nil {
					return false, nil, err
				}
				ready, err := auth.GitHubReady(entry, true, nil)
				if err != nil || !ready {
					return false, nil, err
				}
				if !auth.GitHubTokenPlaintext(entry) {
					return true, nil, nil
				}
				if auth.GitHubPlaintextHeadlessOK(entry) {
					return true, &CheckResult{Name: "gh", Status: "pass", Details: "authenticated (headless 0600 hosts.yml)", Condition: "healthy"}, nil
				}
				return true, &CheckResult{Name: "gh", Status: "warn", Details: "authenticated; token in plaintext hosts.yml: unlock the system keyring, then run gh auth logout and dot login github", Condition: "insecure"}, nil
			},
		},
		{
			label: "gcloud", tool: "gcloud", enabled: slices.Contains(cfg.Auth.Login, "gcp"),
			fn: func(c context.Context) (bool, *CheckResult, error) {
				ok, err := auth.GcloudReady(c, s, auth.GcloudCLITokenCmd())
				return ok, nil, err
			},
		},
		{
			label: "gcloud-adc", tool: "gcloud", enabled: slices.Contains(cfg.Auth.Login, "gcp"),
			fn: func(c context.Context) (bool, *CheckResult, error) {
				ok, err := auth.ADCReady(c, s)
				return ok, nil, err
			},
		},
		{
			label: "gws", tool: "gws", enabled: slices.Contains(cfg.Auth.Login, "workspace"),
			fn: func(c context.Context) (bool, *CheckResult, error) {
				ok, err := auth.WorkspaceReady(c, s, nil)
				return ok, nil, err
			},
		},
	}
	return runner.RunParallel(ctx, probeConcurrency, specs, func(c context.Context, sp spec) (CheckResult, error) {
		if !sp.enabled {
			return CheckResult{Name: sp.label, Status: "skip", Details: "not configured in auth.login", Condition: "skipped"}, nil
		}
		toolPath, ok := s.Runner.Which(sp.tool)
		if !ok {
			return CheckResult{Name: sp.label, Status: "skip", Details: sp.tool + " not installed", Condition: "skipped"}, nil
		}
		ready, custom, err := sp.fn(c)
		if err != nil {
			if errors.Is(err, context.Canceled) || c.Err() != nil {
				return CheckResult{}, c.Err()
			}
			if _, isTimeout := errors.AsType[*errs.TimeoutError](err); isTimeout {
				return CheckResult{Name: sp.label, Status: "fail", Details: "auth check timed out; state unknown", Path: toolPath, Condition: "broken"}, nil
			}
			return CheckResult{Name: sp.label, Status: "fail", Details: fmt.Sprintf("auth check failed (%v)", err), Path: toolPath, Condition: "broken"}, nil
		}
		if custom != nil {
			custom.Path = toolPath
			return *custom, nil
		}
		if ready {
			return CheckResult{Name: sp.label, Status: "pass", Details: "authenticated", Path: toolPath, Condition: "healthy"}, nil
		}
		return CheckResult{Name: sp.label, Status: "fail", Details: "NOT authenticated", Path: toolPath, Condition: "unauthenticated"}, nil
	})
}

func dockerResults(ctx context.Context, s *state.State) ([]CheckResult, error) {
	p, ok := s.Runner.Which("docker")
	if !ok {
		return []CheckResult{{Name: "docker", Status: "skip", Details: "not installed (optional)", Condition: "skipped"}}, nil
	}
	res, errMsg, cerr := probeCmd(ctx, s, []string{"docker", "info"}, probeTimeout)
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

func checkBinaryFreshness(name, binPath, sourceDotDir, sourceVersion, sourceDigest string) CheckResult {
	if _, err := os.Stat(binPath); err != nil {
		return CheckResult{Name: name, Status: "fail", Details: "STALE: installed binary is missing; run mise run deploy", Path: binPath, Condition: "stale"}
	}
	ver, dig, isGo, err := buildinfo.ReadBinaryMeta(binPath)
	if err != nil {
		return CheckResult{Name: name, Status: "fail", Details: "could not verify installed Go binary", Path: binPath, Condition: "broken"}
	}
	if !isGo {
		return CheckResult{Name: name, Status: "fail", Details: "STALE: installed binary is not a Go build; run mise run deploy", Path: binPath, Condition: "stale"}
	}
	if ver == "" || (ver == "dev" && dig == "") {
		return CheckResult{Name: name, Status: "fail", Details: "STALE: installed binary is missing build metadata; run mise run deploy", Path: binPath, Condition: "stale"}
	}
	if sourceDotDir != "" && sourceVersion == "" && sourceDigest == "" {
		return CheckResult{Name: name, Status: "fail", Details: "could not determine source version or digest to verify installed binary", Path: binPath, Condition: "broken"}
	}
	if sourceDigest != "" && dig != "" && dig != sourceDigest {
		return CheckResult{Name: name, Status: "fail", Details: "STALE: installed binary differs from source; run mise run deploy", Path: binPath, Condition: "stale"}
	}
	if sourceVersion != "" && ver != sourceVersion {
		return CheckResult{Name: name, Status: "fail", Details: "STALE: installed version differs from source", Path: binPath, Condition: "stale"}
	}
	if sourceDotDir != "" && dig == "" {
		if sourceVersion == "" {
			return CheckResult{Name: name, Status: "fail", Details: "could not read git tag to verify installed release binary", Path: binPath, Condition: "broken"}
		}
		return CheckResult{Name: name, Status: "pass", Details: "installed release binary matches git tag", Path: binPath, Condition: "healthy"}
	}
	return CheckResult{Name: name, Status: "pass", Details: "installed Go binary matches source", Path: binPath, Condition: "healthy"}
}

func installResults(ctx context.Context, s *state.State) ([]CheckResult, error) {
	home := s.HomeDir()
	if _, ok := s.Runner.Which("chezmoi"); !ok {
		return []CheckResult{{Name: "dot", Status: "skip", Details: "chezmoi not installed", Condition: "skipped"}}, nil
	}
	srcRes, errMsg, cerr := probeCmd(ctx, s, []string{"chezmoi", "source-path"}, probeTimeout)
	if cerr != nil {
		return nil, cerr
	}
	src := ""
	if errMsg == "" && srcRes.ReturnCode == 0 {
		src = strings.TrimSpace(srcRes.Stdout)
	}
	if src == "" || strings.Contains(src, "\n") {
		return []CheckResult{{Name: "dot", Status: "warn", Details: "could not resolve chezmoi source", Condition: "unknown"}}, nil
	}
	var results []CheckResult
	dotDir := filepath.Join(src, "dot")
	goMod := filepath.Join(dotDir, "go.mod")
	if info, err := os.Stat(goMod); err != nil || !info.Mode().IsRegular() {
		results = append(results, CheckResult{Name: "dot", Status: "skip", Details: "chezmoi source is not a Go dot checkout", Condition: "skipped"})
	} else if buildinfo.Stamp == "" && buildinfo.EffectiveVersion() == "dev" {
		results = append(results, CheckResult{Name: "dot", Status: "skip", Details: "running from a source checkout; check the deployed dot instead", Condition: "skipped"})
	} else {
		sourceVer := ""
		if _, ok := s.Runner.Which("git"); ok {
			tagRes, tagErrMsg, tagCerr := probeCmd(ctx, s, []string{"git", "-C", src, "describe", "--tags", "--abbrev=0", "--match", "v*"}, probeTimeout)
			if tagCerr != nil {
				return nil, tagCerr
			}
			if tagErrMsg == "" && tagRes.ReturnCode == 0 {
				sourceVer = strings.TrimPrefix(strings.TrimSpace(tagRes.Stdout), "v")
			}
		}
		sourceDig, digErr := buildinfo.ComputeSourceDigest(dotDir)
		if digErr != nil {
			results = append(results, CheckResult{Name: "dot", Status: "fail", Details: "could not hash Go source tree", Condition: "broken"})
		} else {
			dotBin := filepath.Join(home, ".local", "bin", "dot")
			wsBin := filepath.Join(home, ".local", "bin", "with-secret")
			results = append(results, checkBinaryFreshness("dot", dotBin, dotDir, sourceVer, sourceDig))
			results = append(results, checkBinaryFreshness("with-secret", wsBin, dotDir, sourceVer, sourceDig))
		}
	}
	czCfg, cerr := chezmoiConfigResult(ctx, s, home, src)
	if cerr != nil {
		return nil, cerr
	}
	if czCfg != nil {
		results = append(results, *czCfg)
	}
	return results, nil
}

func chezmoiConfigResult(ctx context.Context, s *state.State, home, source string) (*CheckResult, error) {
	if !lexists(filepath.Join(source, ".chezmoi.toml.tmpl")) {
		return nil, nil
	}
	cfg := config.ExpandPath("~/.config/chezmoi/chezmoi.toml", home)
	info, err := os.Stat(cfg)
	if err != nil || !info.Mode().IsRegular() {
		return nil, nil //nolint:nilerr // optional chezmoi config may not exist yet
	}
	if _, ok := s.Runner.Which("git"); !ok {
		return nil, nil
	}
	res, errMsg, cerr := probeCmd(ctx, s, []string{"git", "-C", source, "log", "-1", "--format=%ct", "--", ".chezmoi.toml.tmpl"}, probeTimeout)
	if cerr != nil {
		return nil, cerr
	}
	if errMsg != "" || res.ReturnCode != 0 {
		return nil, nil
	}
	ts, err := strconv.ParseInt(strings.TrimSpace(res.Stdout), 10, 64)
	if err != nil {
		return nil, nil //nolint:nilerr // ignore unparsable git timestamp for optional check
	}
	if ts > info.ModTime().Unix() {
		return &CheckResult{Name: "chezmoi-config", Status: "warn", Details: "template updated since last init; run chezmoi init", Path: cfg, Condition: "stale"}, nil
	}
	return &CheckResult{Name: "chezmoi-config", Status: "pass", Details: "up to date with .chezmoi.toml.tmpl", Path: cfg, Condition: "healthy"}, nil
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
	shared := config.ExpandPath(sharedSkills, home)
	personaOK := sameFile(config.ExpandPath(spec[0], home), config.ExpandPath(sharedPersona, home))
	skillsTarget := spec[1]
	if skillsTarget == "" {
		skillsTarget = sharedSkills
	}
	skillsOK := sameFile(config.ExpandPath(skillsTarget, home), shared) && hasSkillDir(shared)
	var problems []string
	if !personaOK {
		problems = append(problems, "persona")
	}
	if !skillsOK {
		problems = append(problems, "skills")
	}
	if rev, ok := agentReviewers[name]; ok {
		if !hasGlobMatch(config.ExpandPath(rev[0], home), rev[1]) {
			problems = append(problems, "reviewers")
		}
	}
	if len(problems) > 0 {
		return CheckResult{Name: name, Status: "fail", Details: "discovery broken (" + strings.Join(problems, ",") + "); run chezmoi apply --force", Condition: "broken"}
	}
	return CheckResult{Name: name, Status: "pass", Details: "persona, skills, and reviewers configured", Condition: "healthy"}
}
