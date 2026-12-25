package main

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/secret"
)

const (
	releaseEnvName      = "release"
	releaseTagPattern   = "v*"
	releaseEnvPolicyRaw = `{"deployment_branch_policy":{"protected_branches":false,"custom_branch_policies":true}}`
	releaseTagPolicyRaw = `{"name":"v*","type":"tag"}`
)

type releaseTarget struct {
	Repo    string
	Secrets []string
}

type releaseSecretsOptions struct {
	Check bool
	Repos []string
}

type ghEnvironmentResp struct {
	DeploymentBranchPolicy *struct {
		ProtectedBranches    bool `json:"protected_branches"`
		CustomBranchPolicies bool `json:"custom_branch_policies"`
	} `json:"deployment_branch_policy"`
}

type ghBranchPoliciesResp struct {
	BranchPolicies []struct {
		Name string `json:"name"`
		Type string `json:"type"`
	} `json:"branch_policies"`
}

type ghSecretsResp struct {
	Secrets []struct {
		Name string `json:"name"`
	} `json:"secrets"`
}

var defaultReleaseTargets = []releaseTarget{
	{
		Repo:    "fmind/brain-framework",
		Secrets: []string{"HOMEBREW_TAP_TOKEN"},
	},
	{
		Repo:    "fmind/cli",
		Secrets: []string{"HOMEBREW_TAP_TOKEN", "SCOOP_BUCKET_TOKEN"},
	},
	{
		Repo:    "fmind/supagents",
		Secrets: []string{"HOMEBREW_TAP_TOKEN", "SCOOP_BUCKET_TOKEN"},
	},
}

func selectReleaseTargets(repos []string) ([]releaseTarget, error) {
	if len(repos) == 0 {
		return slices.Clone(defaultReleaseTargets), nil
	}
	allowed := make(map[string]struct{}, len(defaultReleaseTargets))
	for _, t := range defaultReleaseTargets {
		allowed[t.Repo] = struct{}{}
	}
	requested := make(map[string]struct{}, len(repos))
	for _, repo := range repos {
		if _, ok := allowed[repo]; !ok {
			return nil, errs.NewUsage("unknown release target: " + repo)
		}
		requested[repo] = struct{}{}
	}
	var out []releaseTarget
	for _, t := range defaultReleaseTargets {
		if _, ok := requested[t.Repo]; ok {
			out = append(out, t)
		}
	}
	return out, nil
}

func collectAndResolveSecrets(home string, targets []releaseTarget) (map[string]string, error) {
	resolved := make(map[string]string)
	for _, t := range targets {
		for _, name := range t.Secrets {
			if _, ok := resolved[name]; ok {
				continue
			}
			val, _, err := secret.Resolve(home, name)
			if err != nil {
				return nil, err
			}
			resolved[name] = val
		}
	}
	return resolved, nil
}

func hasReleaseTagPolicy(ctx context.Context, r runner.Runner, repo string) (bool, error) {
	endpoint := fmt.Sprintf("repos/%s/environments/%s/deployment-branch-policies", repo, releaseEnvName)
	res, err := r.Run(ctx, []string{"gh", "api", endpoint}, runner.RunOptions{
		Timeout: 30 * time.Second,
		Check:   true,
	})
	if err != nil {
		return false, fmt.Errorf("%s: list deployment policies: %w", repo, err)
	}
	var doc ghBranchPoliciesResp
	if err := json.Unmarshal([]byte(res.Stdout), &doc); err != nil {
		return false, fmt.Errorf("%s: decode deployment policies: %w", repo, err)
	}
	for _, p := range doc.BranchPolicies {
		if p.Type == "tag" && p.Name == releaseTagPattern {
			return true, nil
		}
	}
	return false, nil
}

func checkReleaseEnvPolicy(ctx context.Context, r runner.Runner, repo string) []string {
	endpoint := fmt.Sprintf("repos/%s/environments/%s", repo, releaseEnvName)
	res, err := r.Run(ctx, []string{"gh", "api", endpoint}, runner.RunOptions{
		Timeout: 30 * time.Second,
		Check:   true,
	})
	if err != nil {
		return []string{fmt.Sprintf("%s: missing or unreadable release environment: %v", repo, err)}
	}
	var doc ghEnvironmentResp
	if err := json.Unmarshal([]byte(res.Stdout), &doc); err != nil {
		return []string{fmt.Sprintf("%s: decode release environment: %v", repo, err)}
	}
	p := doc.DeploymentBranchPolicy
	if p == nil || !p.CustomBranchPolicies || p.ProtectedBranches {
		return []string{repo + ": release environment must use custom branch policies without protected_branches"}
	}
	return nil
}

