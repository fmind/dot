package auth_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/auth"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/policy"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func isUsage(err error) bool {
	_, ok := errors.AsType[*errs.UsageError](err)
	return ok
}

func readyGitHubJSON(tokenSource string) string {
	return `{"hosts":{"github.com":[{"active":true,"state":"success","scopes":"` + strings.Join(policy.GitHubScopes, ", ") + `","tokenSource":"` + tokenSource + `"}]}}`
}

func readyWorkspaceJSON(extra ...string) string {
	scopes := slices.Concat(policy.WorkspaceScopes, extra)
	b, err := json.Marshal(map[string]any{"auth_method": "oauth", "token_valid": true, "scopes": scopes})
	if err != nil {
		panic(err)
	}
	return string(b)
}

func TestDryRunTextContracts(t *testing.T) {
	t.Parallel()
	home := t.TempDir()

	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	s.Env = []string{"HOME=" + home, "SSH_TTY=1"}
	s.Runner = &testkit.FakeRunner{}

	if err := auth.Run(t.Context(), s, auth.Options{Provider: "workspace", DryRun: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "$ gws auth login ") {
		t.Fatalf("unexpected workspace dry-run text:\n%s", out.String())
	}

	out.Reset()
	if err := auth.Run(t.Context(), s, auth.Options{Provider: "github", DryRun: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "$ gh auth login ") {
		t.Fatalf("unexpected dry-run text:\n%s", out.String())
	}

	out.Reset()
	if err := auth.Run(t.Context(), s, auth.Options{Provider: "gcp", DryRun: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "--no-launch-browser") {
		t.Fatalf("expected headless SSH flag in GCP dry-run:\n%s", out.String())
	}

	out.Reset()
	if err := auth.Run(t.Context(), s, auth.Options{Provider: "github", DryRun: true, Quiet: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "gh auth login ") {
		t.Fatalf("expected quiet dry-run text without '$ ' prompt:\n%s", out.String())
	}

	out.Reset()
	if err := auth.Run(t.Context(), s, auth.Options{Provider: "github", DryRun: true, Quiet: true, AsJSON: true}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), `"scopes"`) || strings.Contains(out.String(), `"remove_scopes"`) {
		t.Fatalf("expected quiet dry-run JSON to omit scopes:\n%s", out.String())
	}
}

func TestCheckTextQuietAndFlagConflicts(t *testing.T) {
	t.Parallel()
	home := t.TempDir()

	ghPayload := readyGitHubJSON("keyring")
	wsPayload := `{"auth_method":"none","token_valid":false}`

	var out, errBuf bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &errBuf)
	s.Home = home
	s.Env = []string{"HOME=" + home}
	s.Runner = &testkit.FakeRunner{RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
		switch args[0] {
		case "gh":
			return runner.CommandResult{Stdout: ghPayload}, nil
		case "gws":
			return runner.CommandResult{Stdout: wsPayload}, nil
		case "gcloud":
			return runner.CommandResult{Stdout: "ya29.tok"}, nil
		default:
			return runner.CommandResult{}, nil
		}
	}}

	err := auth.Run(t.Context(), s, auth.Options{Check: true, Quiet: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
	if !strings.Contains(out.String(), "workspace: login needed") || strings.Contains(out.String(), "github: ready") {
		t.Fatalf("unexpected quiet check text: %q", out.String())
	}

	// Text check output shows ready, login needed, and unknown states.
	out.Reset()
	errBuf.Reset()
	s.Runner = &testkit.FakeRunner{RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
		switch args[0] {
		case "gh":
			return runner.CommandResult{Stdout: ghPayload}, nil
		case "gws":
			return runner.CommandResult{Stdout: wsPayload}, nil
		default:
			return runner.CommandResult{ReturnCode: 1, Stderr: "boom"}, nil
		}
	}}
	if err := auth.Run(t.Context(), s, auth.Options{Check: true}); err == nil {
		t.Fatal("expected check failure")
	}
	for _, want := range []string{"github: ready", "workspace: login needed", "gcp: unknown"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in check text:\n%s", want, out.String())
		}
	}
	if !strings.Contains(errBuf.String(), "dot login") {
		t.Fatalf("expected remedy hint on stderr, got %q", errBuf.String())
	}

	if err := auth.Run(t.Context(), s, auth.Options{Check: true, Force: true}); !isUsage(err) {
		t.Fatalf("expected usage error for --check --force, got %v", err)
	}
	if err := auth.Run(t.Context(), s, auth.Options{Check: true, Grants: []string{"x"}}); !isUsage(err) {
		t.Fatalf("expected usage error for --check --grant, got %v", err)
	}
	if err := auth.Run(t.Context(), s, auth.Options{Provider: "gcp", Grants: []string{"x"}}); !isUsage(err) {
		t.Fatalf("expected usage error for gcp --grant, got %v", err)
	}
	if err := auth.Run(t.Context(), s, auth.Options{AsJSON: true}); !isUsage(err) {
		t.Fatalf("expected usage error for interactive --json, got %v", err)
	}

	// JSON check (failing, quiet, passing) and dry-run contracts.
	out.Reset()
	errBuf.Reset()
	err = auth.Run(t.Context(), s, auth.Options{Check: true, AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 || errBuf.Len() != 0 {
		t.Fatalf("check --json fail = (err=%v, stderr=%q), want SilentExitError(1)/empty stderr", err, errBuf.String())
	}
	var chkDoc struct {
		Mode      string `json:"mode"`
		Passed    bool   `json:"passed"`
		Providers []struct {
			Provider string `json:"provider"`
			Status   string `json:"status"`
			Error    string `json:"error"`
		} `json:"providers"`
	}
	if uerr := json.Unmarshal(out.Bytes(), &chkDoc); uerr != nil {
		t.Fatalf("decode login check json: %v\n%s", uerr, out.String())
	}
	if chkDoc.Mode != "check" || chkDoc.Passed || len(chkDoc.Providers) != 3 {
		t.Fatalf("unexpected login check json: %+v", chkDoc)
	}

	out.Reset()
	errBuf.Reset()
	err = auth.Run(t.Context(), s, auth.Options{Check: true, AsJSON: true, Quiet: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 || errBuf.Len() != 0 {
		t.Fatalf("check --json -q fail = (err=%v, stderr=%q)", err, errBuf.String())
	}
	if uerr := json.Unmarshal(out.Bytes(), &chkDoc); uerr != nil {
		t.Fatal(uerr)
	}
	if len(chkDoc.Providers) != 2 {
		t.Fatalf("expected quiet check --json to filter ready provider, got %+v", chkDoc.Providers)
	}

	out.Reset()
	errBuf.Reset()
	s.Runner = &testkit.FakeRunner{RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
		switch args[0] {
		case "gh":
			return runner.CommandResult{Stdout: ghPayload}, nil
		case "gws":
			return runner.CommandResult{Stdout: readyWorkspaceJSON()}, nil
		default:
			return runner.CommandResult{Stdout: "ya29.tok"}, nil
		}
	}}
	if err := auth.Run(t.Context(), s, auth.Options{Check: true, AsJSON: true}); err != nil || errBuf.Len() != 0 {
		t.Fatalf("check --json pass = (err=%v, stderr=%q)", err, errBuf.String())
	}
	if uerr := json.Unmarshal(out.Bytes(), &chkDoc); uerr != nil || !chkDoc.Passed || chkDoc.Mode != "check" {
		t.Fatalf("unexpected passing login check json: %v %+v", uerr, chkDoc)
	}

	out.Reset()
	if err := auth.Run(t.Context(), s, auth.Options{Provider: "gcp", DryRun: true, AsJSON: true}); err != nil {
		t.Fatalf("dry-run --json failed: %v", err)
	}
	var dryDoc struct {
		Mode      string `json:"mode"`
		Providers []struct {
			Provider     string     `json:"provider"`
			Commands     [][]string `json:"commands"`
			Scopes       []string   `json:"scopes"`
			RemoveScopes []string   `json:"remove_scopes"`
		} `json:"providers"`
	}
	if uerr := json.Unmarshal(out.Bytes(), &dryDoc); uerr != nil {
		t.Fatalf("decode dry-run json: %v\n%s", uerr, out.String())
	}
	if dryDoc.Mode != "dry_run" || len(dryDoc.Providers) != 1 || dryDoc.Providers[0].Provider != "gcp" || len(dryDoc.Providers[0].Commands) == 0 || len(dryDoc.Providers[0].Scopes) == 0 {
		t.Fatalf("unexpected dry-run json: %+v", dryDoc)
	}

	// Scope diff helpers detect missing, excess, and forbidden scopes deterministically.
	wsDiff := auth.WorkspaceScopeDiff(
		map[string]struct{}{"https://www.googleapis.com/auth/drive": {}, "https://www.googleapis.com/auth/drive.readonly": {}},
		[]string{"drive", "calendar"},
		nil,
	)
	if len(wsDiff.Missing) != 1 || len(wsDiff.Excess) != 1 || !wsDiff.HasGap() {
		t.Fatalf("unexpected WorkspaceScopeDiff: %+v", wsDiff)
	}
	ghDiff, derr := auth.GitHubScopeDiff(&auth.GitHubEntry{Scopes: "repo, delete_repo"}, true, nil)
	if derr != nil || len(ghDiff.Missing) == 0 || len(ghDiff.Excess) != 1 {
		t.Fatalf("unexpected GitHubScopeDiff: %+v err=%v", ghDiff, derr)
	}
}

func TestInteractiveLoginFlowsAndEnvRejections(t *testing.T) {
	t.Parallel()
	home := t.TempDir()

	t.Run("workspace_grant_and_env_reject", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		s := app.New("", true, strings.NewReader(""), &out, &errBuf)
		s.Home = home
		s.Env = []string{"HOME=" + home, "DISPLAY=:0"}
		calls := 0
		r := &testkit.FakeRunner{RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[0] != "gws" {
				t.Fatalf("unexpected tool probe %v", args)
			}
			calls++
			if calls == 1 {
				return runner.CommandResult{Stdout: `{"auth_method":"none","token_valid":false}`}, nil
			}
			return runner.CommandResult{Stdout: readyWorkspaceJSON("https://www.googleapis.com/auth/analytics.readonly")}, nil
		}}
		s.Runner = r
		if err := auth.Run(t.Context(), s, auth.Options{Provider: "workspace", Grants: []string{"analytics.readonly"}}); err != nil {
			t.Fatal(err)
		}
		if ic := r.InteractiveCalls(); len(ic) != 1 || ic[0][0] != "gws" {
			t.Fatalf("expected single gws login call, got %v", ic)
		}
		if !strings.Contains(errBuf.String(), "One-off Workspace scopes granted") {
			t.Fatalf("expected one-off scope notice, got %q", errBuf.String())
		}

		// Already ready short-circuits when matching grants are requested.
		r.ResetCalls()
		if err := auth.Run(t.Context(), s, auth.Options{Provider: "workspace", Grants: []string{"analytics.readonly"}}); err != nil {
			t.Fatal(err)
		}
		if ic := r.InteractiveCalls(); len(ic) != 0 {
			t.Fatalf("expected no login call when ready, got %v", ic)
		}

		// Baseline login reconciles away excess one-off scopes.
		r.ResetCalls()
		reconcileCalls := 0
		r.RunFn = func([]string, runner.RunOptions) (runner.CommandResult, error) {
			reconcileCalls++
			if reconcileCalls == 1 {
				return runner.CommandResult{Stdout: readyWorkspaceJSON("https://www.googleapis.com/auth/analytics.readonly")}, nil
			}
			return runner.CommandResult{Stdout: readyWorkspaceJSON()}, nil
		}
		if err := auth.Run(t.Context(), s, auth.Options{Provider: "workspace"}); err != nil {
			t.Fatal(err)
		}
		if ic := r.InteractiveCalls(); len(ic) != 1 || ic[0][0] != "gws" {
			t.Fatalf("expected reconciliation login when excess scope present, got %v", ic)
		}

		// Already at baseline short-circuits cleanly.
		r.ResetCalls()
		if err := auth.Run(t.Context(), s, auth.Options{Provider: "workspace"}); err != nil {
			t.Fatal(err)
		}
		if ic := r.InteractiveCalls(); len(ic) != 0 {
			t.Fatalf("expected no login call when at baseline, got %v", ic)
		}

		// Post-login still unauthenticated fails.
		r.RunFn = func([]string, runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{Stdout: `{"auth_method":"none","token_valid":false}`}, nil
		}
		if err := auth.Run(t.Context(), s, auth.Options{Provider: "workspace", Force: true}); err == nil || !strings.Contains(err.Error(), "workspace login did not satisfy") {
			t.Fatalf("expected auth error when workspace stays unauthenticated, got %v", err)
		}

		s.Env = append(s.Env, "GOOGLE_WORKSPACE_CLI_TOKEN=external")
		if err := auth.Run(t.Context(), s, auth.Options{Provider: "workspace"}); err == nil || !strings.Contains(err.Error(), "GOOGLE_WORKSPACE_CLI_TOKEN") {
			t.Fatalf("expected env override rejection, got %v", err)
		}
	})

	t.Run("github_login_refresh_and_plaintext_warn", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		s := app.New("", true, strings.NewReader(""), &out, &errBuf)
		s.Home = home
		s.Env = []string{"HOME=" + home, "DISPLAY=:0"}
		step := 0
		r := &testkit.FakeRunner{RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[0] != "gh" {
				t.Fatalf("unexpected tool probe %v", args)
			}
			step++
			switch step {
			case 1:
				return runner.CommandResult{Stdout: `{"hosts":{}}`}, nil
			case 2:
				return runner.CommandResult{Stdout: `{"hosts":{"github.com":[{"active":true,"state":"success","scopes":"repo","tokenSource":"keyring"}]}}`}, nil
			default:
				return runner.CommandResult{Stdout: readyGitHubJSON("/tmp/hosts.yml")}, nil
			}
		}}
		s.Runner = r
		if err := auth.Run(t.Context(), s, auth.Options{Provider: "github"}); err != nil {
			t.Fatal(err)
		}
		if ic := r.InteractiveCalls(); len(ic) != 2 || ic[0][2] != "login" || ic[1][2] != "refresh" {
			t.Fatalf("expected gh login then refresh, got %v", ic)
		}
		if !strings.Contains(errBuf.String(), "plaintext hosts.yml") {
			t.Fatalf("expected plaintext warning, got %q", errBuf.String())
		}

		s.Env = append(s.Env, "GH_TOKEN=ghp_fixture")
		r.RunFn = func([]string, runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{Stdout: readyGitHubJSON("/tmp/hosts.yml")}, nil
		}
		if err := auth.Run(t.Context(), s, auth.Options{Provider: "github", Force: false}); err == nil || !strings.Contains(err.Error(), "environment token controls GitHub") {
			t.Fatalf("expected !force GH_TOKEN rejection, got %v", err)
		}
		if err := auth.Run(t.Context(), s, auth.Options{Provider: "github", Force: true}); err == nil || !strings.Contains(err.Error(), "environment token controls GitHub") {
			t.Fatalf("expected GH_TOKEN rejection, got %v", err)
		}
	})

	t.Run("gcp_login_and_env_reject", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		s := app.New("", true, strings.NewReader(""), &out, &errBuf)
		s.Home = home
		s.Env = []string{"HOME=" + home, "DISPLAY=:0"}
		probes := 0
		r := &testkit.FakeRunner{RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[0] != "gcloud" {
				t.Fatalf("unexpected tool probe %v", args)
			}
			probes++
			if probes <= 2 {
				return runner.CommandResult{ReturnCode: 1, Stderr: "credentials not found"}, nil
			}
			return runner.CommandResult{Stdout: "ya29.ok\n"}, nil
		}}
		s.Runner = r
		if err := auth.Run(t.Context(), s, auth.Options{Provider: "gcp"}); err != nil {
			t.Fatal(err)
		}
		if ic := r.InteractiveCalls(); len(ic) != 2 || ic[0][0] != "gcloud" || ic[1][2] != "application-default" {
			t.Fatalf("expected gcloud login + ADC login, got %v", ic)
		}

		s.Env = append(s.Env, "GOOGLE_APPLICATION_CREDENTIALS=/tmp/sa.json")
		if err := auth.Run(t.Context(), s, auth.Options{Provider: "gcp", Force: false}); err == nil || !strings.Contains(err.Error(), "external credentials override Google Cloud") {
			t.Fatalf("expected !force external credentials rejection, got %v", err)
		}
		if err := auth.Run(t.Context(), s, auth.Options{Provider: "gcp", Force: true}); err == nil || !strings.Contains(err.Error(), "external credentials override Google Cloud") {
			t.Fatalf("expected external credentials rejection, got %v", err)
		}
	})
}

