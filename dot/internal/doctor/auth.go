package doctor

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/auth"
	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
)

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
				if auth.GitHubPlaintextHeadlessOK(entry, s.Getenv) {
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
				if diff.HasGap() {
					return false, &CheckResult{
						Name:      "gws",
						Status:    "fail",
						Details:   "authenticated, scope mismatch (" + formatScopeDiff(diff.Missing, diff.Excess, diff.Forbidden) + ")",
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
