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
	sharedPersona = "~/.agents/AGENTS.md"
	sharedSkills  = "~/.agents/skills"
)

var (
	validDoctorGroups = []string{"secrets", "sync", "agents"}
	agentHosts        = map[string][2]string{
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

func probeTimeoutFor(s *app.State) time.Duration {
	return s.TimeoutOr(probeTimeout)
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

func formatProbeFailure(label, errMsg string, res runner.CommandResult) string {
	if errMsg != "" {
		return label + " " + errMsg
	}
	if detail := res.Diagnostic(160); detail != "" {
		return fmt.Sprintf("%s failed (exit %d: %s)", label, res.ReturnCode, detail)
	}
	return fmt.Sprintf("%s failed (exit %d)", label, res.ReturnCode)
}

func parseOnlyGroups(raw []string) (map[string]bool, error) {
	selected := make(map[string]bool, len(raw))
	if len(raw) == 0 {
		return selected, nil
	}
	for _, entry := range raw {
		for part := range strings.SplitSeq(entry, ",") {
			name := strings.ToLower(strings.TrimSpace(part))
			if name == "" {
				continue
			}
			if !slices.Contains(validDoctorGroups, name) {
				return nil, errs.NewUsage("unknown --only group: " + name + " (expected " + strings.Join(validDoctorGroups, ", ") + ")")
			}
			selected[name] = true
		}
	}
	if len(selected) == 0 {
		return nil, errs.NewUsage("--only must name at least one group")
	}
	return selected, nil
}

func isLiteralSSHPublicKey(keyPath string) bool {
	if strings.HasPrefix(keyPath, "key::") {
		return true
	}
	for _, prefix := range []string{"ssh-", "ecdsa-sha2-", "sk-ssh-", "sk-ecdsa-"} {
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
	args := []string{"git", "config", "--global", "--includes", "--get-regexp", `^(gpg\.format|commit\.gpgsign|user\.signingkey)$`}
	res, errMsg, cerr := probeCmd(ctx, s, args, probeTimeoutFor(s))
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
		return CheckResult{Name: "git-signing", Status: "fail", Details: formatProbeFailure("git config", "", res), Condition: "broken"}, nil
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

func checkSkillLinksDrift(home, src string) []string {
	if src == "" {
		return nil
	}
	skillsRoot := filepath.Join(src, "skills")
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
		if lerr != nil || got != filepath.Join(skillsRoot, name) {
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
			if target, lerr := os.Readlink(full); lerr == nil && target == filepath.Join(skillsRoot, name) {
				drifted = append(drifted, "~/.agents/skills/"+name)
			}
		}
	}
	if got, lerr := os.Readlink(filepath.Join(home, ".gemini", "config", "skills")); lerr != nil || got != "../../.agents/skills" {
		drifted = append(drifted, "~/.gemini/config/skills")
	}
	return drifted
}

func checkChezmoiStatus(ctx context.Context, s *app.State, home, src string) ([]string, error) {
	args := []string{"chezmoi", "status", "--source", src, "--destination", home, "--exclude", "scripts"}
	res, err := s.Runner.Run(ctx, args, runner.RunOptions{Timeout: probeTimeoutFor(s), Check: false})
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return nil, cerr
		}
		return nil, err
	}
	if res.ReturnCode != 0 {
		return nil, errors.New(formatProbeFailure("chezmoi status", "", res))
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
	return []CheckResult{{Name: "config-sync", Status: "pass", Details: "all managed configs, shell blocks, and skills in sync", Condition: "healthy"}}, nil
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

func contextBudgetResult(ctx context.Context, home string) CheckResult {
	rep, err := contextbudget.BuildGlobalReport(ctx, home)
	if err != nil {
		return CheckResult{Name: "context-budget", Status: "fail", Details: "global context check failed: " + err.Error(), Condition: "broken"}
	}
	t := rep.Totals["global"]
	if t.AgentsFiles == 0 && t.Skills == 0 && t.Subagents == 0 {
		return CheckResult{Name: "context-budget", Status: "skip", Details: "no global ~/.agents entries found", Condition: "skipped"}
	}
	b := rep.Budgets["global"]
	sb := rep.SubagentBudgets["global"]
	if !rep.Passed {
		return CheckResult{Name: "context-budget", Status: "fail", Details: strings.Join(rep.FailureReasons("global"), ", "), Condition: "exceeded"}
	}
	if len(rep.Warnings) > 0 {
		return CheckResult{Name: "context-budget", Status: "warn", Details: rep.Warnings[0], Condition: "warning"}
	}
	return CheckResult{
		Name:      "context-budget",
		Status:    "pass",
		Details:   fmt.Sprintf("%d/%d context tokens, %d/%d subagent tokens", b.EstimatedTokens, b.LimitExclusive, sb.EstimatedTokens, sb.LimitExclusive),
		Condition: "healthy",
	}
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
