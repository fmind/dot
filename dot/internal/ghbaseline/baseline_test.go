package ghbaseline_test

import (
	"bytes"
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
}
