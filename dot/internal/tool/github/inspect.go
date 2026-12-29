package github

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"

	"golang.org/x/sync/errgroup"
)

func (c *client) deploymentPolicies(ctx context.Context, base, envName string) (matched bool, others []ghBranchPolicy, err error) {
	encoded := url.PathEscape(envName)
	items, err := apiGetTyped[[]ghBranchPolicy](ctx, c, base+"/environments/"+encoded+"/deployment-branch-policies?per_page=100", true, "branch_policies", base+"/environments/"+encoded)
	if err != nil {
		return false, nil, err
	}
	for _, item := range items {
		if item.Type == "tag" && item.Name == releaseTags {
			matched = true
		} else {
			others = append(others, item)
		}
	}
	return matched, others, nil
}

func rulesetID(item *ghRulesetItem, base string) (int64, error) {
	id, ok := decodeStrictInt(item.ID)
	if !ok {
		return 0, fmt.Errorf("%s/rulesets: unexpected ruleset id", base)
	}
	return id, nil
}

func hasCompleteRulesetDetail(item *ghRulesetItem) bool {
	return item != nil && item.Conditions != nil && item.Conditions.RefName != nil && item.Conditions.RefName.Include != nil && item.Rules != nil
}

func (c *client) rulesetDetail(ctx context.Context, base string, item *ghRulesetItem) (*ghRulesetItem, error) {
	if hasCompleteRulesetDetail(item) {
		return item, nil
	}
	id, err := rulesetID(item, base)
	if err != nil {
		return nil, err
	}
	detail, err := apiGetTyped[ghRulesetItem](ctx, c, fmt.Sprintf("%s/rulesets/%d?includes_parents=true", base, id), false, "", base+"/rulesets")
	if err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *client) tagRulesetCoversReleases(ctx context.Context, base string, item *ghRulesetItem, cache map[int64]*ghRulesetItem) (bool, error) {
	if item.Enforcement != "active" || item.Target == nil || *item.Target != "tag" {
		return false, nil
	}
	id, err := rulesetID(item, base)
	if err != nil {
		return false, err
	}
	detail, ok := cache[id]
	if !ok {
		detail, err = c.rulesetDetail(ctx, base, item)
		if err != nil {
			return false, err
		}
		cache[id] = detail
	}
	if detail.Conditions == nil || detail.Conditions.RefName == nil || detail.Conditions.RefName.Include == nil {
		return false, nil
	}
	hasPattern := false
	for _, entry := range detail.Conditions.RefName.Include {
		if entry == "refs/tags/v*" || entry == "~ALL" {
			hasPattern = true
			break
		}
	}
	if !hasPattern || !excludeIsEmpty(detail.Conditions.RefName.Exclude) || detail.Rules == nil {
		return false, nil
	}
	var hasDel, hasUpd bool
	for _, rawRule := range detail.Rules {
		var rt ghRulesetRuleType
		if json.Unmarshal(rawRule, &rt) != nil {
			continue
		}
		if rt.Type == "deletion" {
			hasDel = true
		}
		if rt.Type == "update" {
			hasUpd = true
		}
	}
	return hasDel && hasUpd, nil
}

func excludeIsEmpty(excRaw jsontext.Value) bool {
	if isJSONNull(excRaw) {
		return true
	}
	if excRaw.Kind() != '[' {
		return false
	}
	var exc []jsontext.Value
	return json.Unmarshal(excRaw, &exc) == nil && len(exc) == 0
}

func (c *client) ownedDetail(ctx context.Context, base string, items, cache map[int64]*ghRulesetItem, id int64) (*ghRulesetItem, error) {
	if cached, ok := cache[id]; ok {
		return cached, nil
	}
	item := items[id]
	if hasCompleteRulesetDetail(item) {
		return item, nil
	}
	detail, err := apiGetTyped[ghRulesetItem](ctx, c, fmt.Sprintf("%s/rulesets/%d", base, id), false, "", base+"/rulesets")
	if err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *client) inspectRulesets(ctx context.Context, base string, state *BaselineState) (owned, ownedTags []int64, byID, cache map[int64]*ghRulesetItem, err error) {
	rulesets, err := apiGetTyped[[]ghRulesetItem](ctx, c, base+"/rulesets?includes_parents=true&per_page=100", true, "", base+"/rulesets")
	if err != nil {
		return nil, nil, nil, nil, err
	}
	byID = make(map[int64]*ghRulesetItem)
	summaries := make([]RulesetSummary, 0, len(rulesets))
	for i := range rulesets {
		item := &rulesets[i]
		id, err := rulesetID(item, base)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		if item.SourceType == nil || *item.SourceType == "Repository" {
			byID[id] = item
			tgt := ""
			if item.Target != nil {
				tgt = *item.Target
			}
			if (item.Target == nil || tgt == "branch") && item.Name == rulesetName {
				owned = append(owned, id)
			}
			if tgt == "tag" && slices.Contains(tagRulesetNames, item.Name) {
				ownedTags = append(ownedTags, id)
			}
		}
		summaries = append(summaries, RulesetSummary{
			ID:          id,
			Name:        item.Name,
			Enforcement: item.Enforcement,
		})
	}
	cache = make(map[int64]*ghRulesetItem)
	tagsProtected := false
	for i := range rulesets {
		covered, err := c.tagRulesetCoversReleases(ctx, base, &rulesets[i], cache)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		if covered {
			tagsProtected = true
			break
		}
	}
	state.HasRulesets = true
	state.Rulesets = summaries
	state.ReleaseTagsProtected = &tagsProtected
	return owned, ownedTags, byID, cache, nil
}

