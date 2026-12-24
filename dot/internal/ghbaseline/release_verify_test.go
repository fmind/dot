package ghbaseline_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	dotcli "github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/ghbaseline"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func TestRunVerifyReleaseUsageAndErrorClassification(t *testing.T) {
	t.Parallel()
	st := &dotcli.State{Home: t.TempDir(), Runner: &testkit.FakeRunner{Bins: map[string]string{"gh": "/usr/bin/gh"}}, Stdin: strings.NewReader(""), Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}}
	cases := []ghbaseline.ReleaseVerifyOptions{
		{Repository: "bad", Tag: "v1.0.0"},
		{Repository: "fmind/dot", Tag: ""},
		{Repository: "fmind/dot", Tag: "-bad"},
		{Repository: "fmind/dot", Tag: "v1.0.0?foo=1"},
		{Repository: "fmind/dot", Tag: "v1.0.0#frag"},
		{Repository: "fmind/dot", Tag: "v1.0.0%2fbad"},
		{Repository: "fmind/dot", Tag: "v1..2"},
		{Repository: "fmind/dot", Tag: "v1.0.0", SHA: "short"},
	}
	for _, tc := range cases {
		if _, ok := errors.AsType[*errs.UsageError](ghbaseline.RunVerifyRelease(t.Context(), st, tc)); !ok {
			t.Fatalf("expected UsageError for %+v", tc)
		}
	}

	// Non-404 API error must NOT be misclassified as not_found.
	r500 := &testkit.FakeRunner{
		Bins: map[string]string{"gh": "/usr/bin/gh"},
		RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{ReturnCode: 1, Stderr: "gh: HTTP 500 Internal Server Error"}, nil
		},
	}
	st500 := &dotcli.State{Home: t.TempDir(), Runner: r500, Stdin: strings.NewReader(""), Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}}
	err := ghbaseline.RunVerifyRelease(t.Context(), st500, ghbaseline.ReleaseVerifyOptions{Repository: "fmind/dot", Tag: "v1.2.3"})
	if err == nil {
		t.Fatal("expected error for HTTP 500")
	}
	if ce, ok := errors.AsType[*errs.CodedError](err); ok && ce.Code == "not_found" {
		t.Fatalf("HTTP 500 misclassified as not_found: %v", err)
	}
	if !strings.Contains(err.Error(), "HTTP 500") {
		t.Fatalf("expected diagnostic line in error, got %v", err)
	}

	// 404 returns not_found.
	r404 := &testkit.FakeRunner{
		Bins: map[string]string{"gh": "/usr/bin/gh"},
		RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{ReturnCode: 1, Stderr: "gh: Not Found (HTTP 404)"}, nil
		},
	}
	st404 := &dotcli.State{Home: t.TempDir(), Runner: r404, Stdin: strings.NewReader(""), Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}}
	err404 := ghbaseline.RunVerifyRelease(t.Context(), st404, ghbaseline.ReleaseVerifyOptions{Repository: "fmind/dot", Tag: "v1.2.3"})
	if ce, ok := errors.AsType[*errs.CodedError](err404); !ok || ce.Code != "not_found" {
		t.Fatalf("expected not_found CodedError, got %T: %v", err404, err404)
	}
}

