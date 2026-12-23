package review_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	dotcli "github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/review"
	"github.com/fmind/dot/dot/internal/runner"
)

type recordedCall struct {
	args []string
	opts runner.RunOptions
}

type fakeRunner struct {
	bins    map[string]bool
	calls   []recordedCall
	handler func(args []string, opts runner.RunOptions) (runner.CommandResult, error)
}

func (f *fakeRunner) Which(cmd string) (string, bool) {
	if f.bins[cmd] {
		return "/usr/bin/" + cmd, true
	}
	return "", false
}

func (f *fakeRunner) Run(_ context.Context, args []string, opts runner.RunOptions) (runner.CommandResult, error) {
	f.calls = append(f.calls, recordedCall{args: slices.Clone(args), opts: opts})
	return f.handler(args, opts)
}

func (f *fakeRunner) Interactive(context.Context, []string, runner.InteractiveOptions) (int, error) {
	return 0, nil
}

func (f *fakeRunner) RequiresTTY() bool { return false }

func newState(home string, r runner.Runner, stdout *bytes.Buffer) *dotcli.State {
	return &dotcli.State{
		Home:   home,
		Runner: r,
		Stdin:  strings.NewReader(""),
		Stdout: stdout,
		Stderr: io.Discard,
	}
}

func TestNormalizeAndValidationUsageErrors(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		opts review.Options
	}{
		{"missing_model", review.Options{Mode: "code"}},
		{"invalid_mode", review.Options{Mode: "other", Model: "gemini-helium"}},
		{"invalid_effort", review.Options{Mode: "code", Model: "gemini-helium", Effort: "turbo"}},
		{"effort_suffix_conflict", review.Options{Mode: "code", Model: "gemini-helium-medium", Effort: "medium"}},
		{"bad_timeout", review.Options{Mode: "code", Model: "gemini-helium", Timeout: "0s"}},
		{"factcheck_missing_extract", review.Options{Mode: "factcheck", Model: "gemini-helium"}},
		{"code_with_extract", review.Options{Mode: "code", Model: "gemini-helium", Extract: "/tmp/x.md"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var out bytes.Buffer
			err := review.Run(t.Context(), newState(t.TempDir(), &fakeRunner{bins: map[string]bool{"agy": true}}, &out), tc.opts)
			if _, ok := errors.AsType[*errs.UsageError](err); !ok {
				t.Fatalf("expected *errs.UsageError for %s, got %T: %v", tc.name, err, err)
			}
		})
	}
}

func TestCodeModeSafeGitFlagsAndEffort(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	home := t.TempDir()
	var agyArgs []string
	var gitCalls [][]string
	r := &fakeRunner{
		bins: map[string]bool{"agy": true},
		handler: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[0] == "git" {
				gitCalls = append(gitCalls, args)
				if slices.Contains(args, "rev-parse") {
					return runner.CommandResult{Stdout: repo + "\n"}, nil
				}
				return runner.CommandResult{Stdout: ""}, nil
			}
			agyArgs = args
			return runner.CommandResult{Stdout: `{"status":"SUCCESS","finished_reason":null,"denied_actions":[],"structured_output":{"verdict":"PASS"}}`}, nil
		},
	}
	var out bytes.Buffer
	err := review.Run(t.Context(), newState(home, r, &out), review.Options{
		Mode:             "code",
		Model:            "gemini-helium",
		Effort:           "medium",
		Timeout:          "5m",
		SkipContextCheck: true,
		Cwd:              repo,
	})
	if err != nil {
		t.Fatalf("review.Run failed: %v", err)
	}
	if !strings.Contains(out.String(), `"verdict":"PASS"`) {
		t.Fatalf("unexpected stdout: %s", out.String())
	}
	var sawSafeDiff bool
	for _, gc := range gitCalls {
		if slices.Contains(gc, "diff") && slices.Contains(gc, "core.quotepath=false") && slices.Contains(gc, "--no-ext-diff") && slices.Contains(gc, "--no-textconv") {
			sawSafeDiff = true
		}
	}
	if !sawSafeDiff {
		t.Fatalf("expected safe git diff flags, got calls: %v", gitCalls)
	}
	if !slices.Contains(agyArgs, "--effort") || !slices.Contains(agyArgs, "medium") || !slices.Contains(agyArgs, "--no-server") {
		t.Fatalf("expected --effort medium --no-server in agy args: %v", agyArgs)
	}
	for _, c := range r.calls {
		if c.args[0] == "git" && !slices.Contains(c.opts.UnsetEnv, "GIT_DIR") {
			t.Fatalf("expected LocalGitEnvVars unset for git call: %v", c.opts.UnsetEnv)
		}
	}
}