func (c *client) inspectActions(ctx context.Context, base string, public bool, state *BaselineState) (ghActionsPermissions, error) {
	actions, err := apiGetTyped[ghActionsPermissions](ctx, c, base+"/actions/permissions", false, "", base+"/actions/permissions")
	if err != nil {
		return ghActionsPermissions{}, err
	}
	state.ActionsEnabled = actions.Enabled
	state.AllowedActions = actions.AllowedActions
	state.SHAPinningRequired = actions.SHAPinningRequired
	if actions.Enabled == nil || !*actions.Enabled {
		return actions, nil
	}
	wf, err := apiGetTyped[ghWorkflowPermissions](ctx, c, base+"/actions/permissions/workflow", false, "", base+"/actions/permissions/workflow")
	if err != nil {
		return ghActionsPermissions{}, err
	}
	state.DefaultWorkflowPermissions = wf.DefaultWorkflowPermissions
	state.CanApprovePRReviews = wf.CanApprovePRReviews
	if !public {
		return actions, nil
	}
	ap, err := apiGetTyped[ghForkPRApproval](ctx, c, base+"/actions/permissions/fork-pr-contributor-approval", false, "", base+"/actions/permissions/fork-pr-contributor-approval")
	if err != nil {
		return ghActionsPermissions{}, err
	}
	state.ForkPRApprovalPolicy = ap.ApprovalPolicy
	return actions, nil
}

type publishingInfo struct {
	environments               map[string]envInfo
	otherPolicies              map[string][]ghBranchPolicy
	missingTagPolicies         map[string]struct{}
	publishes                  bool
	environmentsAvailable      bool
	immutableReleasesAvailable bool
}

func (c *client) fetchPublishingEnvs(ctx context.Context, base string, public bool) (map[string]envInfo, bool, error) {
	envs := make(map[string]envInfo)
	items, err := apiGetTyped[[]ghEnvironment](ctx, c, base+"/environments?per_page=100", true, "environments", base+"/environments")
	if err != nil {
		if errors.Is(err, errForbidden) && !public {
			return envs, false, nil
		}
		return envs, false, err
	}
	for i := range items {
		item := &items[i]
		lower := strings.ToLower(item.Name)
		if slices.Contains(publishingEnvironments, lower) {
			if _, dup := envs[lower]; dup {
				return nil, false, fmt.Errorf("%s/environments: duplicate environment matching %q", base, lower)
			}
			envs[lower] = envInfo{key: lower, name: item.Name, raw: item}
		}
	}
	return envs, true, nil
}

func (c *client) inspectEnvPolicies(ctx context.Context, base string, env envInfo) (relTags bool, others []ghBranchPolicy, err error) {
	if env.raw == nil || env.raw.DeploymentBranchPolicy == nil || env.raw.DeploymentBranchPolicy.CustomBranchPolicies == nil || !*env.raw.DeploymentBranchPolicy.CustomBranchPolicies {
		return false, nil, nil
	}
	return c.deploymentPolicies(ctx, base, env.name)
}

func (c *client) inspectEnvSecrets(ctx context.Context, base, envName string) (map[string]bool, error) {
	path := base + "/environments/" + url.PathEscape(envName) + "/secrets?per_page=100"
	items, err := apiGetTyped[[]ghSecretItem](ctx, c, path, true, "secrets", path)
	if err != nil {
		return nil, err
	}
	present := make(map[string]bool, len(items))
	for _, item := range items {
		if item.Name != "" {
			present[item.Name] = true
		}
	}
	return present, nil
}

