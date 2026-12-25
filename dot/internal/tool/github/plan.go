package github

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

type (
	record    map[string]any
	rawRecord map[string]jsontext.Value
)

const (
	releaseEnvName  = "release"
	releaseTags     = "v*"
	rulesetName     = "Protect default branch"
	tagRulesetName  = "Protect release tags"
	ownerRepoLimit  = 1000
	maxWorkersLimit = 16
)

var (
	features               = []string{"issues", "wiki", "projects", "discussions"}
	publishingEnvironments = []string{"pypi", "release"}
	tagRulesetNames        = []string{tagRulesetName, "Immutable release tags", "Immutable version tags"}
	mergeFlags             = []string{
		"--delete-branch-on-merge",
		"--enable-squash-merge",
		"--squash-merge-commit-message", "pr-title-description",
		"--enable-merge-commit=false",
		"--enable-rebase-merge=false",
		"--allow-update-branch",
	}
	mergePolicy = record{
		"delete_branch_on_merge":      true,
		"allow_squash_merge":          true,
		"allow_merge_commit":          false,
		"allow_rebase_merge":          false,
		"allow_update_branch":         true,
		"squash_merge_commit_title":   "PR_TITLE",
		"squash_merge_commit_message": "PR_BODY",
	}
)

type repoState struct {
	repository                 string
	public                     bool
	secretScanning             bool
	actions                    rawRecord
	environments               map[string]rawRecord
	publishes                  bool
	otherPolicies              map[string][]rawRecord
	ownedRulesets              []int64
	ownedTagRulesets           []int64
	report                     record
	missingTagPolicies         map[string]struct{}
	rulesetsAvailable          bool
	environmentsAvailable      bool
	immutableReleasesAvailable bool
	ownedRulesetDetail         rawRecord
	ownedTagRulesetDetail      rawRecord
}

type plannedWrite struct {
	method string
	path   string
	body   record
}

func isJSONNull(raw jsontext.Value) bool {
	return len(raw) == 0 || strings.TrimSpace(string(raw)) == "null"
}

func decodeRecord(raw jsontext.Value, where string) (rawRecord, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed[0] != '{' {
		return nil, fmt.Errorf("%s: expected a JSON object", where)
	}
	var rec rawRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		return nil, fmt.Errorf("%s: expected a JSON object", where)
	}
	return rec, nil
}

func decodeRecordOpt(raw jsontext.Value) (rawRecord, bool) {
	rec, err := decodeRecord(raw, "")
	return rec, err == nil
}

func decodeSlice(raw jsontext.Value, where string) ([]jsontext.Value, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed[0] != '[' {
		return nil, fmt.Errorf("%s: expected a JSON array", where)
	}
	var out []jsontext.Value
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("%s: expected a JSON array", where)
	}
	return out, nil
}

func decodeSliceOpt(raw jsontext.Value) ([]jsontext.Value, bool) {
	out, err := decodeSlice(raw, "")
	return out, err == nil
}

func decodeRecords(raw jsontext.Value, where string) ([]rawRecord, error) {
	items, err := decodeSlice(raw, where)
	if err != nil {
		return nil, err
	}
	out := make([]rawRecord, 0, len(items))
	for _, it := range items {
		rec, err := decodeRecord(it, where)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, nil
}

func decodeString(raw jsontext.Value) (string, bool) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed[0] != '"' {
		return "", false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", false
	}
	return s, true
}

func decodeBool(raw jsontext.Value) (val, ok bool) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed != "true" && trimmed != "false" {
		return false, false
	}
	return trimmed == "true", true
}

func decodeStrictInt(raw jsontext.Value) (int64, bool) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "true" || trimmed == "false" || trimmed == "null" || strings.ContainsAny(trimmed, ".eE\"'") {
		return 0, false
	}
	var n int64
	if err := json.Unmarshal(raw, &n); err != nil {
		return 0, false
	}
	return n, true
}

