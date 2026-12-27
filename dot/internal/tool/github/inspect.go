package github

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"

	"golang.org/x/sync/errgroup"
)

func (c *client) deploymentPolicies(ctx context.Context, base, envName string) (matched bool, others []rawRecord, err error) {
	encoded := url.PathEscape(envName)
	items, err := c.apiGetRecords(ctx, base+"/environments/"+encoded+"/deployment-branch-policies?per_page=100", true, "branch_policies", base+"/environments/"+encoded)
	if err != nil {
		return false, nil, err
	}
	for _, item := range items {
		t, _ := decodeString(item["type"])
		n, _ := decodeString(item["name"])
		if t == "tag" && n == releaseTags {
			matched = true
		} else {
			others = append(others, item)
		}
	}
	return matched, others, nil
}

func rulesetID(item rawRecord, base string) (int64, error) {
	id, ok := decodeStrictInt(item["id"])
	if !ok {
		return 0, fmt.Errorf("%s/rulesets: unexpected ruleset id", base)
	}
	return id, nil
}

func hasCompleteRulesetDetail(item rawRecord) bool {
	conds, ok := decodeRecordOpt(item["conditions"])
	if !ok {
		return false
	}
	refName, ok := decodeRecordOpt(conds["ref_name"])
	if !ok {
		return false
	}
	_, hasInc := decodeSliceOpt(refName["include"])
	_, hasRules := decodeSliceOpt(item["rules"])
	return hasInc && hasRules
}

func (c *client) rulesetDetail(ctx context.Context, base string, item rawRecord) (rawRecord, error) {
	if hasCompleteRulesetDetail(item) {
		return item, nil
	}
	id, err := rulesetID(item, base)
	if err != nil {
		return nil, err
	}
	return c.apiGetRecord(ctx, fmt.Sprintf("%s/rulesets/%d?includes_parents=true", base, id))
}

