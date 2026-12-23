package skills_test

import (
	"encoding/json/v2"
	"slices"
	"strings"
	"testing"
)

func TestUnrelatedActiveTagRulesetDoesNotProtectReleases(t *testing.T) {
	t.Parallel()
	rulesets := []any{
		map[string]any{
			"id":          10,
			"name":        "Wrong pattern",
			"enforcement": "active",
			"target":      "tag",
			"conditions":  map[string]any{"ref_name": map[string]any{"include": []any{"refs/tags/dev-*"}, "exclude": []any{}}},
			"rules":       []any{map[string]any{"type": "deletion"}, map[string]any{"type": "update"}, map[string]any{"type": "non_fast_forward"}},
		},
		map[string]any{
			"id":          11,
			"name":        "Missing update rule",
			"enforcement": "active",
			"target":      "tag",
			"conditions":  map[string]any{"ref_name": map[string]any{"include": []any{"refs/tags/v*"}, "exclude": []any{}}},
			"rules":       []any{map[string]any{"type": "deletion"}, map[string]any{"type": "non_fast_forward"}},
		},
	}
	res, _ := runGHBaseline(t, map[string]any{"before": ghPublicBefore(rulesets)}, "", "--check")
	if res.ExitCode != 1 || !strings.Contains(res.Stdout, `"release_tags_protected": false`) && !strings.Contains(res.Stdout, `"release_tags_protected":false`) {
		t.Fatalf("unexpected result: %+v", res)
	}
	if !strings.Contains(res.Stdout, "release_tags_protected: expected true, found false") {
		t.Fatalf("missing drift line: %s", res.Stdout)
	}
}

func TestTagRulesetExcludePatternsFailClosed(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		exclude any
	}{
		{"v1-star", []any{"refs/tags/v1*"}},
		{"all-tags", []any{"refs/tags/*"}},
		{"string", "refs/tags/v1*"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rulesets := []any{
				map[string]any{
					"id":          12,
					"name":        "Partial exclude",
					"enforcement": "active",
					"target":      "tag",
					"conditions":  map[string]any{"ref_name": map[string]any{"include": []any{"refs/tags/v*"}, "exclude": tc.exclude}},
					"rules":       []any{map[string]any{"type": "deletion"}, map[string]any{"type": "update"}, map[string]any{"type": "non_fast_forward"}},
				},
			}
			res, _ := runGHBaseline(t, map[string]any{"before": ghPublicBefore(rulesets)}, "", "--check")
			if res.ExitCode != 1 || (!strings.Contains(res.Stdout, `"release_tags_protected": false`) && !strings.Contains(res.Stdout, `"release_tags_protected":false`)) {
				t.Fatalf("exclude %v failed open: %+v", tc.exclude, res)
			}
		})
	}
}

func TestOrgParentTagRulesetSummaryFetchesDetailWithoutMutation(t *testing.T) {
	t.Parallel()
	orgSummary := map[string]any{
		"id":          99,
		"name":        "Protect release tags",
		"source_type": "Organization",
		"enforcement": "active",
		"target":      "tag",
	}
	orgDetail := map[string]any{
		"id":          99,
		"name":        "Protect release tags",
		"source_type": "Organization",
		"enforcement": "active",
		"target":      "tag",
		"conditions":  map[string]any{"ref_name": map[string]any{"include": []any{"refs/tags/v*"}, "exclude": []any{}}},
		"rules":       []any{map[string]any{"type": "deletion"}, map[string]any{"type": "update"}, map[string]any{"type": "non_fast_forward"}},
	}
	detailKey := "GET " + ghBase + "/rulesets/99?includes_parents=true"
	before := ghPublicBefore([]any{orgSummary})
	before[detailKey] = orgDetail
	after := ghPublicAfter()
	after["GET "+ghBase+"/rulesets?includes_parents=true&per_page=100"] = []any{
		[]any{
			map[string]any{"id": 3, "name": "Protect default branch", "enforcement": "active", "target": "branch"},
			orgSummary,
		},
	}
	after[detailKey] = orgDetail
	res, calls := runGHBaseline(t, map[string]any{"before": before, "after": after}, "", "--apply", "--disable", "wiki")
	if res.ExitCode != 0 {
		t.Fatalf("apply failed: %+v", res)
	}
	fetched := slices.ContainsFunc(calls, func(c ghCall) bool {
		return len(c.Args) > 0 && c.Args[len(c.Args)-1] == ghBase+"/rulesets/99?includes_parents=true"
	})
	if !fetched || slices.Contains(ghMutations(calls), "PUT "+ghBase+"/rulesets/99") {
		t.Fatalf("org ruleset handling wrong: fetched=%v muts=%v", fetched, ghMutations(calls))
	}
	posts := ghRulesetPosts(calls)
	if len(posts) != 1 || posts[0]["name"] != "Protect default branch" {
		t.Fatalf("unexpected ruleset posts: %+v", posts)
	}
	if !strings.Contains(res.Stdout, "active tag ruleset already protects release tags; existing ruleset preserved") {
		t.Fatalf("missing note in %s", res.Stdout)
	}
}