func rawValueOrNil(raw jsontext.Value) any {
	if isJSONNull(raw) {
		return nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	return v
}

func branchRulesetTemplate() record {
	return record{
		"name":          rulesetName,
		"target":        "branch",
		"enforcement":   "active",
		"conditions":    record{"ref_name": record{"include": []string{"~DEFAULT_BRANCH"}, "exclude": []string{}}},
		"rules":         []any{record{"type": "deletion"}, record{"type": "non_fast_forward"}, record{"type": "required_linear_history"}},
		"bypass_actors": []any{},
	}
}

func tagRulesetTemplate() record {
	return record{
		"name":          tagRulesetName,
		"target":        "tag",
		"enforcement":   "active",
		"conditions":    record{"ref_name": record{"include": []string{"refs/tags/v*"}, "exclude": []string{}}},
		"rules":         []any{record{"type": "deletion"}, record{"type": "update"}, record{"type": "non_fast_forward"}},
		"bypass_actors": []any{},
	}
}

func extractEnvWaitTimer(name string, rules []rawRecord) (int64, error) {
	for _, rule := range rules {
		if t, _ := decodeString(rule["type"]); t != "wait_timer" {
			continue
		}
		rawTimer := rule["wait_timer"]
		if isJSONNull(rawTimer) {
			return 0, nil
		}
		v, ok := decodeStrictInt(rawTimer)
		if !ok || v < 0 {
			return 0, fmt.Errorf("environment %s: invalid wait_timer value %s", name, strings.TrimSpace(string(rawTimer)))
		}
		return v, nil
	}
	return 0, nil
}

func extractEnvReviewers(name string, rules []rawRecord) (reviewers []record, preventSelf bool, err error) {
	firstRev := true
	for _, rule := range rules {
		if t, _ := decodeString(rule["type"]); t != "required_reviewers" {
			continue
		}
		if firstRev {
			if b, ok := decodeBool(rule["prevent_self_review"]); ok {
				preventSelf = b
			}
			firstRev = false
		}
		rawRevs, has := rule["reviewers"]
		if !has || isJSONNull(rawRevs) {
			continue
		}
		revItems, err := decodeRecords(rawRevs, name)
		if err != nil {
			return nil, false, err
		}
		for _, item := range revItems {
			revObj, err := decodeRecord(item["reviewer"], name)
			if err != nil {
				return nil, false, err
			}
			rtype, _ := decodeString(item["type"])
			rid, okID := decodeStrictInt(revObj["id"])
			if (rtype != "User" && rtype != "Team") || !okID {
				return nil, false, fmt.Errorf("environment %s: unexpected reviewer shape; refusing to drop it", name)
			}
			reviewers = append(reviewers, record{"type": rtype, "id": rid})
		}
	}
	return reviewers, preventSelf, nil
}

func environmentBody(name string, env rawRecord) (record, error) {
	if env == nil {
		return record{
			"deployment_branch_policy": record{"protected_branches": false, "custom_branch_policies": true},
		}, nil
	}
	var rules []rawRecord
	if rawRules, has := env["protection_rules"]; has && !isJSONNull(rawRules) {
		var err error
		rules, err = decodeRecords(rawRules, name)
		if err != nil {
			return nil, err
		}
	}
	for _, rule := range rules {
		switch t, _ := decodeString(rule["type"]); t {
		case "wait_timer", "required_reviewers", "branch_policy":
		default:
			return nil, fmt.Errorf("environment %s: unsupported protection rule type %q; refusing to drop it", name, t)
		}
	}
	waitTimer, err := extractEnvWaitTimer(name, rules)
	if err != nil {
		return nil, err
	}
	reviewers, preventSelf, err := extractEnvReviewers(name, rules)
	if err != nil {
		return nil, err
	}
	canBypass := true
	if b, ok := decodeBool(env["can_admins_bypass"]); ok {
		canBypass = b
	}
	var revField any
	if len(reviewers) > 0 {
		revField = reviewers
	}
	return record{
		"wait_timer":               waitTimer,
		"prevent_self_review":      preventSelf,
		"can_admins_bypass":        canBypass,
		"reviewers":                revField,
		"deployment_branch_policy": record{"protected_branches": false, "custom_branch_policies": true},
	}, nil
}

func formatInt64List(ids []int64) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	return strings.Join(parts, ", ")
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
	names := slices.Sorted(maps.Keys(st.otherPolicies))
	for _, name := range names {
		policies := st.otherPolicies[name]
		if len(policies) == 0 {
			continue
		}
		found := make([]string, 0, len(policies))
		for _, item := range policies {
			t, _ := decodeString(item["type"])
			n, _ := decodeString(item["name"])
			var idStr string
			if idInt, ok := decodeStrictInt(item["id"]); ok {
				idStr = strconv.FormatInt(idInt, 10)
			} else {
				idStr = fmt.Sprintf("%v", rawValueOrNil(item["id"]))
			}
			found = append(found, fmt.Sprintf("%s '%s' id %s", t, n, idStr))
		}
		path := fmt.Sprintf("repos/%s/environments/%s/deployment-branch-policies/ID", st.repository, name)
		problems = append(problems, fmt.Sprintf(
			"environment %s: policies other than tag '%s' still allow deployments (%s); delete each only with the user's approval (`gh api --method DELETE %s`), then rerun",
			name, releaseTags, strings.Join(found, ", "), path,
		))
	}
	return problems
}