func TestCodeModeContextBudgetFailsClosedWhenExceeded(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "AGENTS.md"), []byte(strings.Repeat("a", 21000)), 0o600); err != nil {
		t.Fatal(err)
	}
	r := &fakeRunner{
		bins: map[string]bool{"agy": true},
		handler: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[0] == "git" && slices.Contains(args, "rev-parse") {
				return runner.CommandResult{Stdout: repo + "\n"}, nil
			}
			t.Fatal("agy must not run when context budget fails")
			return runner.CommandResult{}, nil
		},
	}
	var out bytes.Buffer
	err := review.Run(t.Context(), newState(home, r, &out), review.Options{
		Mode:  "code",
		Model: "gemini-helium",
		Cwd:   repo,
	})
	if err == nil || !strings.Contains(err.Error(), "dot context --check failed") {
		t.Fatalf("expected context budget failure, got %v", err)
	}
}

func TestFactcheckMergesSettingsRejectsSymlinkAndDeniedActions(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	tmp := t.TempDir()
	extract := filepath.Join(tmp, "extract.md")
	if err := os.WriteFile(extract, []byte("# Claim\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	settingsPath := filepath.Join(home, ".gemini", "antigravity-cli", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settingsPath, []byte(`{"permissions":{"deny":["read_file(/secret)","read_url(localhost)"]}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	var gotSettings string
	r := &fakeRunner{
		bins: map[string]bool{"agy": true},
		handler: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			for i := range len(args) - 1 {
				if args[i] == "--settings" {
					gotSettings = args[i+1]
				}
			}
			return runner.CommandResult{Stdout: `{"status":"SUCCESS","finished_reason":null,"denied_actions":[],"structured_output":{"verdict":"PASS"}}`}, nil
		},
	}
	var out bytes.Buffer
	if err := review.Run(t.Context(), newState(home, r, &out), review.Options{
		Mode:    "factcheck",
		Model:   "gemini-helium",
		Extract: extract,
	}); err != nil {
		t.Fatalf("factcheck failed: %v", err)
	}
	var settings struct {
		AllowNonWorkspaceAccess bool `json:"allowNonWorkspaceAccess"`
		Permissions             struct {
			Deny []string `json:"deny"`
		} `json:"permissions"`
	}
	if err := json.Unmarshal([]byte(gotSettings), &settings); err != nil {
		t.Fatalf("invalid merged settings: %v (%s)", err, gotSettings)
	}
	if settings.AllowNonWorkspaceAccess {
		t.Fatal("allowNonWorkspaceAccess must be false")
	}
	if !slices.Contains(settings.Permissions.Deny, "read_file(/secret)") || !slices.Contains(settings.Permissions.Deny, "read_url(169.254.169.254)") {
		t.Fatalf("merged deny missing expected entries: %v", settings.Permissions.Deny)
	}
	sorted := slices.Clone(settings.Permissions.Deny)
	slices.Sort(sorted)
	sorted = slices.Compact(sorted)
	if diff := cmp.Diff(sorted, settings.Permissions.Deny); diff != "" {
		t.Fatalf("deny rules not sorted/unique:\n%s", diff)
	}

	// Non-empty denied_actions fails closed.
	rDenied := &fakeRunner{
		bins: map[string]bool{"agy": true},
		handler: func([]string, runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{Stdout: `{"status":"SUCCESS","finished_reason":null,"denied_actions":["read_url"],"structured_output":{"verdict":"PASS"}}`}, nil
		},
	}
	if err := review.Run(t.Context(), newState(home, rDenied, &out), review.Options{
		Mode:    "factcheck",
		Model:   "gemini-helium",
		Extract: extract,
	}); err == nil || !strings.Contains(err.Error(), "denied_actions") {
		t.Fatalf("expected denied_actions failure, got %v", err)
	}

	// Symlinked extract fails closed.
	symExtract := filepath.Join(tmp, "sym.md")
	if err := os.Symlink(extract, symExtract); err != nil {
		t.Fatal(err)
	}
	if err := review.Run(t.Context(), newState(home, r, &out), review.Options{
		Mode:    "factcheck",
		Model:   "gemini-helium",
		Extract: symExtract,
	}); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("expected symlink rejection, got %v", err)
	}

	// Malformed settings.json fails closed.
	if err := os.WriteFile(settingsPath, []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := review.Run(t.Context(), newState(home, r, &out), review.Options{
		Mode:    "factcheck",
		Model:   "gemini-helium",
		Extract: extract,
	}); err == nil || !strings.Contains(err.Error(), "invalid JSON") {
		t.Fatalf("expected settings invalid JSON failure, got %v", err)
	}
}

func TestPreflightCaseInsensitiveAndSiblingRoots(t *testing.T) {
	t.Parallel()
	cases := []string{
		".agents/Plugins.json",
		".agent/hooks.json",
		"_agents/mcp_config.json",
		"_agent/agents.json",
	}
	for _, rel := range cases {
		t.Run(rel, func(t *testing.T) {
			t.Parallel()
			repo := t.TempDir()
			target := filepath.Join(repo, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(target, []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
			r := &fakeRunner{
				bins: map[string]bool{"agy": true},
				handler: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
					if args[0] == "git" && slices.Contains(args, "rev-parse") {
						return runner.CommandResult{Stdout: repo + "\n"}, nil
					}
					t.Fatal("agy must not run when preflight refuses repo")
					return runner.CommandResult{}, nil
				},
			}
			var out bytes.Buffer
			err := review.Run(t.Context(), newState(t.TempDir(), r, &out), review.Options{
				Mode:             "code",
				Model:            "gemini-helium",
				SkipContextCheck: true,
				Cwd:              repo,
			})
			if err == nil || !strings.Contains(err.Error(), "refusing untrusted repo agent path") {
				t.Fatalf("expected refusal for %s, got %v", rel, err)
			}
		})
	}
}

func TestTimeoutNormalizationAndBounds(t *testing.T) {
	t.Parallel()
	for _, bad := range []string{"3000000h", "25h", "86401s"} {
		t.Run("reject_"+bad, func(t *testing.T) {
			t.Parallel()
			var out bytes.Buffer
			err := review.Run(t.Context(), newState(t.TempDir(), &fakeRunner{bins: map[string]bool{"agy": true}}, &out), review.Options{
				Mode:    "code",
				Model:   "gemini-helium",
				Timeout: bad,
			})
			if _, ok := errors.AsType[*errs.UsageError](err); !ok {
				t.Fatalf("expected *errs.UsageError for timeout %q, got %T: %v", bad, err, err)
			}
		})
	}

	normCases := []struct {
		raw  string
		want string
	}{
		{"120", "120s"},
		{" 5M ", "5m"},
	}
	for _, tc := range normCases {
		t.Run("norm_"+tc.want, func(t *testing.T) {
			t.Parallel()
			repo := t.TempDir()
			var gotTimeout string
			r := &fakeRunner{
				bins: map[string]bool{"agy": true},
				handler: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
					if args[0] == "git" {
						if slices.Contains(args, "rev-parse") {
							return runner.CommandResult{Stdout: repo + "\n"}, nil
						}
						return runner.CommandResult{}, nil
					}
					for i := range len(args) - 1 {
						if args[i] == "--print-timeout" {
							gotTimeout = args[i+1]
						}
					}
					return runner.CommandResult{Stdout: `{"status":"SUCCESS","finished_reason":null,"denied_actions":[],"structured_output":{"verdict":"PASS"}}`}, nil
				},
			}
			var out bytes.Buffer
			if err := review.Run(t.Context(), newState(t.TempDir(), r, &out), review.Options{
				Mode:             "code",
				Model:            "gemini-helium",
				Timeout:          tc.raw,
				SkipContextCheck: true,
				Cwd:              repo,
			}); err != nil {
				t.Fatalf("review.Run failed: %v", err)
			}
			if gotTimeout != tc.want {
				t.Fatalf("--print-timeout = %q, want %q", gotTimeout, tc.want)
			}
		})
	}
}

func TestValidatePayloadRejectsNonArrayDeniedActions(t *testing.T) {
	t.Parallel()
	for _, payload := range []string{
		`{"status":"SUCCESS","finished_reason":null,"denied_actions":"read_url","structured_output":{"verdict":"PASS"}}`,
		`{"status":"SUCCESS","finished_reason":null,"denied_actions":true,"structured_output":{"verdict":"PASS"}}`,
	} {
		tmp := t.TempDir()
		extract := filepath.Join(tmp, "extract.md")
		if err := os.WriteFile(extract, []byte("# Claim\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		r := &fakeRunner{
			bins: map[string]bool{"agy": true},
			handler: func([]string, runner.RunOptions) (runner.CommandResult, error) {
				return runner.CommandResult{Stdout: payload}, nil
			},
		}
		var out bytes.Buffer
		err := review.Run(t.Context(), newState(t.TempDir(), r, &out), review.Options{
			Mode:    "factcheck",
			Model:   "gemini-helium",
			Extract: extract,
		})
		if err == nil || !strings.Contains(err.Error(), "denied_actions") {
			t.Fatalf("expected denied_actions rejection for %s, got %v", payload, err)
		}
	}
}
