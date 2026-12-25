package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func setupSecretHome(t *testing.T, values map[string]string) string {
	t.Helper()
	home := t.TempDir()
	secDir := filepath.Join(home, ".config/dot/secrets")
	if err := os.MkdirAll(secDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for k, v := range values {
		if err := os.WriteFile(filepath.Join(secDir, k), []byte(v+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

func TestRunReleaseSecretsSyncIdempotentAndNoLeak(t *testing.T) {
	hbToken := "ghp_homebrew_super_secret_token_12345"
	scToken := "ghp_scoop_super_secret_token_67890"
	t.Setenv("HOMEBREW_TAP_TOKEN", "")
	t.Setenv("SCOOP_BUCKET_TOKEN", "")
	if err := os.Unsetenv("HOMEBREW_TAP_TOKEN"); err != nil {
		t.Fatal(err)
	}
	if err := os.Unsetenv("SCOOP_BUCKET_TOKEN"); err != nil {
		t.Fatal(err)
	}
	home := setupSecretHome(t, map[string]string{
		"HOMEBREW_TAP_TOKEN": hbToken,
		"SCOOP_BUCKET_TOKEN": scToken,
	})

	policies := map[string]string{
		"fmind/brain-framework": `{"branch_policies":[]}`,
		"fmind/cli":             `{"branch_policies":[{"name":"v*","type":"tag"}]}`,
		"fmind/supagents":       `{"branch_policies":[{"name":"v*","type":"tag"}]}`,
	}
	fake := &testkit.FakeRunner{
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if len(args) >= 3 && args[0] == "gh" && args[1] == "api" && !slices.Contains(args, "--method") {
				endpoint := args[2]
				for repo, payload := range policies {
					if endpoint == "repos/"+repo+"/environments/release/deployment-branch-policies" {
						return runner.CommandResult{Stdout: payload}, nil
					}
				}
			}
			return runner.CommandResult{}, nil
		},
	}

	var out, errBuf bytes.Buffer
	if err := runReleaseSecrets(t.Context(), fake, home, releaseSecretsOptions{}, &out, &errBuf); err != nil {
		t.Fatalf("sync failed: %v\nstderr=%s", err, errBuf.String())
	}
	if strings.Contains(out.String(), hbToken) || strings.Contains(out.String(), scToken) ||
		strings.Contains(errBuf.String(), hbToken) || strings.Contains(errBuf.String(), scToken) {
		t.Fatal("secret value leaked to stdout or stderr")
	}
	wantOut := strings.Join([]string{
		"fmind/brain-framework: synced (env=release, policy=created, secrets=HOMEBREW_TAP_TOKEN)",
		"fmind/cli: synced (env=release, policy=existing, secrets=HOMEBREW_TAP_TOKEN,SCOOP_BUCKET_TOKEN)",
		"fmind/supagents: synced (env=release, policy=existing, secrets=HOMEBREW_TAP_TOKEN,SCOOP_BUCKET_TOKEN)",
	}, "\n") + "\n"
	if diff := cmp.Diff(wantOut, out.String()); diff != "" {
		t.Fatalf("stdout mismatch (-want +got):\n%s", diff)
	}

	var postCalls []string
	var secretCalls []string
	for _, call := range fake.Calls() {
		for _, arg := range call.Args {
			if strings.Contains(arg, hbToken) || strings.Contains(arg, scToken) {
				t.Fatalf("secret value leaked in argv: %v", call.Args)
			}
		}
		if slices.Contains(call.Args, "POST") {
			postCalls = append(postCalls, strings.Join(call.Args, " "))
		}
		if len(call.Args) >= 3 && call.Args[0] == "gh" && call.Args[1] == "secret" && call.Args[2] == "set" {
			name := call.Args[3]
			wantInput := hbToken
			if name == "SCOOP_BUCKET_TOKEN" {
				wantInput = scToken
			}
			if call.Opts.Input != wantInput {
				t.Fatalf("secret %s was not passed via stdin", name)
			}
			secretCalls = append(secretCalls, strings.Join(call.Args, " "))
		}
	}
	wantPosts := []string{
		"gh api --method POST repos/fmind/brain-framework/environments/release/deployment-branch-policies --input -",
	}
	if diff := cmp.Diff(wantPosts, postCalls); diff != "" {
		t.Fatalf("POST calls mismatch (-want +got):\n%s", diff)
	}
	wantSecrets := []string{
		"gh secret set HOMEBREW_TAP_TOKEN --repo fmind/brain-framework --env release",
		"gh secret set HOMEBREW_TAP_TOKEN --repo fmind/cli --env release",
		"gh secret set SCOOP_BUCKET_TOKEN --repo fmind/cli --env release",
		"gh secret set HOMEBREW_TAP_TOKEN --repo fmind/supagents --env release",
		"gh secret set SCOOP_BUCKET_TOKEN --repo fmind/supagents --env release",
	}
	if diff := cmp.Diff(wantSecrets, secretCalls); diff != "" {
		t.Fatalf("secret set calls mismatch (-want +got):\n%s", diff)
	}
}

func TestRunReleaseSecretsCheckPassAndDrift(t *testing.T) {
	home := setupSecretHome(t, map[string]string{
		"HOMEBREW_TAP_TOKEN": "hb-val",
		"SCOOP_BUCKET_TOKEN": "sc-val",
	})

	t.Run("all-ok", func(t *testing.T) {
		t.Setenv("HOMEBREW_TAP_TOKEN", "")
		t.Setenv("SCOOP_BUCKET_TOKEN", "")
		_ = os.Unsetenv("HOMEBREW_TAP_TOKEN")
		_ = os.Unsetenv("SCOOP_BUCKET_TOKEN")
		fake := &testkit.FakeRunner{
			RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
				if slices.Contains(args, "--method") || slices.Contains(args, "secret") {
					t.Fatalf("check mode must be read-only, got %v", args)
				}
				ep := args[2]
				switch {
				case strings.HasSuffix(ep, "/deployment-branch-policies"):
					return runner.CommandResult{Stdout: `{"branch_policies":[{"name":"v*","type":"tag"}]}`}, nil
				case strings.HasSuffix(ep, "/secrets"):
					return runner.CommandResult{Stdout: `{"secrets":[{"name":"HOMEBREW_TAP_TOKEN"},{"name":"SCOOP_BUCKET_TOKEN"}]}`}, nil
				default:
					return runner.CommandResult{Stdout: `{"deployment_branch_policy":{"protected_branches":false,"custom_branch_policies":true}}`}, nil
				}
			},
		}
		var out, errBuf bytes.Buffer
		if err := runReleaseSecrets(t.Context(), fake, home, releaseSecretsOptions{Check: true}, &out, &errBuf); err != nil {
			t.Fatalf("check failed: %v\nstderr=%s", err, errBuf.String())
		}
		if errBuf.Len() != 0 || !strings.Contains(out.String(), "fmind/brain-framework: ok") {
			t.Fatalf("unexpected output: out=%q err=%q", out.String(), errBuf.String())
		}
	})

	t.Run("drift-detected", func(t *testing.T) {
		t.Setenv("HOMEBREW_TAP_TOKEN", "")
		t.Setenv("SCOOP_BUCKET_TOKEN", "")
		_ = os.Unsetenv("HOMEBREW_TAP_TOKEN")
		_ = os.Unsetenv("SCOOP_BUCKET_TOKEN")
		fake := &testkit.FakeRunner{
			RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
				ep := args[2]
				switch {
				case strings.HasSuffix(ep, "/deployment-branch-policies"):
					return runner.CommandResult{Stdout: `{"branch_policies":[{"name":"v*","type":"branch"}]}`}, nil
				case strings.HasSuffix(ep, "/secrets"):
					return runner.CommandResult{Stdout: `{"secrets":[]}`}, nil
				default:
					return runner.CommandResult{Stdout: `{"deployment_branch_policy":{"protected_branches":true,"custom_branch_policies":false}}`}, nil
				}
			},
		}
		var out, errBuf bytes.Buffer
		err := runReleaseSecrets(t.Context(), fake, home, releaseSecretsOptions{
			Check: true,
			Repos: []string{"fmind/brain-framework"},
		}, &out, &errBuf)
		if err == nil {
			t.Fatal("expected check failure on drift")
		}
		for _, want := range []string{
			"custom branch policies without protected_branches",
			"missing tag deployment policy v*",
			"missing secret HOMEBREW_TAP_TOKEN",
		} {
			if !strings.Contains(errBuf.String(), want) {
				t.Fatalf("missing %q in stderr:\n%s", want, errBuf.String())
			}
		}
	})
}

func TestRunReleaseSecretsErrorsAndFilter(t *testing.T) {
	home := setupSecretHome(t, map[string]string{
		"HOMEBREW_TAP_TOKEN": "hb-val",
	})

	t.Run("unknown-repo-usage-error", func(t *testing.T) {
		t.Setenv("HOMEBREW_TAP_TOKEN", "")
		_ = os.Unsetenv("HOMEBREW_TAP_TOKEN")
		var out, errBuf bytes.Buffer
		err := runReleaseSecrets(t.Context(), &testkit.FakeRunner{}, home, releaseSecretsOptions{Repos: []string{"fmind/nope"}}, &out, &errBuf)
		if _, ok := errors.AsType[*errs.UsageError](err); !ok {
			t.Fatalf("err = %v, want UsageError", err)
		}
	})

	t.Run("missing-gh", func(t *testing.T) {
		t.Setenv("HOMEBREW_TAP_TOKEN", "")
		_ = os.Unsetenv("HOMEBREW_TAP_TOKEN")
		fake := &testkit.FakeRunner{Bins: map[string]string{}}
		var out, errBuf bytes.Buffer
		err := runReleaseSecrets(t.Context(), fake, home, releaseSecretsOptions{Repos: []string{"fmind/brain-framework"}}, &out, &errBuf)
		if err == nil || !strings.Contains(err.Error(), "gh") {
			t.Fatalf("err = %v, want missing gh error", err)
		}
	})

	t.Run("missing-local-secret-stops-before-gh", func(t *testing.T) {
		emptyHome := setupSecretHome(t, nil)
		t.Setenv("HOMEBREW_TAP_TOKEN", "")
		_ = os.Unsetenv("HOMEBREW_TAP_TOKEN")
		fake := &testkit.FakeRunner{}
		var out, errBuf bytes.Buffer
		err := runReleaseSecrets(t.Context(), fake, emptyHome, releaseSecretsOptions{Repos: []string{"fmind/brain-framework"}}, &out, &errBuf)
		if err == nil || !strings.Contains(err.Error(), "HOMEBREW_TAP_TOKEN") {
			t.Fatalf("err = %v, want missing secret error", err)
		}
		if len(fake.Calls()) != 0 {
			t.Fatalf("expected 0 gh calls when local secret missing, got %d", len(fake.Calls()))
		}
	})

	t.Run("gh-failure-propagates", func(t *testing.T) {
		t.Setenv("HOMEBREW_TAP_TOKEN", "")
		_ = os.Unsetenv("HOMEBREW_TAP_TOKEN")
		fake := &testkit.FakeRunner{
			RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
				return runner.CommandResult{}, errors.New("gh boom")
			},
		}
		var out, errBuf bytes.Buffer
		err := runReleaseSecrets(t.Context(), fake, home, releaseSecretsOptions{Repos: []string{"fmind/brain-framework"}}, &out, &errBuf)
		if err == nil || !strings.Contains(err.Error(), "gh boom") {
			t.Fatalf("err = %v, want gh boom", err)
		}
	})
}
