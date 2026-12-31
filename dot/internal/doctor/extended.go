package doctor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/contextbudget"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/trust"
)

const (
	sharedPersona      = "~/.agents/AGENTS.md"
	sharedSkills       = "~/.agents/skills"
	sourceProbeTimeout = 10 * time.Second
)

type agentSpec struct {
	name             string
	persona          string
	skills           string
	reviewersDir     string
	reviewersPattern string
}

var agentSpecs = []agentSpec{
	{
		name:             "agy",
		persona:          "~/.gemini/GEMINI.md",
		skills:           "~/.gemini/config/skills",
		reviewersDir:     "~/.gemini/config/agents",
		reviewersPattern: "fmind-review-*.md",
	},
	{
		name:             "copilot",
		persona:          "~/.copilot/copilot-instructions.md",
		reviewersDir:     "~/.copilot/agents",
		reviewersPattern: "fmind-review-*.agent.md",
	},
	{
		name:             "pi",
		persona:          "~/.pi/agent/AGENTS.md",
		reviewersDir:     "~/.pi/agent/agents",
		reviewersPattern: "fmind-review-*.md",
	},
}

func probeGitCmd(ctx context.Context, s *app.State, args []string, timeout time.Duration) (runner.CommandResult, string, error) {
	res, err := runner.RunGit(ctx, s.Runner, "", runner.RunOptions{Timeout: timeout}, args...)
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

func formatProbeFailure(label string, res runner.CommandResult) string {
	if detail := res.Diagnostic(160); detail != "" {
		return fmt.Sprintf("%s failed (exit %d: %s)", label, res.ReturnCode, detail)
	}
	return fmt.Sprintf("%s failed (exit %d)", label, res.ReturnCode)
}

func probeChezmoiSource(ctx context.Context, s *app.State, home string) (src string, hasChezmoi bool, err error) {
	if s.Runner != nil {
		_, hasChezmoi = s.Runner.Which("chezmoi")
	}
	if raw := strings.TrimSpace(s.Getenv("CHEZMOI_SOURCE_DIR")); raw != "" {
		abs, aerr := filepath.Abs(fsx.ExpandPath(raw, home))
		if aerr != nil {
			return "", hasChezmoi, aerr
		}
		return fsx.EvalReal(abs), hasChezmoi, nil
	}
	if !hasChezmoi {
		return "", false, nil
	}
	res, err := s.Runner.Run(ctx, []string{"chezmoi", "source-path"}, runner.RunOptions{Timeout: sourceProbeTimeout})
	if cerr := runner.CanceledErr(ctx, err); cerr != nil {
		return "", true, cerr
	}
	if err != nil || res.ReturnCode != 0 {
		return "", true, nil //nolint:nilerr // report unresolved source when chezmoi probe fails
	}
	cand := strings.TrimSpace(res.Stdout)
	if cand == "" || strings.Contains(cand, "\n") {
		return "", true, nil
	}
	return fsx.EvalReal(cand), true, nil
}

func isLiteralSSHPublicKey(keyPath string) bool {
	if strings.HasPrefix(keyPath, "key::") {
		return true
	}
	for _, prefix := range []string{"ecdsa-sha2-", "sk-ecdsa-", "sk-ssh-", "ssh-"} {
		if strings.HasPrefix(keyPath, prefix) {
			return true
		}
	}
	return false
}

func gitSigningResult(ctx context.Context, s *app.State, home string) (CheckResult, error) {
	if _, ok := s.Runner.Which("git"); !ok {
		return CheckResult{Name: "git-signing", Status: "skip", Details: "git not installed", Condition: "skipped"}, nil
	}
	args := []string{"config", "--global", "--includes", "--get-regexp", `^(gpg\.format|commit\.gpgsign|user\.signingkey)$`}
	res, errMsg, cerr := probeGitCmd(ctx, s, args, probeTimeout)
	if cerr != nil {
		return CheckResult{}, cerr
	}
	if errMsg != "" {
		return CheckResult{Name: "git-signing", Status: "warn", Details: "git signing check " + errMsg, Condition: "unconfigured"}, nil
	}
	vals := make(map[string]string, 3)
	for line := range strings.SplitSeq(res.Stdout, "\n") {
		rawKey, rawVal, ok := strings.Cut(line, " ")
		if !ok {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(rawKey))
		if k == "gpg.format" || k == "commit.gpgsign" || k == "user.signingkey" {
			vals[k] = strings.TrimSpace(rawVal)
		}
	}
	var missing []string
	if !strings.EqualFold(vals["gpg.format"], "ssh") {
		missing = append(missing, "gpg.format=ssh")
	}
	if !strings.EqualFold(vals["commit.gpgsign"], "true") {
		missing = append(missing, "commit.gpgsign=true")
	}
	keyPath := strings.TrimSpace(vals["user.signingkey"])
	if keyPath == "" {
		missing = append(missing, "user.signingkey")
	}
	if res.ReturnCode != 0 && res.ReturnCode != 1 {
		return CheckResult{Name: "git-signing", Status: "fail", Details: formatProbeFailure("git config", res), Condition: "broken"}, nil
	}
	if len(missing) > 0 {
		return CheckResult{Name: "git-signing", Status: "warn", Details: "incomplete SSH signing config (" + strings.Join(missing, ", ") + ")", Condition: "unconfigured"}, nil
	}
	if isLiteralSSHPublicKey(keyPath) {
		payload := keyPath
		if cut, ok := strings.CutPrefix(keyPath, "key::"); ok {
			payload = cut
		}
		if strings.TrimSpace(payload) == "" {
			return CheckResult{Name: "git-signing", Status: "fail", Details: "configured literal signing key is empty", Condition: "missing"}, nil
		}
		return CheckResult{Name: "git-signing", Status: "pass", Details: "ssh signing enabled (literal key::)", Condition: "healthy"}, nil
	}
	expanded := fsx.ExpandPath(keyPath, home)
	info, err := os.Stat(expanded)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return CheckResult{Name: "git-signing", Status: "fail", Details: "configured signing key missing", Path: report.DisplayPathInHome(expanded, home), Condition: "missing"}, nil
		}
		return CheckResult{Name: "git-signing", Status: "fail", Details: "unable to inspect configured signing key: " + err.Error(), Path: report.DisplayPathInHome(expanded, home), Condition: "broken"}, nil
	}
	if !info.Mode().IsRegular() {
		return CheckResult{Name: "git-signing", Status: "fail", Details: "configured signing key is not a regular file", Path: report.DisplayPathInHome(expanded, home), Condition: "insecure"}, nil
	}
	return CheckResult{Name: "git-signing", Status: "pass", Details: "ssh signing enabled (" + report.DisplayPathInHome(expanded, home) + ")", Condition: "healthy"}, nil
}

