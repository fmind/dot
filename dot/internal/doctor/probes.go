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

	"golang.org/x/sync/errgroup"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/auth"
	"github.com/fmind/dot/dot/internal/buildinfo"
	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/policy"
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

func probeCmd(ctx context.Context, s *app.State, args []string, timeout time.Duration) (runner.CommandResult, string, error) {
	var unset []string
	if len(args) > 0 && args[0] == "git" {
		unset = runner.LocalGitEnvVars()
	}
	res, err := s.Runner.Run(ctx, args, runner.RunOptions{UnsetEnv: unset, Timeout: timeout, Check: false})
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

func resolveMiseBinPaths(ctx context.Context, s *app.State) (miseBin, misePath string, err error) {
	p, ok := s.Runner.Which("mise")
	if !ok {
		return "", "", nil
	}
	res, err := s.Runner.Run(ctx, []string{p, "bin-paths"}, runner.RunOptions{Timeout: min(probeTimeoutFor(s), 15*time.Second), Check: false})
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return "", "", cerr
		}
		return "", "", nil
	}
	if res.ReturnCode == 0 {
		misePath = fsx.ParseMiseBinPaths(res.Stdout)
	}
	return p, misePath, nil
}

func toolVersionArgs(tool string) []string {
	if tool == "go" {
		return []string{"version"}
	}
	return []string{"--version"}
}