func (c *client) tagRulesetCoversReleases(ctx context.Context, base string, item rawRecord, cache map[int64]rawRecord) (bool, error) {
	enf, _ := decodeString(item["enforcement"])
	tgt, _ := decodeString(item["target"])
	if enf != "active" || tgt != "tag" {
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
	conds, ok := decodeRecordOpt(detail["conditions"])
	if !ok {
		return false, nil
	}
	refName, ok := decodeRecordOpt(conds["ref_name"])
	if !ok {
		return false, nil
	}
	incRaw, ok := decodeSliceOpt(refName["include"])
	if !ok {
		return false, nil
	}
	hasPattern := false
	for _, entry := range incRaw {
		if s, okS := decodeString(entry); okS && (s == "refs/tags/v*" || s == "~ALL") {
			hasPattern = true
			break
		}
	}
	if !hasPattern || !excludeIsEmpty(refName["exclude"]) {
		return false, nil
	}
	rulesRaw, ok := decodeSliceOpt(detail["rules"])
	if !ok {
		return false, nil
	}
	var hasDel, hasUpd bool
	for _, r := range rulesRaw {
		rec, okR := decodeRecordOpt(r)
		if !okR {
			continue
		}
		rt, _ := decodeString(rec["type"])
		if rt == "deletion" {
			hasDel = true
		}
		if rt == "update" {
			hasUpd = true
		}
	}
	return hasDel && hasUpd, nil
}

func excludeIsEmpty(excRaw jsontext.Value) bool {
	if len(excRaw) == 0 || isJSONNull(excRaw) {
		return true
	}
	excSlice, ok := decodeSliceOpt(excRaw)
	return ok && len(excSlice) == 0
}

func (c *client) ownedDetail(ctx context.Context, base string, items, cache map[int64]rawRecord, id int64) (rawRecord, error) {
	if cached, ok := cache[id]; ok {
		return cached, nil
	}
	item := items[id]
	if hasCompleteRulesetDetail(item) {
		return item, nil
	}
	return c.apiGetRecord(ctx, fmt.Sprintf("%s/rulesets/%d", base, id))
}

func (c *client) inspectRulesets(ctx context.Context, base string, report record) (owned, ownedTags []int64, byID, cache map[int64]rawRecord, err error) {
	rulesets, err := c.apiGetRecords(ctx, base+"/rulesets?includes_parents=true&per_page=100", true, "", base+"/rulesets")
	if err != nil {
		return nil, nil, nil, nil, err
	}
	byID = make(map[int64]rawRecord)
	summaries := make([]record, 0, len(rulesets))
	for _, item := range rulesets {
		id, err := rulesetID(item, base)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		srcType, hasSrc := decodeString(item["source_type"])
		if !hasSrc || srcType == "Repository" {
			byID[id] = item
			tgt, hasTgt := decodeString(item["target"])
			name, _ := decodeString(item["name"])
			if (!hasTgt || tgt == "branch") && name == rulesetName {
				owned = append(owned, id)
			}
			if tgt == "tag" && slices.Contains(tagRulesetNames, name) {
				ownedTags = append(ownedTags, id)
			}
		}
		summaries = append(summaries, record{
			"id":          id,
			"name":        rawValueOrNil(item["name"]),
			"enforcement": rawValueOrNil(item["enforcement"]),
		})
	}
	cache = make(map[int64]rawRecord)
	tagsProtected := false
	for _, item := range rulesets {
		covered, err := c.tagRulesetCoversReleases(ctx, base, item, cache)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		if covered {
			tagsProtected = true
			break
		}
	}
	report["rulesets"] = summaries
	report["release_tags_protected"] = tagsProtected
	return owned, ownedTags, byID, cache, nil
}

func (c *client) inspectActions(ctx context.Context, base string, public bool, report record) (rawRecord, error) {
	actions, err := c.apiGetRecord(ctx, base+"/actions/permissions")
	if err != nil {
		return nil, err
	}
	report["actions_enabled"] = rawValueOrNil(actions["enabled"])
	report["allowed_actions"] = rawValueOrNil(actions["allowed_actions"])
	report["sha_pinning_required"] = rawValueOrNil(actions["sha_pinning_required"])
	enabledFlag, ok := decodeBool(actions["enabled"])
	if !ok || !enabledFlag {
		return actions, nil
	}
	wf, err := c.apiGetRecord(ctx, base+"/actions/permissions/workflow")
	if err != nil {
		return nil, err
	}
	report["default_workflow_permissions"] = rawValueOrNil(wf["default_workflow_permissions"])
	report["can_approve_pull_request_reviews"] = rawValueOrNil(wf["can_approve_pull_request_reviews"])
	if !public {
		return actions, nil
	}
	ap, err := c.apiGetRecord(ctx, base+"/actions/permissions/fork-pr-contributor-approval")
	if err != nil {
		return nil, err
	}
	report["fork_pr_approval_policy"] = rawValueOrNil(ap["approval_policy"])
	return actions, nil
}

type publishingInfo struct {
	environments               map[string]rawRecord
	otherPolicies              map[string][]rawRecord
	missingTagPolicies         map[string]struct{}
	publishes                  bool
	environmentsAvailable      bool
	immutableReleasesAvailable bool
}

func (c *client) fetchPublishingEnvs(ctx context.Context, base string, public bool) (map[string]rawRecord, bool, error) {
	envs := make(map[string]rawRecord)
	items, err := c.apiGetRecords(ctx, base+"/environments?per_page=100", true, "environments", base+"/environments")
	if err != nil {
		if errors.Is(err, errForbidden) && !public {
			return envs, false, nil
		}
		return envs, false, err
	}
	for _, item := range items {
		name, _ := decodeString(item["name"])
		lower := strings.ToLower(name)
		if slices.Contains(publishingEnvironments, lower) {
			if _, dup := envs[lower]; dup {
				return nil, false, fmt.Errorf("%s/environments: duplicate environment matching %q", base, lower)
			}
			envs[lower] = item
		}
	}
	return envs, true, nil
}

func (c *client) inspectEnvPolicies(ctx context.Context, base, name string, env rawRecord) (relTags bool, others []rawRecord, err error) {
	policy, ok := decodeRecordOpt(env["deployment_branch_policy"])
	if !ok {
		return false, nil, nil
	}
	custom, okB := decodeBool(policy["custom_branch_policies"])
	if !okB || !custom {
		return false, nil, nil
	}
	return c.deploymentPolicies(ctx, base, name)
}

func (c *client) inspectEnvSecrets(ctx context.Context, base, envName string) (map[string]bool, error) {
	path := base + "/environments/" + url.PathEscape(envName) + "/secrets?per_page=100"
	items, err := c.apiGetRecords(ctx, path, true, "secrets", path)
	if err != nil {
		return nil, err
	}
	present := make(map[string]bool, len(items))
	for _, item := range items {
		if name, ok := decodeString(item["name"]); ok && name != "" {
			present[name] = true
		}
	}
	return present, nil
}

func (c *client) inspectPublishing(ctx context.Context, base string, public bool, secrets []string, report record) (publishingInfo, error) {
	info := publishingInfo{
		otherPolicies:              make(map[string][]rawRecord),
		missingTagPolicies:         make(map[string]struct{}),
		immutableReleasesAvailable: true,
	}
	var err error
	info.environments, info.environmentsAvailable, err = c.fetchPublishingEnvs(ctx, base, public)
	if err != nil {
		return info, err
	}
	rels, err := c.apiGetRecords(ctx, base+"/releases?per_page=1", false, "", "releases")
	if err != nil {
		return info, err
	}
	hasReleases := len(rels) > 0
	report["releases"] = hasReleases
	info.publishes = hasReleases || len(info.environments) > 0 || len(secrets) > 0
	if public || info.publishes {
		imm, ierr := c.enabled(ctx, base+"/immutable-releases", false)
		switch {
		case ierr == nil:
			report["immutable_releases"] = imm
		case errors.Is(ierr, errForbidden) && !public:
			info.immutableReleasesAvailable = false
		default:
			return info, ierr
		}
	}
	for name, env := range info.environments {
		relTags, others, perr := c.inspectEnvPolicies(ctx, base, name, env)
		if perr != nil {
			return info, perr
		}
		info.otherPolicies[name] = others
		if !relTags {
			info.missingTagPolicies[name] = struct{}{}
		}
		report["environment."+name+".release_tags_only"] = relTags && len(others) == 0
	}
	if len(secrets) > 0 && info.environmentsAvailable {
		present := make(map[string]bool)
		if _, hasRel := info.environments[releaseEnvName]; hasRel {
			present, err = c.inspectEnvSecrets(ctx, base, releaseEnvName)
			if err != nil {
				return info, err
			}
		} else {
			info.missingTagPolicies[releaseEnvName] = struct{}{}
			report["environment."+releaseEnvName+".release_tags_only"] = false
		}
		for _, name := range secrets {
			report["environment."+releaseEnvName+".secret."+name] = present[name]
		}
	}
	return info, nil
}

type protectionInfo struct {
	owned          []int64
	ownedTags      []int64
	available      bool
	ownedDetail    rawRecord
	ownedTagDetail rawRecord
}

func (c *client) inspectProtection(ctx context.Context, base string, repo rawRecord, public bool, report record) (protectionInfo, error) {
	owned, ownedTags, byID, cache, err := c.inspectRulesets(ctx, base, report)
	if err != nil {
		if errors.Is(err, errForbidden) && !public {
			return protectionInfo{}, nil
		}
		return protectionInfo{}, err
	}
	branch, ok := decodeString(repo["default_branch"])
	if !ok || branch == "" {
		return protectionInfo{}, fmt.Errorf("%s: missing default_branch", base)
	}
	rules, err := c.apiGetRecords(ctx, base+"/rules/branches/"+url.PathEscape(branch)+"?per_page=100", true, "", base+"/rules/branches/"+branch)
	if err != nil {
		if errors.Is(err, errForbidden) && !public {
			return protectionInfo{}, nil
		}
		return protectionInfo{}, err
	}
	present := make(map[string]bool)
	for _, r := range rules {
		if t, okT := decodeString(r["type"]); okT {
			present[t] = true
		}
	}
	branchProtected := true
	for _, req := range defaultBranchRules {
		if !present[req] {
			branchProtected = false
			break
		}
	}
	report["default_branch_protected"] = branchProtected
	info := protectionInfo{owned: owned, ownedTags: ownedTags, available: true}
	if len(owned) == 1 && !branchProtected {
		info.ownedDetail, err = c.ownedDetail(ctx, base, byID, cache, owned[0])
		if err != nil {
			return protectionInfo{}, err
		}
	}
	tagsProtected, _ := report["release_tags_protected"].(bool)
	if len(ownedTags) == 1 && !tagsProtected {
		info.ownedTagDetail, err = c.ownedDetail(ctx, base, byID, cache, ownedTags[0])
		if err != nil {
			return protectionInfo{}, err
		}
	}
	return info, nil
}

func (c *client) inspect(ctx context.Context, repository string, secrets []string) (repoState, error) {
	base := "repos/" + repository
	repo, err := c.apiGetRecord(ctx, base)
	if err != nil {
		return repoState{}, err
	}
	vis, _ := decodeString(repo["visibility"])
	public := vis == "public"
	analysis, _ := decodeRecordOpt(repo["security_and_analysis"])
	statusOf := func(name string) any {
		sub, ok := decodeRecordOpt(analysis[name])
		if !ok {
			return nil
		}
		return rawValueOrNil(sub["status"])
	}
	var (
		vulnAlerts bool
		autoSec    bool
		actions    rawRecord
		pub        publishingInfo
		prot       protectionInfo
		pvrEnabled any
	)
	actionsRep := record{}
	pubRep := record{}
	protRep := record{}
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
		actions, gerr = c.inspectActions(gctx, base, public, actionsRep)
		return gerr
	})
	g.Go(func() error {
		var gerr error
		pub, gerr = c.inspectPublishing(gctx, base, public, secrets, pubRep)
		return gerr
	})
	if public {
		g.Go(func() error {
			pvr, gerr := c.apiGetRecord(gctx, base+"/private-vulnerability-reporting")
			if gerr != nil {
				return gerr
			}
			pvrEnabled = rawValueOrNil(pvr["enabled"])
			return nil
		})
	}
	g.Go(func() error {
		var gerr error
		prot, gerr = c.inspectProtection(gctx, base, repo, public, protRep)
		return gerr
	})
	if err := g.Wait(); err != nil {
		return repoState{}, err
	}
	report := record{
		"visibility":                      rawValueOrNil(repo["visibility"]),
		"default_branch":                  rawValueOrNil(repo["default_branch"]),
		"secret_scanning":                 statusOf("secret_scanning"),
		"secret_scanning_push_protection": statusOf("secret_scanning_push_protection"),
		"vulnerability_alerts":            vulnAlerts,
		"automated_security_fixes":        autoSec,
	}
	for k := range mergePolicy {
		report[k] = rawValueOrNil(repo[k])
	}
	for _, f := range features {
		report["has_"+f] = rawValueOrNil(repo["has_"+f])
	}
	maps.Copy(report, actionsRep)
	maps.Copy(report, pubRep)
	if public {
		report["private_vulnerability_reporting"] = pvrEnabled
	}
	maps.Copy(report, protRep)
	ssStatus := statusOf("secret_scanning")
	hasSS := public || (ssStatus != nil && ssStatus != "")
	if b, isBool := ssStatus.(bool); isBool && !b {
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
		report:                     report,
		missingTagPolicies:         pub.missingTagPolicies,
		rulesetsAvailable:          prot.available,
		environmentsAvailable:      pub.environmentsAvailable,
		immutableReleasesAvailable: pub.immutableReleasesAvailable,
		ownedRulesetDetail:         prot.ownedDetail,
		ownedTagRulesetDetail:      prot.ownedTagDetail,
	}, nil
}