func (c *client) inspectPublishing(ctx context.Context, base string, public bool, secrets []string, state *BaselineState) (publishingInfo, error) {
	info := publishingInfo{
		otherPolicies:              make(map[string][]ghBranchPolicy),
		missingTagPolicies:         make(map[string]struct{}),
		immutableReleasesAvailable: true,
	}
	state.EnvironmentReleaseTagsOnly = make(map[string]bool)
	state.EnvironmentSecrets = make(map[string]bool)
	var err error
	info.environments, info.environmentsAvailable, err = c.fetchPublishingEnvs(ctx, base, public)
	if err != nil {
		return info, err
	}
	rels, err := apiGetTyped[[]ghSecretItem](ctx, c, base+"/releases?per_page=1", false, "", "releases")
	if err != nil {
		return info, err
	}
	hasReleases := len(rels) > 0
	state.Releases = hasReleases
	info.publishes = hasReleases || len(info.environments) > 0 || len(secrets) > 0
	if public || info.publishes {
		imm, ierr := c.enabled(ctx, base+"/immutable-releases", false)
		switch {
		case ierr == nil:
			state.ImmutableReleases = &imm
		case errors.Is(ierr, errForbidden) && !public:
			info.immutableReleasesAvailable = false
		default:
			return info, ierr
		}
	}
	for key, env := range info.environments {
		relTags, others, perr := c.inspectEnvPolicies(ctx, base, env)
		if perr != nil {
			return info, perr
		}
		info.otherPolicies[key] = others
		if !relTags {
			info.missingTagPolicies[key] = struct{}{}
		}
		state.EnvironmentReleaseTagsOnly[key] = relTags && len(others) == 0
	}
	if len(secrets) > 0 && info.environmentsAvailable {
		present := make(map[string]bool)
		if relEnv, hasRel := info.environments[releaseEnvName]; hasRel {
			present, err = c.inspectEnvSecrets(ctx, base, relEnv.name)
			if err != nil {
				return info, err
			}
		} else {
			info.missingTagPolicies[releaseEnvName] = struct{}{}
			state.EnvironmentReleaseTagsOnly[releaseEnvName] = false
		}
		for _, name := range secrets {
			state.EnvironmentSecrets[name] = present[name]
		}
	}
	return info, nil
}

type protectionInfo struct {
	owned          []int64
	ownedTags      []int64
	available      bool
	ownedDetail    *ghRulesetItem
	ownedTagDetail *ghRulesetItem
}

func (c *client) inspectProtection(ctx context.Context, base, branch string, public bool, state *BaselineState) (protectionInfo, error) {
	owned, ownedTags, byID, cache, err := c.inspectRulesets(ctx, base, state)
	if err != nil {
		if errors.Is(err, errForbidden) && !public {
			return protectionInfo{}, nil
		}
		return protectionInfo{}, err
	}
	if branch == "" {
		return protectionInfo{}, fmt.Errorf("%s: missing default_branch", base)
	}
	rules, err := apiGetTyped[[]ghRulesetRuleType](ctx, c, base+"/rules/branches/"+url.PathEscape(branch)+"?per_page=100", true, "", base+"/rules/branches/"+branch)
	if err != nil {
		if errors.Is(err, errForbidden) && !public {
			return protectionInfo{}, nil
		}
		return protectionInfo{}, err
	}
	present := make(map[string]bool, len(rules))
	for _, r := range rules {
		if r.Type != "" {
			present[r.Type] = true
		}
	}
	branchProtected := true
	for _, req := range defaultBranchRules {
		if !present[req] {
			branchProtected = false
			break
		}
	}
	state.DefaultBranchProtected = &branchProtected
	info := protectionInfo{owned: owned, ownedTags: ownedTags, available: true}
	if len(owned) == 1 && !branchProtected {
		info.ownedDetail, err = c.ownedDetail(ctx, base, byID, cache, owned[0])
		if err != nil {
			return protectionInfo{}, err
		}
	}
	if state.ReleaseTagsProtected != nil && !*state.ReleaseTagsProtected && len(ownedTags) == 1 {
		info.ownedTagDetail, err = c.ownedDetail(ctx, base, byID, cache, ownedTags[0])
		if err != nil {
			return protectionInfo{}, err
		}
	}
	return info, nil
}

