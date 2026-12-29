package github_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
	"github.com/fmind/dot/dot/internal/tool/github"
)

const ghBase = "repos/owner/repo"

var (
	ghRepoKeyRE = regexp.MustCompile(`^(repos/[^/?]+/[^/?]+)`)
	ghMerged    = map[string]any{
		"delete_branch_on_merge":      true,
		"allow_squash_merge":          true,
		"allow_merge_commit":          false,
		"allow_rebase_merge":          false,
		"allow_update_branch":         true,
		"squash_merge_commit_title":   "PR_TITLE",
		"squash_merge_commit_message": "PR_BODY",
	}
	ghReviewers = map[string]any{
		"type":                "required_reviewers",
		"prevent_self_review": true,
		"reviewers": []any{
			map[string]any{"type": "User", "reviewer": map[string]any{"id": 7, "login": "owner"}},
		},
	}
)

func ghRepository(visibility string, extra map[string]any) map[string]any {
	m := map[string]any{
		"visibility":            visibility,
		"default_branch":        "main",
		"security_and_analysis": map[string]any{},
	}
	maps.Copy(m, extra)
	return m
}

func ghPublicBefore(rulesets []any) map[string]any {
	if rulesets == nil {
		rulesets = []any{}
	}
	return map[string]any{
		"GET " + ghBase: ghRepository("public", map[string]any{"allow_merge_commit": true}),
		"GET " + ghBase + "/actions/permissions": map[string]any{
			"enabled":              true,
			"allowed_actions":      "selected",
			"sha_pinning_required": false,
		},
		"GET " + ghBase + "/actions/permissions/workflow": map[string]any{
			"default_workflow_permissions":     "write",
			"can_approve_pull_request_reviews": true,
		},
		"GET " + ghBase + "/actions/permissions/fork-pr-contributor-approval": map[string]any{
			"approval_policy": "first_time_contributors",
		},
		"GET " + ghBase + "/environments?per_page=100": []any{
			map[string]any{
				"environments": []any{
					map[string]any{
						"name":             "pypi",
						"protection_rules": []any{map[string]any{"type": "wait_timer", "wait_timer": 5}, ghReviewers},
					},
					map[string]any{"name": "docs"},
				},
			},
		},
		"GET " + ghBase + "/releases?per_page=1":                                       []any{map[string]any{"id": 1}},
		"GET " + ghBase + "/private-vulnerability-reporting":                           map[string]any{"enabled": false},
		"GET " + ghBase + "/rulesets?includes_parents=true&per_page=100":               []any{rulesets},
		"GET " + ghBase + "/rules/branches/main?per_page=100":                          []any{[]any{}},
		"GET " + ghBase + "/environments/pypi/deployment-branch-policies?per_page=100": []any{map[string]any{"branch_policies": []any{}}},
	}
}

func ghPublicAfter() map[string]any {
	pypi := map[string]any{
		"name":                     "pypi",
		"deployment_branch_policy": map[string]any{"protected_branches": false, "custom_branch_policies": true},
	}
	repoFields := maps.Clone(ghMerged)
	repoFields["has_wiki"] = false
	repoFields["security_and_analysis"] = map[string]any{
		"secret_scanning":                 map[string]any{"status": "enabled"},
		"secret_scanning_push_protection": map[string]any{"status": "enabled"},
	}
	return map[string]any{
		"GET " + ghBase: ghRepository("public", repoFields),
		"GET " + ghBase + "/automated-security-fixes": map[string]any{"enabled": true, "paused": false},
		"GET " + ghBase + "/vulnerability-alerts":     nil,
		"GET " + ghBase + "/actions/permissions": map[string]any{
			"enabled":              true,
			"allowed_actions":      "selected",
			"sha_pinning_required": true,
		},
		"GET " + ghBase + "/actions/permissions/workflow": map[string]any{
			"default_workflow_permissions":     "read",
			"can_approve_pull_request_reviews": false,
		},
		"GET " + ghBase + "/actions/permissions/fork-pr-contributor-approval": map[string]any{
			"approval_policy": "all_external_contributors",
		},
		"GET " + ghBase + "/environments?per_page=100":       []any{map[string]any{"environments": []any{pypi}}},
		"GET " + ghBase + "/immutable-releases":              map[string]any{"enabled": true, "enforced_by_owner": false},
		"GET " + ghBase + "/private-vulnerability-reporting": map[string]any{"enabled": true},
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
		"GET " + ghBase + "/environments/pypi/deployment-branch-policies?per_page=100": []any{
			map[string]any{"branch_policies": []any{map[string]any{"name": "v*", "type": "tag"}}},
		},
	}
}

type ghCall struct {
	args []string
	body map[string]any
}

type ghScenario struct {
	ownerRepos []map[string]string
	before     map[string]any
	after      map[string]any
	errors     map[string]any
}

func runGHBaseline(tb testing.TB, scen ghScenario, opts github.BaselineOptions) (string, []ghCall, error) {
	tb.Helper()
	if opts.Repository == "" && opts.Owner == "" {
		opts.Repository = "owner/repo"
	}
	if opts.Workers == 0 {
		opts.Workers = 8
	}
	var (
		mu      sync.Mutex
		calls   []ghCall
		mutated = make(map[string]bool)
		aftered = make(map[string]bool)
	)
	repoKey := func(args []string) string {
		if len(args) >= 3 && args[0] == "repo" && args[1] == "edit" {
			return "repos/" + args[2]
		}
		if len(args) == 0 {
			return ""
		}
		m := ghRepoKeyRE.FindStringSubmatch(args[len(args)-1])
		if len(m) == 2 {
			return m[1]
		}
		return ""
	}
	var out bytes.Buffer
	st := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	st.Runner = &testkit.FakeRunner{
		WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "gh" },
		RunFn: func(fullArgs []string, ro runner.RunOptions) (runner.CommandResult, error) {
			args := append([]string(nil), fullArgs[1:]...)
			var body map[string]any
			if ro.Input != "" && slices.Contains(args, "--input") {
				if err := json.Unmarshal([]byte(ro.Input), &body); err != nil {
					tb.Fatalf("unmarshal gh --input: %v (%s)", err, ro.Input)
				}
			}
			mu.Lock()
			defer mu.Unlock()
			calls = append(calls, ghCall{args: args, body: body})
			if len(args) >= 2 && args[0] == "repo" && args[1] == "list" {
				b, err := json.Marshal(scen.ownerRepos)
				if err != nil {
					tb.Fatal(err)
				}
				return runner.CommandResult{Stdout: string(b)}, nil
			}
			rk := repoKey(args)
			if len(args) < 3 || args[0] != "api" || args[2] != "GET" {
				if rk != "" {
					mutated[rk] = true
				}
				return runner.CommandResult{}, nil
			}
			if rk != "" && mutated[rk] && args[len(args)-1] == rk {
				aftered[rk] = true
			}
			key := "GET " + args[len(args)-1]
			if errVal, ok := scen.errors[key]; ok {
				switch errVal {
				case "403-ratelimit":
					return runner.CommandResult{ReturnCode: 1, Stderr: "gh: API rate limit exceeded (HTTP 403)\n"}, nil
				case "403-pat":
					return runner.CommandResult{ReturnCode: 1, Stderr: "gh: Resource not accessible by personal access token (HTTP 403)\n"}, nil
				case 403:
					return runner.CommandResult{ReturnCode: 1, Stderr: "gh: Upgrade to GitHub Pro or make this repository public to enable this feature. (HTTP 403)\n"}, nil
				case 500:
					return runner.CommandResult{ReturnCode: 1, Stderr: "gh: Internal Server Error (HTTP 500)\n"}, nil
				}
			}
			val, ok := scen.before[key]
			if aftered[rk] {
				if av, aok := scen.after[key]; aok {
					val, ok = av, true
				}
			}
			if !ok {
				return runner.CommandResult{ReturnCode: 1, Stderr: "gh: Not Found (HTTP 404)\n"}, nil
			}
			b, err := json.Marshal(val)
			if err != nil {
				tb.Fatal(err)
			}
			return runner.CommandResult{Stdout: string(b)}, nil
		},
	}
	err := github.RunBaseline(tb.Context(), st, opts)
	return out.String(), calls, err
}