func mergeRuleset(existing rawRecord, tmpl record) (record, error) {
	name, _ := tmpl["name"].(string)
	if existing == nil {
		return nil, fmt.Errorf("ruleset '%s': missing existing definition; refusing to overwrite", name)
	}
	rawRules, ok := decodeSliceOpt(existing["rules"])
	if !ok {
		return nil, fmt.Errorf("ruleset '%s': expected rules list; refusing to overwrite", name)
	}
	preserved := make([]any, 0, len(rawRules)+3)
	present := make(map[string]bool)
	for _, rr := range rawRules {
		obj, okO := decodeRecordOpt(rr)
		if !okO {
			return nil, fmt.Errorf("ruleset '%s': unexpected rule entry; refusing to overwrite", name)
		}
		rt, okT := decodeString(obj["type"])
		if !okT || rt == "" {
			return nil, fmt.Errorf("ruleset '%s': rule missing type string; refusing to overwrite", name)
		}
		var full map[string]any
		if err := json.Unmarshal(rr, &full); err != nil {
			return nil, fmt.Errorf("ruleset '%s': unexpected rule entry; refusing to overwrite", name)
		}
		preserved = append(preserved, full)
		present[rt] = true
	}
	reqRules, _ := tmpl["rules"].([]any)
	for _, r := range reqRules {
		rm, okR := r.(record)
		if !okR {
			continue
		}
		rt, _ := rm["type"].(string)
		if rt != "" && !present[rt] {
			preserved = append(preserved, rm)
			present[rt] = true
		}
	}
	rawConds, ok := decodeRecordOpt(existing["conditions"])
	if !ok {
		return nil, fmt.Errorf("ruleset '%s': expected conditions object; refusing to overwrite", name)
	}
	rawRef, ok := decodeRecordOpt(rawConds["ref_name"])
	if !ok {
		return nil, fmt.Errorf("ruleset '%s': expected conditions.ref_name object; refusing to overwrite", name)
	}
	rawInc, ok := decodeSliceOpt(rawRef["include"])
	if !ok {
		return nil, fmt.Errorf("ruleset '%s': expected conditions.ref_name.include string list; refusing to overwrite", name)
	}
	tmplConds, _ := tmpl["conditions"].(record)
	tmplRef, _ := tmplConds["ref_name"].(record)
	tmplInc, _ := tmplRef["include"].([]string)
	combined := slices.Clone(tmplInc)
	for _, entry := range rawInc {
		s, okS := decodeString(entry)
		if !okS || s == "" {
			return nil, fmt.Errorf("ruleset '%s': expected conditions.ref_name.include string list; refusing to overwrite", name)
		}
		if !slices.Contains(combined, s) {
			combined = append(combined, s)
		}
	}
	tmpl["rules"] = preserved
	tmplRef["include"] = combined
	tmplRef["exclude"] = []string{}
	tmplConds["ref_name"] = tmplRef
	tmpl["conditions"] = tmplConds
	return tmpl, nil
}

