package skills_test

import (
	"encoding/json/v2"
	"maps"
	"slices"
	"strings"
	"testing"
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
	if got := ghMutations(calls); !slices.Equal(got, wantMuts) {
		t.Fatalf("mutations:\ngot:  %v\nwant: %v", got, wantMuts)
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
	if len(report.Drift) != 0 || !slices.Equal(report.Changed["allow_merge_commit"], []any{true, false}) {
		t.Fatalf("unexpected report: %+v", report)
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
			[]any{map[string]any{"type": "deletion"}, map[string]any{"type": "non_fast_forward"}},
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
	if got := ghMutations(calls); !slices.Equal(got, wantMuts) {
		t.Fatalf("mutations:\ngot:  %v\nwant: %v", got, wantMuts)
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
			"conditions":  map[string]any{"ref_name": map[string]any{"include": []any{"refs/tags/v*"}, "exclude": []any{}}},
			"rules":       []any{map[string]any{"type": "deletion"}, map[string]any{"type": "non_fast_forward"}},
		}
		branchRS := map[string]any{"id": 3, "name": "Protect default branch", "enforcement": "active", "target": "branch"}
		before := ghPublicBefore([]any{branchRS, incompleteTag})
		before["GET "+ghBase+"/rules/branches/main?per_page=100"] = []any{
			[]any{map[string]any{"type": "deletion"}, map[string]any{"type": "non_fast_forward"}},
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
		if !slices.Contains(muts, "PUT "+ghBase+"/rulesets/4") {
			t.Fatalf("must repair incomplete tag ruleset id 4: %v", muts)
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
				[]any{map[string]any{"type": "deletion"}, map[string]any{"type": "non_fast_forward"}},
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
		[]any{map[string]any{"type": "deletion"}, map[string]any{"type": "non_fast_forward"}},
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