func ghMutations(calls []ghCall) []string {
	var out []string
	for _, c := range calls {
		if len(c.args) >= 2 && c.args[0] == "repo" && c.args[1] == "edit" {
			out = append(out, "repo edit "+strings.Join(c.args[2:], " "))
		} else if len(c.args) >= 3 && c.args[0] == "api" && c.args[2] != "GET" {
			out = append(out, c.args[2]+" "+c.args[len(c.args)-1])
		}
	}
	return out
}

func ghBodies(calls []ghCall) map[string]map[string]any {
	out := make(map[string]map[string]any)
	for _, c := range calls {
		if c.body != nil && len(c.args) > 0 {
			out[c.args[len(c.args)-1]] = c.body
		}
	}
	return out
}

func ghRulesetPosts(calls []ghCall) []map[string]any {
	var out []map[string]any
	for _, c := range calls {
		if len(c.args) >= 3 && c.args[2] == "POST" && c.args[len(c.args)-1] == ghBase+"/rulesets" {
			out = append(out, c.body)
		}
	}
	return out
}

func assertSilentExit1(t *testing.T, err error) {
	t.Helper()
	se, ok := errors.AsType[*errs.SilentExitError](err)
	if !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
}

func TestPublicApplySetsEveryBaselineSetting(t *testing.T) {
	t.Parallel()
	stdout, calls, err := runGHBaseline(t, ghScenario{before: ghPublicBefore(nil), after: ghPublicAfter()}, github.BaselineOptions{Apply: true, Disable: []string{"wiki"}})
	if err != nil {
		t.Fatalf("apply failed: %v\n%s", err, stdout)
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
		if bypass, ok := post["bypass_actors"].([]any); !ok || len(bypass) != 0 {
			t.Fatalf("ruleset %v must have empty bypass_actors, got %#v", post["name"], post["bypass_actors"])
		}
	}
	ap := sent[ghBase+"/actions/permissions"]
	if enabled, _ := ap["enabled"].(bool); !enabled || ap["allowed_actions"] != "selected" {
		t.Fatalf("actions permissions = %v", ap)
	}
	if pin, _ := ap["sha_pinning_required"].(bool); !pin {
		t.Fatalf("sha_pinning_required = %v", ap)
	}
	pypi := sent[ghBase+"/environments/pypi"]
	if ps, _ := pypi["prevent_self_review"].(bool); !ps {
		t.Fatalf("pypi body = %v", pypi)
	}
	if ab, _ := pypi["can_admins_bypass"].(bool); !ab {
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
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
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
		mode string
		opts github.BaselineOptions
	}{
		{"default", github.BaselineOptions{}},
		{"check", github.BaselineOptions{Check: true}},
		{"apply", github.BaselineOptions{Apply: true}},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			t.Parallel()
			stdout, calls, err := runGHBaseline(t, ghScenario{before: state}, tc.opts)
			assertSilentExit1(t, err)
			var report struct {
				State map[string]any `json:"state"`
				Drift []string       `json:"drift"`
			}
			if err := json.Unmarshal([]byte(stdout), &report); err != nil {
				t.Fatal(err)
			}
			if relOnly, ok := report.State["environment.pypi.release_tags_only"].(bool); !ok || relOnly {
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

func TestPrivateRepositoriesAndRulesetPreservation(t *testing.T) {
	t.Parallel()

	t.Run("private_without_secret_scanning", func(t *testing.T) {
		t.Parallel()
		scen := ghScenario{
			before: map[string]any{
				"GET " + ghBase:                          ghRepository("private", nil),
				"GET " + ghBase + "/actions/permissions": map[string]any{"enabled": false},
				"GET " + ghBase + "/releases?per_page=1": []any{},
			},
			errors: map[string]any{
				"GET " + ghBase + "/environments?per_page=100":                   403,
				"GET " + ghBase + "/rulesets?includes_parents=true&per_page=100": 403,
				"GET " + ghBase + "/rules/branches/main?per_page=100":            403,
			},
			after: map[string]any{
				"GET " + ghBase: ghRepository("private", ghMerged),
				"GET " + ghBase + "/automated-security-fixes": map[string]any{"enabled": true},
				"GET " + ghBase + "/vulnerability-alerts":     nil,
			},
		}
		stdout, calls, err := runGHBaseline(t, scen, github.BaselineOptions{Apply: true})
		if err != nil {
			t.Fatalf("apply failed: %v", err)
		}
		muts := ghMutations(calls)
		if len(muts) != 3 || strings.Contains(muts[0], "--enable-secret-scanning") ||
			muts[1] != "PUT "+ghBase+"/vulnerability-alerts" || muts[2] != "PUT "+ghBase+"/automated-security-fixes" {
			t.Fatalf("unexpected mutations: %v", muts)
		}
		for _, want := range []string{"secret scanning is unavailable", "Actions is disabled", "rulesets unavailable (HTTP 403)"} {
			if !strings.Contains(stdout, want) {
				t.Fatalf("missing note %q in %s", want, stdout)
			}
		}
	})

	t.Run("private_pro_applies_rulesets_and_immutable_releases", func(t *testing.T) {
		t.Parallel()
		scen := ghScenario{
			before: map[string]any{
				"GET " + ghBase:                                                  ghRepository("private", nil),
				"GET " + ghBase + "/actions/permissions":                         map[string]any{"enabled": false},
				"GET " + ghBase + "/environments?per_page=100":                   []any{map[string]any{"environments": []any{}}},
				"GET " + ghBase + "/releases?per_page=1":                         []any{map[string]any{"id": 1}},
				"GET " + ghBase + "/rulesets?includes_parents=true&per_page=100": []any{[]any{}},
				"GET " + ghBase + "/rules/branches/main?per_page=100":            []any{[]any{}},
			},
			after: map[string]any{
				"GET " + ghBase: ghRepository("private", ghMerged),
				"GET " + ghBase + "/automated-security-fixes": map[string]any{"enabled": true},
				"GET " + ghBase + "/vulnerability-alerts":     nil,
				"GET " + ghBase + "/immutable-releases":       map[string]any{"enabled": true},
				"GET " + ghBase + "/rulesets?includes_parents=true&per_page=100": []any{
					[]any{
						map[string]any{"id": 3, "name": "Protect default branch", "enforcement": "active", "target": "branch"},
						map[string]any{
							"id": 4, "name": "Protect release tags", "enforcement": "active", "target": "tag",
							"conditions": map[string]any{"ref_name": map[string]any{"include": []any{"refs/tags/v*"}, "exclude": []any{}}},
							"rules":      []any{map[string]any{"type": "deletion"}, map[string]any{"type": "update"}, map[string]any{"type": "non_fast_forward"}},
						},
					},
				},
				"GET " + ghBase + "/rules/branches/main?per_page=100": []any{
					[]any{map[string]any{"type": "deletion"}, map[string]any{"type": "non_fast_forward"}, map[string]any{"type": "required_linear_history"}},
				},
			},
		}
		_, calls, err := runGHBaseline(t, scen, github.BaselineOptions{Apply: true})
		if err != nil {
			t.Fatalf("apply failed: %v", err)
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
		for _, c := range calls {
			last := c.args[len(c.args)-1]
			if strings.Contains(last, "private-vulnerability-reporting") || strings.Contains(last, "fork-pr-contributor-approval") {
				t.Fatalf("private repo must not call %s", last)
			}
		}
	})

	t.Run("public_branch_compliant_tag_incomplete", func(t *testing.T) {
		t.Parallel()
		incompleteTag := map[string]any{
			"id": 4, "name": "Protect release tags", "enforcement": "active", "target": "tag",
			"conditions": map[string]any{"ref_name": map[string]any{"include": []any{"refs/tags/v*", "refs/tags/release-*"}, "exclude": []any{}}},
			"rules":      []any{map[string]any{"type": "deletion"}, map[string]any{"type": "non_fast_forward"}, map[string]any{"type": "required_signatures"}},
		}
		branchRS := map[string]any{"id": 3, "name": "Protect default branch", "enforcement": "active", "target": "branch"}
		before := ghPublicBefore([]any{branchRS, incompleteTag})
		before["GET "+ghBase+"/rules/branches/main?per_page=100"] = []any{
			[]any{map[string]any{"type": "deletion"}, map[string]any{"type": "non_fast_forward"}, map[string]any{"type": "required_linear_history"}},
		}
		before["GET "+ghBase+"/immutable-releases"] = map[string]any{"enabled": true}
		before["GET "+ghBase+"/private-vulnerability-reporting"] = map[string]any{"enabled": true}
		_, calls, err := runGHBaseline(t, ghScenario{before: before, after: ghPublicAfter()}, github.BaselineOptions{Apply: true, Disable: []string{"wiki"}})
		if err != nil {
			t.Fatalf("apply failed: %v", err)
		}
		muts := ghMutations(calls)
		if slices.Contains(muts, "PUT "+ghBase+"/rulesets/3") {
			t.Fatalf("must not overwrite compliant branch ruleset: %v", muts)
		}
		tagBody, ok := ghBodies(calls)[ghBase+"/rulesets/4"]
		if !ok {
			t.Fatalf("must repair incomplete tag ruleset id 4: %v", muts)
		}
		tagRules, _ := tagBody["rules"].([]any)
		if len(tagRules) != 4 {
			t.Fatalf("PUT /rulesets/4 expected 4 rules, got %+v", tagRules)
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
				[]any{map[string]any{"type": "deletion"}, map[string]any{"type": "non_fast_forward"}, map[string]any{"type": "required_linear_history"}},
			},
		}
		_, calls, err := runGHBaseline(t, ghScenario{before: before}, github.BaselineOptions{Apply: true})
		if err != nil {
			t.Fatalf("apply failed: %v", err)
		}
		muts := ghMutations(calls)
		if slices.Contains(muts, "PUT "+ghBase+"/rulesets/3") || slices.Contains(muts, "POST "+ghBase+"/rulesets") {
			t.Fatalf("must preserve compliant private branch ruleset: %v", muts)
		}
	})
}

func TestBaselineDriftModesEncodingAndMalformedRulesets(t *testing.T) {
	t.Parallel()

	t.Run("duplicate_rulesets_stop_before_change", func(t *testing.T) {
		t.Parallel()
		owned := []any{
			map[string]any{"id": 7, "name": "Protect default branch", "target": "branch"},
			map[string]any{"id": 9, "name": "Protect default branch", "target": "branch"},
		}
		_, calls, err := runGHBaseline(t, ghScenario{before: ghPublicBefore(owned)}, github.BaselineOptions{Apply: true})
		if err == nil || !strings.Contains(err.Error(), "rulesets 7, 9") || !strings.Contains(err.Error(), "nothing was changed") || len(ghMutations(calls)) != 0 {
			t.Fatalf("duplicate rulesets unexpected: err=%v muts=%v", err, ghMutations(calls))
		}
	})

	t.Run("default_and_check_only_read", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			mode string
			opts github.BaselineOptions
		}{
			{"default", github.BaselineOptions{}},
			{"check", github.BaselineOptions{Check: true}},
		} {
			stdout, calls, err := runGHBaseline(t, ghScenario{before: ghPublicBefore(nil)}, tc.opts)
			assertSilentExit1(t, err)
			if len(calls) == 0 || len(ghMutations(calls)) != 0 || strings.Contains(stdout, `"changed"`) {
				t.Fatalf("mode %s unexpected: calls=%d muts=%v out=%s", tc.mode, len(calls), ghMutations(calls), stdout)
			}
			var report struct {
				Drift         []string         `json:"drift"`
				PlannedWrites []map[string]any `json:"planned_writes"`
			}
			if err := json.Unmarshal([]byte(stdout), &report); err != nil {
				t.Fatal(err)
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
			if !slices.ContainsFunc(report.PlannedWrites, func(w map[string]any) bool {
				p, _ := w["path"].(string)
				return w["method"] == "POST" && strings.HasSuffix(p, "/environments/pypi/deployment-branch-policies")
			}) {
				t.Fatalf("planned_writes missing deployment-branch-policies POST: %+v", report.PlannedWrites)
			}
		}
	})

	t.Run("preserve_false_admin_bypass_and_flag_missing_alerts", func(t *testing.T) {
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
		stdout, calls, err := runGHBaseline(t, ghScenario{before: before, after: after}, github.BaselineOptions{Apply: true, Disable: []string{"wiki"}})
		assertSilentExit1(t, err)
		if bypass, ok := ghBodies(calls)[ghBase+"/environments/pypi"]["can_admins_bypass"].(bool); !ok || bypass {
			t.Fatalf("can_admins_bypass not preserved: %v", ghBodies(calls)[ghBase+"/environments/pypi"])
		}
		if !strings.Contains(stdout, "vulnerability_alerts: expected true, found false") {
			t.Fatalf("missing vulnerability_alerts drift: %s", stdout)
		}
	})

	t.Run("slash_branch_url_encoded", func(t *testing.T) {
		t.Parallel()
		before := ghPublicBefore(nil)
		fields := maps.Clone(ghMerged)
		fields["default_branch"] = "release/v1"
		before["GET "+ghBase] = ghRepository("public", fields)
		delete(before, "GET "+ghBase+"/rules/branches/main?per_page=100")
		before["GET "+ghBase+"/rules/branches/release%2Fv1?per_page=100"] = []any{
			[]any{map[string]any{"type": "deletion"}, map[string]any{"type": "non_fast_forward"}, map[string]any{"type": "required_linear_history"}},
		}
		stdout, calls, _ := runGHBaseline(t, ghScenario{before: before}, github.BaselineOptions{Check: true})
		foundEncoded := slices.ContainsFunc(calls, func(c ghCall) bool {
			return len(c.args) > 0 && c.args[len(c.args)-1] == ghBase+"/rules/branches/release%2Fv1?per_page=100"
		})
		if !foundEncoded || !strings.Contains(stdout, `"default_branch_protected":true`) {
			t.Fatalf("encoded branch check failed: found=%v stdout=%s", foundEncoded, stdout)
		}
	})

	t.Run("invalid_wait_timer_bool_fails_closed", func(t *testing.T) {
		t.Parallel()
		before := ghPublicBefore(nil)
		before["GET "+ghBase+"/environments?per_page=100"] = []any{
			map[string]any{"environments": []any{map[string]any{"name": "pypi", "protection_rules": []any{map[string]any{"type": "wait_timer", "wait_timer": true}}}}},
		}
		_, calls, err := runGHBaseline(t, ghScenario{before: before}, github.BaselineOptions{Apply: true, Disable: []string{"wiki"}})
		if err == nil || !strings.Contains(err.Error(), "wait_timer") || len(ghMutations(calls)) != 0 {
			t.Fatalf("expected wait_timer failure before mutations: err=%v muts=%v", err, ghMutations(calls))
		}
	})

	t.Run("linear_history_missing_repaired", func(t *testing.T) {
		t.Parallel()
		branchRS := map[string]any{"id": 3, "name": "Protect default branch", "enforcement": "active", "target": "branch"}
		before := ghPublicBefore([]any{branchRS})
		before["GET "+ghBase+"/rulesets/3"] = map[string]any{
			"id": 3, "name": "Protect default branch", "target": "branch", "enforcement": "active",
			"conditions": map[string]any{"ref_name": map[string]any{"include": []any{"~DEFAULT_BRANCH", "refs/heads/release/*"}, "exclude": []any{}}},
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
		chkOut, _, chkErr := runGHBaseline(t, ghScenario{before: before}, github.BaselineOptions{Check: true})
		assertSilentExit1(t, chkErr)
		if !strings.Contains(chkOut, "default_branch_protected: expected true, found false") {
			t.Fatalf("expected linear history drift: %s", chkOut)
		}
		_, calls, applyErr := runGHBaseline(t, ghScenario{before: before, after: ghPublicAfter()}, github.BaselineOptions{Apply: true, Disable: []string{"wiki"}})
		if applyErr != nil {
			t.Fatalf("apply failed: %v", applyErr)
		}
		putBody, ok := ghBodies(calls)[ghBase+"/rulesets/3"]
		if !ok {
			t.Fatalf("expected PUT /rulesets/3: %v", ghMutations(calls))
		}
		rawRules, _ := putBody["rules"].([]any)
		if len(rawRules) != 5 {
			t.Fatalf("PUT /rulesets/3 expected 5 rules, got %+v", rawRules)
		}
	})

	t.Run("day_one_release_protection_follows_public_actions", func(t *testing.T) {
		t.Parallel()
		before := ghPublicBefore(nil)
		before["GET "+ghBase+"/environments?per_page=100"] = []any{map[string]any{"environments": []any{}}}
		before["GET "+ghBase+"/releases?per_page=1"] = []any{}
		delete(before, "GET "+ghBase+"/environments/pypi/deployment-branch-policies?per_page=100")
		stdout, _, err := runGHBaseline(t, ghScenario{before: before}, github.BaselineOptions{Check: true})
		assertSilentExit1(t, err)
		var report struct {
			Drift []string `json:"drift"`
		}
		if err := json.Unmarshal([]byte(stdout), &report); err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"immutable_releases: expected true, found false", "release_tags_protected: expected true, found false"} {
			if !slices.Contains(report.Drift, want) {
				t.Fatalf("drift missing %q: %v", want, report.Drift)
			}
		}

		repoFields := maps.Clone(ghMerged)
		repoFields["security_and_analysis"] = map[string]any{
			"secret_scanning":                 map[string]any{"status": "enabled"},
			"secret_scanning_push_protection": map[string]any{"status": "enabled"},
		}
		disabled := map[string]any{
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
				[]any{map[string]any{"type": "deletion"}, map[string]any{"type": "non_fast_forward"}, map[string]any{"type": "required_linear_history"}},
			},
		}
		disOut, _, disErr := runGHBaseline(t, ghScenario{before: disabled}, github.BaselineOptions{Check: true})
		if disErr != nil || !strings.Contains(disOut, "no GitHub release, publishing environment, or public Actions workflow; immutable releases skipped") {
			t.Fatalf("disabled actions skip failed: err=%v out=%s", disErr, disOut)
		}
	})

	t.Run("malformed_null_rules_and_empty_conditions", func(t *testing.T) {
		t.Parallel()
		nullRS := map[string]any{
			"id": 3, "name": "Protect default branch", "target": "branch", "enforcement": "active",
			"conditions": map[string]any{"ref_name": map[string]any{"include": []any{"~DEFAULT_BRANCH"}, "exclude": []any{}}},
			"rules":      nil,
		}
		b1 := ghPublicBefore([]any{nullRS})
		b1["GET "+ghBase+"/rulesets/3"] = nullRS
		_, calls1, err1 := runGHBaseline(t, ghScenario{before: b1}, github.BaselineOptions{Apply: true})
		if err1 == nil || !strings.Contains(err1.Error(), "rules") || len(ghMutations(calls1)) != 0 {
			t.Fatalf("null rules unexpected: err=%v muts=%v", err1, ghMutations(calls1))
		}

		emptyRS := map[string]any{
			"id": 3, "name": "Protect default branch", "target": "branch", "enforcement": "active",
			"conditions": map[string]any{},
			"rules":      []any{map[string]any{"type": "deletion"}, map[string]any{"type": "non_fast_forward"}},
		}
		b2 := ghPublicBefore([]any{emptyRS})
		b2["GET "+ghBase+"/rulesets/3"] = emptyRS
		_, calls2, err2 := runGHBaseline(t, ghScenario{before: b2}, github.BaselineOptions{Apply: true})
		if err2 == nil || !strings.Contains(err2.Error(), "conditions") || len(ghMutations(calls2)) != 0 {
			t.Fatalf("empty conditions unexpected: err=%v muts=%v", err2, ghMutations(calls2))
		}
	})
}

func TestOwnerModeAndRateLimits(t *testing.T) {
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
				[]any{map[string]any{"type": "deletion"}, map[string]any{"type": "non_fast_forward"}, map[string]any{"type": "required_linear_history"}},
			},
		}
	}

	t.Run("all_clean", func(t *testing.T) {
		t.Parallel()
		before := compliantRepo("repos/fmind/alpha")
		maps.Copy(before, compliantRepo("repos/fmind/beta"))
		stdout, calls, err := runGHBaseline(t, ghScenario{
			ownerRepos: []map[string]string{{"nameWithOwner": "fmind/beta"}, {"nameWithOwner": "fmind/alpha"}},
			before:     before,
		}, github.BaselineOptions{Owner: "fmind", Check: true})
		if err != nil {
			t.Fatalf("expected clean: %v\n%s", err, stdout)
		}
		if diff := cmp.Diff([]string{"repo", "list", "--no-archived", "--limit", "1000", "--json", "nameWithOwner", "--", "fmind"}, calls[0].args); diff != "" {
			t.Fatalf("first call mismatch (-want +got):\n%s", diff)
		}
		var summary struct {
			Owner        string           `json:"owner"`
			Total        int              `json:"total"`
			Clean        int              `json:"clean"`
			Drifted      int              `json:"drifted"`
			Errors       int              `json:"errors"`
			Repositories []map[string]any `json:"repositories"`
		}
		if err := json.Unmarshal([]byte(stdout), &summary); err != nil {
			t.Fatal(err)
		}
		if summary.Owner != "fmind" || summary.Total != 2 || summary.Clean != 2 || summary.Drifted != 0 || summary.Errors != 0 {
			t.Fatalf("unexpected summary: %+v", summary)
		}
		if summary.Repositories[0]["repository"] != "fmind/alpha" || summary.Repositories[1]["repository"] != "fmind/beta" {
			t.Fatalf("repositories not sorted: %+v", summary.Repositories)
		}
	})

	t.Run("drift_error_and_owner_apply", func(t *testing.T) {
		t.Parallel()
		before := compliantRepo("repos/fmind/alpha")
		maps.Copy(before, compliantRepo("repos/fmind/beta"))
		before["GET repos/fmind/beta"] = ghRepository("public", map[string]any{"allow_merge_commit": true})
		stdout, _, err := runGHBaseline(t, ghScenario{
			ownerRepos: []map[string]string{{"nameWithOwner": "fmind/alpha"}, {"nameWithOwner": "fmind/beta"}, {"nameWithOwner": "fmind/broken"}},
			before:     before,
			errors:     map[string]any{"GET repos/fmind/broken": 500},
		}, github.BaselineOptions{Owner: "fmind", Check: true})
		assertSilentExit1(t, err)
		var summary struct {
			Total   int `json:"total"`
			Clean   int `json:"clean"`
			Drifted int `json:"drifted"`
			Errors  int `json:"errors"`
		}
		if err := json.Unmarshal([]byte(stdout), &summary); err != nil || summary.Total != 3 || summary.Clean != 1 || summary.Drifted != 1 || summary.Errors != 1 {
			t.Fatalf("unexpected summary: %+v (err=%v)", summary, err)
		}

		_, calls, applyErr := runGHBaseline(t, ghScenario{
			ownerRepos: []map[string]string{{"nameWithOwner": "fmind/alpha"}, {"nameWithOwner": "fmind/beta"}},
			before:     before,
			after:      compliantRepo("repos/fmind/beta"),
		}, github.BaselineOptions{Owner: "fmind", Apply: true})
		if applyErr != nil {
			t.Fatalf("owner apply failed: %v", applyErr)
		}
		muts := ghMutations(calls)
		if !slices.ContainsFunc(muts, func(m string) bool { return strings.HasPrefix(m, "repo edit fmind/beta ") }) ||
			slices.ContainsFunc(muts, func(m string) bool { return strings.Contains(m, "fmind/alpha") }) {
			t.Fatalf("unexpected owner apply mutations: %v", muts)
		}
	})

	t.Run("foreign_owner_truncation_and_403_variants", func(t *testing.T) {
		t.Parallel()
		if _, _, err := runGHBaseline(t, ghScenario{
			ownerRepos: []map[string]string{{"nameWithOwner": "other/repo"}},
			before:     map[string]any{},
		}, github.BaselineOptions{Owner: "fmind", Check: true}); err == nil || !strings.Contains(err.Error(), "owner") {
			t.Fatalf("expected foreign owner error, got %v", err)
		}
		repos := make([]map[string]string, 1000)
		for i := range repos {
			repos[i] = map[string]string{"nameWithOwner": fmt.Sprintf("fmind/r%04d", i)}
		}
		if _, _, err := runGHBaseline(t, ghScenario{ownerRepos: repos, before: map[string]any{}}, github.BaselineOptions{Owner: "fmind", Check: true}); err == nil || !strings.Contains(err.Error(), "1000") {
			t.Fatalf("expected truncation error, got %v", err)
		}
		priv := map[string]any{
			"GET " + ghBase:                                ghRepository("private", ghMerged),
			"GET " + ghBase + "/actions/permissions":       map[string]any{"enabled": false},
			"GET " + ghBase + "/releases?per_page=1":       []any{},
			"GET " + ghBase + "/environments?per_page=100": []any{map[string]any{"environments": []any{}}},
		}
		if _, _, err := runGHBaseline(t, ghScenario{
			before: priv,
			errors: map[string]any{"GET " + ghBase + "/rulesets?includes_parents=true&per_page=100": "403-ratelimit"},
		}, github.BaselineOptions{Check: true}); err == nil || !strings.Contains(err.Error(), "rate limit") {
			t.Fatalf("expected rate limit error, got %v", err)
		}
		if _, _, err := runGHBaseline(t, ghScenario{
			before: priv,
			errors: map[string]any{"GET " + ghBase + "/rulesets?includes_parents=true&per_page=100": "403-pat"},
		}, github.BaselineOptions{Check: true}); err == nil || !strings.Contains(err.Error(), "personal access token") {
			t.Fatalf("expected PAT error, got %v", err)
		}
	})
}

