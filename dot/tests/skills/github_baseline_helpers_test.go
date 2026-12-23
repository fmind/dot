package skills_test

import (
	"encoding/json/v2"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/fmind/dot/dot/internal/testkit"
)

const (
	ghBaselineScript = "skills/github/references/repository/scripts/settings_baseline.py"
	ghBase           = "repos/owner/repo"
)

var ghMerged = map[string]any{
	"delete_branch_on_merge":      true,
	"allow_squash_merge":          true,
	"allow_merge_commit":          false,
	"allow_rebase_merge":          false,
	"allow_update_branch":         true,
	"squash_merge_commit_title":   "PR_TITLE",
	"squash_merge_commit_message": "PR_BODY",
}

var ghReviewers = map[string]any{
	"type":                "required_reviewers",
	"prevent_self_review": true,
	"reviewers": []any{
		map[string]any{"type": "User", "reviewer": map[string]any{"id": 7, "login": "owner"}},
	},
}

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
	Args []string       `json:"args"`
	Body map[string]any `json:"body"`
}

func runGHBaseline(tb testing.TB, scenario map[string]any, repo string, args ...string) (testkit.Result, []ghCall) {
	tb.Helper()
	if repo == "" && !slices.Contains(args, "--owner") {
		repo = "owner/repo"
	}
	fullArgs := append([]string{}, args...)
	if repo != "" {
		fullArgs = append([]string{repo}, args...)
	}
	return runGHBaselineArgs(tb, scenario, fullArgs...)
}

func runGHBaselineArgs(tb testing.TB, scenario map[string]any, fullArgs ...string) (testkit.Result, []ghCall) {
	tb.Helper()
	tmp := tb.TempDir()
	py := testkit.RequireNativeBinary(tb, "python3")
	logPath := filepath.Join(tmp, "calls.jsonl")
	scenPath := writeFile(tb, tmp, "scenario.json", mustJSON(tb, scenario))
	fakeGH := fmt.Sprintf(`#!%s
import json, re, sys
from pathlib import Path
log = Path(%q)
args = sys.argv[1:]
body = sys.stdin.read() if "--input" in args else ""
with log.open("a") as stream:
    stream.write(json.dumps({"args": args, "body": json.loads(body) if body else None}) + "\n")
scenario = json.loads(Path(%q).read_text())
if args[:2] == ["repo", "list"]:
    if "owner_repos" in scenario and scenario["owner_repos"] is None:
        sys.stderr.write("gh: failed to list repositories\n")
        sys.exit(1)
    print(json.dumps(scenario.get("owner_repos", [])))
    sys.exit(0)
if args[0] != "api" or args[2] != "GET":
    sys.exit(0)
def repo_key(call):
    if call[:2] == ["repo", "edit"] and len(call) >= 3:
        return f"repos/{call[2]}"
    match = re.match(r"^(repos/[^/?]+/[^/?]+)", call[-1])
    return match.group(1) if match else None
mutated_repos = set()
after_repos = set()
for line in log.read_text().splitlines():
    call = json.loads(line)["args"]
    if call[:2] == ["repo", "list"]:
        continue
    rk = repo_key(call)
    if call[0] != "api" or call[2] != "GET":
        if rk:
            mutated_repos.add(rk)
    elif rk and rk in mutated_repos and call[-1] == rk:
        after_repos.add(rk)
cur_repo = repo_key(args)
responses = {**scenario["before"], **(scenario.get("after", {}) if cur_repo in after_repos else {})}
key = f"GET {args[-1]}"
if scenario.get("errors", {}).get(key) == "403-ratelimit":
    sys.stderr.write("gh: API rate limit exceeded (HTTP 403)\n")
    sys.exit(1)
if scenario.get("errors", {}).get(key) == "403-pat":
    sys.stderr.write("gh: Resource not accessible by personal access token (HTTP 403)\n")
    sys.exit(1)
if scenario.get("errors", {}).get(key) == 403:
    sys.stderr.write("gh: Upgrade to GitHub Pro or make this repository public to enable this feature. (HTTP 403)\n")
    sys.exit(1)
if scenario.get("errors", {}).get(key) == 500:
    sys.stderr.write("gh: Internal Server Error (HTTP 500)\n")
    sys.exit(1)
if key not in responses:
    sys.stderr.write("gh: Not Found (HTTP 404)\n")
    sys.exit(1)
print(json.dumps(responses[key]))
`, py, logPath, scenPath)
	testkit.WriteExecutable(tb, filepath.Join(tmp, "gh"), fakeGH, 0o700)
	env := testkit.BaseEnv(tb, tmp, "PATH="+tmp+string(os.PathListSeparator)+filepath.Dir(py)+string(os.PathListSeparator)+"/usr/bin:/bin")
	res := testkit.RunPythonScript(tb, ghBaselineScript, testkit.RunOpts{Env: env, Timeout: 120 * time.Second}, fullArgs...)
	var calls []ghCall
	if data, err := os.ReadFile(logPath); err == nil {
		for _, line := range splitLines(string(data)) {
			if line == "" {
				continue
			}
			var c ghCall
			if err := json.Unmarshal([]byte(line), &c); err != nil {
				tb.Fatalf("decode gh call: %v", err)
			}
			calls = append(calls, c)
		}
	}
	return res, calls
}

func ghMutations(calls []ghCall) []string {
	var out []string
	for _, c := range calls {
		if len(c.Args) >= 2 && c.Args[0] == "repo" && c.Args[1] == "edit" {
			out = append(out, "repo edit "+joinSpaces(c.Args[2:]))
		} else if len(c.Args) >= 3 && c.Args[2] != "GET" {
			out = append(out, c.Args[2]+" "+c.Args[len(c.Args)-1])
		}
	}
	return out
}

func joinSpaces(parts []string) string {
	if len(parts) == 0 {
		return ""
	}
	n := len(parts) - 1
	for _, p := range parts {
		n += len(p)
	}
	b := make([]byte, 0, n)
	for i, p := range parts {
		if i > 0 {
			b = append(b, ' ')
		}
		b = append(b, p...)
	}
	return string(b)
}

func ghBodies(calls []ghCall) map[string]map[string]any {
	out := make(map[string]map[string]any)
	for _, c := range calls {
		if c.Body != nil && len(c.Args) > 0 {
			out[c.Args[len(c.Args)-1]] = c.Body
		}
	}
	return out
}

func ghRulesetPosts(calls []ghCall) []map[string]any {
	var out []map[string]any
	for _, c := range calls {
		if len(c.Args) >= 3 && c.Args[2] == "POST" && c.Args[len(c.Args)-1] == ghBase+"/rulesets" {
			out = append(out, c.Body)
		}
	}
	return out
}