func TestRunVerifyReleaseAnnotatedTagAndAssets(t *testing.T) {
	t.Parallel()
	const (
		tagObj = "1111111111111111111111111111111111111111"
		commit = "2222222222222222222222222222222222222222"
	)
	assetBytes := []byte("hello-binary\n")
	sum := sha256.Sum256(assetBytes)
	checksumLine := hex.EncodeToString(sum[:]) + "  app.tar.gz\n"
	var sawAttest []string

	r := &testkit.FakeRunner{
		Bins: map[string]string{"gh": "/usr/bin/gh"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			joined := strings.Join(args, " ")
			switch {
			case strings.Contains(joined, "git/ref/tags/v1.2.3"):
				return runner.CommandResult{Stdout: `{"object":{"type":"tag","sha":"` + tagObj + `"}}`}, nil
			case strings.Contains(joined, "git/tags/"+tagObj):
				return runner.CommandResult{Stdout: `{"object":{"type":"commit","sha":"` + commit + `"}}`}, nil
			case strings.HasPrefix(joined, "gh release view"):
				return runner.CommandResult{Stdout: `{"tagName":"v1.2.3","name":"v1.2.3","isDraft":false,"isPrerelease":false,"isImmutable":true,"url":"https://github.com/fmind/dot/releases/tag/v1.2.3","assets":[{"name":"app.tar.gz"},{"name":"checksums.txt"}]}`}, nil
			case strings.Contains(joined, "actions/runs?head_sha="+commit):
				return runner.CommandResult{Stdout: `{"workflow_runs":[` +
					`{"id":10,"name":"CD","path":".github/workflows/cd.yml","run_attempt":2,"status":"completed","conclusion":"failure","event":"push","html_url":"https://example.test/10"},` +
					`{"id":20,"name":"CD","path":".github/workflows/cd.yml","run_attempt":1,"status":"completed","conclusion":"success","event":"push","html_url":"https://example.test/20"}` +
					`]}`}, nil
			case strings.HasPrefix(joined, "gh release download"):
				dir := args[len(args)-1]
				if err := os.WriteFile(filepath.Join(dir, "app.tar.gz"), assetBytes, 0o600); err != nil {
					return runner.CommandResult{ReturnCode: 1}, err
				}
				if err := os.WriteFile(filepath.Join(dir, "checksums.txt"), []byte(checksumLine), 0o600); err != nil {
					return runner.CommandResult{ReturnCode: 1}, err
				}
				return runner.CommandResult{}, nil
			case strings.HasPrefix(joined, "gh release verify"), strings.HasPrefix(joined, "gh release verify-asset"):
				return runner.CommandResult{}, nil
			case strings.HasPrefix(joined, "gh attestation verify"):
				sawAttest = slices.Clone(args)
				return runner.CommandResult{}, nil
			default:
				return runner.CommandResult{ReturnCode: 1, Stderr: "unexpected: " + joined}, nil
			}
		},
	}

	var out bytes.Buffer
	st := &dotcli.State{Home: t.TempDir(), Runner: r, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}}
	if err := ghbaseline.RunVerifyRelease(t.Context(), st, ghbaseline.ReleaseVerifyOptions{
		Repository: "fmind/dot",
		Tag:        "v1.2.3",
		SHA:        commit,
		AsJSON:     true,
	}); err != nil {
		t.Fatalf("verify-release failed: %v", err)
	}
	var rep ghbaseline.ReleaseReport
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("unmarshal release report: %v (%s)", err, out.String())
	}
	if !rep.Passed || rep.TagObjectSHA != tagObj || rep.CommitSHA != commit || rep.ProofRung != "release-published" || len(rep.Assets) != 1 || !rep.Assets[0].Verified {
		t.Fatalf("unexpected release report: %+v", rep)
	}
	if !slices.Contains(sawAttest, "--signer-workflow") || !slices.Contains(sawAttest, "fmind/dot/.github/workflows/cd.yml") || !slices.Contains(sawAttest, "--source-digest") || !slices.Contains(sawAttest, commit) {
		t.Fatalf("missing attestation flags: %v", sawAttest)
	}

	// --skip-assets caps proof_rung at exact-head-CI when assets exist.
	out.Reset()
	if err := ghbaseline.RunVerifyRelease(t.Context(), st, ghbaseline.ReleaseVerifyOptions{
		Repository: "fmind/dot",
		Tag:        "v1.2.3",
		SkipAssets: true,
		AsJSON:     true,
	}); err != nil {
		t.Fatalf("verify-release --skip-assets failed: %v", err)
	}
	var skipRep ghbaseline.ReleaseReport
	if err := json.Unmarshal(out.Bytes(), &skipRep); err != nil {
		t.Fatal(err)
	}
	if skipRep.ProofRung != "exact-head-CI" {
		t.Fatalf("skip-assets proof_rung = %q, want exact-head-CI", skipRep.ProofRung)
	}

	// Text mode + --skip-assets + SHA mismatch fails with SilentExitError(1).
	out.Reset()
	err := ghbaseline.RunVerifyRelease(t.Context(), st, ghbaseline.ReleaseVerifyOptions{
		Repository: "fmind/dot",
		Tag:        "v1.2.3",
		SHA:        "3333333333333333333333333333333333333333",
		SkipAssets: true,
	})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 || !strings.Contains(out.String(), "FAIL") {
		t.Fatalf("sha mismatch = (err=%v, out=%q)", err, out.String())
	}
}