func TestTagRulesetProtectionScenarios(t *testing.T) {
	t.Parallel()

	t.Run("unrelated_and_missing_update", func(t *testing.T) {
		t.Parallel()
		rulesets := []any{
			map[string]any{
				"id": 10, "name": "Wrong pattern", "enforcement": "active", "target": "tag",
				"conditions": map[string]any{"ref_name": map[string]any{"include": []any{"refs/tags/dev-*"}, "exclude": []any{}}},
				"rules":      []any{map[string]any{"type": "deletion"}, map[string]any{"type": "update"}, map[string]any{"type": "non_fast_forward"}},
			},
			map[string]any{
				"id": 11, "name": "Missing update rule", "enforcement": "active", "target": "tag",
				"conditions": map[string]any{"ref_name": map[string]any{"include": []any{"refs/tags/v*"}, "exclude": []any{}}},
				"rules":      []any{map[string]any{"type": "deletion"}, map[string]any{"type": "non_fast_forward"}},
			},
		}
		stdout, _, err := runGHBaseline(t, ghScenario{before: ghPublicBefore(rulesets)}, github.BaselineOptions{Check: true})
		assertSilentExit1(t, err)
		if !strings.Contains(stdout, `"release_tags_protected":false`) || !strings.Contains(stdout, "release_tags_protected: expected true, found false") {
			t.Fatalf("unexpected result: %s", stdout)
		}
	})

	t.Run("exclude_patterns_fail_closed", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name    string
			exclude any
		}{
			{"v1-star", []any{"refs/tags/v1*"}},
			{"all-tags", []any{"refs/tags/*"}},
			{"string", "refs/tags/v1*"},
		} {
			rulesets := []any{
				map[string]any{
					"id": 12, "name": "Partial exclude", "enforcement": "active", "target": "tag",
					"conditions": map[string]any{"ref_name": map[string]any{"include": []any{"refs/tags/v*"}, "exclude": tc.exclude}},
					"rules":      []any{map[string]any{"type": "deletion"}, map[string]any{"type": "update"}, map[string]any{"type": "non_fast_forward"}},
				},
			}
			stdout, _, err := runGHBaseline(t, ghScenario{before: ghPublicBefore(rulesets)}, github.BaselineOptions{Check: true})
			assertSilentExit1(t, err)
			if !strings.Contains(stdout, `"release_tags_protected":false`) {
				t.Fatalf("exclude %v failed open: %s", tc.exclude, stdout)
			}
		}
	})

	t.Run("org_parent_summary_fetches_detail_without_mutation", func(t *testing.T) {
		t.Parallel()
		orgSummary := map[string]any{"id": 99, "name": "Protect release tags", "source_type": "Organization", "enforcement": "active", "target": "tag"}
		orgDetail := map[string]any{
			"id": 99, "name": "Protect release tags", "source_type": "Organization", "enforcement": "active", "target": "tag",
			"conditions": map[string]any{"ref_name": map[string]any{"include": []any{"refs/tags/v*"}, "exclude": []any{}}},
			"rules":      []any{map[string]any{"type": "deletion"}, map[string]any{"type": "update"}, map[string]any{"type": "non_fast_forward"}},
		}
		detailKey := "GET " + ghBase + "/rulesets/99?includes_parents=true"
		before := ghPublicBefore([]any{orgSummary})
		before[detailKey] = orgDetail
		after := ghPublicAfter()
		after["GET "+ghBase+"/rulesets?includes_parents=true&per_page=100"] = []any{
			[]any{map[string]any{"id": 3, "name": "Protect default branch", "enforcement": "active", "target": "branch"}, orgSummary},
		}
		after[detailKey] = orgDetail
		stdout, calls, err := runGHBaseline(t, ghScenario{before: before, after: after}, github.BaselineOptions{Apply: true, Disable: []string{"wiki"}})
		if err != nil {
			t.Fatalf("apply failed: %v", err)
		}
		fetched := slices.ContainsFunc(calls, func(c ghCall) bool {
			return len(c.args) > 0 && c.args[len(c.args)-1] == ghBase+"/rulesets/99?includes_parents=true"
		})
		if !fetched || slices.Contains(ghMutations(calls), "PUT "+ghBase+"/rulesets/99") {
			t.Fatalf("org ruleset wrong: fetched=%v muts=%v", fetched, ghMutations(calls))
		}
		if posts := ghRulesetPosts(calls); len(posts) != 1 || posts[0]["name"] != "Protect default branch" {
			t.Fatalf("unexpected posts: %+v", posts)
		}
		if !strings.Contains(stdout, "active tag ruleset already protects release tags; existing ruleset preserved") {
			t.Fatalf("missing note: %s", stdout)
		}
	})

	t.Run("legacy_tag_ruleset_preserved_and_upgraded_without_branch_collision", func(t *testing.T) {
		t.Parallel()
		branchWithTagName := map[string]any{
			"id": 22, "name": "Protect release tags", "enforcement": "active", "target": "branch",
			"conditions": map[string]any{"ref_name": map[string]any{"include": []any{"~DEFAULT_BRANCH"}, "exclude": []any{}}},
			"rules":      []any{map[string]any{"type": "deletion"}, map[string]any{"type": "non_fast_forward"}},
		}
		legacy := []any{
			map[string]any{
				"id": 21, "name": "Immutable release tags", "enforcement": "active", "target": "tag",
				"conditions": map[string]any{"ref_name": map[string]any{"include": []any{"refs/tags/v*"}, "exclude": []any{}}},
				"rules":      []any{map[string]any{"type": "deletion"}, map[string]any{"type": "update"}},
			},
			branchWithTagName,
		}
		before := ghPublicBefore(legacy)
		chkOut, _, _ := runGHBaseline(t, ghScenario{before: before}, github.BaselineOptions{Check: true})
		if !strings.Contains(chkOut, `"release_tags_protected":true`) || !strings.Contains(chkOut, "active tag ruleset already protects release tags; existing ruleset preserved") {
			t.Fatalf("compliant legacy check failed: %s", chkOut)
		}
		_, calls, applyErr := runGHBaseline(t, ghScenario{before: before, after: ghPublicAfter()}, github.BaselineOptions{Apply: true, Disable: []string{"wiki"}})
		if applyErr != nil {
			t.Fatalf("compliant legacy apply failed: %v", applyErr)
		}
		muts := ghMutations(calls)
		if slices.Contains(muts, "PUT "+ghBase+"/rulesets/21") || slices.Contains(muts, "PUT "+ghBase+"/rulesets/22") {
			t.Fatalf("compliant legacy mutated: %v", muts)
		}

		incomplete := []any{
			map[string]any{
				"id": 21, "name": "Immutable release tags", "enforcement": "active", "target": "tag",
				"conditions": map[string]any{"ref_name": map[string]any{"include": []any{"refs/tags/v*"}, "exclude": []any{}}},
				"rules":      []any{map[string]any{"type": "deletion"}},
			},
			branchWithTagName,
		}
		incBefore := ghPublicBefore(incomplete)
		incChkOut, _, _ := runGHBaseline(t, ghScenario{before: incBefore}, github.BaselineOptions{Check: true})
		if !strings.Contains(incChkOut, `"release_tags_protected":false`) {
			t.Fatalf("incomplete legacy check failed: %s", incChkOut)
		}
		_, incCalls, incErr := runGHBaseline(t, ghScenario{before: incBefore, after: ghPublicAfter()}, github.BaselineOptions{Apply: true, Disable: []string{"wiki"}})
		if incErr != nil {
			t.Fatalf("incomplete legacy apply failed: %v", incErr)
		}
		incMuts := ghMutations(incCalls)
		if !slices.Contains(incMuts, "PUT "+ghBase+"/rulesets/21") || slices.Contains(incMuts, "PUT "+ghBase+"/rulesets/22") {
			t.Fatalf("incomplete legacy muts = %v", incMuts)
		}
	})
}

