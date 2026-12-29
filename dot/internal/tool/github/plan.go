package github

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

func branchRulesetTemplate() rulesetReq {
	return rulesetReq{
		Name:        rulesetName,
		Target:      "branch",
		Enforcement: "active",
		Conditions: ghRulesetConditions{
			RefName: &ghRulesetRefName{Include: []string{"~DEFAULT_BRANCH"}, Exclude: jsontext.Value("[]")},
		},
		Rules: []jsontext.Value{
			mustRawRule("deletion"),
			mustRawRule("non_fast_forward"),
			mustRawRule("required_linear_history"),
		},
		BypassActors: []jsontext.Value{},
	}
}

func tagRulesetTemplate() rulesetReq {
	return rulesetReq{
		Name:        tagRulesetName,
		Target:      "tag",
		Enforcement: "active",
		Conditions: ghRulesetConditions{
			RefName: &ghRulesetRefName{Include: []string{"refs/tags/v*"}, Exclude: jsontext.Value("[]")},
		},
		Rules: []jsontext.Value{
			mustRawRule("deletion"),
			mustRawRule("update"),
			mustRawRule("non_fast_forward"),
		},
		BypassActors: []jsontext.Value{},
	}
}

func extractEnvWaitTimer(name string, rules []ghProtectionRule) (int64, error) {
	for _, rule := range rules {
		if rule.Type != "wait_timer" {
			continue
		}
		if isJSONNull(rule.WaitTimer) {
			return 0, nil
		}
		v, ok := decodeStrictInt(rule.WaitTimer)
		if !ok || v < 0 {
			return 0, fmt.Errorf("environment %s: invalid wait_timer value %s", name, strings.TrimSpace(string(rule.WaitTimer)))
		}
		return v, nil
	}
	return 0, nil
}

func extractEnvReviewers(name string, rules []ghProtectionRule) (reviewers []reviewerReq, preventSelf bool, err error) {
	firstRev := true
	for _, rule := range rules {
		if rule.Type != "required_reviewers" {
			continue
		}
		if firstRev {
			if rule.PreventSelfReview != nil {
				preventSelf = *rule.PreventSelfReview
			}
			firstRev = false
		}
		for _, item := range rule.Reviewers {
			rid, okID := decodeStrictInt(item.Reviewer.ID)
			if (item.Type != "User" && item.Type != "Team") || !okID {
				return nil, false, fmt.Errorf("environment %s: unexpected reviewer shape; refusing to drop it", name)
			}
			reviewers = append(reviewers, reviewerReq{Type: item.Type, ID: rid})
		}
	}
	return reviewers, preventSelf, nil
}

func environmentBody(name string, env *ghEnvironment) (environmentReq, error) {
	dbp := deploymentBranchPolicyReq{ProtectedBranches: false, CustomBranchPolicies: true}
	if env == nil {
		return environmentReq{DeploymentBranchPolicy: dbp}, nil
	}
	for _, rule := range env.ProtectionRules {
		switch rule.Type {
		case "wait_timer", "required_reviewers", "branch_policy":
		default:
			return environmentReq{}, fmt.Errorf("environment %s: unsupported protection rule type %q; refusing to drop it", name, rule.Type)
		}
	}
	waitTimer, err := extractEnvWaitTimer(name, env.ProtectionRules)
	if err != nil {
		return environmentReq{}, err
	}
	reviewers, preventSelf, err := extractEnvReviewers(name, env.ProtectionRules)
	if err != nil {
		return environmentReq{}, err
	}
	canBypass := true
	if env.CanAdminsBypass != nil {
		canBypass = *env.CanAdminsBypass
	}
	return environmentReq{
		WaitTimer:              &waitTimer,
		PreventSelfReview:      &preventSelf,
		CanAdminsBypass:        &canBypass,
		Reviewers:              reviewers,
		DeploymentBranchPolicy: dbp,
	}, nil
}

func duplicates(st repoState) string {
	if len(st.ownedRulesets) >= 2 {
		return fmt.Sprintf("duplicate '%s' rulesets %s: delete extras only with the user's approval, then rerun", rulesetName, formatInt64List(st.ownedRulesets))
	}
	if len(st.ownedTagRulesets) >= 2 {
		return fmt.Sprintf("duplicate '%s' rulesets %s: delete extras only with the user's approval, then rerun", tagRulesetName, formatInt64List(st.ownedTagRulesets))
	}
	return ""
}

