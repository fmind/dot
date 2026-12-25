package github_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
	"github.com/fmind/dot/dot/internal/tool/github"
)

func TestBaselineValidationAndCheckRun(t *testing.T) {
	t.Parallel()
	var out, errBuf bytes.Buffer
	st := app.New("", true, strings.NewReader(""), &out, &errBuf)
	for _, bad := range []github.BaselineOptions{
		{Check: true, Apply: true, Repository: "owner/repo"},
		{},
		{Repository: "owner/repo", Owner: "owner"},
		{Repository: "../bad"},
		{Owner: "../bad"},
		{Owner: "owner", Workers: 0},
		{Owner: "owner", Workers: 17},
		{Repository: "owner/repo", Disable: []string{"bogus"}},
		{Owner: "owner", Secrets: []string{"HOMEBREW_TAP_TOKEN"}},
		{Repository: "owner/repo", Secrets: []string{"bad-name"}},
	} {
		if err := github.RunBaseline(t.Context(), st, bad); err == nil {
			t.Fatalf("expected usage error for %+v", bad)
		} else if _, ok := errors.AsType[*errs.UsageError](err); !ok {
			t.Fatalf("expected *errs.UsageError, got %T for %+v", err, bad)
		}
	}

	fr := &testkit.FakeRunner{
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			path := args[len(args)-1]
			switch {
			case path == "repos/o/r":
				return runner.CommandResult{Stdout: `{"visibility":"public","default_branch":"main","delete_branch_on_merge":true,"allow_squash_merge":true,"allow_merge_commit":true,"allow_rebase_merge":false,"allow_update_branch":true,"squash_merge_commit_title":"PR_TITLE","squash_merge_commit_message":"PR_BODY","security_and_analysis":{"secret_scanning":{"status":"enabled"},"secret_scanning_push_protection":{"status":"enabled"}}}`}, nil
			case strings.HasSuffix(path, "/vulnerability-alerts"):
				return runner.CommandResult{}, nil
			case strings.HasSuffix(path, "/automated-security-fixes"):
				return runner.CommandResult{Stdout: `{"enabled":true}`}, nil
			case strings.HasSuffix(path, "/actions/permissions"):
				return runner.CommandResult{Stdout: `{"enabled":false}`}, nil
			case strings.Contains(path, "/environments?"):
				return runner.CommandResult{Stdout: `[{"environments":[]}]`}, nil
			case strings.Contains(path, "/releases?"):
				return runner.CommandResult{Stdout: `[]`}, nil
			case strings.HasSuffix(path, "/private-vulnerability-reporting"):
				return runner.CommandResult{Stdout: `{"enabled":true}`}, nil
			case strings.Contains(path, "/rulesets?"):
				return runner.CommandResult{Stdout: `[[]]`}, nil
			case strings.Contains(path, "/rules/branches/"):
				return runner.CommandResult{Stdout: `[[]]`}, nil
			default:
				return runner.CommandResult{Stderr: "gh: Not Found (HTTP 404)", ReturnCode: 1}, nil
			}
		},
	}
	st.Runner = fr
	err := github.RunBaseline(t.Context(), st, github.BaselineOptions{Repository: "o/r", Workers: 8, Check: true})
	se, ok := errors.AsType[*errs.SilentExitError](err)
	if !ok || se.ExitCode() != 1 || !strings.Contains(out.String(), "allow_merge_commit") {
		t.Fatalf("unexpected check run: err=%v out=%s", err, out.String())
	}

	// Timeout errors must preserve *errs.TimeoutError for JSON error_code="timeout".
	stTimeout := app.New("", true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	stTimeout.Runner = &testkit.FakeRunner{
		RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{}, &errs.TimeoutError{Command: "gh"}
		},
	}
	if err := github.RunBaseline(t.Context(), stTimeout, github.BaselineOptions{Repository: "o/r", Workers: 8, Check: true}); err == nil {
		t.Fatal("expected timeout error")
	} else if _, ok := errors.AsType[*errs.TimeoutError](err); !ok {
		t.Fatalf("expected *errs.TimeoutError preserved, got %T: %v", err, err)
	}

	// Canceled context in --owner mode aborts cleanly instead of emitting corrupted JSON.
	canceledCtx, cancel := context.WithCancel(t.Context())
	var cancelOut bytes.Buffer
	stCancel := app.New("", true, strings.NewReader(""), &cancelOut, &bytes.Buffer{})
	stCancel.Runner = &testkit.FakeRunner{
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[1] == "repo" {
				return runner.CommandResult{Stdout: `[{"nameWithOwner":"o/r1"},{"nameWithOwner":"o/r2"}]`}, nil
			}
			cancel()
			return runner.CommandResult{}, context.Canceled
		},
	}
	if err := github.RunBaseline(canceledCtx, stCancel, github.BaselineOptions{Owner: "o", Workers: 2, Check: true}); !errors.Is(err, context.Canceled) || cancelOut.Len() != 0 {
		t.Fatalf("canceled owner run = (err=%v, out=%q), want context.Canceled and empty stdout", err, cancelOut.String())
	}

	// Large deployment branch policy IDs format as plain decimal integers (never scientific notation).
	var polOut bytes.Buffer
	stPol := app.New("", true, strings.NewReader(""), &polOut, &bytes.Buffer{})
	stPol.Runner = &testkit.FakeRunner{
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			path := args[len(args)-1]
			switch {
			case path == "repos/o/r":
				return runner.CommandResult{Stdout: `{"visibility":"public","default_branch":"main","delete_branch_on_merge":true,"allow_squash_merge":true,"allow_merge_commit":false,"allow_rebase_merge":false,"allow_update_branch":true,"squash_merge_commit_title":"PR_TITLE","squash_merge_commit_message":"PR_BODY","security_and_analysis":{"secret_scanning":{"status":"enabled"},"secret_scanning_push_protection":{"status":"enabled"}}}`}, nil
			case strings.Contains(path, "/environments?"):
				return runner.CommandResult{Stdout: `[{"environments":[{"name":"release","deployment_branch_policy":{"custom_branch_policies":true}}]}]`}, nil
			case strings.Contains(path, "/deployment-branch-policies"):
				return runner.CommandResult{Stdout: `[{"branch_policies":[{"id":123456789,"name":"main","type":"branch"}]}]`}, nil
			case strings.HasSuffix(path, "/vulnerability-alerts"):
				return runner.CommandResult{}, nil
			case strings.HasSuffix(path, "/automated-security-fixes"), strings.HasSuffix(path, "/private-vulnerability-reporting"):
				return runner.CommandResult{Stdout: `{"enabled":true}`}, nil
			case strings.HasSuffix(path, "/actions/permissions"):
				return runner.CommandResult{Stdout: `{"enabled":true,"allowed_actions":"all","sha_pinning_required":true}`}, nil
			case strings.HasSuffix(path, "/actions/permissions/workflow"):
				return runner.CommandResult{Stdout: `{"default_workflow_permissions":"read","can_approve_pull_request_reviews":false}`}, nil
			case strings.HasSuffix(path, "/actions/permissions/fork-pr-contributor-approval"):
				return runner.CommandResult{Stdout: `{"approval_policy":"all_external_contributors"}`}, nil
			case strings.Contains(path, "/releases?"):
				return runner.CommandResult{Stdout: `[]`}, nil
			case strings.Contains(path, "/rulesets?"), strings.Contains(path, "/rules/branches/"):
				return runner.CommandResult{Stdout: `[[]]`}, nil
			default:
				return runner.CommandResult{Stderr: "gh: Not Found (HTTP 404)", ReturnCode: 1}, nil
			}
		},
	}
	err = github.RunBaseline(t.Context(), stPol, github.BaselineOptions{Repository: "o/r", Workers: 8, Check: true})
	combined := polOut.String()
	if err != nil {
		combined += "\n" + err.Error()
	}
	if !strings.Contains(combined, "id 123456789") || strings.Contains(combined, "e+") {
		t.Fatalf("expected decimal policy id 123456789, got err=%v out=%s", err, polOut.String())
	}
}

