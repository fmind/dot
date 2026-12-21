package auth_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/auth"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/policy"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/state"
)

type stubRunner struct {
	runFn         func(args []string) (runner.CommandResult, error)
	interactiveFn func(args []string) (int, error)
	interactive   [][]string
}

func (s *stubRunner) Which(cmd string) (string, bool) { return "/usr/bin/" + cmd, true }
func (s *stubRunner) Run(_ context.Context, args []string, _ runner.RunOptions) (runner.CommandResult, error) {
	if s.runFn == nil {
		return runner.CommandResult{}, nil
	}
	return s.runFn(args)
}

func (s *stubRunner) Interactive(_ context.Context, args []string, _ runner.InteractiveOptions) (int, error) {
	s.interactive = append(s.interactive, args)
	if s.interactiveFn != nil {
		return s.interactiveFn(args)
	}
	return 0, nil
}
func (s *stubRunner) RequiresTTY() bool { return false }

func readyGitHubJSON(tokenSource string) string {
	return `{"hosts":{"github.com":[{"active":true,"state":"success","scopes":"` + strings.Join(policy.GitHubScopes, ", ") + `","tokenSource":"` + tokenSource + `"}]}}`
}

func readyWorkspaceJSON(extra ...string) string {
	scopes := append(append([]string(nil), policy.WorkspaceScopes...), extra...)
	b, err := json.Marshal(map[string]any{"auth_method": "oauth", "token_valid": true, "scopes": scopes})
	if err != nil {
		panic(err)
	}
	return string(b)
}

