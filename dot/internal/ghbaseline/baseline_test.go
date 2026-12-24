package ghbaseline_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	dotcli "github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/ghbaseline"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func TestBaselineValidationAndCheckRun(t *testing.T) {
	t.Parallel()
	var out, errBuf bytes.Buffer
	st := dotcli.New("", true, strings.NewReader(""), &out, &errBuf)
	for _, bad := range []ghbaseline.Options{
		{Check: true, Apply: true, Repository: "owner/repo"},
		{},
		{Repository: "owner/repo", Owner: "owner"},
		{Repository: "../bad"},
		{Owner: "../bad"},
		{Owner: "owner", Workers: 0},
		{Owner: "owner", Workers: 17},
		{Repository: "owner/repo", Disable: []string{"bogus"}},
	} {
		if err := ghbaseline.Run(t.Context(), st, bad); err == nil {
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
	err := ghbaseline.Run(t.Context(), st, ghbaseline.Options{Repository: "o/r", Workers: 8, Check: true})
	se, ok := errors.AsType[*errs.SilentExitError](err)
	if !ok || se.ExitCode() != 1 || !strings.Contains(out.String(), "allow_merge_commit") {
		t.Fatalf("unexpected check run: err=%v out=%s", err, out.String())
	}

	// Timeout errors must preserve *errs.TimeoutError for JSON error_code="timeout".
	stTimeout := dotcli.New("", true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	stTimeout.Runner = &testkit.FakeRunner{
		RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{}, &errs.TimeoutError{Command: "gh"}
		},
	}
	if err := ghbaseline.Run(t.Context(), stTimeout, ghbaseline.Options{Repository: "o/r", Workers: 8, Check: true}); err == nil {
		t.Fatal("expected timeout error")
	} else if _, ok := errors.AsType[*errs.TimeoutError](err); !ok {
		t.Fatalf("expected *errs.TimeoutError preserved, got %T: %v", err, err)
	}

	// Canceled context in --owner mode aborts cleanly instead of emitting corrupted JSON.
	canceledCtx, cancel := context.WithCancel(t.Context())
	var cancelOut bytes.Buffer
	stCancel := dotcli.New("", true, strings.NewReader(""), &cancelOut, &bytes.Buffer{})
	stCancel.Runner = &testkit.FakeRunner{
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[1] == "repo" {
				return runner.CommandResult{Stdout: `[{"nameWithOwner":"o/r1"},{"nameWithOwner":"o/r2"}]`}, nil
			}
			cancel()
			return runner.CommandResult{}, context.Canceled
		},
	}
	if err := ghbaseline.Run(canceledCtx, stCancel, ghbaseline.Options{Owner: "o", Workers: 2, Check: true}); !errors.Is(err, context.Canceled) || cancelOut.Len() != 0 {
		t.Fatalf("canceled owner run = (err=%v, out=%q), want context.Canceled and empty stdout", err, cancelOut.String())
	}

	// Large deployment branch policy IDs format as plain decimal integers (never scientific notation).
	var polOut bytes.Buffer
	stPol := dotcli.New("", true, strings.NewReader(""), &polOut, &bytes.Buffer{})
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
	err = ghbaseline.Run(t.Context(), stPol, ghbaseline.Options{Repository: "o/r", Workers: 8, Check: true})
	combined := polOut.String()
	if err != nil {
		combined += "\n" + err.Error()
	}
	if !strings.Contains(combined, "id 123456789") || strings.Contains(combined, "e+") {
		t.Fatalf("expected decimal policy id 123456789, got err=%v out=%s", err, polOut.String())
	}
}