func runGHBaselineWithHome(tb testing.TB, home string, scen ghScenario, opts github.BaselineOptions) (stdout, stderr string, calls []ghCall, secretInputs map[string]string, err error) {
	tb.Helper()
	if opts.Repository == "" && opts.Owner == "" {
		opts.Repository = "owner/repo"
	}
	if opts.Workers == 0 {
		opts.Workers = 8
	}
	var (
		mu      sync.Mutex
		mutated = make(map[string]bool)
		aftered = make(map[string]bool)
	)
	secretInputs = make(map[string]string)
	var outBuf, errBuf bytes.Buffer
	st := app.New("", true, strings.NewReader(""), &outBuf, &errBuf)
	st.Home = home
	st.Runner = &testkit.FakeRunner{
		WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "gh" },
		RunFn: func(fullArgs []string, ro runner.RunOptions) (runner.CommandResult, error) {
			args := append([]string(nil), fullArgs[1:]...)
			var body map[string]any
			if ro.Input != "" && slices.Contains(args, "--input") {
				if uerr := json.Unmarshal([]byte(ro.Input), &body); uerr != nil {
					tb.Fatalf("unmarshal gh --input: %v (%s)", uerr, ro.Input)
				}
			}
			mu.Lock()
			defer mu.Unlock()
			calls = append(calls, ghCall{args: args, body: body})
			if len(args) >= 3 && args[0] == "secret" && args[1] == "set" {
				secretInputs[args[2]] = ro.Input
				mutated["repos/owner/repo"] = true
				return runner.CommandResult{}, nil
			}
			if len(args) < 3 || args[0] != "api" || args[2] != "GET" {
				mutated["repos/owner/repo"] = true
				return runner.CommandResult{}, nil
			}
			if mutated["repos/owner/repo"] && args[len(args)-1] == ghBase {
				aftered["repos/owner/repo"] = true
			}
			key := "GET " + args[len(args)-1]
			if errVal, ok := scen.errors[key]; ok && errVal == 403 {
				return runner.CommandResult{ReturnCode: 1, Stderr: "gh: Upgrade to GitHub Pro or make this repository public to enable this feature. (HTTP 403)\n"}, nil
			}
			val, ok := scen.before[key]
			if aftered["repos/owner/repo"] {
				if av, aok := scen.after[key]; aok {
					val, ok = av, true
				}
			}
			if !ok {
				return runner.CommandResult{ReturnCode: 1, Stderr: "gh: Not Found (HTTP 404)\n"}, nil
			}
			b, merr := json.Marshal(val)
			if merr != nil {
				tb.Fatal(merr)
			}
			return runner.CommandResult{Stdout: string(b)}, nil
		},
	}
	err = github.RunBaseline(tb.Context(), st, opts)
	return outBuf.String(), errBuf.String(), calls, secretInputs, err
}