func resolveSkillLinkTarget(catalog, rawTarget string) string {
	target := rawTarget
	if !filepath.IsAbs(target) {
		target = filepath.Join(catalog, target)
	}
	return fsx.EvalRealAncestor(target)
}

func checkSkillLinksDrift(home, src string) []string {
	if src == "" {
		return nil
	}
	skillsRoot := filepath.Join(fsx.EvalReal(src), "skills")
	entries, err := os.ReadDir(skillsRoot)
	if err != nil {
		return nil
	}
	catalog := filepath.Join(home, ".agents", "skills")
	var drifted []string
	active := make(map[string]struct{})
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if info, serr := os.Lstat(filepath.Join(skillsRoot, name, "SKILL.md")); serr != nil || !info.Mode().IsRegular() {
			continue
		}
		active[name] = struct{}{}
		link := filepath.Join(catalog, name)
		got, lerr := os.Readlink(link)
		if lerr != nil || resolveSkillLinkTarget(catalog, got) != filepath.Join(skillsRoot, name) {
			drifted = append(drifted, "~/.agents/skills/"+name)
		}
	}
	if catEntries, cerr := os.ReadDir(catalog); cerr == nil {
		for _, e := range catEntries {
			name := e.Name()
			if _, ok := active[name]; ok {
				continue
			}
			full := filepath.Join(catalog, name)
			if target, lerr := os.Readlink(full); lerr == nil && resolveSkillLinkTarget(catalog, target) == filepath.Join(skillsRoot, name) {
				drifted = append(drifted, "~/.agents/skills/"+name)
			}
		}
	}
	return drifted
}

func checkChezmoiStatus(ctx context.Context, s *app.State, home, src string) ([]string, error) {
	args := []string{"chezmoi", "status", "--source", src, "--destination", home, "--exclude", "scripts"}
	res, err := s.Runner.Run(ctx, args, runner.RunOptions{Timeout: probeTimeout})
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return nil, cerr
		}
		return nil, err
	}
	if res.ReturnCode != 0 {
		return nil, errors.New(formatProbeFailure("chezmoi status", res))
	}
	var drifted []string
	for line := range strings.SplitSeq(res.Stdout, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		target := strings.TrimSpace(line)
		if len(line) > 2 {
			target = strings.TrimSpace(line[2:])
		}
		if target != "" {
			drifted = append(drifted, target)
		}
	}
	return drifted, nil
}