func TestRunVerifyReleaseSignerWorkflowNewerRunAndCancel(t *testing.T) {
	t.Parallel()
	const commit = "4444444444444444444444444444444444444444"

	// Older run with higher attempt succeeds, newer run ID fails -> must fail.
	rNewerFail := &testkit.FakeRunner{
		Bins: map[string]string{"gh": "/usr/bin/gh"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			joined := strings.Join(args, " ")
			switch {
			case strings.Contains(joined, "git/ref/tags/v2.0.0"):
				return runner.CommandResult{Stdout: `{"object":{"type":"commit","sha":"` + commit + `"}}`}, nil
			case strings.HasPrefix(joined, "gh release view"):
				return runner.CommandResult{Stdout: `{"tagName":"v2.0.0","isDraft":false,"isImmutable":true,"assets":[]}`}, nil
			case strings.Contains(joined, "actions/runs?head_sha="+commit):
				return runner.CommandResult{Stdout: `{"workflow_runs":[` +
					`{"id":1,"name":"CD","path":".github/workflows/cd.yml","run_attempt":5,"status":"completed","conclusion":"success","event":"push","html_url":"https://example.test/1"},` +
					`{"id":2,"name":"CD","path":".github/workflows/cd.yml","run_attempt":1,"status":"completed","conclusion":"failure","event":"push","html_url":"https://example.test/2"}` +
					`]}`}, nil
			default:
				return runner.CommandResult{ReturnCode: 1}, nil
			}
		},
	}
	var out bytes.Buffer
	st := &dotcli.State{Home: t.TempDir(), Runner: rNewerFail, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}}
	err := ghbaseline.RunVerifyRelease(t.Context(), st, ghbaseline.ReleaseVerifyOptions{Repository: "fmind/dot", Tag: "v2.0.0", AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1) on newer failing run, got %v", err)
	}

	// Missing expected signer workflow fails even if another workflow passed.
	rWrongWF := &testkit.FakeRunner{
		Bins: map[string]string{"gh": "/usr/bin/gh"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			joined := strings.Join(args, " ")
			switch {
			case strings.Contains(joined, "git/ref/tags/v2.0.0"):
				return runner.CommandResult{Stdout: `{"object":{"type":"commit","sha":"` + commit + `"}}`}, nil
			case strings.HasPrefix(joined, "gh release view"):
				return runner.CommandResult{Stdout: `{"tagName":"v2.0.0","isDraft":false,"isImmutable":true,"assets":[]}`}, nil
			case strings.Contains(joined, "actions/runs?head_sha="+commit):
				return runner.CommandResult{Stdout: `{"workflow_runs":[{"id":1,"name":"CI","path":".github/workflows/ci.yml","run_attempt":1,"status":"completed","conclusion":"success","event":"push"}]}`}, nil
			default:
				return runner.CommandResult{ReturnCode: 1}, nil
			}
		},
	}
	out.Reset()
	stWrong := &dotcli.State{Home: t.TempDir(), Runner: rWrongWF, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}}
	err = ghbaseline.RunVerifyRelease(t.Context(), stWrong, ghbaseline.ReleaseVerifyOptions{Repository: "fmind/dot", Tag: "v2.0.0", AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 || !strings.Contains(out.String(), "signer-workflow") {
		t.Fatalf("expected signer-workflow failure, got err=%v out=%s", err, out.String())
	}

	// Context cancellation during asset download propagates context.Canceled.
	ctx, cancel := context.WithCancel(t.Context())
	rCancel := &testkit.FakeRunner{
		Bins: map[string]string{"gh": "/usr/bin/gh"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			joined := strings.Join(args, " ")
			switch {
			case strings.Contains(joined, "git/ref/tags/v2.0.0"):
				return runner.CommandResult{Stdout: `{"object":{"type":"commit","sha":"` + commit + `"}}`}, nil
			case strings.HasPrefix(joined, "gh release view"):
				return runner.CommandResult{Stdout: `{"tagName":"v2.0.0","isDraft":false,"isImmutable":true,"assets":[{"name":"app.tar.gz"}]}`}, nil
			case strings.Contains(joined, "actions/runs?head_sha="+commit):
				return runner.CommandResult{Stdout: `{"workflow_runs":[{"id":1,"name":"CD","path":".github/workflows/cd.yml","run_attempt":1,"status":"completed","conclusion":"success","event":"push"}]}`}, nil
			case strings.HasPrefix(joined, "gh release download"):
				cancel()
				return runner.CommandResult{}, context.Canceled
			default:
				return runner.CommandResult{ReturnCode: 1}, nil
			}
		},
	}
	stCancel := &dotcli.State{Home: t.TempDir(), Runner: rCancel, Stdin: strings.NewReader(""), Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}}
	if err := ghbaseline.RunVerifyRelease(ctx, stCancel, ghbaseline.ReleaseVerifyOptions{Repository: "fmind/dot", Tag: "v2.0.0"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestRunVerifyReleaseChecksumsRequiredAndPaginationChecked(t *testing.T) {
	t.Parallel()
	const commit = "5555555555555555555555555555555555555555"

	// Missing checksums.txt on a release with assets must fail closed.
	rNoChk := &testkit.FakeRunner{
		Bins: map[string]string{"gh": "/usr/bin/gh"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			joined := strings.Join(args, " ")
			switch {
			case strings.Contains(joined, "git/ref/tags/v3.0.0"):
				return runner.CommandResult{Stdout: `{"object":{"type":"commit","sha":"` + commit + `"}}`}, nil
			case strings.HasPrefix(joined, "gh release view"):
				return runner.CommandResult{Stdout: `{"tagName":"v3.0.0","isDraft":false,"isImmutable":true,"assets":[{"name":"app.tar.gz","size":12}]}`}, nil
			case strings.Contains(joined, "actions/runs?head_sha="+commit):
				return runner.CommandResult{Stdout: `[{"total_count":1,"workflow_runs":[{"id":1,"name":"CD","path":".github/workflows/cd.yml","run_attempt":1,"status":"completed","conclusion":"success","event":"push"}]}]`}, nil
			case strings.HasPrefix(joined, "gh release download"):
				dir := args[len(args)-1]
				return runner.CommandResult{}, os.WriteFile(filepath.Join(dir, "app.tar.gz"), []byte("hello-binary"), 0o600)
			case strings.HasPrefix(joined, "gh release verify"):
				return runner.CommandResult{}, nil
			default:
				return runner.CommandResult{ReturnCode: 1, Stderr: "unexpected: " + joined}, nil
			}
		},
	}
	var out bytes.Buffer
	st := &dotcli.State{Home: t.TempDir(), Runner: rNoChk, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{}}
	err := ghbaseline.RunVerifyRelease(t.Context(), st, ghbaseline.ReleaseVerifyOptions{Repository: "fmind/dot", Tag: "v3.0.0", AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 || !strings.Contains(out.String(), "missing checksums.txt") {
		t.Fatalf("expected missing checksums.txt failure, got err=%v out=%s", err, out.String())
	}

	// Incomplete paginated actions/runs must fail closed.
	rTrunc := &testkit.FakeRunner{
		Bins: map[string]string{"gh": "/usr/bin/gh"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			joined := strings.Join(args, " ")
			switch {
			case strings.Contains(joined, "git/ref/tags/v3.0.0"):
				return runner.CommandResult{Stdout: `{"object":{"type":"commit","sha":"` + commit + `"}}`}, nil
			case strings.HasPrefix(joined, "gh release view"):
				return runner.CommandResult{Stdout: `{"tagName":"v3.0.0","isDraft":false,"isImmutable":true,"assets":[]}`}, nil
			case strings.Contains(joined, "actions/runs?head_sha="+commit):
				return runner.CommandResult{Stdout: `[{"total_count":2,"workflow_runs":[{"id":1,"name":"CD","path":".github/workflows/cd.yml","run_attempt":1,"status":"completed","conclusion":"success","event":"push"}]}]`}, nil
			default:
				return runner.CommandResult{ReturnCode: 1}, nil
			}
		},
	}
	stTrunc := &dotcli.State{Home: t.TempDir(), Runner: rTrunc, Stdin: strings.NewReader(""), Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}}
	if err := ghbaseline.RunVerifyRelease(t.Context(), stTrunc, ghbaseline.ReleaseVerifyOptions{Repository: "fmind/dot", Tag: "v3.0.0"}); err == nil || !strings.Contains(err.Error(), "incomplete actions/runs") {
		t.Fatalf("expected incomplete pagination error, got %v", err)
	}
}