func checkSingleTool(ctx context.Context, s *app.State, tool, resolvedMiseBin, misePath string, deep bool) (CheckResult, error) {
	p, ok := s.Runner.Which(tool)
	if !ok {
		return CheckResult{Name: tool, Status: "fail", Details: "command not found", Condition: "missing"}, nil
	}
	if deep && tool != "mise" && resolvedMiseBin != "" && misePath != "" {
		rp, _ := filepath.EvalSymlinks(p)
		if rp != "" && rp == resolvedMiseBin {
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

func toolResults(ctx context.Context, s *app.State, deep bool) ([]CheckResult, error) {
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
	resolvedMiseBin := ""
	if miseBin != "" {
		resolvedMiseBin, _ = filepath.EvalSymlinks(miseBin)
	}
	return runner.RunParallel(ctx, probeConcurrency(), policy.DoctorTools, func(c context.Context, tool string) (CheckResult, error) {
		return checkSingleTool(c, s, tool, resolvedMiseBin, misePath, true)
	})
}

type authSpec struct {
	label   string
	tool    string
	enabled bool
	fn      func(context.Context) (bool, *CheckResult, error)
}

func runAuthSpec(ctx context.Context, s *app.State, sp authSpec) (CheckResult, error) {
	if !sp.enabled {
		return CheckResult{Name: sp.label, Status: "skip", Details: "not configured in auth.login", Condition: "skipped"}, nil
	}
	toolPath, ok := s.Runner.Which(sp.tool)
	if !ok {
		return CheckResult{Name: sp.label, Status: "skip", Details: sp.tool + " not installed", Condition: "skipped"}, nil
	}
	ready, custom, err := sp.fn(ctx)
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return CheckResult{}, cerr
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
}

func formatScopeDiff(missing, excess, forbidden []string) string {
	var parts []string
	if len(missing) > 0 {
		parts = append(parts, "missing: "+strings.Join(missing, ", "))
	}
	if len(excess) > 0 {
		parts = append(parts, "excess: "+strings.Join(excess, ", "))
	}
	if len(forbidden) > 0 {
		parts = append(parts, "forbidden: "+strings.Join(forbidden, ", "))
	}
	return strings.Join(parts, "; ")
}

func authResults(ctx context.Context, s *app.State, cfg config.Config) ([]CheckResult, error) {
	specs := []authSpec{
		{
			label: "gh", tool: "gh", enabled: slices.Contains(cfg.Auth.Login, "github"),
			fn: func(c context.Context) (bool, *CheckResult, error) {
				entry, _, err := auth.GitHubStatus(c, s)
				if err != nil {
					return false, nil, err
				}
				if entry == nil {
					return false, nil, nil
				}
				diff, derr := auth.GitHubScopeDiff(entry, true, nil)
				if derr != nil {
					return false, nil, derr
				}
				if diff.HasGap() {
					return false, &CheckResult{
						Name:      "gh",
						Status:    "fail",
						Details:   "authenticated, scope mismatch (" + formatScopeDiff(diff.Missing, diff.Excess, diff.Forbidden) + ")",
						Condition: "scopes_mismatch",
					}, nil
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
				granted, ok, err := auth.WorkspaceGranted(c, s)
				if err != nil || !ok {
					return false, nil, err
				}
				diff := auth.WorkspaceScopeDiff(granted, cfg.Auth.Workspace.Scopes(), nil)
				if len(diff.Missing) > 0 || len(diff.Forbidden) > 0 {
					return false, &CheckResult{
						Name:      "gws",
						Status:    "fail",
						Details:   "authenticated, scope mismatch (" + formatScopeDiff(diff.Missing, nil, diff.Forbidden) + ")",
						Condition: "scopes_mismatch",
					}, nil
				}
				return true, nil, nil
			},
		},
	}
	return runner.RunParallel(ctx, probeConcurrency(), specs, func(c context.Context, sp authSpec) (CheckResult, error) {
		return runAuthSpec(c, s, sp)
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

type tagTreeStatus int

const (
	tagTreeUnknown tagTreeStatus = iota
	tagTreeClean
	tagTreeStale
)

var dotSourcePathspecs = []string{
	"dot/go.mod",
	"dot/go.sum",
	":(glob)dot/**/*.go",
	":(exclude,glob)dot/**/*_test.go",
	":(exclude,glob)dot/cmd/tasks/**",
	":(exclude,glob)dot/internal/testkit/**",
	":(glob)dot/cmd/**/*.json",
	":(glob)dot/internal/**/*.json",
	":(exclude,glob)dot/**/testdata/**",
}

func formatProbeFailure(label, errMsg string, res runner.CommandResult) string {
	if errMsg != "" {
		return label + " " + errMsg
	}
	detail := runner.DiagnosticLine(res.Stderr, 160)
	if detail == "" {
		detail = runner.DiagnosticLine(res.Stdout, 160)
	}
	if detail != "" {
		return fmt.Sprintf("%s failed (exit %d: %s)", label, res.ReturnCode, detail)
	}
	return fmt.Sprintf("%s failed (exit %d)", label, res.ReturnCode)
}

func probeBinaryVersion(ctx context.Context, s *app.State, name, binPath string) (ver, errDetail string, err error) {
	res, errMsg, cerr := probeCmd(ctx, s, []string{binPath, "--version"}, probeTimeoutFor(s))
	if cerr != nil {
		return "", "", cerr
	}
	if errMsg != "" || res.ReturnCode != 0 {
		return "", formatProbeFailure("version probe", errMsg, res), nil
	}
	line, _, _ := strings.Cut(strings.TrimSpace(res.Stdout), "\n")
	parsed, ok := strings.CutPrefix(strings.TrimSpace(line), name+" version ")
	if !ok || !buildinfo.ValidVersion(parsed) {
		return "", "", nil
	}
	return parsed, "", nil
}

func checkDotSourceAgainstRef(ctx context.Context, s *app.State, src, ref string) (tagTreeStatus, string, error) {
	if src == "" || ref == "" {
		return tagTreeUnknown, "", nil
	}
	if _, ok := s.Runner.Which("git"); !ok {
		return tagTreeUnknown, "git not installed", nil
	}
	diffArgs := append([]string{"git", "-C", src, "diff", "--quiet", ref, "--"}, dotSourcePathspecs...)
	diffRes, errMsg, cerr := probeCmd(ctx, s, diffArgs, probeTimeoutFor(s))
	if cerr != nil {
		return tagTreeUnknown, "", cerr
	}
	if errMsg != "" {
		return tagTreeUnknown, formatProbeFailure("git diff", errMsg, diffRes), nil
	}
	if diffRes.ReturnCode == 1 {
		return tagTreeStale, "", nil
	}
	if diffRes.ReturnCode != 0 {
		return tagTreeUnknown, formatProbeFailure("git diff", "", diffRes), nil
	}
	lsArgs := append([]string{"git", "-C", src, "ls-files", "--others", "--exclude-standard", "--"}, dotSourcePathspecs...)
	lsRes, errMsg, cerr := probeCmd(ctx, s, lsArgs, probeTimeoutFor(s))
	if cerr != nil {
		return tagTreeUnknown, "", cerr
	}
	if errMsg != "" || lsRes.ReturnCode != 0 {
		return tagTreeUnknown, formatProbeFailure("git ls-files", errMsg, lsRes), nil
	}
	if strings.TrimSpace(lsRes.Stdout) != "" {
		return tagTreeStale, "", nil
	}
	return tagTreeClean, "", nil
}

func checkDotCommittedDrift(ctx context.Context, s *app.State, src, rev string) (tagTreeStatus, string, error) {
	if src == "" || rev == "" {
		return tagTreeUnknown, "", nil
	}
	if _, ok := s.Runner.Which("git"); !ok {
		return tagTreeUnknown, "git not installed", nil
	}
	diffArgs := append([]string{"git", "-C", src, "diff", "--quiet", rev, "HEAD", "--"}, dotSourcePathspecs...)
	diffRes, errMsg, cerr := probeCmd(ctx, s, diffArgs, probeTimeoutFor(s))
	if cerr != nil {
		return tagTreeUnknown, "", cerr
	}
	if errMsg != "" {
		return tagTreeUnknown, formatProbeFailure("git diff", errMsg, diffRes), nil
	}
	if diffRes.ReturnCode == 1 {
		return tagTreeStale, "", nil
	}
	if diffRes.ReturnCode != 0 {
		return tagTreeUnknown, formatProbeFailure("git diff", "", diffRes), nil
	}
	return tagTreeClean, "", nil
}

func verifyRefFreshness(name, binPath, cleanMsg string, refCheck func() (tagTreeStatus, string, error)) (CheckResult, error) {
	status := tagTreeUnknown
	detail := ""
	if refCheck != nil {
		var err error
		status, detail, err = refCheck()
		if err != nil {
			return CheckResult{}, err
		}
	}
	switch status {
	case tagTreeClean:
		return CheckResult{Name: name, Status: "pass", Details: cleanMsg, Path: binPath, Condition: "healthy"}, nil
	case tagTreeStale:
		return CheckResult{Name: name, Status: "fail", Details: "STALE: installed binary differs from source; run mise run deploy", Path: binPath, Condition: "stale"}, nil
	default:
		details := "could not verify source tree against git ref"
		if detail != "" {
			details += ": " + detail
		}
		return CheckResult{Name: name, Status: "fail", Details: details, Path: binPath, Condition: "broken"}, nil
	}
}

func readBinaryVersion(ctx context.Context, s *app.State, name, binPath string, meta buildinfo.BinaryMeta) (ver, errDetail string, err error) {
	if buildinfo.Version != "" {
		if exe, exeErr := os.Executable(); exeErr == nil && sameFile(exe, binPath) {
			return strings.TrimPrefix(strings.TrimSpace(buildinfo.Version), "v"), "", nil
		}
	}
	if meta.VCSRevision == "" && meta.ModuleVersion != "" {
		return meta.ModuleVersion, "", nil
	}
	return probeBinaryVersion(ctx, s, name, binPath)
}

func checkBinaryFreshness(
	ctx context.Context,
	s *app.State,
	name, binPath, src, sourceVer string,
	refCheck func(ref string) (tagTreeStatus, string, error),
	committedCheck func(rev string) (tagTreeStatus, string, error),
) (CheckResult, error) {
	if _, err := os.Stat(binPath); err != nil {
		return CheckResult{Name: name, Status: "fail", Details: "STALE: installed binary is missing; run mise run deploy", Path: binPath, Condition: "stale"}, nil //nolint:nilerr // report missing binary as a doctor check result
	}
	meta, err := buildinfo.ReadBinaryMeta(binPath)
	if err != nil {
		return CheckResult{Name: name, Status: "fail", Details: "could not verify installed Go binary", Path: binPath, Condition: "broken"}, nil //nolint:nilerr // report unreadable binary as a doctor check result
	}
	if !meta.IsGoBinary {
		return CheckResult{Name: name, Status: "fail", Details: "STALE: installed binary is not a Go build; run mise run deploy", Path: binPath, Condition: "stale"}, nil
	}
	ver, errDetail, err := readBinaryVersion(ctx, s, name, binPath, meta)
	if err != nil {
		return CheckResult{}, err
	}
	if errDetail != "" {
		return CheckResult{Name: name, Status: "fail", Details: "could not verify installed Go binary: " + errDetail, Path: binPath, Condition: "broken"}, nil
	}
	if ver == "" || (ver == "dev" && meta.VCSRevision == "") {
		return CheckResult{Name: name, Status: "fail", Details: "STALE: installed binary is missing build metadata; run mise run deploy", Path: binPath, Condition: "stale"}, nil
	}
	if sourceVer != "" && ver != sourceVer {
		return CheckResult{Name: name, Status: "fail", Details: "STALE: installed version differs from source", Path: binPath, Condition: "stale"}, nil
	}
	if meta.VCSRevision != "" {
		return checkVCSBinaryFreshness(name, binPath, meta, refCheck, committedCheck)
	}
	if src != "" && sourceVer == "" {
		return CheckResult{Name: name, Status: "fail", Details: "could not read git tag to verify installed release binary", Path: binPath, Condition: "broken"}, nil
	}
	var check func() (tagTreeStatus, string, error)
	if refCheck != nil {
		check = func() (tagTreeStatus, string, error) { return refCheck("v" + sourceVer) }
	}
	return verifyRefFreshness(name, binPath, "installed release binary matches git tag", check)
}

func checkVCSBinaryFreshness(
	name, binPath string,
	meta buildinfo.BinaryMeta,
	refCheck func(ref string) (tagTreeStatus, string, error),
	committedCheck func(rev string) (tagTreeStatus, string, error),
) (CheckResult, error) {
	if meta.VCSModified {
		return checkDirtyBinaryFreshness(name, binPath, meta.VCSRevision, committedCheck)
	}
	var check func() (tagTreeStatus, string, error)
	if refCheck != nil {
		check = func() (tagTreeStatus, string, error) { return refCheck(meta.VCSRevision) }
	}
	return verifyRefFreshness(name, binPath, "installed Go binary matches source", check)
}

func checkDirtyBinaryFreshness(name, binPath, rev string, committedCheck func(rev string) (tagTreeStatus, string, error)) (CheckResult, error) {
	dirtyWarn := CheckResult{
		Name:      name,
		Status:    "warn",
		Details:   "installed binary was built from uncommitted changes; commit and run mise run deploy to verify freshness",
		Path:      binPath,
		Condition: "dirty",
	}
	if committedCheck == nil {
		return dirtyWarn, nil
	}
	status, detail, cerr := committedCheck(rev)
	if cerr != nil {
		return CheckResult{}, cerr
	}
	switch status {
	case tagTreeStale:
		return CheckResult{Name: name, Status: "fail", Details: "STALE: installed binary differs from committed source; run mise run deploy", Path: binPath, Condition: "stale"}, nil
	case tagTreeUnknown:
		details := "could not verify committed source drift"
		if detail != "" {
			details += ": " + detail
		}
		return CheckResult{Name: name, Status: "fail", Details: details, Path: binPath, Condition: "broken"}, nil
	default:
		return dirtyWarn, nil
	}
}

func isRegularFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
}

func checkInstalledBinaries(ctx context.Context, s *app.State, home, src string) ([]CheckResult, error) {
	sourceVer := ""
	if _, ok := s.Runner.Which("git"); ok {
		tagRes, tagErrMsg, tagCerr := probeCmd(ctx, s, []string{"git", "-C", src, "describe", "--tags", "--abbrev=0", "--match", "v*"}, probeTimeoutFor(s))
		if tagCerr != nil {
			return nil, tagCerr
		}
		if tagErrMsg == "" && tagRes.ReturnCode == 0 {
			sourceVer = strings.TrimPrefix(strings.TrimSpace(tagRes.Stdout), "v")
		}
	}
	refCheck := func(ref string) (tagTreeStatus, string, error) {
		return checkDotSourceAgainstRef(ctx, s, src, ref)
	}
	committedCheck := func(rev string) (tagTreeStatus, string, error) {
		return checkDotCommittedDrift(ctx, s, src, rev)
	}
	dotRes, err := checkBinaryFreshness(ctx, s, "dot", filepath.Join(home, ".local", "bin", "dot"), src, sourceVer, refCheck, committedCheck)
	if err != nil {
		return nil, err
	}
	return []CheckResult{dotRes}, nil
}

func installedBinaryResults(ctx context.Context, s *app.State, home, src string) ([]CheckResult, error) {
	dotDir := filepath.Join(src, "dot")
	if !isRegularFile(filepath.Join(dotDir, "go.mod")) {
		return []CheckResult{{Name: "dot", Status: "skip", Details: "chezmoi source is not a Go dot checkout", Condition: "skipped"}}, nil
	}
	rev, _ := buildinfo.CurrentVCS()
	if rev == "" && buildinfo.EffectiveVersion() == "dev" {
		return []CheckResult{{Name: "dot", Status: "skip", Details: "running from a source checkout; check the deployed dot instead", Condition: "skipped"}}, nil
	}
	return checkInstalledBinaries(ctx, s, home, src)
}

func installResults(ctx context.Context, s *app.State, home, src string, hasChezmoi bool) ([]CheckResult, error) {
	if !hasChezmoi {
		return []CheckResult{{Name: "dot", Status: "skip", Details: "chezmoi not installed", Condition: "skipped"}}, nil
	}
	if src == "" {
		return []CheckResult{{Name: "dot", Status: "warn", Details: "could not resolve chezmoi source", Condition: "unknown"}}, nil
	}
	var results []CheckResult
	var czCfg CheckResult
	var hasCzCfg bool
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		var rerr error
		results, rerr = installedBinaryResults(gctx, s, home, src)
		return rerr
	})
	g.Go(func() error {
		var rerr error
		czCfg, hasCzCfg, rerr = chezmoiConfigResult(gctx, s, home, src)
		return rerr
	})
	if err := g.Wait(); err != nil {
		return nil, err
	}
	if hasCzCfg {
		results = append(results, czCfg)
	}
	return results, nil
}

func chezmoiConfigResult(ctx context.Context, s *app.State, home, source string) (CheckResult, bool, error) {
	if !lexists(filepath.Join(source, ".chezmoi.toml.tmpl")) {
		return CheckResult{}, false, nil
	}
	cfg := fsx.ExpandPath("~/.config/chezmoi/chezmoi.toml", home)
	info, err := os.Stat(cfg)
	if err != nil || !info.Mode().IsRegular() {
		return CheckResult{}, false, nil //nolint:nilerr // optional chezmoi config may not exist yet
	}
	if _, ok := s.Runner.Which("git"); !ok {
		return CheckResult{}, false, nil
	}
	res, errMsg, cerr := probeCmd(ctx, s, []string{"git", "-C", source, "log", "-1", "--format=%ct", "--", ".chezmoi.toml.tmpl"}, probeTimeoutFor(s))
	if cerr != nil {
		return CheckResult{}, false, cerr
	}
	if errMsg != "" || res.ReturnCode != 0 {
		return CheckResult{}, false, nil
	}
	ts, err := strconv.ParseInt(strings.TrimSpace(res.Stdout), 10, 64)
	if err != nil {
		return CheckResult{}, false, nil //nolint:nilerr // ignore unparsable git timestamp for optional check
	}
	if ts > info.ModTime().Unix() {
		return CheckResult{Name: "chezmoi-config", Status: "warn", Details: "template updated since last init; run chezmoi init", Path: cfg, Condition: "stale"}, true, nil
	}
	return CheckResult{Name: "chezmoi-config", Status: "pass", Details: "up to date with .chezmoi.toml.tmpl", Path: cfg, Condition: "healthy"}, true, nil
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
