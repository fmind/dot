package auth_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/auth"
	"github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
)

func isUsage(err error) bool {
	_, ok := errors.AsType[*errs.UsageError](err)
	return ok
}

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
	return `{"hosts":{"github.com":[{"active":true,"state":"success","scopes":"` + strings.Join(config.GitHubScopes, ", ") + `","tokenSource":"` + tokenSource + `"}]}}`
}

func readyWorkspaceJSON(extra ...string) string {
	scopes := append(append([]string(nil), config.WorkspaceScopes...), extra...)
	b, err := json.Marshal(map[string]any{"auth_method": "oauth", "token_valid": true, "scopes": scopes})
	if err != nil {
		panic(err)
	}
	return string(b)
}

func TestDryRunTextContracts(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SSH_TTY", "1")

	var out bytes.Buffer
	s := cli.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Runner = &stubRunner{}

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
}

func TestCheckTextQuietAndFlagConflicts(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	ghPayload := readyGitHubJSON("keyring")
	wsPayload := `{"auth_method":"none","token_valid":false}`

	var out, errBuf bytes.Buffer
	s := cli.New("", true, strings.NewReader(""), &out, &errBuf)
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

	if err := auth.Run(t.Context(), s, auth.Options{Check: true, Force: true}); !isUsage(err) {
		t.Fatalf("expected usage error for --check --force, got %v", err)
	}
	if err := auth.Run(t.Context(), s, auth.Options{Check: true, Grants: []string{"x"}}); !isUsage(err) {
		t.Fatalf("expected usage error for --check --grant, got %v", err)
	}
	if err := auth.Run(t.Context(), s, auth.Options{Provider: "gcp", Grants: []string{"x"}}); !isUsage(err) {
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
		s := cli.New("", true, strings.NewReader(""), &out, &errBuf)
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
		if err := auth.Run(t.Context(), s, auth.Options{Provider: "workspace", Force: true}); err == nil || !strings.Contains(err.Error(), "workspace login did not satisfy") {
			t.Fatalf("expected auth error when workspace stays unauthenticated, got %v", err)
		}

		t.Setenv("GOOGLE_WORKSPACE_CLI_TOKEN", "external")
		if err := auth.Run(t.Context(), s, auth.Options{Provider: "workspace"}); err == nil || !strings.Contains(err.Error(), "GOOGLE_WORKSPACE_CLI_TOKEN") {
			t.Fatalf("expected env override rejection, got %v", err)
		}
	})

	t.Run("github_login_refresh_and_plaintext_warn", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		s := cli.New("", true, strings.NewReader(""), &out, &errBuf)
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
		var out, errBuf bytes.Buffer
		s := cli.New("", true, strings.NewReader(""), &out, &errBuf)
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
		config.GitHubScopes,
		nil,
		nil,
		config.GitHubForbiddenScopes,
	)
	if err != nil || len(scopes) != 1 || scopes[0] != "read:project" {
		t.Fatalf("OneOffScopes dedup = (%v, %v)", scopes, err)
	}
	if _, err := auth.OneOffScopes([]string{"bad scope!"}, nil, nil, nil, nil); !isUsage(err) {
		t.Fatalf("expected invalid scope usage error, got %v", err)
	}
	if _, err := auth.OneOffScopes([]string{"admin:enterprise"}, nil, nil, nil, config.GitHubForbiddenScopes); !isUsage(err) {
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

	s := cli.New("", true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	s.Runner = &stubRunner{runFn: func([]string) (runner.CommandResult, error) {
		return runner.CommandResult{ReturnCode: 2}, nil
	}}
	if _, _, err := auth.WorkspaceGranted(t.Context(), s); err == nil || !strings.Contains(err.Error(), "status failed") {
		t.Fatalf("expected auth error on non-zero status exit, got %v", err)
	}
	s.ClearProbes()
	s.Runner = &stubRunner{runFn: func([]string) (runner.CommandResult, error) {
		return runner.CommandResult{Stdout: "{bad"}, nil
	}}
	if _, _, err := auth.WorkspaceGranted(t.Context(), s); err == nil || !strings.Contains(err.Error(), "invalid status JSON") {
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
