package skills_test

import (
	"encoding/json/v2"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestPublicApplySetsEveryBaselineSetting(t *testing.T) {
	t.Parallel()
	res, calls := runGHBaseline(t, map[string]any{"before": ghPublicBefore(nil), "after": ghPublicAfter()}, "", "--apply", "--disable", "wiki")
	if res.ExitCode != 0 {
		t.Fatalf("apply failed (%d): %s%s", res.ExitCode, res.Stdout, res.Stderr)
	}
	wantMuts := []string{
		"repo edit owner/repo --delete-branch-on-merge --enable-squash-merge --squash-merge-commit-message pr-title-description --enable-merge-commit=false --enable-rebase-merge=false --allow-update-branch --enable-wiki=false --enable-secret-scanning --enable-secret-scanning-push-protection",
		"PUT " + ghBase + "/vulnerability-alerts",
		"PUT " + ghBase + "/automated-security-fixes",
		"PUT " + ghBase + "/actions/permissions",
		"PUT " + ghBase + "/actions/permissions/workflow",
		"PUT " + ghBase + "/actions/permissions/fork-pr-contributor-approval",
		"PUT " + ghBase + "/immutable-releases",
		"PUT " + ghBase + "/environments/pypi",
		"POST " + ghBase + "/environments/pypi/deployment-branch-policies",
		"PUT " + ghBase + "/private-vulnerability-reporting",
		"POST " + ghBase + "/rulesets",
		"POST " + ghBase + "/rulesets",
	}
	if diff := cmp.Diff(wantMuts, ghMutations(calls)); diff != "" {
		t.Fatalf("mutations mismatch (-want +got):\n%s", diff)
	}
	sent := ghBodies(calls)
	posts := ghRulesetPosts(calls)
	if len(posts) != 2 || posts[0]["name"] != "Protect default branch" || posts[1]["name"] != "Protect release tags" || posts[1]["target"] != "tag" {
		t.Fatalf("ruleset posts = %+v", posts)
	}
	for _, post := range posts {
		bypass, ok := post["bypass_actors"].([]any)
		if !ok || len(bypass) != 0 {
			t.Fatalf("ruleset %v must have empty bypass_actors, got %#v", post["name"], post["bypass_actors"])
		}
	}
	ap := sent[ghBase+"/actions/permissions"]
	apEnabled, _ := ap["enabled"].(bool)
	apPin, _ := ap["sha_pinning_required"].(bool)
	if !apEnabled || ap["allowed_actions"] != "selected" || !apPin {
		t.Fatalf("actions permissions = %v", ap)
	}
	pypi := sent[ghBase+"/environments/pypi"]
	preventSelf, _ := pypi["prevent_self_review"].(bool)
	adminsBypass, _ := pypi["can_admins_bypass"].(bool)
	if !preventSelf || !adminsBypass {
		t.Fatalf("pypi body = %v", pypi)
	}
	pol := sent[ghBase+"/environments/pypi/deployment-branch-policies"]
	if pol["name"] != "v*" || pol["type"] != "tag" {
		t.Fatalf("policy body = %v", pol)
	}
	var report struct {
		Drift   []string         `json:"drift"`
		Changed map[string][]any `json:"changed"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Drift) != 0 {
		t.Fatalf("unexpected drift: %+v", report)
	}
	if diff := cmp.Diff([]any{true, false}, report.Changed["allow_merge_commit"]); diff != "" {
		t.Fatalf("allow_merge_commit change mismatch (-want +got):\n%s", diff)
	}
}

func TestOtherDeploymentPoliciesAreDriftAndNeverDeleted(t *testing.T) {
	t.Parallel()
	policies := ghBase + "/environments/pypi/deployment-branch-policies"
	state := ghPublicBefore(nil)
	maps.Copy(state, ghPublicAfter())
	state["GET "+policies+"?per_page=100"] = []any{
		map[string]any{
			"branch_policies": []any{
				map[string]any{"id": 4, "name": "v*", "type": "tag"},
				map[string]any{"id": 5, "name": "main", "type": "branch"},
				map[string]any{"id": 6, "name": "*", "type": "tag"},
			},
		},
	}
	for _, tc := range []struct {
		mode  string
		flags []string
	}{
		{"default", nil},
		{"check", []string{"--check"}},
		{"apply", []string{"--apply"}},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			t.Parallel()
			res, calls := runGHBaseline(t, map[string]any{"before": state}, "", tc.flags...)
			if res.ExitCode != 1 {
				t.Fatalf("expected exit 1, got %d: %s", res.ExitCode, res.Stderr)
			}
			var report struct {
				State map[string]any `json:"state"`
				Drift []string       `json:"drift"`
			}
			if err := json.Unmarshal([]byte(res.Stdout), &report); err != nil {
				t.Fatal(err)
			}
			relOnly, hasRelOnly := report.State["environment.pypi.release_tags_only"].(bool)
			if !hasRelOnly || relOnly {
				t.Fatalf("release_tags_only = %v, want false", report.State["environment.pypi.release_tags_only"])
			}
			if len(report.Drift) != 2 || !strings.Contains(report.Drift[1], "branch 'main' id 5, tag '*' id 6") {
				t.Fatalf("unexpected drift: %v", report.Drift)
			}
			muts := ghMutations(calls)
			if tc.mode != "apply" && len(muts) != 0 {
				t.Fatalf("mode %s mutated: %v", tc.mode, muts)
			}
			for _, m := range muts {
				if strings.Contains(m, policies) {
					t.Fatalf("must not mutate deployment policies: %s", m)
				}
			}
		})
	}
}

func TestPrivateRepositoryWithoutSecretScanningReportsGap(t *testing.T) {
	t.Parallel()
	before := map[string]any{
		"GET " + ghBase:                          ghRepository("private", nil),
		"GET " + ghBase + "/actions/permissions": map[string]any{"enabled": false},
		"GET " + ghBase + "/releases?per_page=1": []any{},
	}
	errors := map[string]any{
		"GET " + ghBase + "/environments?per_page=100":                   403,
		"GET " + ghBase + "/rulesets?includes_parents=true&per_page=100": 403,
		"GET " + ghBase + "/rules/branches/main?per_page=100":            403,
	}
	after := map[string]any{
		"GET " + ghBase: ghRepository("private", ghMerged),
		"GET " + ghBase + "/automated-security-fixes": map[string]any{"enabled": true},
		"GET " + ghBase + "/vulnerability-alerts":     nil,
	}
	res, calls := runGHBaseline(t, map[string]any{"before": before, "after": after, "errors": errors}, "", "--apply")
	if res.ExitCode != 0 {
		t.Fatalf("apply failed: %+v", res)
	}
	muts := ghMutations(calls)
	if len(muts) != 3 || strings.Contains(muts[0], "--enable-secret-scanning") ||
		muts[1] != "PUT "+ghBase+"/vulnerability-alerts" || muts[2] != "PUT "+ghBase+"/automated-security-fixes" {
		t.Fatalf("unexpected mutations: %v", muts)
	}
	for _, want := range []string{"secret scanning is unavailable", "Actions is disabled", "rulesets unavailable (HTTP 403)"} {
		if !strings.Contains(res.Stdout, want) {
			t.Fatalf("missing expected note %q in %s", want, res.Stdout)
		}
	}
}

func TestPrivateProRepositoryAppliesRulesetsAndImmutableReleases(t *testing.T) {
	t.Parallel()
	before := map[string]any{
		"GET " + ghBase:                                                  ghRepository("private", nil),
		"GET " + ghBase + "/actions/permissions":                         map[string]any{"enabled": false},
		"GET " + ghBase + "/environments?per_page=100":                   []any{map[string]any{"environments": []any{}}},
		"GET " + ghBase + "/releases?per_page=1":                         []any{map[string]any{"id": 1}},
		"GET " + ghBase + "/rulesets?includes_parents=true&per_page=100": []any{[]any{}},
		"GET " + ghBase + "/rules/branches/main?per_page=100":            []any{[]any{}},
	}
	after := map[string]any{
		"GET " + ghBase: ghRepository("private", ghMerged),
		"GET " + ghBase + "/automated-security-fixes": map[string]any{"enabled": true},
		"GET " + ghBase + "/vulnerability-alerts":     nil,
		"GET " + ghBase + "/immutable-releases":       map[string]any{"enabled": true},
		"GET " + ghBase + "/rulesets?includes_parents=true&per_page=100": []any{
			[]any{
				map[string]any{"id": 3, "name": "Protect default branch", "enforcement": "active", "target": "branch"},
				map[string]any{
					"id":          4,
					"name":        "Protect release tags",
					"enforcement": "active",
					"target":      "tag",
					"conditions":  map[string]any{"ref_name": map[string]any{"include": []any{"refs/tags/v*"}, "exclude": []any{}}},
					"rules":       []any{map[string]any{"type": "deletion"}, map[string]any{"type": "update"}, map[string]any{"type": "non_fast_forward"}},
				},
			},
		},
		"GET " + ghBase + "/rules/branches/main?per_page=100": []any{
			[]any{
				map[string]any{"type": "deletion"},
				map[string]any{"type": "non_fast_forward"},
				map[string]any{"type": "required_linear_history"},
			},
		},
	}
	res, calls := runGHBaseline(t, map[string]any{"before": before, "after": after}, "", "--apply")
	if res.ExitCode != 0 {
		t.Fatalf("apply failed (%d): %s%s", res.ExitCode, res.Stdout, res.Stderr)
	}
	wantMuts := []string{
		"repo edit owner/repo --delete-branch-on-merge --enable-squash-merge --squash-merge-commit-message pr-title-description --enable-merge-commit=false --enable-rebase-merge=false --allow-update-branch",
		"PUT " + ghBase + "/vulnerability-alerts",
		"PUT " + ghBase + "/automated-security-fixes",
		"PUT " + ghBase + "/immutable-releases",
		"POST " + ghBase + "/rulesets",
		"POST " + ghBase + "/rulesets",
	}
	if diff := cmp.Diff(wantMuts, ghMutations(calls)); diff != "" {
		t.Fatalf("mutations mismatch (-want +got):\n%s", diff)
	}
	posts := ghRulesetPosts(calls)
	if len(posts) != 2 || posts[0]["name"] != "Protect default branch" || posts[1]["name"] != "Protect release tags" || posts[1]["target"] != "tag" {
		t.Fatalf("ruleset posts = %+v", posts)
	}
	for _, post := range posts {
		bypass, ok := post["bypass_actors"].([]any)
		if !ok || len(bypass) != 0 {
			t.Fatalf("ruleset %v must have empty bypass_actors, got %#v", post["name"], post["bypass_actors"])
		}
	}
	for _, c := range calls {
		last := c.Args[len(c.Args)-1]
		if strings.Contains(last, "private-vulnerability-reporting") || strings.Contains(last, "fork-pr-contributor-approval") {
			t.Fatalf("private repo must not call %s", last)
		}
	}
}

func TestApplyPreservesAlreadyCompliantOwnedRuleset(t *testing.T) {
	t.Parallel()
	t.Run("public_branch_compliant_tag_incomplete", func(t *testing.T) {
		t.Parallel()
		incompleteTag := map[string]any{
			"id":          4,
			"name":        "Protect release tags",
			"enforcement": "active",
			"target":      "tag",
			"conditions":  map[string]any{"ref_name": map[string]any{"include": []any{"refs/tags/v*", "refs/tags/release-*"}, "exclude": []any{}}},
			"rules":       []any{map[string]any{"type": "deletion"}, map[string]any{"type": "non_fast_forward"}, map[string]any{"type": "required_signatures"}},
		}
		branchRS := map[string]any{"id": 3, "name": "Protect default branch", "enforcement": "active", "target": "branch"}
		before := ghPublicBefore([]any{branchRS, incompleteTag})
		before["GET "+ghBase+"/rules/branches/main?per_page=100"] = []any{
			[]any{
				map[string]any{"type": "deletion"},
				map[string]any{"type": "non_fast_forward"},
				map[string]any{"type": "required_linear_history"},
			},
		}
		before["GET "+ghBase+"/immutable-releases"] = map[string]any{"enabled": true}
		before["GET "+ghBase+"/private-vulnerability-reporting"] = map[string]any{"enabled": true}
		res, calls := runGHBaseline(t, map[string]any{"before": before, "after": ghPublicAfter()}, "", "--apply", "--disable", "wiki")
		if res.ExitCode != 0 {
			t.Fatalf("apply failed (%d): %s%s", res.ExitCode, res.Stdout, res.Stderr)
		}
		muts := ghMutations(calls)
		if slices.Contains(muts, "PUT "+ghBase+"/rulesets/3") {
			t.Fatalf("must not overwrite already-compliant branch ruleset: %v", muts)
		}
		tagBody, ok := ghBodies(calls)[ghBase+"/rulesets/4"]
		if !ok {
			t.Fatalf("must repair incomplete tag ruleset id 4: %v", muts)
		}
		tagRules, _ := tagBody["rules"].([]any)
		if len(tagRules) != 4 {
			t.Fatalf("PUT /rulesets/4 expected 4 rules, got %+v", tagRules)
		}
		tagTypes := make(map[string]bool)
		for _, r := range tagRules {
			if m, ok := r.(map[string]any); ok {
				if rt, ok := m["type"].(string); ok {
					tagTypes[rt] = true
				}
			}
		}
		for _, want := range []string{"deletion", "non_fast_forward", "required_signatures", "update"} {
			if !tagTypes[want] {
				t.Fatalf("PUT /rulesets/4 missing rule %q: %+v", want, tagBody)
			}
		}
		conds, _ := tagBody["conditions"].(map[string]any)
		refName, _ := conds["ref_name"].(map[string]any)
		inc, _ := refName["include"].([]any)
		if !slices.Contains(inc, any("refs/tags/v*")) || !slices.Contains(inc, any("refs/tags/release-*")) {
			t.Fatalf("PUT /rulesets/4 dropped include patterns: %+v", tagBody)
		}
	})
	t.Run("private_branch_compliant_preserved", func(t *testing.T) {
		t.Parallel()
		branchRS := map[string]any{"id": 3, "name": "Protect default branch", "enforcement": "active", "target": "branch"}
		before := map[string]any{
			"GET " + ghBase: ghRepository("private", ghMerged),
			"GET " + ghBase + "/vulnerability-alerts":                        nil,
			"GET " + ghBase + "/automated-security-fixes":                    map[string]any{"enabled": true},
			"GET " + ghBase + "/actions/permissions":                         map[string]any{"enabled": false},
			"GET " + ghBase + "/environments?per_page=100":                   []any{map[string]any{"environments": []any{}}},
			"GET " + ghBase + "/releases?per_page=1":                         []any{},
			"GET " + ghBase + "/rulesets?includes_parents=true&per_page=100": []any{[]any{branchRS}},
			"GET " + ghBase + "/rules/branches/main?per_page=100": []any{
				[]any{
					map[string]any{"type": "deletion"},
					map[string]any{"type": "non_fast_forward"},
					map[string]any{"type": "required_linear_history"},
				},
			},
		}
		res, calls := runGHBaseline(t, map[string]any{"before": before}, "", "--apply")
		if res.ExitCode != 0 {
			t.Fatalf("apply failed (%d): %s%s", res.ExitCode, res.Stdout, res.Stderr)
		}
		muts := ghMutations(calls)
		if slices.Contains(muts, "PUT "+ghBase+"/rulesets/3") || slices.Contains(muts, "POST "+ghBase+"/rulesets") {
			t.Fatalf("must preserve compliant private branch ruleset: %v", muts)
		}
	})
}

func TestDuplicateRulesetsStopBeforeAnyChange(t *testing.T) {
	t.Parallel()
	owned := []any{
		map[string]any{"id": 7, "name": "Protect default branch", "target": "branch"},
		map[string]any{"id": 9, "name": "Protect default branch", "target": "branch"},
	}
	res, calls := runGHBaseline(t, map[string]any{"before": ghPublicBefore(owned)}, "", "--apply")
	if res.ExitCode != 1 || !strings.Contains(res.Stderr, "rulesets 7, 9") || !strings.Contains(res.Stderr, "nothing was changed") || len(ghMutations(calls)) != 0 {
		t.Fatalf("duplicate rulesets unexpected: res=%+v muts=%v", res, ghMutations(calls))
	}
}

func TestDefaultAndCheckOnlyReadAndReportDrift(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		mode  string
		flags []string
	}{
		{"default", nil},
		{"check", []string{"--check"}},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			t.Parallel()
			res, calls := runGHBaseline(t, map[string]any{"before": ghPublicBefore(nil)}, "", tc.flags...)
			if res.ExitCode != 1 || len(calls) == 0 || len(ghMutations(calls)) != 0 {
				t.Fatalf("mode %s unexpected: exit=%d calls=%d muts=%v", tc.mode, res.ExitCode, len(calls), ghMutations(calls))
			}
			var report struct {
				Drift         []string         `json:"drift"`
				PlannedWrites []map[string]any `json:"planned_writes"`
			}
			if err := json.Unmarshal([]byte(res.Stdout), &report); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(res.Stdout, `"changed"`) || len(report.PlannedWrites) == 0 {
				t.Fatalf("unexpected report: %s", res.Stdout)
			}
			for _, want := range []string{
				"allow_merge_commit: expected false, found true",
				"vulnerability_alerts: expected true, found false",
				"automated_security_fixes: expected true, found false",
				"default_branch_protected: expected true, found false",
				"release_tags_protected: expected true, found false",
			} {
				if !slices.Contains(report.Drift, want) {
					t.Fatalf("drift missing %q: %v", want, report.Drift)
				}
			}
			foundPolWrite := false
			for _, w := range report.PlannedWrites {
				p, _ := w["path"].(string)
				if w["method"] == "POST" && strings.HasSuffix(p, "/environments/pypi/deployment-branch-policies") {
					foundPolWrite = true
				}
			}
			if !foundPolWrite {
				t.Fatalf("planned_writes missing deployment-branch-policies POST: %+v", report.PlannedWrites)
			}
		})
	}
}

func TestInvalidRepositoryIsUsageError(t *testing.T) {
	t.Parallel()
	res, calls := runGHBaseline(t, map[string]any{"before": map[string]any{}}, "../escape", "--check")
	if res.ExitCode != 2 || len(calls) != 0 {
		t.Fatalf("expected exit 2 and 0 calls, got exit=%d calls=%d", res.ExitCode, len(calls))
	}
}

func TestEnvironmentPreservesFalseAdminBypassAndFlagsMissingAlerts(t *testing.T) {
	t.Parallel()
	before := ghPublicBefore(nil)
	before["GET "+ghBase+"/environments?per_page=100"] = []any{
		map[string]any{
			"environments": []any{
				map[string]any{
					"name":              "pypi",
					"can_admins_bypass": false,
					"protection_rules":  []any{map[string]any{"type": "wait_timer", "wait_timer": 5}, ghReviewers},
				},
			},
		},
	}
	after := ghPublicAfter()
	delete(after, "GET "+ghBase+"/vulnerability-alerts")
	res, calls := runGHBaseline(t, map[string]any{"before": before, "after": after}, "", "--apply", "--disable", "wiki")
	if res.ExitCode != 1 {
		t.Fatalf("expected exit 1, got %d", res.ExitCode)
	}
	adminsBypass, hasBypass := ghBodies(calls)[ghBase+"/environments/pypi"]["can_admins_bypass"].(bool)
	if !hasBypass || adminsBypass {
		t.Fatalf("can_admins_bypass not preserved: %v", ghBodies(calls)[ghBase+"/environments/pypi"])
	}
	if !strings.Contains(res.Stdout, "vulnerability_alerts: expected true, found false") {
		t.Fatalf("missing vulnerability_alerts drift: %s", res.Stdout)
	}
}

func TestDefaultBranchWithSlashIsURLEncoded(t *testing.T) {
	t.Parallel()
	before := ghPublicBefore(nil)
	fields := maps.Clone(ghMerged)
	fields["default_branch"] = "release/v1"
	before["GET "+ghBase] = ghRepository("public", fields)
	delete(before, "GET "+ghBase+"/rules/branches/main?per_page=100")
	before["GET "+ghBase+"/rules/branches/release%2Fv1?per_page=100"] = []any{
		[]any{
			map[string]any{"type": "deletion"},
			map[string]any{"type": "non_fast_forward"},
			map[string]any{"type": "required_linear_history"},
		},
	}
	res, calls := runGHBaseline(t, map[string]any{"before": before}, "", "--check")
	foundEncoded := slices.ContainsFunc(calls, func(c ghCall) bool {
		return len(c.Args) > 0 && c.Args[len(c.Args)-1] == ghBase+"/rules/branches/release%2Fv1?per_page=100"
	})
	if !foundEncoded || (!strings.Contains(res.Stdout, `"default_branch_protected": true`) && !strings.Contains(res.Stdout, `"default_branch_protected":true`)) {
		t.Fatalf("encoded branch check failed: found=%v stdout=%s", foundEncoded, res.Stdout)
	}
}

func TestInvalidWaitTimerBoolFailsClosedViaCLI(t *testing.T) {
	t.Parallel()
	before := ghPublicBefore(nil)
	before["GET "+ghBase+"/environments?per_page=100"] = []any{
		map[string]any{
			"environments": []any{
				map[string]any{
					"name":             "pypi",
					"protection_rules": []any{map[string]any{"type": "wait_timer", "wait_timer": true}},
				},
			},
		},
	}
	res, calls := runGHBaseline(t, map[string]any{"before": before}, "", "--apply", "--disable", "wiki")
	if res.ExitCode != 1 || !strings.Contains(res.Stderr, "wait_timer") || len(ghMutations(calls)) != 0 {
		t.Fatalf("expected wait_timer failure before mutations: res=%+v muts=%v", res, ghMutations(calls))
	}
}

func TestLinearHistoryMissingIsRepairedOnBranchRuleset(t *testing.T) {
	t.Parallel()
	branchRS := map[string]any{"id": 3, "name": "Protect default branch", "enforcement": "active", "target": "branch"}
	before := ghPublicBefore([]any{branchRS})
	before["GET "+ghBase+"/rulesets/3"] = map[string]any{
		"id":          3,
		"name":        "Protect default branch",
		"target":      "branch",
		"enforcement": "active",
		"conditions":  map[string]any{"ref_name": map[string]any{"include": []any{"~DEFAULT_BRANCH", "refs/heads/release/*"}, "exclude": []any{}}},
		"rules": []any{
			map[string]any{"type": "deletion"},
			map[string]any{"type": "non_fast_forward"},
			map[string]any{"type": "required_signatures"},
			map[string]any{"type": "pull_request", "parameters": map[string]any{"required_approving_review_count": 1}},
		},
		"bypass_actors": []any{},
	}
	before["GET "+ghBase+"/rules/branches/main?per_page=100"] = []any{
		[]any{map[string]any{"type": "deletion"}, map[string]any{"type": "non_fast_forward"}},
	}
	chk, _ := runGHBaseline(t, map[string]any{"before": before}, "", "--check")
	if chk.ExitCode != 1 || !strings.Contains(chk.Stdout, "default_branch_protected: expected true, found false") {
		t.Fatalf("expected linear history drift on check: %+v", chk)
	}
	res, calls := runGHBaseline(t, map[string]any{"before": before, "after": ghPublicAfter()}, "", "--apply", "--disable", "wiki")
	if res.ExitCode != 0 {
		t.Fatalf("apply failed (%d): %s%s", res.ExitCode, res.Stdout, res.Stderr)
	}
	putBody, ok := ghBodies(calls)[ghBase+"/rulesets/3"]
	if !ok {
		t.Fatalf("expected PUT /rulesets/3, got mutations: %v", ghMutations(calls))
	}
	rawRules, _ := putBody["rules"].([]any)
	if len(rawRules) != 5 {
		t.Fatalf("PUT /rulesets/3 expected 5 unique rules, got %+v", rawRules)
	}
	ruleByType := make(map[string]map[string]any)
	for _, r := range rawRules {
		if m, ok := r.(map[string]any); ok {
			if rt, ok := m["type"].(string); ok {
				ruleByType[rt] = m
			}
		}
	}
	for _, want := range []string{"deletion", "non_fast_forward", "required_linear_history", "required_signatures", "pull_request"} {
		if _, exists := ruleByType[want]; !exists {
			t.Fatalf("PUT /rulesets/3 missing rule %q: %+v", want, putBody)
		}
	}
	prParams, _ := ruleByType["pull_request"]["parameters"].(map[string]any)
	if count, ok := prParams["required_approving_review_count"].(float64); !ok || count != 1 {
		t.Fatalf("PUT /rulesets/3 dropped pull_request parameters: %+v", ruleByType["pull_request"])
	}
	conds, _ := putBody["conditions"].(map[string]any)
	refName, _ := conds["ref_name"].(map[string]any)
	inc, _ := refName["include"].([]any)
	if !slices.Contains(inc, any("~DEFAULT_BRANCH")) || !slices.Contains(inc, any("refs/heads/release/*")) {
		t.Fatalf("PUT /rulesets/3 dropped include patterns: %+v", putBody)
	}
}

func TestDayOneReleaseProtectionFollowsPublicActions(t *testing.T) {
	t.Parallel()
	t.Run("public_actions_enabled_without_releases", func(t *testing.T) {
		t.Parallel()
		before := ghPublicBefore(nil)
		before["GET "+ghBase+"/environments?per_page=100"] = []any{map[string]any{"environments": []any{}}}
		before["GET "+ghBase+"/releases?per_page=1"] = []any{}
		delete(before, "GET "+ghBase+"/environments/pypi/deployment-branch-policies?per_page=100")
		res, _ := runGHBaseline(t, map[string]any{"before": before}, "", "--check")
		if res.ExitCode != 1 {
			t.Fatalf("expected exit 1, got %d: %s", res.ExitCode, res.Stdout)
		}
		var report struct {
			Drift []string `json:"drift"`
		}
		if err := json.Unmarshal([]byte(res.Stdout), &report); err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			"immutable_releases: expected true, found false",
			"release_tags_protected: expected true, found false",
		} {
			if !slices.Contains(report.Drift, want) {
				t.Fatalf("drift missing %q: %v", want, report.Drift)
			}
		}
	})
	t.Run("public_actions_disabled_without_releases_skips_both", func(t *testing.T) {
		t.Parallel()
		repoFields := maps.Clone(ghMerged)
		repoFields["security_and_analysis"] = map[string]any{
			"secret_scanning":                 map[string]any{"status": "enabled"},
			"secret_scanning_push_protection": map[string]any{"status": "enabled"},
		}
		before := map[string]any{
			"GET " + ghBase: ghRepository("public", repoFields),
			"GET " + ghBase + "/vulnerability-alerts":            nil,
			"GET " + ghBase + "/automated-security-fixes":        map[string]any{"enabled": true},
			"GET " + ghBase + "/actions/permissions":             map[string]any{"enabled": false},
			"GET " + ghBase + "/environments?per_page=100":       []any{map[string]any{"environments": []any{}}},
			"GET " + ghBase + "/releases?per_page=1":             []any{},
			"GET " + ghBase + "/private-vulnerability-reporting": map[string]any{"enabled": true},
			"GET " + ghBase + "/rulesets?includes_parents=true&per_page=100": []any{
				[]any{map[string]any{"id": 3, "name": "Protect default branch", "enforcement": "active", "target": "branch"}},
			},
			"GET " + ghBase + "/rules/branches/main?per_page=100": []any{
				[]any{
					map[string]any{"type": "deletion"},
					map[string]any{"type": "non_fast_forward"},
					map[string]any{"type": "required_linear_history"},
				},
			},
		}
		res, _ := runGHBaseline(t, map[string]any{"before": before}, "", "--check")
		if res.ExitCode != 0 {
			t.Fatalf("expected clean exit 0, got %d: %s%s", res.ExitCode, res.Stdout, res.Stderr)
		}
		if !strings.Contains(res.Stdout, "no GitHub release, publishing environment, or public Actions workflow; immutable releases skipped") {
			t.Fatalf("missing skip note: %s", res.Stdout)
		}
	})
}

func TestOwnerModeChecksAndAppliesAcrossRepositories(t *testing.T) {
	t.Parallel()
	compliantRepo := func(base string) map[string]any {
		repoFields := maps.Clone(ghMerged)
		repoFields["security_and_analysis"] = map[string]any{
			"secret_scanning":                 map[string]any{"status": "enabled"},
			"secret_scanning_push_protection": map[string]any{"status": "enabled"},
		}
		return map[string]any{
			"GET " + base:                                      ghRepository("public", repoFields),
			"GET " + base + "/vulnerability-alerts":            nil,
			"GET " + base + "/automated-security-fixes":        map[string]any{"enabled": true},
			"GET " + base + "/actions/permissions":             map[string]any{"enabled": false},
			"GET " + base + "/environments?per_page=100":       []any{map[string]any{"environments": []any{}}},
			"GET " + base + "/releases?per_page=1":             []any{},
			"GET " + base + "/private-vulnerability-reporting": map[string]any{"enabled": true},
			"GET " + base + "/rulesets?includes_parents=true&per_page=100": []any{
				[]any{map[string]any{"id": 1, "name": "Protect default branch", "enforcement": "active", "target": "branch"}},
			},
			"GET " + base + "/rules/branches/main?per_page=100": []any{
				[]any{
					map[string]any{"type": "deletion"},
					map[string]any{"type": "non_fast_forward"},
					map[string]any{"type": "required_linear_history"},
				},
			},
		}
	}
	t.Run("all_clean", func(t *testing.T) {
		t.Parallel()
		before := compliantRepo("repos/fmind/alpha")
		maps.Copy(before, compliantRepo("repos/fmind/beta"))
		res, calls := runGHBaseline(t, map[string]any{
			"owner_repos": []map[string]string{{"nameWithOwner": "fmind/beta"}, {"nameWithOwner": "fmind/alpha"}},
			"before":      before,
		}, "", "--owner", "fmind", "--check")
		if res.ExitCode != 0 {
			t.Fatalf("expected exit 0, got %d: %s%s", res.ExitCode, res.Stdout, res.Stderr)
		}
		if len(calls) == 0 {
			t.Fatalf("expected at least one gh call")
		}
		if diff := cmp.Diff([]string{"repo", "list", "--no-archived", "--limit", "1000", "--json", "nameWithOwner", "--", "fmind"}, calls[0].Args); diff != "" {
			t.Fatalf("first gh call mismatch (-want +got):\n%s", diff)
		}
		var summary struct {
			Owner        string           `json:"owner"`
			Total        int              `json:"total"`
			Clean        int              `json:"clean"`
			Drifted      int              `json:"drifted"`
			Errors       int              `json:"errors"`
			Repositories []map[string]any `json:"repositories"`
		}
		if err := json.Unmarshal([]byte(res.Stdout), &summary); err != nil {
			t.Fatal(err)
		}
		if summary.Owner != "fmind" || summary.Total != 2 || summary.Clean != 2 || summary.Drifted != 0 || summary.Errors != 0 {
			t.Fatalf("unexpected summary: %+v", summary)
		}
		if summary.Repositories[0]["repository"] != "fmind/alpha" || summary.Repositories[1]["repository"] != "fmind/beta" {
			t.Fatalf("repositories not sorted: %+v", summary.Repositories)
		}
	})
	t.Run("drift_and_error_continue_siblings", func(t *testing.T) {
		t.Parallel()
		before := compliantRepo("repos/fmind/alpha")
		maps.Copy(before, compliantRepo("repos/fmind/beta"))
		before["GET repos/fmind/beta"] = ghRepository("public", map[string]any{"allow_merge_commit": true})
		res, _ := runGHBaseline(t, map[string]any{
			"owner_repos": []map[string]string{
				{"nameWithOwner": "fmind/alpha"},
				{"nameWithOwner": "fmind/beta"},
				{"nameWithOwner": "fmind/broken"},
			},
			"before": before,
			"errors": map[string]any{"GET repos/fmind/broken": 500},
		}, "", "--owner", "fmind", "--check")
		if res.ExitCode != 1 {
			t.Fatalf("expected exit 1, got %d: %s%s", res.ExitCode, res.Stdout, res.Stderr)
		}
		var summary struct {
			Total   int `json:"total"`
			Clean   int `json:"clean"`
			Drifted int `json:"drifted"`
			Errors  int `json:"errors"`
		}
		if err := json.Unmarshal([]byte(res.Stdout), &summary); err != nil {
			t.Fatal(err)
		}
		if summary.Total != 3 || summary.Clean != 1 || summary.Drifted != 1 || summary.Errors != 1 {
			t.Fatalf("unexpected summary: %+v", summary)
		}
	})
	t.Run("owner_apply_updates_drifted_repo", func(t *testing.T) {
		t.Parallel()
		before := compliantRepo("repos/fmind/alpha")
		betaBefore := compliantRepo("repos/fmind/beta")
		betaBefore["GET repos/fmind/beta"] = ghRepository("public", map[string]any{"allow_merge_commit": true})
		maps.Copy(before, betaBefore)
		after := compliantRepo("repos/fmind/beta")
		res, calls := runGHBaseline(t, map[string]any{
			"owner_repos": []map[string]string{{"nameWithOwner": "fmind/alpha"}, {"nameWithOwner": "fmind/beta"}},
			"before":      before,
			"after":       after,
		}, "", "--owner", "fmind", "--apply")
		if res.ExitCode != 0 {
			t.Fatalf("expected exit 0, got %d: %s%s", res.ExitCode, res.Stdout, res.Stderr)
		}
		muts := ghMutations(calls)
		if !slices.ContainsFunc(muts, func(m string) bool { return strings.HasPrefix(m, "repo edit fmind/beta ") }) {
			t.Fatalf("expected repo edit fmind/beta in mutations: %v", muts)
		}
		if slices.ContainsFunc(muts, func(m string) bool { return strings.Contains(m, "fmind/alpha") }) {
			t.Fatalf("already-compliant fmind/alpha must not be mutated: %v", muts)
		}
	})
}

func TestOwnerAndRepositoryValidationErrors(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		args []string
	}{
		{"missing_target", []string{"--check"}},
		{"both_targets", []string{"fmind/dot", "--owner", "fmind"}},
		{"invalid_owner", []string{"--owner", "../bad"}},
		{"leading_dash_owner", []string{"--owner=--source"}},
		{"zero_workers", []string{"--owner", "fmind", "--workers", "0"}},
		{"excess_workers", []string{"--owner", "fmind", "--workers", "17"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			res, calls := runGHBaselineArgs(t, map[string]any{"before": map[string]any{}}, tc.args...)
			if res.ExitCode != 2 || len(calls) != 0 {
				t.Fatalf("case %s expected exit 2 and 0 calls, got exit=%d calls=%d stderr=%s", tc.name, res.ExitCode, len(calls), res.Stderr)
			}
		})
	}
}

func TestOwnerModeFailsClosedOnForeignOwnerTruncationAndRateLimit(t *testing.T) {
	t.Parallel()
	t.Run("foreign_owner_repo", func(t *testing.T) {
		t.Parallel()
		res, _ := runGHBaseline(t, map[string]any{
			"owner_repos": []map[string]string{{"nameWithOwner": "other/repo"}},
			"before":      map[string]any{},
		}, "", "--owner", "fmind", "--check")
		if res.ExitCode != 1 || !strings.Contains(res.Stderr, "owner") {
			t.Fatalf("expected foreign owner failure: %+v", res)
		}
	})
	t.Run("limit_1000_truncation", func(t *testing.T) {
		t.Parallel()
		repos := make([]map[string]string, 1000)
		for i := range repos {
			repos[i] = map[string]string{"nameWithOwner": "fmind/r" + strings.Repeat("0", 4) + string(rune('a'+i%26))}
		}
		res, _ := runGHBaseline(t, map[string]any{
			"owner_repos": repos,
			"before":      map[string]any{},
		}, "", "--owner", "fmind", "--check")
		if res.ExitCode != 1 || !strings.Contains(res.Stderr, "1000") {
			t.Fatalf("expected truncation failure: %+v", res)
		}
	})
	t.Run("private_repo_rate_limit_403_fails_closed", func(t *testing.T) {
		t.Parallel()
		before := map[string]any{
			"GET " + ghBase:                          ghRepository("private", ghMerged),
			"GET " + ghBase + "/actions/permissions": map[string]any{"enabled": false},
			"GET " + ghBase + "/releases?per_page=1": []any{},
			"GET " + ghBase + "/environments?per_page=100": []any{
				map[string]any{"environments": []any{}},
			},
		}
		res, _ := runGHBaseline(t, map[string]any{
			"before": before,
			"errors": map[string]any{
				"GET " + ghBase + "/rulesets?includes_parents=true&per_page=100": "403-ratelimit",
			},
		}, "", "--check")
		if res.ExitCode != 1 || !strings.Contains(res.Stderr, "rate limit") {
			t.Fatalf("expected rate-limit 403 to fail closed: %+v", res)
		}
	})
	t.Run("private_repo_pat_403_fails_closed", func(t *testing.T) {
		t.Parallel()
		before := map[string]any{
			"GET " + ghBase:                          ghRepository("private", ghMerged),
			"GET " + ghBase + "/actions/permissions": map[string]any{"enabled": false},
			"GET " + ghBase + "/releases?per_page=1": []any{},
			"GET " + ghBase + "/environments?per_page=100": []any{
				map[string]any{"environments": []any{}},
			},
		}
		res, _ := runGHBaseline(t, map[string]any{
			"before": before,
			"errors": map[string]any{
				"GET " + ghBase + "/rulesets?includes_parents=true&per_page=100": "403-pat",
			},
		}, "", "--check")
		if res.ExitCode != 1 || !strings.Contains(res.Stderr, "personal access token") {
			t.Fatalf("expected PAT 403 to fail closed: %+v", res)
		}
	})
	t.Run("malformed_null_rules_fails_closed_before_mutation", func(t *testing.T) {
		t.Parallel()
		branchRS := map[string]any{"id": 3, "name": "Protect default branch", "enforcement": "active", "target": "branch", "rules": nil}
		before := ghPublicBefore([]any{branchRS})
		before["GET "+ghBase+"/rulesets/3"] = map[string]any{
			"id":          3,
			"name":        "Protect default branch",
			"target":      "branch",
			"enforcement": "active",
			"conditions":  map[string]any{"ref_name": map[string]any{"include": []any{"~DEFAULT_BRANCH"}, "exclude": []any{}}},
			"rules":       nil,
		}
		res, calls := runGHBaseline(t, map[string]any{"before": before}, "", "--apply")
		if res.ExitCode != 1 || !strings.Contains(res.Stderr, "rules") || len(ghMutations(calls)) != 0 {
			t.Fatalf("expected null rules to fail closed before mutation: res=%+v muts=%v", res, ghMutations(calls))
		}
	})
	t.Run("malformed_empty_conditions_fails_closed_before_mutation", func(t *testing.T) {
		t.Parallel()
		branchRS := map[string]any{
			"id":          3,
			"name":        "Protect default branch",
			"enforcement": "active",
			"target":      "branch",
			"conditions":  map[string]any{},
			"rules":       []any{map[string]any{"type": "deletion"}, map[string]any{"type": "non_fast_forward"}},
		}
		before := ghPublicBefore([]any{branchRS})
		before["GET "+ghBase+"/rulesets/3"] = branchRS
		res, calls := runGHBaseline(t, map[string]any{"before": before}, "", "--apply")
		if res.ExitCode != 1 || !strings.Contains(res.Stderr, "conditions") || len(ghMutations(calls)) != 0 {
			t.Fatalf("expected empty conditions to fail closed before mutation: res=%+v muts=%v", res, ghMutations(calls))
		}
	})
}