func TestDryRunJSONAndTextContracts(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SSH_TTY", "1")

	var out bytes.Buffer
	s := state.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Runner = &stubRunner{}

	if err := auth.Run(t.Context(), s, auth.Options{Provider: "workspace", DryRun: true, AsJSON: true}); err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Schema    string `json:"schema"`
		Mode      string `json:"mode"`
		Providers []struct {
			Provider string     `json:"provider"`
			Scopes   []string   `json:"scopes"`
			Commands [][]string `json:"commands"`
		} `json:"providers"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out.String())
	}
	if doc.Schema != "dot.login/v1" || doc.Mode != "dry_run" || len(doc.Providers) != 1 || doc.Providers[0].Provider != "workspace" {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if len(doc.Providers[0].Scopes) != len(policy.WorkspaceScopes) {
		t.Fatalf("scopes = %d, want %d", len(doc.Providers[0].Scopes), len(policy.WorkspaceScopes))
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
}

func TestCheckJSONTextQuietAndFlagConflicts(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	ghPayload := readyGitHubJSON("keyring")
	wsPayload := `{"auth_method":"none","token_valid":false}`

	var out, errBuf bytes.Buffer
	s := state.New("", true, strings.NewReader(""), &out, &errBuf)
	s.Runner = &stubRunner{runFn: func(args []string) (runner.CommandResult, error) {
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

	err := auth.Run(t.Context(), s, auth.Options{Check: true, AsJSON: true, Quiet: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
	var doc struct {
		Passed    bool `json:"passed"`
		Providers []struct {
			Provider string `json:"provider"`
			Status   string `json:"status"`
		} `json:"providers"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Passed || len(doc.Providers) != 1 || doc.Providers[0].Provider != "workspace" || doc.Providers[0].Status != "login_needed" {
		t.Fatalf("unexpected quiet check JSON: %+v", doc)
	}

	// Text check output shows ready, login needed, and unknown states.
	out.Reset()
	errBuf.Reset()
	s.ClearProbes()
	s.Runner = &stubRunner{runFn: func(args []string) (runner.CommandResult, error) {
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

	if err := auth.Run(t.Context(), s, auth.Options{Check: true, Force: true}); errs.CodeOf(err) != errs.CodeUsage {
		t.Fatalf("expected usage error for --check --force, got %v", err)
	}
	if err := auth.Run(t.Context(), s, auth.Options{Check: true, Grants: []string{"x"}}); errs.CodeOf(err) != errs.CodeUsage {
		t.Fatalf("expected usage error for --check --grant, got %v", err)
	}
	if err := auth.Run(t.Context(), s, auth.Options{AsJSON: true}); errs.CodeOf(err) != errs.CodeUsage {
		t.Fatalf("expected usage error for bare --json, got %v", err)
	}
	if err := auth.Run(t.Context(), s, auth.Options{Provider: "gcp", Grants: []string{"x"}}); errs.CodeOf(err) != errs.CodeUsage {
		t.Fatalf("expected usage error for gcp --grant, got %v", err)
	}
}

func TestInteractiveLoginFlowsAndEnvRejections(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GOOGLE_WORKSPACE_CLI_TOKEN", "")
	t.Setenv("GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE", "")
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", "")
	t.Setenv("CLOUDSDK_AUTH_CREDENTIAL_FILE_OVERRIDE", "")
	t.Setenv("CLOUDSDK_AUTH_ACCESS_TOKEN", "")
	t.Setenv("DISPLAY", ":0")

	t.Run("workspace_grant_and_env_reject", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		s := state.New("", true, strings.NewReader(""), &out, &errBuf)
		calls := 0
		r := &stubRunner{runFn: func([]string) (runner.CommandResult, error) {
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
		if len(r.interactive) != 1 || r.interactive[0][0] != "gws" {
			t.Fatalf("expected single gws login call, got %v", r.interactive)
		}
		if !strings.Contains(errBuf.String(), "One-off Workspace scopes granted") {
			t.Fatalf("expected one-off scope notice, got %q", errBuf.String())
		}

		// Already ready short-circuits.
		r.interactive = nil
		if err := auth.Run(t.Context(), s, auth.Options{Provider: "workspace"}); err != nil {
			t.Fatal(err)
		}
		if len(r.interactive) != 0 {
			t.Fatalf("expected no login call when ready, got %v", r.interactive)
		}

		// Post-login still unauthenticated fails.
		r.runFn = func([]string) (runner.CommandResult, error) {
			return runner.CommandResult{Stdout: `{"auth_method":"none","token_valid":false}`}, nil
		}
		if err := auth.Run(t.Context(), s, auth.Options{Provider: "workspace", Force: true}); errs.CodeOf(err) != errs.CodeAuth {
			t.Fatalf("expected auth error when workspace stays unauthenticated, got %v", err)
		}

		t.Setenv("GOOGLE_WORKSPACE_CLI_TOKEN", "external")
		if err := auth.Run(t.Context(), s, auth.Options{Provider: "workspace"}); errs.CodeOf(err) != errs.CodeAuth {
			t.Fatalf("expected env override rejection, got %v", err)
		}
	})

	t.Run("github_login_refresh_and_plaintext_warn", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		s := state.New("", true, strings.NewReader(""), &out, &errBuf)
		step := 0
		r := &stubRunner{runFn: func([]string) (runner.CommandResult, error) {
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
		if len(r.interactive) != 2 || r.interactive[0][2] != "login" || r.interactive[1][2] != "refresh" {
			t.Fatalf("expected gh login then refresh, got %v", r.interactive)
		}
		if !strings.Contains(errBuf.String(), "plaintext hosts.yml") {
			t.Fatalf("expected plaintext warning, got %q", errBuf.String())
		}

		t.Setenv("GH_TOKEN", "ghp_fixture")
		r.runFn = func([]string) (runner.CommandResult, error) {
			return runner.CommandResult{Stdout: `{"hosts":{}}`}, nil
		}
		if err := auth.Run(t.Context(), s, auth.Options{Provider: "github", Force: true}); errs.CodeOf(err) != errs.CodeAuth {
			t.Fatalf("expected GH_TOKEN rejection, got %v", err)
		}
	})

	t.Run("gcp_login_and_env_reject", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		s := state.New("", true, strings.NewReader(""), &out, &errBuf)
		probes := 0
		r := &stubRunner{runFn: func([]string) (runner.CommandResult, error) {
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
		if len(r.interactive) != 2 || r.interactive[0][0] != "gcloud" || r.interactive[1][2] != "application-default" {
			t.Fatalf("expected gcloud login + ADC login, got %v", r.interactive)
		}

		t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", "/tmp/sa.json")
		if err := auth.Run(t.Context(), s, auth.Options{Provider: "gcp", Force: true}); errs.CodeOf(err) != errs.CodeAuth {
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
	if _, err := auth.OneOffScopes([]string{"bad scope!"}, nil, nil, nil, nil); errs.CodeOf(err) != errs.CodeUsage {
		t.Fatalf("expected invalid scope usage error, got %v", err)
	}
	if _, err := auth.OneOffScopes([]string{"admin:enterprise"}, nil, nil, nil, policy.GitHubForbiddenScopes); errs.CodeOf(err) != errs.CodeUsage {
		t.Fatalf("expected forbidden scope usage error, got %v", err)
	}

	if entry, err := auth.ParseGitHubEntry([]byte(`{"hosts":{}}`)); err != nil || entry != nil {
		t.Fatalf("missing host = (%+v, %v), want nil/nil", entry, err)
	}
	if entry, err := auth.ParseGitHubEntry([]byte(`{"hosts":{"github.com":[]}}`)); err != nil || entry != nil {
		t.Fatalf("empty host list = (%+v, %v), want nil/nil", entry, err)
	}
	if entry, err := auth.ParseGitHubEntry([]byte(`{"hosts":{"github.com":[{"active":true,"state":"error","error":"HTTP 401 unauthorized"}]}}`)); err != nil || entry != nil {
		t.Fatalf("401 entry = (%+v, %v), want nil/nil", entry, err)
	}

	s := state.New("", true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	s.Runner = &stubRunner{runFn: func([]string) (runner.CommandResult, error) {
		return runner.CommandResult{ReturnCode: 2}, nil
	}}
	if _, err := auth.WorkspaceGranted(t.Context(), s); errs.CodeOf(err) != errs.CodeAuth {
		t.Fatalf("expected auth error on non-zero status exit, got %v", err)
	}
	s.ClearProbes()
	s.Runner = &stubRunner{runFn: func([]string) (runner.CommandResult, error) {
		return runner.CommandResult{Stdout: "{bad"}, nil
	}}
	if _, err := auth.WorkspaceGranted(t.Context(), s); errs.CodeOf(err) != errs.CodeAuth {
		t.Fatalf("expected auth error on invalid JSON, got %v", err)
	}
	s.ClearProbes()
	s.Runner = &stubRunner{runFn: func([]string) (runner.CommandResult, error) {
		return runner.CommandResult{ReturnCode: 1, Stderr: "invalid_grant"}, nil
	}}
	if ready, err := auth.GcloudReady(t.Context(), s, auth.GcloudCLITokenCmd()); err != nil || ready {
		t.Fatalf("invalid_grant = (%v, %v), want false/nil", ready, err)
	}
}
