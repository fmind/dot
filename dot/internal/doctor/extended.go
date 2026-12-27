package doctor

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/configsync"
	"github.com/fmind/dot/dot/internal/contextbudget"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/trust"
)

var validDoctorGroups = []string{
	"auth",
	"secrets",
	"sync",
	"systemd",
	"docker",
	"resources",
	"tools",
	"install",
	"agents",
}

func probeTimeoutFor(s *app.State) time.Duration {
	if s != nil && s.Timeout > 0 {
		return s.Timeout
	}
	return probeTimeout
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
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		k := strings.ToLower(fields[0])
		if k == "gpg.format" || k == "commit.gpgsign" || k == "user.signingkey" {
			vals[k] = strings.Join(fields[1:], " ")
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
	if payload, ok := strings.CutPrefix(keyPath, "key::"); ok {
		if strings.TrimSpace(payload) == "" {
			return CheckResult{Name: "git-signing", Status: "fail", Details: "configured literal signing key is empty", Condition: "missing"}, nil
		}
		return CheckResult{Name: "git-signing", Status: "pass", Details: "ssh signing enabled (literal key::)", Condition: "healthy"}, nil
	}
	expanded := fsx.ExpandPath(keyPath, home)
	if _, err := os.Stat(expanded); err != nil {
		return CheckResult{Name: "git-signing", Status: "fail", Details: "configured signing key missing", Path: report.DisplayPathInHome(expanded, home), Condition: "missing"}, nil //nolint:nilerr // report missing key as doctor check result
	}
	return CheckResult{Name: "git-signing", Status: "pass", Details: "ssh signing enabled (" + report.DisplayPathInHome(expanded, home) + ")", Condition: "healthy"}, nil
}

func resolveDoctorChezmoiSource(ctx context.Context, s *app.State, home string) (src string, hasChezmoi bool, err error) {
	if raw := strings.TrimSpace(os.Getenv("CHEZMOI_SOURCE_DIR")); raw != "" {
		abs, aerr := filepath.Abs(fsx.ExpandPath(raw, home))
		if aerr != nil {
			return "", true, aerr
		}
		return fsx.EvalReal(abs), true, nil
	}
	if _, ok := s.Runner.Which("chezmoi"); !ok {
		return "", false, nil
	}
	srcRes, errMsg, cerr := probeCmd(ctx, s, []string{"chezmoi", "source-path"}, probeTimeoutFor(s))
	if cerr != nil {
		return "", true, cerr
	}
	if errMsg != "" || srcRes.ReturnCode != 0 {
		return "", true, nil
	}
	cand := strings.TrimSpace(srcRes.Stdout)
	if cand == "" || strings.Contains(cand, "\n") {
		return "", true, nil
	}
	return cand, true, nil
}

func syncResults(ctx context.Context, home, src string) ([]CheckResult, error) {
	if src == "" {
		return []CheckResult{{Name: "config-sync", Status: "skip", Details: "chezmoi source has no configs/ directory", Condition: "skipped"}}, nil
	}
	info, err := os.Stat(filepath.Join(src, "configs"))
	if err != nil || !info.IsDir() {
		return []CheckResult{{Name: "config-sync", Status: "skip", Details: "chezmoi source has no configs/ directory", Condition: "skipped"}}, nil //nolint:nilerr // source without configs/ skips config-sync check
	}
	results, err := configsync.SyncConfigs(ctx, configsync.ConfigsOptions{
		Source: src,
		Home:   home,
		Write:  false,
		Diff:   false,
	})
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return nil, cerr
		}
		return []CheckResult{{Name: "config-sync", Status: "fail", Details: "config sync check failed: " + err.Error(), Condition: "broken"}}, nil
	}
	var drifted []string
	securityDrifted := false
	for _, r := range results {
		if r.Status != "changed" {
			continue
		}
		drifted = append(drifted, r.Spec)
		if r.Spec == "antigravity-settings.json" || r.Spec == "antigravity-remote.json" {
			securityDrifted = true
		}
	}
	if len(drifted) == 0 {
		return []CheckResult{{Name: "config-sync", Status: "pass", Details: "all managed configs, shell blocks, and skills in sync", Condition: "healthy"}}, nil
	}
	slices.Sort(drifted)
	if securityDrifted {
		return []CheckResult{{
			Name:      "config-sync",
			Status:    "fail",
			Details:   fmt.Sprintf("%d target(s) drifted including Antigravity security floor; run dot sync --diff", len(drifted)),
			Condition: "drifted",
		}}, nil
	}
	return []CheckResult{{
		Name:      "config-sync",
		Status:    "warn",
		Details:   fmt.Sprintf("%d target(s) drifted (%s); run dot sync", len(drifted), strings.Join(drifted, ", ")),
		Condition: "drifted",
	}}, nil
}

func contextBudgetResult(home string) CheckResult {
	rep, err := contextbudget.BuildGlobalReport(home)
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
		var reasons []string
		if !b.Passed {
			reasons = append(reasons, fmt.Sprintf("context %d >= %d", b.EstimatedTokens, b.LimitExclusive))
		}
		if !sb.Passed {
			reasons = append(reasons, fmt.Sprintf("subagents %d >= %d", sb.EstimatedTokens, sb.LimitExclusive))
		}
		if len(rep.Duplicates) > 0 {
			reasons = append(reasons, fmt.Sprintf("%d duplicate skill(s)", len(rep.Duplicates)))
		}
		if len(rep.DuplicateSubagents) > 0 {
			reasons = append(reasons, fmt.Sprintf("%d duplicate subagent(s)", len(rep.DuplicateSubagents)))
		}
		return CheckResult{Name: "context-budget", Status: "fail", Details: strings.Join(reasons, ", "), Condition: "exceeded"}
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
	prunableForbidden := 0
	manualForbidden := 0
	stale := 0
	for _, e := range audit.Entries {
		if e.Status == "forbidden" {
			prunableForbidden++
		} else if e.Status != "ok" {
			stale++
		}
	}
	for _, p := range audit.Projects {
		if p.Status == "forbidden" {
			if p.Local {
				prunableForbidden++
			} else {
				manualForbidden++
			}
		} else if p.Local && p.Status != "ok" {
			stale++
		}
	}
	if prunableForbidden > 0 || manualForbidden > 0 {
		var detail string
		switch {
		case prunableForbidden > 0 && manualForbidden > 0:
			detail = fmt.Sprintf("%d forbidden trust entry(s); run dot trust prune and fix non-local project files in ~/.gemini/config/projects", prunableForbidden+manualForbidden)
		case manualForbidden > 0:
			detail = fmt.Sprintf("%d forbidden non-local agy project(s); edit or remove in ~/.gemini/config/projects", manualForbidden)
		default:
			detail = fmt.Sprintf("%d forbidden trust entry(s); run dot trust prune", prunableForbidden)
		}
		return CheckResult{Name: "trust-hygiene", Status: "fail", Details: detail, Condition: "insecure"}
	}
	if stale > 0 {
		return CheckResult{Name: "trust-hygiene", Status: "warn", Details: fmt.Sprintf("%d stale/temp trust entry(s); run dot trust prune", stale), Condition: "stale"}
	}
	return CheckResult{Name: "trust-hygiene", Status: "pass", Details: fmt.Sprintf("%d trusted folder(s) clean across %s", len(audit.Entries), strings.Join(audit.Harnesses, ", ")), Condition: "healthy"}
}