func TestLegacyTagRulesetIsAcceptedAndUpgradedWithoutBranchCollision(t *testing.T) {
	t.Parallel()
	branchWithTagName := map[string]any{
		"id":          22,
		"name":        "Protect release tags",
		"enforcement": "active",
		"target":      "branch",
		"conditions":  map[string]any{"ref_name": map[string]any{"include": []any{"~DEFAULT_BRANCH"}, "exclude": []any{}}},
		"rules":       []any{map[string]any{"type": "deletion"}, map[string]any{"type": "non_fast_forward"}},
	}

	t.Run("compliant_preserved", func(t *testing.T) {
		t.Parallel()
		legacy := []any{
			map[string]any{
				"id":          21,
				"name":        "Immutable release tags",
				"enforcement": "active",
				"target":      "tag",
				"conditions":  map[string]any{"ref_name": map[string]any{"include": []any{"refs/tags/v*"}, "exclude": []any{}}},
				"rules":       []any{map[string]any{"type": "deletion"}, map[string]any{"type": "update"}},
			},
			branchWithTagName,
		}
		before := ghPublicBefore(legacy)
		chk, _ := runGHBaseline(t, map[string]any{"before": before}, "", "--check")
		var chkReport struct {
			State         map[string]any   `json:"state"`
			Notes         []string         `json:"notes"`
			PlannedWrites []map[string]any `json:"planned_writes"`
		}
		if err := json.Unmarshal([]byte(chk.Stdout), &chkReport); err != nil {
			t.Fatal(err)
		}
		tagsProt, _ := chkReport.State["release_tags_protected"].(bool)
		if !tagsProt {
			t.Fatalf("expected release_tags_protected=true: %+v", chkReport.State)
		}
		if !slices.Contains(chkReport.Notes, "active tag ruleset already protects release tags; existing ruleset preserved") {
			t.Fatalf("missing preserve note: %v", chkReport.Notes)
		}
		for _, w := range chkReport.PlannedWrites {
			p, _ := w["path"].(string)
			if w["method"] == "PUT" && (strings.HasSuffix(p, "/rulesets/21") || strings.HasSuffix(p, "/rulesets/22")) {
				t.Fatalf("compliant legacy tag ruleset must not be overwritten: %+v", chkReport.PlannedWrites)
			}
		}

		applyRes, calls := runGHBaseline(t, map[string]any{"before": before, "after": ghPublicAfter()}, "", "--apply", "--disable", "wiki")
		if applyRes.ExitCode != 0 {
			t.Fatalf("apply failed: %+v", applyRes)
		}
		muts := ghMutations(calls)
		if slices.Contains(muts, "PUT "+ghBase+"/rulesets/21") || slices.Contains(muts, "PUT "+ghBase+"/rulesets/22") {
			t.Fatalf("unexpected ruleset mutations: %v", muts)
		}
		posts := ghRulesetPosts(calls)
		if len(posts) != 1 || posts[0]["name"] != "Protect default branch" {
			t.Fatalf("unexpected ruleset posts: %+v", posts)
		}
	})

	t.Run("incomplete_upgraded_without_branch_collision", func(t *testing.T) {
		t.Parallel()
		incompleteLegacy := []any{
			map[string]any{
				"id":          21,
				"name":        "Immutable release tags",
				"enforcement": "active",
				"target":      "tag",
				"conditions":  map[string]any{"ref_name": map[string]any{"include": []any{"refs/tags/v*"}, "exclude": []any{}}},
				"rules":       []any{map[string]any{"type": "deletion"}},
			},
			branchWithTagName,
		}
		before := ghPublicBefore(incompleteLegacy)
		chk, _ := runGHBaseline(t, map[string]any{"before": before}, "", "--check")
		var chkReport struct {
			State         map[string]any   `json:"state"`
			PlannedWrites []map[string]any `json:"planned_writes"`
		}
		if err := json.Unmarshal([]byte(chk.Stdout), &chkReport); err != nil {
			t.Fatal(err)
		}
		tagsProt, _ := chkReport.State["release_tags_protected"].(bool)
		if tagsProt {
			t.Fatalf("expected release_tags_protected=false: %+v", chkReport.State)
		}
		hasPut21 := slices.ContainsFunc(chkReport.PlannedWrites, func(w map[string]any) bool {
			p, _ := w["path"].(string)
			return w["method"] == "PUT" && strings.HasSuffix(p, "/rulesets/21")
		})
		hasPut22 := slices.ContainsFunc(chkReport.PlannedWrites, func(w map[string]any) bool {
			p, _ := w["path"].(string)
			return w["method"] == "PUT" && strings.HasSuffix(p, "/rulesets/22")
		})
		if !hasPut21 || hasPut22 {
			t.Fatalf("expected PUT /rulesets/21 only in planned_writes: %+v", chkReport.PlannedWrites)
		}

		applyRes, calls := runGHBaseline(t, map[string]any{"before": before, "after": ghPublicAfter()}, "", "--apply", "--disable", "wiki")
		if applyRes.ExitCode != 0 {
			t.Fatalf("apply failed: %+v", applyRes)
		}
		muts := ghMutations(calls)
		if !slices.Contains(muts, "PUT "+ghBase+"/rulesets/21") || slices.Contains(muts, "PUT "+ghBase+"/rulesets/22") {
			t.Fatalf("unexpected ruleset mutations: %v", muts)
		}
	})
}