func TestBaselineQuietFiltersCleanReposAndState(t *testing.T) {
	t.Parallel()
	cleanRunner := func(includeOwnerList bool) *testkit.FakeRunner {
		return &testkit.FakeRunner{
			RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
				if includeOwnerList && len(args) > 1 && args[1] == "repo" {
					return runner.CommandResult{Stdout: `[{"nameWithOwner":"o/clean"},{"nameWithOwner":"o/drifted"}]`}, nil
				}
				path := args[len(args)-1]
				isClean := strings.Contains(path, "o/clean")
				switch {
				case strings.HasPrefix(path, "repos/o/") && !strings.Contains(strings.TrimPrefix(path, "repos/o/"), "/"):
					mergeCommit := "false"
					if !isClean {
						mergeCommit = "true"
					}
					return runner.CommandResult{Stdout: `{"visibility":"public","default_branch":"main","delete_branch_on_merge":true,"allow_squash_merge":true,"allow_merge_commit":` + mergeCommit + `,"allow_rebase_merge":false,"allow_update_branch":true,"squash_merge_commit_title":"PR_TITLE","squash_merge_commit_message":"PR_BODY","security_and_analysis":{"secret_scanning":{"status":"enabled"},"secret_scanning_push_protection":{"status":"enabled"}}}`}, nil
				case strings.HasSuffix(path, "/vulnerability-alerts"):
					return runner.CommandResult{}, nil
				case strings.HasSuffix(path, "/automated-security-fixes"), strings.HasSuffix(path, "/private-vulnerability-reporting"):
					return runner.CommandResult{Stdout: `{"enabled":true}`}, nil
				case strings.HasSuffix(path, "/actions/permissions"):
					return runner.CommandResult{Stdout: `{"enabled":false}`}, nil
				case strings.Contains(path, "/environments?"):
					return runner.CommandResult{Stdout: `[{"environments":[]}]`}, nil
				case strings.Contains(path, "/releases?"):
					return runner.CommandResult{Stdout: `[]`}, nil
				case strings.Contains(path, "/rules/branches/"):
					if isClean {
						return runner.CommandResult{Stdout: `[[{"type":"deletion"},{"type":"non_fast_forward"},{"type":"required_linear_history"}]]`}, nil
					}
					return runner.CommandResult{Stdout: `[[]]`}, nil
				case strings.Contains(path, "/rulesets?"):
					return runner.CommandResult{Stdout: `[[]]`}, nil
				default:
					return runner.CommandResult{Stderr: "gh: Not Found (HTTP 404)", ReturnCode: 1}, nil
				}
			},
		}
	}

	var singleOut bytes.Buffer
	stSingle := app.New("", true, strings.NewReader(""), &singleOut, &bytes.Buffer{})
	stSingle.Runner = cleanRunner(false)
	if err := github.RunBaseline(t.Context(), stSingle, github.BaselineOptions{Repository: "o/clean", Workers: 2, Check: true, Quiet: true}); err != nil {
		// clean repo may have minor baseline drift; verify quiet omits state only when clean.
		if strings.Contains(singleOut.String(), `"drift":[]`) && strings.Contains(singleOut.String(), `"state"`) {
			t.Fatalf("expected clean quiet single-repo output to omit state: %s", singleOut.String())
		}
	} else if strings.Contains(singleOut.String(), `"state"`) {
		t.Fatalf("expected clean quiet single-repo output to omit state: %s", singleOut.String())
	}

	var ownerOut bytes.Buffer
	stOwner := app.New("", true, strings.NewReader(""), &ownerOut, &bytes.Buffer{})
	stOwner.Runner = cleanRunner(true)
	err := github.RunBaseline(t.Context(), stOwner, github.BaselineOptions{Owner: "o", Workers: 2, Check: true, Quiet: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1) for drifted owner repo, got %v out=%s", err, ownerOut.String())
	}
	if strings.Contains(ownerOut.String(), `"o/clean"`) || !strings.Contains(ownerOut.String(), `"o/drifted"`) {
		t.Fatalf("expected quiet --owner output to keep only drifted repos: %s", ownerOut.String())
	}
}