func checkReleaseSecrets(ctx context.Context, r runner.Runner, target releaseTarget) []string {
	endpoint := fmt.Sprintf("repos/%s/environments/%s/secrets", target.Repo, releaseEnvName)
	res, err := r.Run(ctx, []string{"gh", "api", endpoint}, runner.RunOptions{
		Timeout: 30 * time.Second,
		Check:   true,
	})
	if err != nil {
		return []string{fmt.Sprintf("%s: list release secrets: %v", target.Repo, err)}
	}
	var doc ghSecretsResp
	if err := json.Unmarshal([]byte(res.Stdout), &doc); err != nil {
		return []string{fmt.Sprintf("%s: decode release secrets: %v", target.Repo, err)}
	}
	present := make(map[string]struct{}, len(doc.Secrets))
	for _, s := range doc.Secrets {
		present[s.Name] = struct{}{}
	}
	var drift []string
	for _, name := range target.Secrets {
		if _, ok := present[name]; !ok {
			drift = append(drift, fmt.Sprintf("%s: missing secret %s in %s environment", target.Repo, name, releaseEnvName))
		}
	}
	return drift
}

func checkOneReleaseTarget(ctx context.Context, r runner.Runner, target releaseTarget) []string {
	drift := checkReleaseEnvPolicy(ctx, r, target.Repo)
	hasPolicy, err := hasReleaseTagPolicy(ctx, r, target.Repo)
	if err != nil {
		drift = append(drift, err.Error())
	} else if !hasPolicy {
		drift = append(drift, fmt.Sprintf("%s: missing tag deployment policy %s", target.Repo, releaseTagPattern))
	}
	drift = append(drift, checkReleaseSecrets(ctx, r, target)...)
	return drift
}

func syncOneReleaseTarget(ctx context.Context, r runner.Runner, target releaseTarget, resolved map[string]string) (string, error) {
	envEndpoint := fmt.Sprintf("repos/%s/environments/%s", target.Repo, releaseEnvName)
	if _, err := r.Run(ctx, []string{"gh", "api", "--method", "PUT", envEndpoint, "--input", "-"}, runner.RunOptions{
		Input:   releaseEnvPolicyRaw,
		Timeout: 30 * time.Second,
		Check:   true,
	}); err != nil {
		return "", fmt.Errorf("%s: configure release environment: %w", target.Repo, err)
	}

	hasPolicy, err := hasReleaseTagPolicy(ctx, r, target.Repo)
	if err != nil {
		return "", err
	}
	policyState := "existing"
	if !hasPolicy {
		policyEndpoint := fmt.Sprintf("repos/%s/environments/%s/deployment-branch-policies", target.Repo, releaseEnvName)
		if _, err := r.Run(ctx, []string{"gh", "api", "--method", "POST", policyEndpoint, "--input", "-"}, runner.RunOptions{
			Input:   releaseTagPolicyRaw,
			Timeout: 30 * time.Second,
			Check:   true,
		}); err != nil {
			return "", fmt.Errorf("%s: create tag deployment policy: %w", target.Repo, err)
		}
		policyState = "created"
	}

	for _, name := range target.Secrets {
		if _, err := r.Run(ctx, []string{"gh", "secret", "set", name, "--repo", target.Repo, "--env", releaseEnvName}, runner.RunOptions{
			Input:   resolved[name],
			Timeout: 30 * time.Second,
			Check:   true,
		}); err != nil {
			return "", fmt.Errorf("%s: set secret %s: %w", target.Repo, name, err)
		}
	}
	return policyState, nil
}

func checkReleaseTargets(ctx context.Context, r runner.Runner, targets []releaseTarget, stdout, stderr io.Writer) error {
	var drift []string
	for _, target := range targets {
		repoDrift := checkOneReleaseTarget(ctx, r, target)
		if len(repoDrift) == 0 {
			if _, err := fmt.Fprintf(stdout, "%s: ok (env=%s, policy=%s, secrets=%s)\n", target.Repo, releaseEnvName, releaseTagPattern, strings.Join(target.Secrets, ",")); err != nil {
				return err
			}
			continue
		}
		if _, err := fmt.Fprintf(stdout, "%s: drift (%d)\n", target.Repo, len(repoDrift)); err != nil {
			return err
		}
		drift = append(drift, repoDrift...)
	}
	for _, msg := range drift {
		_, _ = fmt.Fprintln(stderr, msg)
	}
	if len(drift) > 0 {
		return errors.New("release secrets check failed")
	}
	return nil
}

// runReleaseSecrets verifies or idempotently syncs GitHub release environment policies and secrets.
func runReleaseSecrets(ctx context.Context, r runner.Runner, home string, opts releaseSecretsOptions, stdout, stderr io.Writer) error {
	targets, err := selectReleaseTargets(opts.Repos)
	if err != nil {
		return err
	}
	if _, ok := r.Which("gh"); !ok {
		return errors.New("required tools are missing: gh")
	}
	resolved, err := collectAndResolveSecrets(home, targets)
	if err != nil {
		return err
	}
	if opts.Check {
		return checkReleaseTargets(ctx, r, targets, stdout, stderr)
	}
	for _, target := range targets {
		policyState, err := syncOneReleaseTarget(ctx, r, target, resolved)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(stdout, "%s: synced (env=%s, policy=%s, secrets=%s)\n", target.Repo, releaseEnvName, policyState, strings.Join(target.Secrets, ",")); err != nil {
			return err
		}
	}
	return nil
}
