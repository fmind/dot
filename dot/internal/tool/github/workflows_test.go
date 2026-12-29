package github

import (
	"bytes"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func TestParseWorkflowSecretTargets(t *testing.T) {
	t.Parallel()
	wanted := map[string]bool{"WORKFLOW_DISPATCH_TOKEN": true}
	tests := []struct {
		name         string
		yaml         string
		wantTargets  []secretTarget
		wantProblems []string
	}{
		{
			name: "scalar_release_env_and_bracket_syntax",
			yaml: `
name: CD
jobs:
  publish:
    environment: release
    steps:
      - env:
          GH_TOKEN: ${{ secrets.WORKFLOW_DISPATCH_TOKEN }}
        run: echo ok
  scoop:
    environment: Release
    steps:
      - env:
          GH_TOKEN: ${{ secrets['WORKFLOW_DISPATCH_TOKEN'] }}
        run: echo ok
`,
			wantTargets: []secretTarget{{Env: "release", Name: "WORKFLOW_DISPATCH_TOKEN"}},
		},
		{
			name: "mapping_production_env",
			yaml: `
name: Deploy
jobs:
  deploy:
    environment:
      name: production
      url: https://example.com
    steps:
      - env:
          GH_TOKEN: ${{ secrets.WORKFLOW_DISPATCH_TOKEN }}
        run: echo ok
`,
			wantTargets: []secretTarget{{Env: "production", Name: "WORKFLOW_DISPATCH_TOKEN"}},
		},
		{
			name: "ignores_comments_and_literal_strings",
			yaml: `
name: CI
jobs:
  test:
    # secrets.WORKFLOW_DISPATCH_TOKEN is ignored in comments
    steps:
      - run: echo "secrets.WORKFLOW_DISPATCH_TOKEN"
`,
			wantTargets: nil,
		},
		{
			name: "fails_closed_missing_dynamic_and_unsupported_env",
			yaml: `
name: Bad
jobs:
  missing_env:
    steps:
      - env:
          GH_TOKEN: ${{ secrets.WORKFLOW_DISPATCH_TOKEN }}
        run: echo ok
  dynamic_env:
    environment: ${{ inputs.env }}
    steps:
      - env:
          GH_TOKEN: ${{ secrets.WORKFLOW_DISPATCH_TOKEN }}
        run: echo ok
  staging_env:
    environment: staging
    steps:
      - env:
          GH_TOKEN: ${{ secrets.WORKFLOW_DISPATCH_TOKEN }}
        run: echo ok
`,
			wantProblems: []string{
				`workflow test.yml job "dynamic_env" references secrets.WORKFLOW_DISPATCH_TOKEN without a supported static environment (release or production)`,
				`workflow test.yml job "missing_env" references secrets.WORKFLOW_DISPATCH_TOKEN without a supported static environment (release or production)`,
				`workflow test.yml job "staging_env" references secrets.WORKFLOW_DISPATCH_TOKEN without a supported static environment (release or production)`,
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			targets, problems, err := parseWorkflowSecretTargets("test.yml", []byte(tc.yaml), wanted)
			if err != nil {
				t.Fatalf("parseWorkflowSecretTargets error = %v", err)
			}
			if diff := cmp.Diff(tc.wantTargets, targets); diff != "" {
				t.Fatalf("targets mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.wantProblems, problems); diff != "" {
				t.Fatalf("problems mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

type fakeGHRepo struct {
	workflows      map[string]string
	envs           []map[string]any            //allow:dynamic-map test fixture matching GitHub REST JSON
	branchPolicies map[string][]map[string]any //allow:dynamic-map test fixture matching GitHub REST JSON
	envSecrets     map[string][]string
	defaultBranch  string
	releases       bool
	actionsEnabled bool
}

func mustMarshalJSON(tb testing.TB, v any) string {
	tb.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		tb.Fatal(err)
	}
	return string(b)
}

func b64(s string) string {
	return base64.StdEncoding.EncodeToString([]byte(s))
}

func writeLocalSecret(tb testing.TB, home, name, val string) {
	tb.Helper()
	dir := filepath.Join(home, ".config", "dot", "secrets")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		tb.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(val+"\n"), 0o600); err != nil {
		tb.Fatal(err)
	}
}

func makeOwnerFakeRunner(t *testing.T, owner string, repos map[string]*fakeGHRepo, muts *[]string, secretWrites map[string]string) *testkit.FakeRunner {
	t.Helper()
	return &testkit.FakeRunner{
		WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "gh" },
		RunFn: func(fullArgs []string, opts runner.RunOptions) (runner.CommandResult, error) {
			args := fullArgs[1:]
			if len(args) >= 2 && args[0] == "repo" && args[1] == "list" {
				names := make([]string, 0, len(repos))
				for n := range repos {
					names = append(names, n)
				}
				slices.Sort(names)
				list := make([]ghOwnerRepo, 0, len(names))
				for _, n := range names {
					list = append(list, ghOwnerRepo{NameWithOwner: owner + "/" + n})
				}
				return runner.CommandResult{Stdout: mustMarshalJSON(t, list)}, nil
			}
			if len(args) >= 2 && args[0] == "secret" && args[1] == "set" {
				secName := args[2]
				var repoName, envName string
				for i := 3; i+1 < len(args); i++ {
					switch args[i] {
					case "--repo":
						repoName = args[i+1]
					case "--env":
						envName = args[i+1]
					}
				}
				secretWrites[repoName+":"+envName+":"+secName] = opts.Input
				slug := strings.TrimPrefix(repoName, owner+"/")
				if r := repos[slug]; r != nil {
					if r.envSecrets == nil {
						r.envSecrets = make(map[string][]string)
					}
					if !slices.Contains(r.envSecrets[envName], secName) {
						r.envSecrets[envName] = append(r.envSecrets[envName], secName)
					}
				}
				return runner.CommandResult{}, nil
			}
			if len(args) >= 2 && args[0] == "api" {
				method := "GET"
				for i := 1; i+1 < len(args); i++ {
					if args[i] == "--method" {
						method = args[i+1]
					}
				}
				path := args[len(args)-1]
				if method != "GET" {
					*muts = append(*muts, method+" "+path)
					if method == "PUT" && strings.Contains(path, "/environments/") {
						rest := strings.TrimPrefix(path, "repos/"+owner+"/")
						slug, after, _ := strings.Cut(rest, "/environments/")
						envName := after
						if r := repos[slug]; r != nil {
							r.envs = append(r.envs, map[string]any{ //allow:dynamic-map test fixture
								"name":                     envName,
								"deployment_branch_policy": map[string]any{"protected_branches": false, "custom_branch_policies": true}, //allow:dynamic-map test fixture
							})
						}
					}
					if method == "POST" && strings.HasSuffix(path, "/deployment-branch-policies") {
						rest := strings.TrimPrefix(path, "repos/"+owner+"/")
						slug, after, _ := strings.Cut(rest, "/environments/")
						envName := strings.TrimSuffix(after, "/deployment-branch-policies")
						if r := repos[slug]; r != nil {
							if r.branchPolicies == nil {
								r.branchPolicies = make(map[string][]map[string]any) //allow:dynamic-map test fixture
							}
							r.branchPolicies[envName] = append(r.branchPolicies[envName], map[string]any{"id": 1, "name": "v*", "type": "tag"}) //allow:dynamic-map test fixture
						}
					}
					return runner.CommandResult{}, nil
				}
				if !strings.HasPrefix(path, "repos/"+owner+"/") {
					return runner.CommandResult{ReturnCode: 1, Stderr: "gh: Not Found (HTTP 404)"}, nil
				}
				rest := strings.TrimPrefix(path, "repos/"+owner+"/")
				slug, sub, hasSub := strings.Cut(rest, "/")
				r := repos[slug]
				if r == nil {
					return runner.CommandResult{ReturnCode: 1, Stderr: "gh: Not Found (HTTP 404)"}, nil
				}
				defBranch := r.defaultBranch
				if defBranch == "" {
					defBranch = "main"
				}
				if !hasSub {
					return runner.CommandResult{Stdout: mustMarshalJSON(t, map[string]any{ //allow:dynamic-map test fixture
						"visibility":                  "public",
						"default_branch":              defBranch,
						"delete_branch_on_merge":      true,
						"allow_squash_merge":          true,
						"allow_merge_commit":          false,
						"allow_rebase_merge":          false,
						"allow_update_branch":         true,
						"squash_merge_commit_title":   "PR_TITLE",
						"squash_merge_commit_message": "PR_BODY",
						"security_and_analysis": map[string]any{ //allow:dynamic-map test fixture
							"secret_scanning":                 map[string]any{"status": "enabled"}, //allow:dynamic-map test fixture
							"secret_scanning_push_protection": map[string]any{"status": "enabled"}, //allow:dynamic-map test fixture
						},
					})}, nil
				}
				switch {
				case sub == "vulnerability-alerts":
					return runner.CommandResult{}, nil
				case sub == "automated-security-fixes", sub == "private-vulnerability-reporting", sub == "immutable-releases":
					return runner.CommandResult{Stdout: `{"enabled":true}`}, nil
				case sub == "actions/permissions":
					return runner.CommandResult{Stdout: mustMarshalJSON(t, map[string]any{"enabled": r.actionsEnabled, "allowed_actions": "all", "sha_pinning_required": true})}, nil //allow:dynamic-map test fixture
				case sub == "actions/permissions/workflow":
					return runner.CommandResult{Stdout: `{"default_workflow_permissions":"read","can_approve_pull_request_reviews":false}`}, nil
				case sub == "actions/permissions/fork-pr-contributor-approval":
					return runner.CommandResult{Stdout: `{"approval_policy":"all_external_contributors"}`}, nil
				case sub == "contents/.github/workflows":
					if len(r.workflows) == 0 {
						return runner.CommandResult{ReturnCode: 1, Stderr: "gh: Not Found (HTTP 404)"}, nil
					}
					names := make([]string, 0, len(r.workflows))
					for n := range r.workflows {
						names = append(names, n)
					}
					slices.Sort(names)
					entries := make([]ghContentEntry, 0, len(names))
					for _, n := range names {
						entries = append(entries, ghContentEntry{Name: n, Path: ".github/workflows/" + n, Type: "file"})
					}
					return runner.CommandResult{Stdout: mustMarshalJSON(t, entries)}, nil
				case strings.HasPrefix(sub, "contents/.github/workflows/"):
					name := strings.TrimPrefix(sub, "contents/.github/workflows/")
					body, ok := r.workflows[name]
					if !ok {
						return runner.CommandResult{ReturnCode: 1, Stderr: "gh: Not Found (HTTP 404)"}, nil
					}
					return runner.CommandResult{Stdout: mustMarshalJSON(t, ghContentFile{Encoding: "base64", Content: b64(body)})}, nil
				case strings.HasPrefix(sub, "environments?"):
					envs := r.envs
					if envs == nil {
						envs = []map[string]any{} //allow:dynamic-map test fixture
					}
					return runner.CommandResult{Stdout: mustMarshalJSON(t, []any{map[string]any{"environments": envs}})}, nil //allow:dynamic-map test fixture
				case strings.HasPrefix(sub, "environments/"):
					tail := strings.TrimPrefix(sub, "environments/")
					envName, kind, _ := strings.Cut(tail, "/")
					if strings.HasPrefix(kind, "deployment-branch-policies") {
						pols := r.branchPolicies[envName]
						if pols == nil {
							pols = []map[string]any{} //allow:dynamic-map test fixture
						}
						return runner.CommandResult{Stdout: mustMarshalJSON(t, []any{map[string]any{"branch_policies": pols}})}, nil //allow:dynamic-map test fixture
					}
					if strings.HasPrefix(kind, "secrets") {
						items := make([]ghSecretItem, 0, len(r.envSecrets[envName]))
						for _, sn := range r.envSecrets[envName] {
							items = append(items, ghSecretItem{Name: sn})
						}
						return runner.CommandResult{Stdout: mustMarshalJSON(t, []any{map[string]any{"secrets": items}})}, nil //allow:dynamic-map test fixture
					}
				case strings.HasPrefix(sub, "releases?"):
					if r.releases {
						return runner.CommandResult{Stdout: `[{"id":1}]`}, nil
					}
					return runner.CommandResult{Stdout: `[]`}, nil
				case strings.HasPrefix(sub, "rules/branches/"):
					return runner.CommandResult{Stdout: `[[{"type":"deletion"},{"type":"non_fast_forward"},{"type":"required_linear_history"}]]`}, nil
				case strings.HasPrefix(sub, "rulesets?"):
					if r.releases {
						return runner.CommandResult{Stdout: `[[{"id":10,"name":"Protect release tags","enforcement":"active","target":"tag","conditions":{"ref_name":{"include":["refs/tags/v*"],"exclude":[]}},"rules":[{"type":"deletion"},{"type":"update"}]}]]`}, nil
					}
					return runner.CommandResult{Stdout: `[[{"id":10,"name":"Protect release tags","enforcement":"active","target":"tag","conditions":{"ref_name":{"include":["refs/tags/v*"],"exclude":[]}},"rules":[{"type":"deletion"},{"type":"update"}]}]]`}, nil
				}
			}
			return runner.CommandResult{ReturnCode: 1, Stderr: "gh: Not Found (HTTP 404)"}, nil
		},
	}
}

func TestBaselineOwnerDiscoversAndSyncsWorkflowSecrets(t *testing.T) {
	t.Parallel()
	const tokenVal = "github_pat_synthetic_dispatch_value"
	home := t.TempDir()
	writeLocalSecret(t, home, "WORKFLOW_DISPATCH_TOKEN", tokenVal)

	releaseWF := `
jobs:
  publish:
    environment: release
    steps:
      - env:
          GH_TOKEN: ${{ secrets.WORKFLOW_DISPATCH_TOKEN }}
        run: echo release
`
	prodWF := `
jobs:
  deploy:
    environment:
      name: production
    steps:
      - env:
          GH_TOKEN: ${{ secrets.WORKFLOW_DISPATCH_TOKEN }}
        run: echo prod
`
	repos := map[string]*fakeGHRepo{
		"repo-a": {
			actionsEnabled: true,
			releases:       true,
			workflows:      map[string]string{"cd.yml": releaseWF},
		},
		"repo-b": {
			actionsEnabled: true,
			workflows:      map[string]string{"deploy.yml": prodWF},
			envs: []map[string]any{ //allow:dynamic-map test fixture
				{"name": "production", "deployment_branch_policy": map[string]any{"protected_branches": false, "custom_branch_policies": true}}, //allow:dynamic-map test fixture
			},
			branchPolicies: map[string][]map[string]any{ //allow:dynamic-map test fixture
				"production": {{"id": 1, "name": "main", "type": "branch"}}, //allow:dynamic-map test fixture
			},
		},
		"repo-c": {
			actionsEnabled: true,
			workflows:      map[string]string{"ci.yml": "jobs:\n  test:\n    steps:\n      - run: echo hi\n"},
		},
		"repo-d": {
			actionsEnabled: true,
			workflows:      map[string]string{"deploy.yml": prodWF},
			envs: []map[string]any{ //allow:dynamic-map test fixture
				{"name": "production", "deployment_branch_policy": map[string]any{"protected_branches": false, "custom_branch_policies": true}}, //allow:dynamic-map test fixture
			},
			branchPolicies: map[string][]map[string]any{ //allow:dynamic-map test fixture
				"production": { //allow:dynamic-map test fixture
					{"id": 1, "name": "main", "type": "branch"},
					{"id": 2, "name": "dev", "type": "branch"},
				},
			},
		},
	}

	var muts []string
	secretWrites := make(map[string]string)
	var out, errBuf bytes.Buffer
	st := app.New("", true, strings.NewReader(""), &out, &errBuf)
	st.Home = home
	st.Runner = makeOwnerFakeRunner(t, "fmind", repos, &muts, secretWrites)

	err := RunBaseline(t.Context(), st, BaselineOptions{
		Owner:   "fmind",
		Workers: 2,
		Apply:   true,
		Secrets: []string{"WORKFLOW_DISPATCH_TOKEN"},
	})
	se, ok := errors.AsType[*errs.SilentExitError](err)
	if !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1) due to repo-d failure, got err=%v out=%s", err, out.String())
	}

	var rep struct {
		Total   int `json:"total"`
		Clean   int `json:"clean"`
		Drifted int `json:"drifted"`
		Errors  int `json:"errors"`
	}
	if uerr := json.Unmarshal(out.Bytes(), &rep); uerr != nil {
		t.Fatalf("unmarshal owner report: %v out=%s", uerr, out.String())
	}
	if rep.Total != 4 || rep.Clean != 3 || rep.Drifted != 0 || rep.Errors != 1 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	wantWrites := map[string]string{
		"fmind/repo-a:release:WORKFLOW_DISPATCH_TOKEN":    tokenVal,
		"fmind/repo-b:production:WORKFLOW_DISPATCH_TOKEN": tokenVal,
	}
	if diff := cmp.Diff(wantWrites, secretWrites); diff != "" {
		t.Fatalf("secretWrites mismatch (-want +got):\n%s", diff)
	}
	// repo-a creates release env + v* policy; repo-b must NEVER PUT production env; repo-c and repo-d untouched.
	wantMuts := []string{
		"POST repos/fmind/repo-a/environments/release/deployment-branch-policies",
		"PUT repos/fmind/repo-a/environments/release",
	}
	slices.Sort(muts)
	if diff := cmp.Diff(wantMuts, muts); diff != "" {
		t.Fatalf("mutations mismatch (-want +got):\n%s", diff)
	}
	if strings.Contains(out.String()+errBuf.String(), tokenVal) {
		t.Fatal("secret value leaked in output")
	}

	// Missing local secret fails fast before listing or mutating repos.
	var emptyMuts []string
	emptyWrites := make(map[string]string)
	var listCalled bool
	stMissing := app.New("", true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	stMissing.Home = t.TempDir()
	stMissing.Runner = &testkit.FakeRunner{
		WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "gh" },
		RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
			listCalled = true
			return runner.CommandResult{}, nil
		},
	}
	mErr := RunBaseline(t.Context(), stMissing, BaselineOptions{
		Owner:   "fmind",
		Workers: 2,
		Apply:   true,
		Secrets: []string{"WORKFLOW_DISPATCH_TOKEN"},
	})
	if mErr == nil || listCalled || len(emptyMuts) != 0 || len(emptyWrites) != 0 {
		t.Fatalf("missing local secret should fail before calling gh: err=%v listCalled=%v", mErr, listCalled)
	}
}

func TestBaselineSingleRepoProductionSecretCheckAndApply(t *testing.T) {
	t.Parallel()
	const tokenVal = "github_pat_synthetic_prod"
	home := t.TempDir()
	writeLocalSecret(t, home, "WORKFLOW_DISPATCH_TOKEN", tokenVal)

	repos := map[string]*fakeGHRepo{
		"www": {
			actionsEnabled: true,
			envs: []map[string]any{ //allow:dynamic-map test fixture
				{"name": "production", "deployment_branch_policy": map[string]any{"protected_branches": false, "custom_branch_policies": true}}, //allow:dynamic-map test fixture
			},
			branchPolicies: map[string][]map[string]any{ //allow:dynamic-map test fixture
				"production": {{"id": 1, "name": "main", "type": "branch"}}, //allow:dynamic-map test fixture
			},
		},
	}
	var muts []string
	secretWrites := make(map[string]string)
	var chkOut bytes.Buffer
	stChk := app.New("", true, strings.NewReader(""), &chkOut, &bytes.Buffer{})
	stChk.Home = home
	stChk.Runner = makeOwnerFakeRunner(t, "fmind", repos, &muts, secretWrites)

	chkErr := RunBaseline(t.Context(), stChk, BaselineOptions{
		Repository: "fmind/www",
		Workers:    2,
		Check:      true,
		Secrets:    []string{"production:WORKFLOW_DISPATCH_TOKEN"},
	})
	if se, ok := errors.AsType[*errs.SilentExitError](chkErr); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected drift exit 1, got err=%v out=%s", chkErr, chkOut.String())
	}
	if !strings.Contains(chkOut.String(), `"repos/fmind/www/environments/production/secrets/WORKFLOW_DISPATCH_TOKEN"`) {
		t.Fatalf("expected planned write for production secret, got %s", chkOut.String())
	}

	var appOut bytes.Buffer
	stApp := app.New("", true, strings.NewReader(""), &appOut, &bytes.Buffer{})
	stApp.Home = home
	stApp.Runner = makeOwnerFakeRunner(t, "fmind", repos, &muts, secretWrites)
	if err := RunBaseline(t.Context(), stApp, BaselineOptions{
		Repository: "fmind/www",
		Workers:    2,
		Apply:      true,
		Secrets:    []string{"production:WORKFLOW_DISPATCH_TOKEN"},
	}); err != nil {
		t.Fatalf("apply production secret failed: err=%v out=%s", err, appOut.String())
	}
	if len(muts) != 0 {
		t.Fatalf("expected zero REST mutations when syncing production secret, got %v", muts)
	}
	wantWrites := map[string]string{"fmind/www:production:WORKFLOW_DISPATCH_TOKEN": tokenVal}
	if diff := cmp.Diff(wantWrites, secretWrites); diff != "" {
		t.Fatalf("secretWrites mismatch (-want +got):\n%s", diff)
	}
	if !strings.Contains(appOut.String(), `"production:WORKFLOW_DISPATCH_TOKEN"`) {
		t.Fatalf("expected secrets_synced to include production prefix, got %s", appOut.String())
	}
}