func writeTestSecret(tb testing.TB, home, name, val string) {
	tb.Helper()
	dir := filepath.Join(home, ".config", "dot", "secrets")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		tb.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(val+"\n"), 0o600); err != nil {
		tb.Fatal(err)
	}
}

func TestBaselineReleaseSecretsCheckApplyRotateAndFailClosed(t *testing.T) {
	t.Parallel()
	const secretVal = "ghp_supersecretvalue_123456"

	t.Run("check_missing_env_and_secret_without_local_secret", func(t *testing.T) {
		t.Parallel()
		before := ghPublicBefore(nil)
		before["GET "+ghBase+"/environments?per_page=100"] = []any{map[string]any{"environments": []any{}}}
		stdout, stderr, calls, _, err := runGHBaselineWithHome(t, t.TempDir(), ghScenario{before: before}, github.BaselineOptions{
			Check:   true,
			Secrets: []string{"HOMEBREW_TAP_TOKEN", "HOMEBREW_TAP_TOKEN"},
		})
		assertSilentExit1(t, err)
		if len(ghMutations(calls)) != 0 || strings.Contains(stdout+stderr, secretVal) {
			t.Fatalf("check mutated or leaked: muts=%v", ghMutations(calls))
		}
		var rep struct {
			State         map[string]any               `json:"state"`
			PlannedWrites []github.PlannedWriteSummary `json:"planned_writes"`
		}
		if uerr := json.Unmarshal([]byte(stdout), &rep); uerr != nil {
			t.Fatal(uerr)
		}
		if got, _ := rep.State["environment.release.secret.HOMEBREW_TAP_TOKEN"].(bool); got {
			t.Fatalf("expected missing secret false, got %+v", rep.State)
		}
		foundSecretPlan := false
		for _, pw := range rep.PlannedWrites {
			if pw.Method == "SECRET" && pw.Path == ghBase+"/environments/release/secrets/HOMEBREW_TAP_TOKEN" {
				foundSecretPlan = true
			}
		}
		if !foundSecretPlan {
			t.Fatalf("planned writes missing SECRET entry: %+v", rep.PlannedWrites)
		}
	})

	t.Run("apply_creates_env_policy_and_writes_secret_without_echoing", func(t *testing.T) {
		t.Parallel()
		home := t.TempDir()
		writeTestSecret(t, home, "HOMEBREW_TAP_TOKEN", secretVal)
		before := ghPublicBefore(nil)
		before["GET "+ghBase+"/environments?per_page=100"] = []any{map[string]any{"environments": []any{}}}
		after := ghPublicAfter()
		after["GET "+ghBase+"/environments?per_page=100"] = []any{map[string]any{"environments": []any{
			map[string]any{"name": "release", "deployment_branch_policy": map[string]any{"protected_branches": false, "custom_branch_policies": true}},
		}}}
		after["GET "+ghBase+"/environments/release/deployment-branch-policies?per_page=100"] = []any{
			map[string]any{"branch_policies": []any{map[string]any{"name": "v*", "type": "tag"}}},
		}
		after["GET "+ghBase+"/environments/release/secrets?per_page=100"] = []any{
			map[string]any{"secrets": []any{map[string]any{"name": "HOMEBREW_TAP_TOKEN"}}},
		}
		stdout, stderr, calls, secretInputs, err := runGHBaselineWithHome(t, home, ghScenario{before: before, after: after}, github.BaselineOptions{
			Apply:   true,
			Disable: []string{"wiki"},
			Secrets: []string{"HOMEBREW_TAP_TOKEN"},
		})
		if err != nil {
			t.Fatalf("apply with secret failed: %v stderr=%s out=%s", err, stderr, stdout)
		}
		if secretInputs["HOMEBREW_TAP_TOKEN"] != secretVal {
			t.Fatalf("secret stdin = %q, want expected value", secretInputs["HOMEBREW_TAP_TOKEN"])
		}
		if strings.Contains(stdout+stderr, secretVal) {
			t.Fatal("secret value leaked to stdout or stderr")
		}
		muts := ghMutations(calls)
		if !slices.Contains(muts, "PUT "+ghBase+"/environments/release") || !slices.Contains(muts, "POST "+ghBase+"/environments/release/deployment-branch-policies") {
			t.Fatalf("expected release env and policy mutations, got %v", muts)
		}
		if !strings.Contains(stdout, `"environment.release.secret.HOMEBREW_TAP_TOKEN":[false,true]`) {
			t.Fatalf("expected changed entry for new secret, got %s", stdout)
		}
	})

	t.Run("apply_rotates_existing_secret_on_clean_repo", func(t *testing.T) {
		t.Parallel()
		home := t.TempDir()
		writeTestSecret(t, home, "SCOOP_BUCKET_TOKEN", secretVal)
		clean := ghPublicAfter()
		clean["GET "+ghBase+"/releases?per_page=1"] = []any{map[string]any{"id": 1}}
		clean["GET "+ghBase+"/environments?per_page=100"] = []any{map[string]any{"environments": []any{
			map[string]any{"name": "release", "deployment_branch_policy": map[string]any{"protected_branches": false, "custom_branch_policies": true}},
		}}}
		clean["GET "+ghBase+"/environments/release/deployment-branch-policies?per_page=100"] = []any{
			map[string]any{"branch_policies": []any{map[string]any{"name": "v*", "type": "tag"}}},
		}
		clean["GET "+ghBase+"/environments/release/secrets?per_page=100"] = []any{
			map[string]any{"secrets": []any{map[string]any{"name": "SCOOP_BUCKET_TOKEN"}}},
		}
		_, _, calls, secretInputs, err := runGHBaselineWithHome(t, home, ghScenario{before: clean, after: clean}, github.BaselineOptions{
			Apply:   true,
			Disable: []string{"wiki"},
			Secrets: []string{"SCOOP_BUCKET_TOKEN"},
		})
		if err != nil {
			t.Fatalf("rotate failed: %v", err)
		}
		if secretInputs["SCOOP_BUCKET_TOKEN"] != secretVal || len(ghMutations(calls)) != 0 {
			t.Fatalf("expected secret rotation with zero baseline REST mutations: got input=%v muts=%v", secretInputs, ghMutations(calls))
		}

		// Case-insensitive "Release" environment must still trigger leftover-policy fail-closed guard.
		mixedCase := ghPublicAfter()
		mixedCase["GET "+ghBase+"/releases?per_page=1"] = []any{map[string]any{"id": 1}}
		mixedCase["GET "+ghBase+"/environments?per_page=100"] = []any{map[string]any{"environments": []any{
			map[string]any{"name": "Release", "deployment_branch_policy": map[string]any{"custom_branch_policies": true}},
		}}}
		mixedCase["GET "+ghBase+"/environments/Release/deployment-branch-policies?per_page=100"] = []any{
			map[string]any{"branch_policies": []any{map[string]any{"id": 11, "name": "main", "type": "branch"}}},
		}
		mixedCase["GET "+ghBase+"/environments/Release/secrets?per_page=100"] = []any{map[string]any{"secrets": []any{}}}
		_, _, mCalls, mSecrets, mErr := runGHBaselineWithHome(t, home, ghScenario{before: mixedCase}, github.BaselineOptions{
			Apply:   true,
			Secrets: []string{"SCOOP_BUCKET_TOKEN"},
		})
		if mErr == nil || !strings.Contains(mErr.Error(), "unexpected deployment policies") || len(mSecrets) != 0 || len(ghMutations(mCalls)) != 0 {
			t.Fatalf("mixed-case Release env bypassed leftover policy guard: err=%v muts=%v secrets=%v", mErr, ghMutations(mCalls), mSecrets)
		}

		// Secret crossing 300-char tail boundary must be redacted before truncation.
		longSecret := strings.Repeat("A", 12) + "_SECRET_SUFFIX_99999"
		writeTestSecret(t, home, "LONG_TOKEN", longSecret)
		var secErrBuf bytes.Buffer
		stLeak := app.New("", true, strings.NewReader(""), &bytes.Buffer{}, &secErrBuf)
		stLeak.Home = home
		stLeak.Runner = &testkit.FakeRunner{
			WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "gh" },
			RunFn: func(fullArgs []string, _ runner.RunOptions) (runner.CommandResult, error) {
				args := fullArgs[1:]
				if len(args) >= 2 && args[0] == "secret" && args[1] == "set" {
					return runner.CommandResult{
						ReturnCode: 1,
						Stderr:     strings.Repeat("x", 20) + longSecret + strings.Repeat("y", 285),
					}, nil
				}
				key := "GET " + args[len(args)-1]
				val, ok := clean[key]
				if !ok {
					return runner.CommandResult{ReturnCode: 1, Stderr: "gh: Not Found (HTTP 404)\n"}, nil
				}
				b, merr := json.Marshal(val)
				if merr != nil {
					t.Fatal(merr)
				}
				return runner.CommandResult{Stdout: string(b)}, nil
			},
		}
		leakErr := github.RunBaseline(t.Context(), stLeak, github.BaselineOptions{
			Repository: "owner/repo",
			Workers:    8,
			Apply:      true,
			Disable:    []string{"wiki"},
			Secrets:    []string{"LONG_TOKEN"},
		})
		if leakErr == nil || strings.Contains(leakErr.Error(), "SECRET_SUFFIX_99999") {
			t.Fatalf("expected truncated-boundary secret redacted, got err=%v", leakErr)
		}
	})

	t.Run("apply_fails_closed_missing_secret_leftover_policy_403_and_unknown_rule", func(t *testing.T) {
		t.Parallel()
		before := ghPublicBefore(nil)
		before["GET "+ghBase+"/environments?per_page=100"] = []any{map[string]any{"environments": []any{}}}
		_, _, calls, secretInputs, err := runGHBaselineWithHome(t, t.TempDir(), ghScenario{before: before}, github.BaselineOptions{
			Apply:   true,
			Secrets: []string{"MISSING_RELEASE_SECRET_XYZ"},
		})
		if err == nil || len(ghMutations(calls)) != 0 || len(secretInputs) != 0 {
			t.Fatalf("missing secret should fail with zero writes: err=%v muts=%v secrets=%v", err, ghMutations(calls), secretInputs)
		}

		home := t.TempDir()
		writeTestSecret(t, home, "HOMEBREW_TAP_TOKEN", secretVal)
		leftover := ghPublicAfter()
		leftover["GET "+ghBase+"/releases?per_page=1"] = []any{map[string]any{"id": 1}}
		leftover["GET "+ghBase+"/environments?per_page=100"] = []any{map[string]any{"environments": []any{
			map[string]any{"name": "release", "deployment_branch_policy": map[string]any{"custom_branch_policies": true}},
		}}}
		leftover["GET "+ghBase+"/environments/release/deployment-branch-policies?per_page=100"] = []any{
			map[string]any{"branch_policies": []any{map[string]any{"id": 9, "name": "main", "type": "branch"}}},
		}
		leftover["GET "+ghBase+"/environments/release/secrets?per_page=100"] = []any{map[string]any{"secrets": []any{}}}
		_, _, calls, secretInputs, err = runGHBaselineWithHome(t, home, ghScenario{before: leftover}, github.BaselineOptions{
			Apply:   true,
			Secrets: []string{"HOMEBREW_TAP_TOKEN"},
		})
		if err == nil || !strings.Contains(err.Error(), "unexpected deployment policies") || len(secretInputs) != 0 || len(ghMutations(calls)) != 0 {
			t.Fatalf("leftover policy should fail before writes: err=%v muts=%v secrets=%v", err, ghMutations(calls), secretInputs)
		}

		priv := map[string]any{
			"GET " + ghBase:                          ghRepository("private", nil),
			"GET " + ghBase + "/actions/permissions": map[string]any{"enabled": false},
			"GET " + ghBase + "/releases?per_page=1": []any{},
		}
		privErrs := map[string]any{
			"GET " + ghBase + "/environments?per_page=100":                   403,
			"GET " + ghBase + "/immutable-releases":                          403,
			"GET " + ghBase + "/rulesets?includes_parents=true&per_page=100": 403,
		}
		chkOut, _, chkCalls, chkSecrets, chkErr := runGHBaselineWithHome(t, home, ghScenario{
			before: priv,
			errors: privErrs,
		}, github.BaselineOptions{
			Check:   true,
			Secrets: []string{"HOMEBREW_TAP_TOKEN"},
		})
		assertSilentExit1(t, chkErr)
		if !strings.Contains(chkOut, "unavailable") || len(chkSecrets) != 0 || len(ghMutations(chkCalls)) != 0 {
			t.Fatalf("403 check should report unavailable drift without writes: err=%v out=%s", chkErr, chkOut)
		}
		_, _, calls, secretInputs, err = runGHBaselineWithHome(t, home, ghScenario{
			before: priv,
			errors: privErrs,
		}, github.BaselineOptions{
			Apply:   true,
			Secrets: []string{"HOMEBREW_TAP_TOKEN"},
		})
		if err == nil || !strings.Contains(err.Error(), "unavailable") || len(secretInputs) != 0 || len(ghMutations(calls)) != 0 {
			t.Fatalf("403 environments should fail before writes: err=%v muts=%v secrets=%v", err, ghMutations(calls), secretInputs)
		}

		unknownRule := ghPublicBefore(nil)
		unknownRule["GET "+ghBase+"/environments?per_page=100"] = []any{map[string]any{"environments": []any{
			map[string]any{
				"name":             "release",
				"protection_rules": []any{map[string]any{"type": "custom_deployment_protection_rule"}},
			},
		}}}
		unknownRule["GET "+ghBase+"/environments/release/secrets?per_page=100"] = []any{map[string]any{"secrets": []any{}}}
		_, _, calls, secretInputs, err = runGHBaselineWithHome(t, home, ghScenario{before: unknownRule}, github.BaselineOptions{
			Apply:   true,
			Secrets: []string{"HOMEBREW_TAP_TOKEN"},
		})
		if err == nil || !strings.Contains(err.Error(), "unsupported protection rule type") || len(secretInputs) != 0 || len(ghMutations(calls)) != 0 {
			t.Fatalf("unknown rule should fail before writes: err=%v muts=%v secrets=%v", err, ghMutations(calls), secretInputs)
		}
	})
}