func (c *client) inspect(ctx context.Context, repository string, secrets []string) (repoState, error) {
	base := "repos/" + repository
	repo, err := apiGetTyped[ghRepoResponse](ctx, c, base, false, "", base)
	if err != nil {
		return repoState{}, err
	}
	public := repo.Visibility == "public"
	var (
		vulnAlerts bool
		autoSec    bool
		actions    ghActionsPermissions
		pub        publishingInfo
		prot       protectionInfo
		pvrEnabled *bool
		actionsSt  BaselineState
		pubSt      BaselineState
		protSt     BaselineState
	)
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		var gerr error
		vulnAlerts, gerr = c.enabled(gctx, base+"/vulnerability-alerts", true)
		return gerr
	})
	g.Go(func() error {
		var gerr error
		autoSec, gerr = c.enabled(gctx, base+"/automated-security-fixes", false)
		return gerr
	})
	g.Go(func() error {
		var gerr error
		actions, gerr = c.inspectActions(gctx, base, public, &actionsSt)
		return gerr
	})
	g.Go(func() error {
		var gerr error
		pub, gerr = c.inspectPublishing(gctx, base, public, secrets, &pubSt)
		return gerr
	})
	if public {
		g.Go(func() error {
			pvr, gerr := apiGetTyped[ghEnabledResponse](gctx, c, base+"/private-vulnerability-reporting", false, "", base+"/private-vulnerability-reporting")
			if gerr != nil {
				return gerr
			}
			pvrEnabled = pvr.Enabled
			return nil
		})
	}
	g.Go(func() error {
		var gerr error
		prot, gerr = c.inspectProtection(gctx, base, repo.DefaultBranch, public, &protSt)
		return gerr
	})
	if err := g.Wait(); err != nil {
		return repoState{}, err
	}
	state := BaselineState{
		Visibility:                 repo.Visibility,
		DefaultBranch:              repo.DefaultBranch,
		VulnerabilityAlerts:        vulnAlerts,
		AutomatedSecurityFixes:     autoSec,
		DeleteBranchOnMerge:        repo.DeleteBranchOnMerge,
		AllowSquashMerge:           repo.AllowSquashMerge,
		AllowMergeCommit:           repo.AllowMergeCommit,
		AllowRebaseMerge:           repo.AllowRebaseMerge,
		AllowUpdateBranch:          repo.AllowUpdateBranch,
		SquashMergeCommitTitle:     repo.SquashMergeCommitTitle,
		SquashMergeCommitMessage:   repo.SquashMergeCommitMessage,
		HasIssues:                  repo.HasIssues,
		HasWiki:                    repo.HasWiki,
		HasProjects:                repo.HasProjects,
		HasDiscussions:             repo.HasDiscussions,
		ActionsEnabled:             actionsSt.ActionsEnabled,
		AllowedActions:             actionsSt.AllowedActions,
		SHAPinningRequired:         actionsSt.SHAPinningRequired,
		DefaultWorkflowPermissions: actionsSt.DefaultWorkflowPermissions,
		CanApprovePRReviews:        actionsSt.CanApprovePRReviews,
		ForkPRApprovalPolicy:       actionsSt.ForkPRApprovalPolicy,
		Releases:                   pubSt.Releases,
		ImmutableReleases:          pubSt.ImmutableReleases,
		PrivateVulnReporting:       pvrEnabled,
		HasRulesets:                protSt.HasRulesets,
		Rulesets:                   protSt.Rulesets,
		ReleaseTagsProtected:       protSt.ReleaseTagsProtected,
		DefaultBranchProtected:     protSt.DefaultBranchProtected,
		EnvironmentReleaseTagsOnly: maps.Clone(pubSt.EnvironmentReleaseTagsOnly),
		EnvironmentSecrets:         maps.Clone(pubSt.EnvironmentSecrets),
	}
	if repo.SecurityAndAnalysis != nil {
		if repo.SecurityAndAnalysis.SecretScanning != nil {
			state.SecretScanning = repo.SecurityAndAnalysis.SecretScanning.Status
		}
		if repo.SecurityAndAnalysis.SecretScanningPushProtection != nil {
			state.SecretScanningPushProt = repo.SecurityAndAnalysis.SecretScanningPushProtection.Status
		}
	}
	ssVal := rawOrNil(state.SecretScanning)
	hasSS := public || (ssVal != nil && ssVal != "")
	if b, isBool := ssVal.(bool); isBool && !b {
		hasSS = public
	}
	return repoState{
		repository:                 repository,
		public:                     public,
		secretScanning:             hasSS,
		actions:                    actions,
		environments:               pub.environments,
		publishes:                  pub.publishes,
		otherPolicies:              pub.otherPolicies,
		ownedRulesets:              prot.owned,
		ownedTagRulesets:           prot.ownedTags,
		state:                      state,
		missingTagPolicies:         pub.missingTagPolicies,
		rulesetsAvailable:          prot.available,
		environmentsAvailable:      pub.environmentsAvailable,
		immutableReleasesAvailable: pub.immutableReleasesAvailable,
		ownedRulesetDetail:         prot.ownedDetail,
		ownedTagRulesetDetail:      prot.ownedTagDetail,
	}, nil
}