func protectsReleases(st repoState) bool {
	en, ok := decodeBool(st.actions["enabled"])
	return st.publishes || (st.public && ok && en)
}

func plan(st repoState, opts BaselineOptions) (expected record, notes []string, writes []plannedWrite, secretWrites []string, err error) {
	base := "repos/" + st.repository
	expected = maps.Clone(mergePolicy)
	for _, f := range opts.Disable {
		expected["has_"+f] = false
	}
	expected["vulnerability_alerts"] = true
	expected["automated_security_fixes"] = true
	writes = []plannedWrite{
		{method: "PUT", path: base + "/vulnerability-alerts"},
		{method: "PUT", path: base + "/automated-security-fixes"},
	}
	if st.secretScanning {
		expected["secret_scanning"] = "enabled"
		expected["secret_scanning_push_protection"] = "enabled"
	} else {
		notes = append(notes, "secret scanning is unavailable (no security_and_analysis.secret_scanning); left unchanged")
	}
	planActions(st, base, opts.SkipSHAPinning, expected, &notes, &writes)
	if err := planRulesetsAndReleases(st, base, opts.Secrets, expected, &notes, &writes, &secretWrites); err != nil {
		return nil, nil, nil, nil, err
	}
	return expected, notes, writes, secretWrites, nil
}

func planActions(st repoState, base string, skipPin bool, expected record, notes *[]string, writes *[]plannedWrite) {
	enabledFlag, ok := decodeBool(st.actions["enabled"])
	if !ok || !enabledFlag {
		*notes = append(*notes, "GitHub Actions is disabled; Actions hardening left untouched")
		return
	}
	if !skipPin {
		expected["sha_pinning_required"] = true
		body := record{"enabled": true, "sha_pinning_required": true}
		if allowed := rawValueOrNil(st.actions["allowed_actions"]); allowed != nil {
			body["allowed_actions"] = allowed
		}
		*writes = append(*writes, plannedWrite{method: "PUT", path: base + "/actions/permissions", body: body})
	}
	expected["default_workflow_permissions"] = "read"
	expected["can_approve_pull_request_reviews"] = false
	*writes = append(*writes, plannedWrite{
		method: "PUT",
		path:   base + "/actions/permissions/workflow",
		body:   record{"default_workflow_permissions": "read", "can_approve_pull_request_reviews": false},
	})
	if st.public {
		expected["fork_pr_approval_policy"] = "all_external_contributors"
		*writes = append(*writes, plannedWrite{
			method: "PUT",
			path:   base + "/actions/permissions/fork-pr-contributor-approval",
			body:   record{"approval_policy": "all_external_contributors"},
		})
	}
}