func leftoverPolicies(st repoState) []string {
	var problems []string
	for _, key := range slices.Sorted(maps.Keys(st.otherPolicies)) {
		policies := st.otherPolicies[key]
		if len(policies) == 0 {
			continue
		}
		envName := key
		if info, ok := st.environments[key]; ok {
			envName = info.name
		}
		found := make([]string, 0, len(policies))
		for _, item := range policies {
			found = append(found, fmt.Sprintf("%s '%s' id %s", item.Type, item.Name, formatPolicyID(item.ID)))
		}
		path := fmt.Sprintf("repos/%s/environments/%s/deployment-branch-policies/ID", st.repository, url.PathEscape(envName))
		problems = append(problems, fmt.Sprintf(
			"environment %s: policies other than tag '%s' still allow deployments (%s); delete each only with the user's approval (`gh api --method DELETE %s`), then rerun",
			envName, releaseTags, strings.Join(found, ", "), path,
		))
	}
	return problems
}

func mergeRuleset(existing *ghRulesetItem, tmpl rulesetReq) (rulesetReq, error) {
	if existing == nil {
		return rulesetReq{}, fmt.Errorf("ruleset '%s': missing existing definition; refusing to overwrite", tmpl.Name)
	}
	if existing.Rules == nil {
		return rulesetReq{}, fmt.Errorf("ruleset '%s': expected rules list; refusing to overwrite", tmpl.Name)
	}
	preserved := make([]jsontext.Value, 0, len(existing.Rules)+3)
	present := make(map[string]bool, len(existing.Rules))
	for _, rr := range existing.Rules {
		if rr.Kind() != '{' {
			return rulesetReq{}, fmt.Errorf("ruleset '%s': unexpected rule entry; refusing to overwrite", tmpl.Name)
		}
		var rt ghRulesetRuleType
		if err := json.Unmarshal(rr, &rt); err != nil || rt.Type == "" {
			return rulesetReq{}, fmt.Errorf("ruleset '%s': rule missing type string; refusing to overwrite", tmpl.Name)
		}
		preserved = append(preserved, rr)
		present[rt.Type] = true
	}
	for _, reqRule := range tmpl.Rules {
		var rt ghRulesetRuleType
		_ = json.Unmarshal(reqRule, &rt)
		if rt.Type != "" && !present[rt.Type] {
			preserved = append(preserved, reqRule)
			present[rt.Type] = true
		}
	}
	if existing.Conditions == nil || existing.Conditions.RefName == nil || existing.Conditions.RefName.Include == nil {
		return rulesetReq{}, fmt.Errorf("ruleset '%s': expected conditions.ref_name.include string list; refusing to overwrite", tmpl.Name)
	}
	combined := slices.Clone(tmpl.Conditions.RefName.Include)
	for _, s := range existing.Conditions.RefName.Include {
		if s == "" {
			return rulesetReq{}, fmt.Errorf("ruleset '%s': expected conditions.ref_name.include string list; refusing to overwrite", tmpl.Name)
		}
		if !slices.Contains(combined, s) {
			combined = append(combined, s)
		}
	}
	tmpl.Rules = preserved
	tmpl.Conditions.RefName.Include = combined
	tmpl.Conditions.RefName.Exclude = jsontext.Value("[]")
	return tmpl, nil
}

func protectsReleases(st repoState) bool {
	return st.publishes || (st.public && st.actions.Enabled != nil && *st.actions.Enabled)
}

func eqBool(p *bool, want bool) bool {
	return p != nil && *p == want
}

func eqStr(p *string, want string) bool {
	return p != nil && *p == want
}

type baselinePlan struct {
	expected      map[string]jsontext.Value
	notes         []string
	writes        []plannedWrite
	secretWrites  []secretTarget
	needsRepoEdit bool
}

func jsonBool(v bool) jsontext.Value {
	return jsontext.Value(strconv.FormatBool(v))
}

func jsonStr(v string) jsontext.Value {
	return jsontext.Value(strconv.Quote(v))
}