func syncResults(ctx context.Context, s *app.State, home, src string, hasChezmoi bool) ([]CheckResult, error) {
	srcExists := false
	if src != "" {
		if info, err := os.Stat(src); err == nil && info.IsDir() {
			srcExists = true
		}
	}
	if !hasChezmoi || !srcExists {
		return []CheckResult{{Name: "config-sync", Status: "skip", Details: "chezmoi source unavailable", Condition: "skipped"}}, nil
	}
	drifted := checkSkillLinksDrift(home, src)
	czDrifted, err := checkChezmoiStatus(ctx, s, home, src)
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return nil, cerr
		}
		return []CheckResult{{Name: "config-sync", Status: "fail", Details: "chezmoi status check failed: " + err.Error(), Condition: "broken"}}, nil
	}
	drifted = append(drifted, czDrifted...)
	slices.Sort(drifted)
	drifted = slices.Compact(drifted)
	if len(drifted) > 0 {
		return []CheckResult{{
			Name:      "config-sync",
			Status:    "warn",
			Details:   fmt.Sprintf("%d target(s) drifted (%s); run mise run diff && mise run apply", len(drifted), strings.Join(drifted, ", ")),
			Condition: "drifted",
		}}, nil
	}
	return []CheckResult{{Name: "config-sync", Status: "pass", Details: "all managed configs and skills in sync", Condition: "healthy"}}, nil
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

func inspectAgent(home string, spec agentSpec) CheckResult {
	shared := fsx.ExpandPath(sharedSkills, home)
	personaOK := sameFile(fsx.ExpandPath(spec.persona, home), fsx.ExpandPath(sharedPersona, home))
	skillsTarget := spec.skills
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
	if spec.reviewersDir != "" && !hasGlobMatch(fsx.ExpandPath(spec.reviewersDir, home), spec.reviewersPattern) {
		problems = append(problems, "reviewers")
	}
	if len(problems) > 0 {
		return CheckResult{Name: spec.name, Status: "fail", Details: "discovery broken (" + strings.Join(problems, ",") + "); run chezmoi apply --force", Condition: "broken"}
	}
	return CheckResult{Name: spec.name, Status: "pass", Details: "persona, skills, and reviewers configured", Condition: "healthy"}
}

func contextBudgetResult(ctx context.Context, home string) (CheckResult, error) {
	rep, err := contextbudget.BuildGlobalReport(ctx, home)
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return CheckResult{}, cerr
		}
		return CheckResult{Name: "context-budget", Status: "fail", Details: "global context check failed: " + err.Error(), Condition: "broken"}, nil
	}
	t := rep.Totals["global"]
	if t.AgentsFiles == 0 && t.Skills == 0 && t.Subagents == 0 {
		return CheckResult{Name: "context-budget", Status: "skip", Details: "no global ~/.agents entries found", Condition: "skipped"}, nil
	}
	b := rep.Budgets["global"]
	sb := rep.SubagentBudgets["global"]
	if !rep.Passed {
		return CheckResult{Name: "context-budget", Status: "fail", Details: strings.Join(rep.FailureReasons("global"), ", "), Condition: "exceeded"}, nil
	}
	if len(rep.Warnings) > 0 {
		return CheckResult{Name: "context-budget", Status: "warn", Details: rep.Warnings[0], Condition: "warning"}, nil
	}
	return CheckResult{
		Name:      "context-budget",
		Status:    "pass",
		Details:   fmt.Sprintf("%d/%d context tokens, %d/%d subagent tokens", b.EstimatedTokens, b.LimitExclusive, sb.EstimatedTokens, sb.LimitExclusive),
		Condition: "healthy",
	}, nil
}

func trustHygieneResult(home string) CheckResult {
	audit, err := trust.Audit(home)
	if err != nil {
		return CheckResult{Name: "trust-hygiene", Status: "fail", Details: "trust audit failed: " + err.Error(), Condition: "broken"}
	}
	if len(audit.Harnesses) == 0 {
		return CheckResult{Name: "trust-hygiene", Status: "skip", Details: "no agent harnesses installed", Condition: "skipped"}
	}
	forbidden := 0
	stale := 0
	for _, e := range audit.Entries {
		if e.Status == "forbidden" {
			forbidden++
		} else if e.Status != "ok" {
			stale++
		}
	}
	if forbidden > 0 {
		return CheckResult{
			Name:      "trust-hygiene",
			Status:    "fail",
			Details:   fmt.Sprintf("%d forbidden trust entry(s); run dot trust prune", forbidden),
			Condition: "insecure",
		}
	}
	if stale > 0 {
		return CheckResult{
			Name:      "trust-hygiene",
			Status:    "warn",
			Details:   fmt.Sprintf("%d stale/temp trust entry(s); run dot trust prune", stale),
			Condition: "stale",
		}
	}
	return CheckResult{
		Name:      "trust-hygiene",
		Status:    "pass",
		Details:   fmt.Sprintf("%d trusted folder(s) clean across %s", len(audit.Entries), strings.Join(audit.Harnesses, ", ")),
		Condition: "healthy",
	}
}