func planReleaseItems(st repoState, base string, secrets []string, expected record, notes *[]string, writes *[]plannedWrite, secretWrites *[]string) error {
	if !protectsReleases(st) && len(secrets) == 0 {
		*notes = append(*notes, "no GitHub release, publishing environment, or public Actions workflow; immutable releases skipped")
		return nil
	}
	if st.immutableReleasesAvailable {
		expected["immutable_releases"] = true
		*writes = append(*writes, plannedWrite{method: "PUT", path: base + "/immutable-releases"})
	} else {
		*notes = append(*notes, "private repository immutable releases unavailable (HTTP 403); skipped")
	}
	envSet := make(map[string]rawRecord, len(st.environments)+1)
	maps.Copy(envSet, st.environments)
	if len(secrets) > 0 && st.environmentsAvailable {
		if _, ok := envSet[releaseEnvName]; !ok {
			envSet[releaseEnvName] = nil
		}
	}
	envNames := slices.Sorted(maps.Keys(envSet))
	for _, name := range envNames {
		body, err := environmentBody(name, envSet[name])
		if err != nil {
			return err
		}
		expected["environment."+name+".release_tags_only"] = true
		*writes = append(*writes, plannedWrite{method: "PUT", path: base + "/environments/" + name, body: body})
		if _, missing := st.missingTagPolicies[name]; missing {
			*writes = append(*writes, plannedWrite{
				method: "POST",
				path:   base + "/environments/" + name + "/deployment-branch-policies",
				body:   record{"name": releaseTags, "type": "tag"},
			})
		}
	}
	if len(secrets) > 0 && st.environmentsAvailable {
		for _, name := range secrets {
			expected["environment."+releaseEnvName+".secret."+name] = true
			*secretWrites = append(*secretWrites, name)
		}
	}
	return nil
}

func planRulesetsAndReleases(st repoState, base string, secrets []string, expected record, notes *[]string, writes *[]plannedWrite, secretWrites *[]string) error {
	if !st.environmentsAvailable {
		*notes = append(*notes, "private repository environments unavailable (HTTP 403); skipped")
	}
	if err := planReleaseItems(st, base, secrets, expected, notes, writes, secretWrites); err != nil {
		return err
	}
	if st.public {
		expected["private_vulnerability_reporting"] = true
		*writes = append(*writes, plannedWrite{method: "PUT", path: base + "/private-vulnerability-reporting"})
	} else {
		*notes = append(*notes, "private repository: fork PR approval and private vulnerability reporting skipped")
	}
	if !st.rulesetsAvailable {
		*notes = append(*notes, "private repository rulesets unavailable (HTTP 403); skipped")
		return nil
	}
	expected["default_branch_protected"] = true
	branchProt, _ := st.report["default_branch_protected"].(bool)
	switch {
	case branchProt:
		*notes = append(*notes, "default branch already blocks deletion, force pushes, and merge commits; existing ruleset preserved")
	case len(st.ownedRulesets) > 0:
		merged, err := mergeRuleset(st.ownedRulesetDetail, branchRulesetTemplate())
		if err != nil {
			return err
		}
		*writes = append(*writes, plannedWrite{method: "PUT", path: fmt.Sprintf("%s/rulesets/%d", base, st.ownedRulesets[0]), body: merged})
	default:
		*writes = append(*writes, plannedWrite{method: "POST", path: base + "/rulesets", body: branchRulesetTemplate()})
	}
	if !protectsReleases(st) {
		return nil
	}
	return planTagRuleset(st, base, expected, notes, writes)
}

func planTagRuleset(st repoState, base string, expected record, notes *[]string, writes *[]plannedWrite) error {
	expected["release_tags_protected"] = true
	tagsProt, _ := st.report["release_tags_protected"].(bool)
	switch {
	case tagsProt:
		*notes = append(*notes, "active tag ruleset already protects release tags; existing ruleset preserved")
	case len(st.ownedTagRulesets) > 0:
		merged, err := mergeRuleset(st.ownedTagRulesetDetail, tagRulesetTemplate())
		if err != nil {
			return err
		}
		*writes = append(*writes, plannedWrite{method: "PUT", path: fmt.Sprintf("%s/rulesets/%d", base, st.ownedTagRulesets[0]), body: merged})
	default:
		*writes = append(*writes, plannedWrite{method: "POST", path: base + "/rulesets", body: tagRulesetTemplate()})
	}
	return nil
}