func plan(st repoState, opts BaselineOptions) (baselinePlan, error) {
	base := "repos/" + st.repository
	bp := baselinePlan{
		expected: map[string]jsontext.Value{
			"delete_branch_on_merge":      jsonBool(true),
			"allow_squash_merge":          jsonBool(true),
			"allow_merge_commit":          jsonBool(false),
			"allow_rebase_merge":          jsonBool(false),
			"allow_update_branch":         jsonBool(true),
			"squash_merge_commit_title":   jsonStr("PR_TITLE"),
			"squash_merge_commit_message": jsonStr("PR_BODY"),
			"vulnerability_alerts":        jsonBool(true),
			"automated_security_fixes":    jsonBool(true),
		},
	}
	s := st.state
	bp.needsRepoEdit = !eqBool(s.DeleteBranchOnMerge, true) ||
		!eqBool(s.AllowSquashMerge, true) ||
		!eqBool(s.AllowMergeCommit, false) ||
		!eqBool(s.AllowRebaseMerge, false) ||
		!eqBool(s.AllowUpdateBranch, true) ||
		!eqStr(s.SquashMergeCommitTitle, "PR_TITLE") ||
		!eqStr(s.SquashMergeCommitMessage, "PR_BODY")
	for _, f := range opts.Disable {
		bp.expected["has_"+f] = jsonBool(false)
		var cur *bool
		switch f {
		case "issues":
			cur = s.HasIssues
		case "wiki":
			cur = s.HasWiki
		case "projects":
			cur = s.HasProjects
		case "discussions":
			cur = s.HasDiscussions
		}
		if !eqBool(cur, false) {
			bp.needsRepoEdit = true
		}
	}
	if !s.VulnerabilityAlerts {
		bp.writes = append(bp.writes, plannedWrite{method: "PUT", path: base + "/vulnerability-alerts"})
	}
	if !s.AutomatedSecurityFixes {
		bp.writes = append(bp.writes, plannedWrite{method: "PUT", path: base + "/automated-security-fixes"})
	}
	if st.secretScanning {
		bp.expected["secret_scanning"] = jsonStr("enabled")
		bp.expected["secret_scanning_push_protection"] = jsonStr("enabled")
		ssStr, _ := rawOrNil(s.SecretScanning).(string)
		ppStr, _ := rawOrNil(s.SecretScanningPushProt).(string)
		if ssStr != "enabled" || ppStr != "enabled" {
			bp.needsRepoEdit = true
		}
	} else {
		bp.notes = append(bp.notes, "secret scanning is unavailable (no security_and_analysis.secret_scanning); left unchanged")
	}
	planActions(st, base, opts.SkipSHAPinning, &bp)
	if err := planRulesetsAndReleases(st, base, &bp); err != nil {
		return baselinePlan{}, err
	}
	return bp, nil
}

func planActions(st repoState, base string, skipPin bool, bp *baselinePlan) {
	if st.actions.Enabled == nil || !*st.actions.Enabled {
		bp.notes = append(bp.notes, "GitHub Actions is disabled; Actions hardening left untouched")
		return
	}
	s := st.state
	if !skipPin {
		bp.expected["sha_pinning_required"] = jsonBool(true)
		if !eqBool(s.SHAPinningRequired, true) {
			bp.writes = append(bp.writes, plannedWrite{
				method: "PUT",
				path:   base + "/actions/permissions",
				body: actionsPermissionsReq{
					Enabled:            true,
					SHAPinningRequired: true,
					AllowedActions:     st.actions.AllowedActions,
				},
			})
		}
	}
	bp.expected["default_workflow_permissions"] = jsonStr("read")
	bp.expected["can_approve_pull_request_reviews"] = jsonBool(false)
	if !eqStr(s.DefaultWorkflowPermissions, "read") || !eqBool(s.CanApprovePRReviews, false) {
		bp.writes = append(bp.writes, plannedWrite{
			method: "PUT",
			path:   base + "/actions/permissions/workflow",
			body:   workflowPermissionsReq{DefaultWorkflowPermissions: "read", CanApprovePRReviews: false},
		})
	}
	if st.public {
		bp.expected["fork_pr_approval_policy"] = jsonStr("all_external_contributors")
		if !eqStr(s.ForkPRApprovalPolicy, "all_external_contributors") {
			bp.writes = append(bp.writes, plannedWrite{
				method: "PUT",
				path:   base + "/actions/permissions/fork-pr-contributor-approval",
				body:   forkPRApprovalReq{ApprovalPolicy: "all_external_contributors"},
			})
		}
	}
}

func planPublishingEnvs(st repoState, base string, hasReleaseTarget bool, bp *baselinePlan) error {
	if st.immutableReleasesAvailable {
		bp.expected["immutable_releases"] = jsonBool(true)
		if !eqBool(st.state.ImmutableReleases, true) {
			bp.writes = append(bp.writes, plannedWrite{method: "PUT", path: base + "/immutable-releases"})
		}
	} else {
		bp.notes = append(bp.notes, "private repository immutable releases unavailable (HTTP 403); skipped")
	}
	envSet := make(map[string]envInfo, len(st.environments)+1)
	maps.Copy(envSet, st.environments)
	if hasReleaseTarget && st.environmentsAvailable {
		if _, ok := envSet[releaseEnvName]; !ok {
			envSet[releaseEnvName] = envInfo{key: releaseEnvName, name: releaseEnvName}
		}
	}
	for _, key := range slices.Sorted(maps.Keys(envSet)) {
		env := envSet[key]
		body, err := environmentBody(env.name, env.raw)
		if err != nil {
			return err
		}
		bp.expected["environment."+key+".release_tags_only"] = jsonBool(true)
		encoded := url.PathEscape(env.name)
		needsEnvPut := env.raw == nil ||
			env.raw.DeploymentBranchPolicy == nil ||
			!eqBool(env.raw.DeploymentBranchPolicy.CustomBranchPolicies, true) ||
			eqBool(env.raw.DeploymentBranchPolicy.ProtectedBranches, true)
		if needsEnvPut {
			bp.writes = append(bp.writes, plannedWrite{method: "PUT", path: base + "/environments/" + encoded, body: body})
		}
		if _, missing := st.missingTagPolicies[key]; missing {
			bp.writes = append(bp.writes, plannedWrite{
				method: "POST",
				path:   base + "/environments/" + encoded + "/deployment-branch-policies",
				body:   branchPolicyReq{Name: releaseTags, Type: "tag"},
			})
		}
	}
	return nil
}