func TestOneOffScopesAndProbeEdgeCases(t *testing.T) {
	t.Parallel()

	scopes, err := auth.OneOffScopes(
		[]string{"read:project", "read:project", "repo"},
		policy.GitHubScopes,
		nil,
		nil,
		policy.GitHubForbiddenScopes,
	)
	if err != nil || len(scopes) != 1 || scopes[0] != "read:project" {
		t.Fatalf("OneOffScopes dedup = (%v, %v)", scopes, err)
	}
	if _, err := auth.OneOffScopes([]string{"bad scope!"}, nil, nil, nil, nil); !isUsage(err) {
		t.Fatalf("expected invalid scope usage error, got %v", err)
	}
	if _, err := auth.OneOffScopes([]string{"admin:enterprise"}, nil, nil, nil, policy.GitHubForbiddenScopes); !isUsage(err) {
		t.Fatalf("expected forbidden scope usage error, got %v", err)
	}

	if entry, ok, err := auth.ParseGitHubEntry([]byte(`{"hosts":{}}`)); err != nil || ok || entry != nil {
		t.Fatalf("missing host = (%+v, %v, %v), want nil/false/nil", entry, ok, err)
	}
	if entry, ok, err := auth.ParseGitHubEntry([]byte(`{"hosts":{"github.com":[]}}`)); err != nil || ok || entry != nil {
		t.Fatalf("empty host list = (%+v, %v, %v), want nil/false/nil", entry, ok, err)
	}
	if entry, ok, err := auth.ParseGitHubEntry([]byte(`{"hosts":{"github.com":[{"active":true,"state":"error","error":"HTTP 401 unauthorized"}]}}`)); err != nil || ok || entry != nil {
		t.Fatalf("401 entry = (%+v, %v, %v), want nil/false/nil", entry, ok, err)
	}
	if entry, ok, err := auth.ParseGitHubEntry([]byte(`{"hosts":{"github.com":[{"active":true,"state":"error","error":"HTTP 401: Bad credentials (https://api.github.com/)"}]}}`)); err != nil || ok || entry != nil {
		t.Fatalf("live gh 401 entry = (%+v, %v, %v), want nil/false/nil", entry, ok, err)
	}

	s := app.New("", true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	s.Runner = &testkit.FakeRunner{RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
		return runner.CommandResult{ReturnCode: 2}, nil
	}}
	if _, _, err := auth.WorkspaceGranted(t.Context(), s); err == nil || !strings.Contains(err.Error(), "status failed") {
		t.Fatalf("expected auth error on non-zero status exit, got %v", err)
	}
	s.Runner = &testkit.FakeRunner{RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
		return runner.CommandResult{Stdout: "{bad"}, nil
	}}
	if _, _, err := auth.WorkspaceGranted(t.Context(), s); err == nil || !strings.Contains(err.Error(), "invalid status JSON") {
		t.Fatalf("expected auth error on invalid JSON, got %v", err)
	}
	s.Runner = &testkit.FakeRunner{RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
		return runner.CommandResult{ReturnCode: 1, Stderr: "invalid_grant"}, nil
	}}
	if ready, err := auth.GcloudReady(t.Context(), s, auth.GcloudCLITokenCmd()); err != nil || ready {
		t.Fatalf("invalid_grant = (%v, %v), want false/nil", ready, err)
	}

	// requireTTY fails closed on non-TTY streams when Runner.RequiresTTY is true.
	var out, errBuf bytes.Buffer
	sTTY := app.New("", true, strings.NewReader(""), &out, &errBuf)
	sTTY.Runner = &testkit.FakeRunner{NeedTTY: true, RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
		return runner.CommandResult{Stdout: `{"auth_method":"none","token_valid":false}`}, nil
	}}
	if err := auth.Run(t.Context(), sTTY, auth.Options{Provider: "workspace"}); err == nil || !strings.Contains(err.Error(), "requires a terminal") {
		t.Fatalf("expected TTY requirement error, got %v", err)
	}

	// GitHubReady: empty scopes error, implied scopes satisfy requirements, remove scopes fail under reconcile.
	if _, err := auth.GitHubReady(&auth.GitHubEntry{Active: true, State: "success", Scopes: "  "}, true, nil); err == nil {
		t.Fatal("expected error when GitHub reports empty scopes")
	}
	impliedScopes := make([]string, 0, len(policy.GitHubScopes))
	for _, sc := range policy.GitHubScopes {
		if sc == "read:user" || sc == "user:email" {
			continue
		}
		impliedScopes = append(impliedScopes, sc)
	}
	impliedScopes = append(impliedScopes, "user")
	impliedEntry := &auth.GitHubEntry{Active: true, State: "success", Scopes: strings.Join(impliedScopes, ",")}
	if ok, err := auth.GitHubReady(impliedEntry, false, nil); err != nil || !ok {
		t.Fatalf("implied user scope should satisfy read:user/user:email without reconcile: (%v, %v)", ok, err)
	}
	if ok, err := auth.GitHubReady(impliedEntry, true, nil); err != nil || ok {
		t.Fatalf("reconcile should flag excess user scope under allowlist diffing: (%v, %v)", ok, err)
	}
	withRem := slices.Concat(policy.GitHubScopes, []string{"delete_repo"})
	if ok, err := auth.GitHubReady(&auth.GitHubEntry{Active: true, State: "success", Scopes: strings.Join(withRem, ",")}, true, nil); err != nil || ok {
		t.Fatalf("reconcile should reject delete_repo: (%v, %v)", ok, err)
	}

	// WorkspaceReady rejects forbidden scope and >50-scope grant overflow.
	sWS := app.New("", true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	sWS.Runner = &testkit.FakeRunner{RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
		return runner.CommandResult{Stdout: readyWorkspaceJSON("https://mail.google.com/")}, nil
	}}
	if ok, err := auth.WorkspaceReady(t.Context(), sWS, nil); err != nil || ok {
		t.Fatalf("WorkspaceReady should reject forbidden scope: (%v, %v)", ok, err)
	}
	manyGrants := make([]string, 0, policy.WorkspaceScopeLimit)
	for i := range policy.WorkspaceScopeLimit {
		manyGrants = append(manyGrants, "scope."+string(rune('a'+i%26))+string(rune('a'+i/26)))
	}
	if err := auth.Run(t.Context(), sWS, auth.Options{Provider: "workspace", DryRun: true, Grants: manyGrants}); err == nil || !strings.Contains(err.Error(), "exceeding") {
		t.Fatalf("expected >50 scope limit error, got %v", err)
	}
}