func planSecretWrites(st repoState, bp *baselinePlan) {
	if !st.environmentsAvailable {
		return
	}
	for _, t := range st.secretTargets {
		switch t.Env {
		case releaseEnvName:
			bp.expected["environment."+releaseEnvName+".secret."+t.Name] = jsonBool(true)
			bp.secretWrites = append(bp.secretWrites, t)
		case productionEnvName:
			if st.productionEnv != nil && len(st.productionProblems) == 0 {
				bp.expected["environment."+productionEnvName+".secret."+t.Name] = jsonBool(true)
				bp.secretWrites = append(bp.secretWrites, t)
			}
		}
	}
}

func planReleaseItems(st repoState, base string, bp *baselinePlan) error {
	hasReleaseTarget := slices.ContainsFunc(st.secretTargets, func(t secretTarget) bool { return t.Env == releaseEnvName })
	if protectsReleases(st) || hasReleaseTarget {
		if err := planPublishingEnvs(st, base, hasReleaseTarget, bp); err != nil {
			return err
		}
	} else {
		bp.notes = append(bp.notes, "no GitHub release, publishing environment, or public Actions workflow; immutable releases skipped")
	}
	planSecretWrites(st, bp)
	return nil
}

func planRulesetsAndReleases(st repoState, base string, bp *baselinePlan) error {
	if !st.environmentsAvailable {
		bp.notes = append(bp.notes, "private repository environments unavailable (HTTP 403); skipped")
	}
	if err := planReleaseItems(st, base, bp); err != nil {
		return err
	}
	if st.public {
		bp.expected["private_vulnerability_reporting"] = jsonBool(true)
		if !eqBool(st.state.PrivateVulnReporting, true) {
			bp.writes = append(bp.writes, plannedWrite{method: "PUT", path: base + "/private-vulnerability-reporting"})
		}
	} else {
		bp.notes = append(bp.notes, "private repository: fork PR approval and private vulnerability reporting skipped")
	}
	if !st.rulesetsAvailable {
		bp.notes = append(bp.notes, "private repository rulesets unavailable (HTTP 403); skipped")
		return nil
	}
	bp.expected["default_branch_protected"] = jsonBool(true)
	branchProt := eqBool(st.state.DefaultBranchProtected, true)
	switch {
	case branchProt:
		bp.notes = append(bp.notes, "default branch already blocks deletion, force pushes, and merge commits; existing ruleset preserved")
	case len(st.ownedRulesets) > 0:
		merged, err := mergeRuleset(st.ownedRulesetDetail, branchRulesetTemplate())
		if err != nil {
			return err
		}
		bp.writes = append(bp.writes, plannedWrite{method: "PUT", path: fmt.Sprintf("%s/rulesets/%d", base, st.ownedRulesets[0]), body: merged})
	default:
		bp.writes = append(bp.writes, plannedWrite{method: "POST", path: base + "/rulesets", body: branchRulesetTemplate()})
	}
	if !protectsReleases(st) {
		return nil
	}
	return planTagRuleset(st, base, bp)
}

func planTagRuleset(st repoState, base string, bp *baselinePlan) error {
	bp.expected["release_tags_protected"] = jsonBool(true)
	tagsProt := eqBool(st.state.ReleaseTagsProtected, true)
	switch {
	case tagsProt:
		bp.notes = append(bp.notes, "active tag ruleset already protects release tags; existing ruleset preserved")
	case len(st.ownedTagRulesets) > 0:
		merged, err := mergeRuleset(st.ownedTagRulesetDetail, tagRulesetTemplate())
		if err != nil {
			return err
		}
		bp.writes = append(bp.writes, plannedWrite{method: "PUT", path: fmt.Sprintf("%s/rulesets/%d", base, st.ownedTagRulesets[0]), body: merged})
	default:
		bp.writes = append(bp.writes, plannedWrite{method: "POST", path: base + "/rulesets", body: tagRulesetTemplate()})
	}
	return nil
}
