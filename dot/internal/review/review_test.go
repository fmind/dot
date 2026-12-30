package review_test

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/review"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func newState(home string, r runner.Runner, stdout *bytes.Buffer) *app.State {
	return &app.State{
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
		{"invalid_mode", review.Options{Mode: "other", Model: "gemini-helium"}},
		{"invalid_effort", review.Options{Mode: "code", Model: "gemini-helium", Effort: "turbo"}},
		{"effort_suffix_conflict", review.Options{Mode: "code", Model: "gemini-helium-medium", Effort: "medium"}},
		{"bad_timeout", review.Options{Mode: "code", Model: "gemini-helium", Timeout: "0s"}},
		{"bad_base_flag", review.Options{Mode: "code", Base: "-x"}},
		{"factcheck_with_base", review.Options{Mode: "factcheck", Base: "main", Extract: "/tmp/x.md"}},
		{"factcheck_missing_extract", review.Options{Mode: "factcheck", Model: "gemini-helium"}},
		{"code_with_extract", review.Options{Mode: "code", Model: "gemini-helium", Extract: "/tmp/x.md"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var out bytes.Buffer
			err := review.Run(t.Context(), newState(t.TempDir(), &testkit.FakeRunner{Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"}}, &out), tc.opts)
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
	var mu sync.Mutex
	var gitCalls [][]string
	r := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[0] == "git" {
				mu.Lock()
				gitCalls = append(gitCalls, args)
				mu.Unlock()
				if slices.Contains(args, "rev-parse") {
					if slices.Contains(args, "HEAD^{commit}") {
						return runner.CommandResult{ReturnCode: 1}, nil
					}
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
		AsJSON:           true,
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
	for _, c := range r.Calls() {
		if c.Args[0] == "git" && !slices.Contains(c.Opts.UnsetEnv, "GIT_DIR") {
			t.Fatalf("expected LocalGitEnvVars unset for git call: %v", c.Opts.UnsetEnv)
		}
	}
}

func TestCodeModeDefaultsBaseAndParallelMultiAgent(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	home := t.TempDir()
	var mu sync.Mutex
	var sawAgents []string
	var sawMergeBase bool
	r := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[0] == "git" {
				if slices.Contains(args, "rev-parse") {
					if slices.Contains(args, "HEAD^{commit}") {
						return runner.CommandResult{ReturnCode: 1}, nil
					}
					return runner.CommandResult{Stdout: repo + "\n"}, nil
				}
				if slices.Contains(args, "merge-base") {
					mu.Lock()
					sawMergeBase = true
					mu.Unlock()
					return runner.CommandResult{Stdout: "abc123\n"}, nil
				}
				return runner.CommandResult{Stdout: ""}, nil
			}
			for i, a := range args {
				if a == "--agent" && i+1 < len(args) {
					mu.Lock()
					sawAgents = append(sawAgents, args[i+1])
					mu.Unlock()
					if args[i+1] == "fmind-review-security" {
						return runner.CommandResult{Stdout: `{"status":"SUCCESS","finished_reason":null,"denied_actions":[],"structured_output":{"verdict":"REVISE","summary":"sec"}}`}, nil
					}
				}
			}
			return runner.CommandResult{Stdout: `{"status":"SUCCESS","finished_reason":null,"denied_actions":[],"structured_output":{"verdict":"PASS","summary":"code"}}`}, nil
		},
	}
	var out bytes.Buffer
	err := review.Run(t.Context(), newState(home, r, &out), review.Options{
		Mode:             "code",
		Agents:           []string{"code", "security", "code"},
		Base:             "origin/main",
		SkipContextCheck: true,
		AsJSON:           true,
		Cwd:              repo,
	})
	if err != nil {
		t.Fatalf("parallel review failed: %v", err)
	}
	if !sawMergeBase {
		t.Fatal("expected git merge-base call for --base")
	}
	slices.Sort(sawAgents)
	if diff := cmp.Diff([]string{"fmind-review-code", "fmind-review-security"}, sawAgents); diff != "" {
		t.Fatalf("agent fan-out mismatch (-want +got):\n%s", diff)
	}
	var rep struct {
		Verdict string           `json:"verdict"`
		Agents  []map[string]any `json:"agents"`
	}
	if uerr := json.Unmarshal(out.Bytes(), &rep); uerr != nil || rep.Verdict != "REVISE" || len(rep.Agents) != 2 {
		t.Fatalf("unexpected aggregated report: %v %+v (%s)", uerr, rep, out.String())
	}
}

func TestCodeModeContextBudgetFailsClosedWhenExceeded(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "AGENTS.md"), []byte(strings.Repeat("a", 21000)), 0o600); err != nil {
		t.Fatal(err)
	}
	r := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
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
	r := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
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
	if !slices.Contains(settings.Permissions.Deny, "read_file(/secret)") || !slices.Contains(settings.Permissions.Deny, "read_url(localhost)") {
		t.Fatalf("merged deny missing expected entries: %v", settings.Permissions.Deny)
	}
	sorted := slices.Clone(settings.Permissions.Deny)
	slices.Sort(sorted)
	sorted = slices.Compact(sorted)
	if diff := cmp.Diff(sorted, settings.Permissions.Deny); diff != "" {
		t.Fatalf("deny rules not sorted/unique:\n%s", diff)
	}

	// Non-empty denied_actions fails closed.
	rDenied := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
		RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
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

	// Non-string entries in permissions.deny are skipped while valid strings are preserved.
	if err := os.WriteFile(settingsPath, []byte(`{"permissions":{"deny":["read_file(/keep)",123,null,true,{"nested":"x"}]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	gotSettings = ""
	if err := review.Run(t.Context(), newState(home, r, &out), review.Options{
		Mode:    "factcheck",
		Model:   "gemini-helium",
		Extract: extract,
	}); err != nil {
		t.Fatalf("factcheck with mixed deny entries failed: %v", err)
	}
	settings.Permissions.Deny = nil
	if err := json.Unmarshal([]byte(gotSettings), &settings); err != nil {
		t.Fatalf("invalid merged settings for mixed deny: %v (%s)", err, gotSettings)
	}
	if !slices.Contains(settings.Permissions.Deny, "read_file(/keep)") {
		t.Fatalf("mixed deny dropped valid string entry: %v", settings.Permissions.Deny)
	}
}

func TestPreflightCaseInsensitiveAndSiblingRoots(t *testing.T) {
	t.Parallel()
	cases := []string{
		".agents/Plugins.json",
		".agents/rules/custom.md",
		".agents/rules.json",
		".agents/skills.json",
		".agents/workflows/deploy.md",
		".agents/workflows.json",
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
			r := &testkit.FakeRunner{
				Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
				RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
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
			err := review.Run(t.Context(), newState(t.TempDir(), &testkit.FakeRunner{Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"}}, &out), review.Options{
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
			r := &testkit.FakeRunner{
				Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
				RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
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
		r := &testkit.FakeRunner{
			Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
			RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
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

func TestPreflightRejectsUnreadableCustomizationDir(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root bypasses 0111 directory read permissions")
	}
	repo := t.TempDir()
	agentsDir := filepath.Join(repo, ".agents")
	if err := os.MkdirAll(agentsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(agentsDir, 0o111); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(agentsDir, 0o755) })

	r := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[0] == "git" && slices.Contains(args, "rev-parse") {
				return runner.CommandResult{Stdout: repo + "\n"}, nil
			}
			t.Fatal("agy must not run when .agents is unreadable")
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
	if err == nil || !strings.Contains(err.Error(), "refusing unreadable repo agent path") {
		t.Fatalf("expected unreadable customization dir refusal, got %v", err)
	}
}

func TestAgyFailureRedactsSecretsAndPreservesUTF8(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	tok := "ghp_" + "A1b2C3d4E5f6G7h8I9j0K1l2M3n4O5p6Q7r8"
	longUTF8 := "\x1b[31m" + strings.Repeat("é", 420) + " " + tok + "\x1b[0m"
	r := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[0] == "git" {
				if slices.Contains(args, "rev-parse") {
					if slices.Contains(args, "HEAD^{commit}") {
						return runner.CommandResult{ReturnCode: 1}, nil
					}
					return runner.CommandResult{Stdout: repo + "\n"}, nil
				}
				return runner.CommandResult{}, nil
			}
			return runner.CommandResult{ReturnCode: 1, Stderr: longUTF8}, nil
		},
	}
	var out bytes.Buffer
	err := review.Run(t.Context(), newState(t.TempDir(), r, &out), review.Options{
		Mode:             "code",
		Model:            "gemini-helium",
		SkipContextCheck: true,
		Cwd:              repo,
	})
	if err == nil {
		t.Fatal("expected error on non-zero agy exit")
	}
	msg := err.Error()
	if strings.Contains(msg, "\x1b") || strings.Contains(msg, tok) {
		t.Fatalf("error leaked ANSI or token: %q", msg)
	}
	if strings.ContainsRune(msg, '\uFFFD') {
		t.Fatalf("error split multibyte UTF-8 rune: %q", msg)
	}

	// Secret in stderr on shorter output is redacted.
	rShort := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[0] == "git" {
				if slices.Contains(args, "rev-parse") {
					if slices.Contains(args, "HEAD^{commit}") {
						return runner.CommandResult{ReturnCode: 1}, nil
					}
					return runner.CommandResult{Stdout: repo + "\n"}, nil
				}
				return runner.CommandResult{}, nil
			}
			return runner.CommandResult{ReturnCode: 2, Stderr: "auth failed: https://u:s3cr3t@example.com " + tok}, nil
		},
	}
	err = review.Run(t.Context(), newState(t.TempDir(), rShort, &out), review.Options{
		Mode:             "code",
		Model:            "gemini-helium",
		SkipContextCheck: true,
		Cwd:              repo,
	})
	if err == nil || strings.Contains(err.Error(), "s3cr3t") || strings.Contains(err.Error(), tok) || !strings.Contains(err.Error(), "<redacted>") {
		t.Fatalf("expected redacted agy failure, got %v", err)
	}
}

func TestMissingAgyValidatePayloadCachedDiffExtractAndSchema(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	var out bytes.Buffer

	// Missing agy on PATH.
	err := review.Run(t.Context(), newState(t.TempDir(), &testkit.FakeRunner{Bins: map[string]string{}}, &out), review.Options{
		Mode:  "code",
		Model: "gemini-helium",
		Cwd:   repo,
	})
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected missing agy error, got %v", err)
	}

	// Unborn HEAD falls back to git diff --cached and custom --schema is passed through.
	schemaPath := filepath.Join(t.TempDir(), "custom.schema.json")
	if err := os.WriteFile(schemaPath, []byte(`{"type":"object"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var sawCached bool
	var gotSchema string
	rUnborn := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[0] == "git" {
				if slices.Contains(args, "rev-parse") {
					if slices.Contains(args, "HEAD^{commit}") {
						return runner.CommandResult{ReturnCode: 1}, nil
					}
					return runner.CommandResult{Stdout: repo + "\n"}, nil
				}
				if slices.Contains(args, "HEAD") {
					return runner.CommandResult{ReturnCode: 128, Stderr: "fatal: ambiguous argument 'HEAD'"}, nil
				}
				if slices.Contains(args, "--cached") {
					sawCached = true
					return runner.CommandResult{Stdout: "diff --git a/x b/x\n"}, nil
				}
				return runner.CommandResult{}, nil
			}
			for i := range len(args) - 1 {
				if args[i] == "--json-schema" {
					gotSchema = args[i+1]
				}
			}
			return runner.CommandResult{Stdout: `{"status":"SUCCESS","finished_reason":null,"denied_actions":[],"structured_output":{"verdict":"PASS"}}`}, nil
		},
	}
	if err := review.Run(t.Context(), newState(t.TempDir(), rUnborn, &out), review.Options{
		Mode:             "code",
		Model:            "gemini-helium",
		Schema:           schemaPath,
		SkipContextCheck: true,
		Cwd:              repo,
	}); err != nil {
		t.Fatalf("unborn HEAD fallback failed: %v", err)
	}
	if !sawCached || filepath.Base(gotSchema) != "review.schema.json" || gotSchema == fsx.EvalReal(schemaPath) {
		t.Fatalf("sawCached=%v gotSchema=%q (want true, staged review.schema.json distinct from %q)", sawCached, gotSchema, schemaPath)
	}

	// Missing custom --schema fails closed.
	if err := review.Run(t.Context(), newState(t.TempDir(), rUnborn, &out), review.Options{
		Mode:             "code",
		Model:            "gemini-helium",
		Schema:           filepath.Join(t.TempDir(), "missing.json"),
		SkipContextCheck: true,
		Cwd:              repo,
	}); err == nil || !strings.Contains(err.Error(), "schema file not found") {
		t.Fatalf("expected missing schema error, got %v", err)
	}

	// Symlinked ancestor dir on --extract fails closed.
	realDir := filepath.Join(t.TempDir(), "real")
	symDir := filepath.Join(t.TempDir(), "symdir")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realDir, "extract.md"), []byte("# Claim\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realDir, symDir); err != nil {
		t.Fatal(err)
	}
	if err := review.Run(t.Context(), newState(t.TempDir(), rUnborn, &out), review.Options{
		Mode:    "factcheck",
		Model:   "gemini-helium",
		Extract: filepath.Join(symDir, "extract.md"),
	}); err == nil || !strings.Contains(err.Error(), "symlinked directory") {
		t.Fatalf("expected symlinked ancestor refusal, got %v", err)
	}

	// Abnormal agy payloads fail closed.
	for _, tc := range []struct {
		name    string
		payload string
		want    string
	}{
		{"bad_json", "{oops", "invalid JSON"},
		{"trailing_garbage", `{"status":"SUCCESS","finished_reason":null,"structured_output":{"verdict":"PASS"}} trailing`, "trailing tokens"},
		{"non_object", `["x"]`, "not a JSON object"},
		{"bad_status", `{"status":"ERROR"}`, `status is "ERROR"`},
		{"finished_reason", `{"status":"SUCCESS","finished_reason":"MAX_TOKENS"}`, "finished abnormally"},
		{"missing_output", `{"status":"SUCCESS","finished_reason":null}`, "structured_output.verdict"},
		{"invalid_verdict", `{"status":"SUCCESS","finished_reason":null,"structured_output":{"verdict":"MAYBE"}}`, "structured_output.verdict"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rBad := &testkit.FakeRunner{
				Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
				RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
					if args[0] == "git" {
						if slices.Contains(args, "rev-parse") {
							return runner.CommandResult{Stdout: repo + "\n"}, nil
						}
						return runner.CommandResult{}, nil
					}
					return runner.CommandResult{Stdout: tc.payload}, nil
				},
			}
			var b bytes.Buffer
			err := review.Run(t.Context(), newState(t.TempDir(), rBad, &b), review.Options{
				Mode:             "code",
				Model:            "gemini-helium",
				SkipContextCheck: true,
				Cwd:              repo,
			})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("%s: got %v, want substring %q", tc.name, err, tc.want)
			}
		})
	}
}

func TestCodeModeCapturesManifestAndRootDocs(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		rootDocs []string
		wantDocs string
	}{
		{"with_root_docs", []string{"AGENTS.md", "SECURITY.md"}, "Root docs present: AGENTS.md, SECURITY.md."},
		{"no_root_docs", nil, "Root docs present: none."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repo := t.TempDir()
			for _, doc := range tc.rootDocs {
				if err := os.WriteFile(filepath.Join(repo, doc), []byte("# doc\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			// Put a directory named DESIGN.md to ensure only regular files count.
			if err := os.Mkdir(filepath.Join(repo, "DESIGN.md"), 0o755); err != nil {
				t.Fatal(err)
			}
			var gotPrompt string
			var gotManifest string
			var sawLsFiles bool
			r := &testkit.FakeRunner{
				Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
				RunFn: func(args []string, opts runner.RunOptions) (runner.CommandResult, error) {
					if args[0] == "git" {
						if slices.Contains(args, "rev-parse") {
							return runner.CommandResult{Stdout: repo + "\n"}, nil
						}
						if slices.Contains(args, "ls-files") {
							sawLsFiles = slices.Contains(args, "core.quotepath=false") && slices.Contains(opts.UnsetEnv, "GIT_DIR")
							return runner.CommandResult{Stdout: "README.md\nsrc/app.go\n"}, nil
						}
						return runner.CommandResult{Stdout: ""}, nil
					}
					for i := range len(args) - 1 {
						if args[i] == "-p" {
							gotPrompt = args[i+1]
						}
						if args[i] == "--add-dir" {
							data, err := os.ReadFile(filepath.Join(args[i+1], "manifest.txt"))
							if err != nil {
								t.Fatalf("read manifest.txt: %v", err)
							}
							gotManifest = string(data)
						}
					}
					return runner.CommandResult{Stdout: `{"status":"SUCCESS","finished_reason":null,"denied_actions":[],"structured_output":{"verdict":"PASS"}}`}, nil
				},
			}
			var out bytes.Buffer
			if err := review.Run(t.Context(), newState(t.TempDir(), r, &out), review.Options{
				Mode:             "code",
				Model:            "gemini-helium",
				SkipContextCheck: true,
				Cwd:              repo,
			}); err != nil {
				t.Fatalf("review.Run failed: %v", err)
			}
			if !sawLsFiles {
				t.Fatal("expected git -c core.quotepath=false ls-files with LocalGitEnvVars unset")
			}
			if gotManifest != "README.md\nsrc/app.go\n" {
				t.Fatalf("manifest.txt = %q, want %q", gotManifest, "README.md\nsrc/app.go\n")
			}
			if !strings.Contains(gotPrompt, "manifest.txt") {
				t.Fatalf("prompt missing manifest.txt: %s", gotPrompt)
			}
			if !strings.Contains(gotPrompt, tc.wantDocs) {
				t.Fatalf("prompt missing %q: %s", tc.wantDocs, gotPrompt)
			}
		})
	}
}

func TestCodeModeTruncatesManifestAndFailsClosedOnLsFilesError(t *testing.T) {
	t.Parallel()
	t.Run("truncates_over_2000_lines", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		var b strings.Builder
		for i := range 2050 {
			b.WriteString("pkg/file_")
			b.WriteString(strings.Repeat("0", 4))
			b.WriteString(".go\n")
			_ = i
		}
		var gotManifest string
		r := &testkit.FakeRunner{
			Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
			RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
				if args[0] == "git" {
					if slices.Contains(args, "rev-parse") {
						return runner.CommandResult{Stdout: repo + "\n"}, nil
					}
					if slices.Contains(args, "ls-files") {
						return runner.CommandResult{Stdout: b.String()}, nil
					}
					return runner.CommandResult{}, nil
				}
				for i := range len(args) - 1 {
					if args[i] == "--add-dir" {
						data, err := os.ReadFile(filepath.Join(args[i+1], "manifest.txt"))
						if err != nil {
							t.Fatalf("read manifest.txt: %v", err)
						}
						gotManifest = string(data)
					}
				}
				return runner.CommandResult{Stdout: `{"status":"SUCCESS","finished_reason":null,"denied_actions":[],"structured_output":{"verdict":"PASS"}}`}, nil
			},
		}
		var out bytes.Buffer
		if err := review.Run(t.Context(), newState(t.TempDir(), r, &out), review.Options{
			Mode:             "code",
			Model:            "gemini-helium",
			SkipContextCheck: true,
			Cwd:              repo,
		}); err != nil {
			t.Fatalf("review.Run failed: %v", err)
		}
		lines := strings.Split(strings.TrimSuffix(gotManifest, "\n"), "\n")
		if len(lines) != 2001 {
			t.Fatalf("manifest line count = %d, want 2001 (2000 entries + truncation note)", len(lines))
		}
		if lines[2000] != "# ... truncated after 2000 tracked files" {
			t.Fatalf("unexpected truncation line: %q", lines[2000])
		}
	})

	t.Run("fails_closed_on_ls_files_error", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		r := &testkit.FakeRunner{
			Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
			RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
				if args[0] == "git" {
					if slices.Contains(args, "rev-parse") {
						return runner.CommandResult{Stdout: repo + "\n"}, nil
					}
					if slices.Contains(args, "ls-files") {
						return runner.CommandResult{ReturnCode: 128, Stderr: "\x1b[31mindex corrupt\x1b[0m\nsecond line"}, nil
					}
					return runner.CommandResult{}, nil
				}
				t.Fatal("agy must not run when git ls-files fails")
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
		if err == nil || !strings.Contains(err.Error(), "git ls-files failed") || !strings.Contains(err.Error(), "index corrupt") {
			t.Fatalf("expected sanitized git ls-files failure, got %v", err)
		}
		if strings.Contains(err.Error(), "\x1b") || strings.Contains(err.Error(), "\n") {
			t.Fatalf("git ls-files error leaked ANSI or newline: %q", err.Error())
		}
	})
}

func TestAllowRepoMCPContract(t *testing.T) {
	t.Parallel()
	newRepoRunner := func(repo string, failIfAgy bool) *testkit.FakeRunner {
		return &testkit.FakeRunner{
			Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
			RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
				if args[0] == "git" {
					if slices.Contains(args, "rev-parse") {
						return runner.CommandResult{Stdout: repo + "\n"}, nil
					}
					return runner.CommandResult{}, nil
				}
				if failIfAgy {
					t.Fatal("agy must not run when preflight refuses repo")
				}
				return runner.CommandResult{Stdout: `{"status":"SUCCESS","finished_reason":null,"denied_actions":[],"structured_output":{"verdict":"PASS"}}`}, nil
			},
		}
	}

	t.Run("default_refuses_root_mcp", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		mcp := filepath.Join(repo, ".agents", "mcp_config.json")
		if err := os.MkdirAll(filepath.Dir(mcp), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(mcp, []byte(`{"mcpServers":{}}`), 0o600); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		err := review.Run(t.Context(), newState(t.TempDir(), newRepoRunner(repo, true), &out), review.Options{
			Mode:             "code",
			Agents:           []string{"code"},
			SkipContextCheck: true,
			Cwd:              repo,
		})
		if err == nil || !strings.Contains(err.Error(), "refusing untrusted repo agent path") {
			t.Fatalf("expected default refusal of mcp_config.json, got %v", err)
		}
	})

	t.Run("allows_valid_root_mcp_with_builtin_agents", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		mcp := filepath.Join(repo, ".agents", "mcp_config.json")
		if err := os.MkdirAll(filepath.Dir(mcp), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(mcp, []byte(`{"mcpServers":{}}`), 0o600); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		err := review.Run(t.Context(), newState(t.TempDir(), newRepoRunner(repo, false), &out), review.Options{
			Mode:             "code",
			Agents:           []string{"code", "security"},
			SkipContextCheck: true,
			AllowRepoMCP:     true,
			Cwd:              repo,
		})
		if err != nil {
			t.Fatalf("expected --allow-repo-mcp to pass with valid root mcp_config.json, got %v", err)
		}
	})

	t.Run("rejects_custom_agent_and_factcheck", func(t *testing.T) {
		t.Parallel()
		var out bytes.Buffer
		st := newState(t.TempDir(), &testkit.FakeRunner{Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"}}, &out)
		for _, tc := range []review.Options{
			{Mode: "code", Agents: []string{"custom-agent"}, AllowRepoMCP: true},
			{Mode: "factcheck", Extract: "/tmp/x.md", AllowRepoMCP: true},
		} {
			if _, ok := errors.AsType[*errs.UsageError](review.Run(t.Context(), st, tc)); !ok {
				t.Fatalf("expected UsageError for %+v", tc)
			}
		}
	})

	t.Run("rejects_symlink_invalid_json_nested_and_siblings", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			name  string
			setup func(t *testing.T, repo string)
			cwd   func(repo string) string
		}{
			{
				name: "symlink_mcp",
				setup: func(t *testing.T, repo string) {
					t.Helper()
					realFile := filepath.Join(t.TempDir(), "mcp.json")
					if err := os.WriteFile(realFile, []byte(`{}`), 0o600); err != nil {
						t.Fatal(err)
					}
					dir := filepath.Join(repo, ".agents")
					if err := os.MkdirAll(dir, 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(realFile, filepath.Join(dir, "mcp_config.json")); err != nil {
						t.Fatal(err)
					}
				},
			},
			{
				name: "invalid_json",
				setup: func(t *testing.T, repo string) {
					t.Helper()
					mcp := filepath.Join(repo, ".agents", "mcp_config.json")
					if err := os.MkdirAll(filepath.Dir(mcp), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(mcp, []byte(`{bad`), 0o600); err != nil {
						t.Fatal(err)
					}
				},
			},
			{
				name: "nested_subdir_mcp",
				setup: func(t *testing.T, repo string) {
					t.Helper()
					mcp := filepath.Join(repo, "sub", ".agents", "mcp_config.json")
					if err := os.MkdirAll(filepath.Dir(mcp), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(mcp, []byte(`{}`), 0o600); err != nil {
						t.Fatal(err)
					}
				},
				cwd: func(repo string) string { return filepath.Join(repo, "sub") },
			},
			{
				name: "hooks_still_refused",
				setup: func(t *testing.T, repo string) {
					t.Helper()
					dir := filepath.Join(repo, ".agents")
					if err := os.MkdirAll(dir, 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(dir, "mcp_config.json"), []byte(`{}`), 0o600); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(dir, "hooks.json"), []byte(`{}`), 0o600); err != nil {
						t.Fatal(err)
					}
				},
			},
			{
				name: "sibling_dot_agent_refused",
				setup: func(t *testing.T, repo string) {
					t.Helper()
					mcp := filepath.Join(repo, ".agent", "mcp_config.json")
					if err := os.MkdirAll(filepath.Dir(mcp), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(mcp, []byte(`{}`), 0o600); err != nil {
						t.Fatal(err)
					}
				},
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				repo := t.TempDir()
				tc.setup(t, repo)
				cwd := repo
				if tc.cwd != nil {
					cwd = tc.cwd(repo)
				}
				var out bytes.Buffer
				err := review.Run(t.Context(), newState(t.TempDir(), newRepoRunner(repo, true), &out), review.Options{
					Mode:             "code",
					Agents:           []string{"code"},
					SkipContextCheck: true,
					AllowRepoMCP:     true,
					Cwd:              cwd,
				})
				if err == nil {
					t.Fatalf("expected --allow-repo-mcp to refuse case %s", tc.name)
				}
			})
		}
	})
}

func TestPreflightErrorsAndLockfileDiffExclusion(t *testing.T) {
	t.Parallel()

	// Non-git directory returns NotGitWorkTreeError with recovery hint.
	nonGit := t.TempDir()
	rNonGit := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
		RunFn: func(_ []string, _ runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{ReturnCode: 128, Stderr: "fatal: not a git repository (or any of the parent directories): .git"}, nil
		},
	}
	err := review.Run(t.Context(), newState(t.TempDir(), rNonGit, &bytes.Buffer{}), review.Options{
		Mode:             "code",
		Agents:           []string{"code"},
		SkipContextCheck: true,
		Cwd:              nonGit,
	})
	if _, ok := errors.AsType[*errs.NotGitWorkTreeError](err); !ok {
		t.Fatalf("expected NotGitWorkTreeError outside git repo, got %T: %v", err, err)
	}

	// .agents/mcp_config.json without --allow-repo-mcp returns conflict CodedError mentioning --allow-repo-mcp.
	repo := t.TempDir()
	mcp := filepath.Join(repo, ".agents", "mcp_config.json")
	if err := os.MkdirAll(filepath.Dir(mcp), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mcp, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	err = review.Run(t.Context(), newState(t.TempDir(), &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if slices.Contains(args, "rev-parse") {
				return runner.CommandResult{Stdout: repo + "\n"}, nil
			}
			return runner.CommandResult{}, nil
		},
	}, &bytes.Buffer{}), review.Options{
		Mode:             "code",
		Agents:           []string{"code"},
		SkipContextCheck: true,
		Cwd:              repo,
	})
	if ce, ok := errors.AsType[*errs.CodedError](err); !ok || ce.Code != "conflict" || !strings.Contains(ce.Hint, "--allow-repo-mcp") {
		t.Fatalf("expected conflict CodedError with --allow-repo-mcp hint, got %T: %v", err, err)
	}

	// Real git repo: modified mise.lock is excluded from working.diff while main.go is kept, and files.txt lists both.
	gitRepo := t.TempDir()
	gitBin := testkit.RequireNativeBinary(t, "git")
	home := t.TempDir()
	gitEnv := testkit.CleanGitEnv(home, "")
	runGit := func(args ...string) {
		t.Helper()
		res := testkit.Run(t, testkit.RunOpts{Dir: gitRepo, Env: gitEnv}, gitBin, args...)
		if res.ExitCode != 0 {
			t.Fatalf("git %v failed (%d): %s%s", args, res.ExitCode, res.Stdout, res.Stderr)
		}
	}
	if err := os.WriteFile(filepath.Join(gitRepo, "main.go"), []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitRepo, "mise.lock"), []byte("old-lock-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit("init", "-b", "main")
	runGit("-c", "user.name=T", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "add", ".")
	runGit("-c", "user.name=T", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-m", "init")
	if err := os.WriteFile(filepath.Join(gitRepo, "main.go"), []byte("package main\nfunc ok() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitRepo, "mise.lock"), []byte("new-lock-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var diffBody, filesBody string
	realRunner := runner.NewOSRunner()
	wrapped := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
		RunFn: func(args []string, opts runner.RunOptions) (runner.CommandResult, error) {
			if args[0] == "git" {
				return realRunner.Run(t.Context(), args, opts)
			}
			for i, a := range args {
				if a == "--add-dir" && i+1 < len(args) {
					db, _ := os.ReadFile(filepath.Join(args[i+1], "working.diff"))
					fb, _ := os.ReadFile(filepath.Join(args[i+1], "files.txt"))
					diffBody, filesBody = string(db), string(fb)
				}
			}
			return runner.CommandResult{Stdout: `{"status":"SUCCESS","finished_reason":null,"denied_actions":[],"structured_output":{"verdict":"PASS"}}`}, nil
		},
	}
	if err := review.Run(t.Context(), newState(home, wrapped, &bytes.Buffer{}), review.Options{
		Mode:             "code",
		Agents:           []string{"code"},
		SkipContextCheck: true,
		Cwd:              gitRepo,
	}); err != nil {
		t.Fatalf("review.Run on real repo failed: %v", err)
	}
	if !strings.Contains(diffBody, "func ok()") || strings.Contains(diffBody, "new-lock-token") {
		t.Fatalf("working.diff should keep main.go and exclude mise.lock:\n%s", diffBody)
	}
	if !strings.Contains(filesBody, "mise.lock") || !strings.Contains(filesBody, "main.go") {
		t.Fatalf("files.txt should still list both files:\n%s", filesBody)
	}
}

func TestReviewConfigDefaultsAndOverrides(t *testing.T) {
	t.Parallel()

	runWith := func(t *testing.T, yamlBody string, opts review.Options) ([]string, error) {
		t.Helper()
		home := t.TempDir()
		repo := t.TempDir()
		cfgDir := filepath.Join(home, ".config")
		if err := os.MkdirAll(cfgDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if yamlBody != "" {
			if err := os.WriteFile(filepath.Join(cfgDir, "dot.yaml"), []byte(yamlBody), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		var agyArgs []string
		r := &testkit.FakeRunner{
			Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
			RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
				if args[0] == "git" {
					if slices.Contains(args, "rev-parse") {
						return runner.CommandResult{Stdout: repo + "\n"}, nil
					}
					return runner.CommandResult{Stdout: ""}, nil
				}
				agyArgs = args
				return runner.CommandResult{Stdout: `{"status":"SUCCESS","finished_reason":null,"denied_actions":[],"structured_output":{"verdict":"PASS"}}`}, nil
			},
		}
		opts.Mode = "code"
		opts.SkipContextCheck = true
		opts.Cwd = repo
		var out bytes.Buffer
		err := review.Run(t.Context(), newState(home, r, &out), opts)
		return agyArgs, err
	}

	argVal := func(args []string, flag string) (string, bool) {
		for i := range len(args) - 1 {
			if args[i] == flag {
				return args[i+1], true
			}
		}
		return "", false
	}

	t.Run("dot_yaml_defaults_apply", func(t *testing.T) {
		t.Parallel()
		args, err := runWith(t, "review:\n  model: gemini-neon\n  effort: high\n  timeout: 12m\n", review.Options{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if m, _ := argVal(args, "--model"); m != "gemini-neon" {
			t.Fatalf("model = %q, want gemini-neon (args=%v)", m, args)
		}
		if e, _ := argVal(args, "--effort"); e != "high" {
			t.Fatalf("effort = %q, want high (args=%v)", e, args)
		}
		if to, _ := argVal(args, "--print-timeout"); to != "12m" {
			t.Fatalf("timeout = %q, want 12m (args=%v)", to, args)
		}
	})

	t.Run("cli_flags_override_dot_yaml", func(t *testing.T) {
		t.Parallel()
		args, err := runWith(t, "review:\n  model: gemini-neon\n  effort: high\n  timeout: 12m\n", review.Options{
			Model:   "gemini-hydrogen",
			Effort:  "low",
			Timeout: "5m",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if m, _ := argVal(args, "--model"); m != "gemini-hydrogen" {
			t.Fatalf("model = %q, want gemini-hydrogen", m)
		}
		if e, _ := argVal(args, "--effort"); e != "low" {
			t.Fatalf("effort = %q, want low", e)
		}
		if to, _ := argVal(args, "--print-timeout"); to != "5m" {
			t.Fatalf("timeout = %q, want 5m", to)
		}
	})

	t.Run("cli_suffixed_model_with_config_effort_omits_effort", func(t *testing.T) {
		t.Parallel()
		args, err := runWith(t, "review:\n  effort: high\n", review.Options{Model: "gemini-helium-low"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if m, _ := argVal(args, "--model"); m != "gemini-helium-low" {
			t.Fatalf("model = %q, want gemini-helium-low", m)
		}
		if _, hasEffort := argVal(args, "--effort"); hasEffort {
			t.Fatalf("expected --effort omitted for suffixed CLI model, got %v", args)
		}
	})

	t.Run("cli_unsuffixed_model_with_config_suffixed_model_defaults_effort", func(t *testing.T) {
		t.Parallel()
		args, err := runWith(t, "review:\n  model: gemini-neon-high\n", review.Options{Model: "gemini-helium"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if e, _ := argVal(args, "--effort"); e != "medium" {
			t.Fatalf("effort = %q, want medium (args=%v)", e, args)
		}
	})

	t.Run("cli_effort_conflicts_with_config_suffixed_model", func(t *testing.T) {
		t.Parallel()
		_, err := runWith(t, "review:\n  model: gemini-neon-high\n", review.Options{Effort: "low"})
		if _, ok := errors.AsType[*errs.UsageError](err); !ok {
			t.Fatalf("expected UsageError, got %T: %v", err, err)
		}
	})

	t.Run("invalid_dot_yaml_fails_closed", func(t *testing.T) {
		t.Parallel()
		_, err := runWith(t, "review:\n  effort: invalid\n", review.Options{})
		if err == nil || !strings.Contains(err.Error(), "validation error") {
			t.Fatalf("expected validation error, got %v", err)
		}
	})
}

func TestPrintSchema(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	st := &app.State{
		Home:   t.TempDir(),
		Runner: &testkit.FakeRunner{},
		Stdin:  strings.NewReader(""),
		Stdout: &out,
		Stderr: &bytes.Buffer{},
	}
	if err := review.Run(t.Context(), st, review.Options{PrintSchema: true}); err != nil {
		t.Fatalf("PrintSchema failed: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("PrintSchema emitted invalid JSON: %v\n%s", err, out.String())
	}
	if _, ok := doc["properties"]; !ok {
		t.Fatalf("PrintSchema missing schema properties: %s", out.String())
	}
	if _, ok := errors.AsType[*errs.UsageError](review.Run(t.Context(), st, review.Options{PrintSchema: true, Base: "main"})); !ok {
		t.Fatal("expected UsageError when combining PrintSchema with Base")
	}
}

func TestDefaultSchemaPathForwardedToAgy(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	extract := filepath.Join(tmp, "extract.md")
	if err := os.WriteFile(extract, []byte("# Claim\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var seenArgs []string
	st := &app.State{
		Home:   tmp,
		Stdin:  strings.NewReader(""),
		Stdout: &bytes.Buffer{},
		Stderr: &bytes.Buffer{},
		Runner: &testkit.FakeRunner{
			Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
			RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
				seenArgs = append([]string(nil), args...)
				return runner.CommandResult{Stdout: `{"status":"SUCCESS","finished_reason":null,"denied_actions":[],"structured_output":{"verdict":"PASS"}}`}, nil
			},
		},
	}
	if err := review.Run(t.Context(), st, review.Options{Mode: "factcheck", Extract: extract, SkipContextCheck: true}); err != nil {
		t.Fatal(err)
	}
	idx := slices.Index(seenArgs, "--json-schema")
	if idx < 0 || idx+1 >= len(seenArgs) || !strings.HasSuffix(seenArgs[idx+1], "review.schema.json") {
		t.Fatalf("expected embedded review.schema.json in agy args, got %v", seenArgs)
	}
}

func TestTextSummaryFailOnAndDryRun(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	home := t.TempDir()

	// Usage errors for invalid --fail-on and --print-schema conflicts.
	for _, tc := range []review.Options{
		{Mode: "code", FailOn: "warn"},
		{PrintSchema: true, DryRun: true},
		{PrintSchema: true, FailOn: "block"},
	} {
		var out bytes.Buffer
		if _, ok := errors.AsType[*errs.UsageError](review.Run(t.Context(), newState(home, &testkit.FakeRunner{Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"}}, &out), tc)); !ok {
			t.Fatalf("expected UsageError for %+v", tc)
		}
	}

	// Single-agent default text summary with findings, deletions, unverified, and --fail-on gating.
	singlePayload := `{"status":"SUCCESS","finished_reason":null,"denied_actions":[],"structured_output":{"verdict":"REVISE","summary":"needs cleanup","findings":[{"severity":"P1","id":"F-1","rule":"R1","loc":"a.go:10","conf":"high","issue":"unchecked err","evidence":"line 10","fix":"handle err"}],"deletions":["old.go"],"unverified":["live api"]}}`
	rSingle := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[0] == "git" {
				if slices.Contains(args, "rev-parse") {
					if slices.Contains(args, "HEAD^{commit}") {
						return runner.CommandResult{ReturnCode: 1}, nil
					}
					return runner.CommandResult{Stdout: repo + "\n"}, nil
				}
				return runner.CommandResult{Stdout: ""}, nil
			}
			return runner.CommandResult{Stdout: singlePayload}, nil
		},
	}

	var out bytes.Buffer
	// Default (no --fail-on) exits 0 and emits readable text summary.
	if err := review.Run(t.Context(), newState(home, rSingle, &out), review.Options{
		Mode: "code", SkipContextCheck: true, Cwd: repo,
	}); err != nil {
		t.Fatalf("single text review failed: %v", err)
	}
	for _, want := range []string{"REVISE review (fmind-review-code): needs cleanup", "SEVERITY", "F-1", "a.go:10", "unchecked err", "fix: handle err", "old.go", "live api"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in text summary:\n%s", want, out.String())
		}
	}

	// Quiet omits fix/deletions/unverified details.
	out.Reset()
	if err := review.Run(t.Context(), newState(home, rSingle, &out), review.Options{
		Mode: "code", SkipContextCheck: true, Quiet: true, Cwd: repo,
	}); err != nil {
		t.Fatalf("quiet text review failed: %v", err)
	}
	if strings.Contains(out.String(), "fix:") || strings.Contains(out.String(), "old.go") || strings.Contains(out.String(), "live api") {
		t.Fatalf("quiet summary leaked verbose sections:\n%s", out.String())
	}

	// --fail-on block passes on REVISE, while --fail-on revise exits 1 (SilentExitError).
	out.Reset()
	if err := review.Run(t.Context(), newState(home, rSingle, &out), review.Options{
		Mode: "code", SkipContextCheck: true, FailOn: "block", Cwd: repo,
	}); err != nil {
		t.Fatalf("--fail-on block should pass on REVISE, got %v", err)
	}
	out.Reset()
	err := review.Run(t.Context(), newState(home, rSingle, &out), review.Options{
		Mode: "code", SkipContextCheck: true, FailOn: "revise", AsJSON: true, Cwd: repo,
	})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 || !strings.Contains(out.String(), `"verdict":"REVISE"`) {
		t.Fatalf("--fail-on revise json = (err=%v, out=%q), want SilentExitError(1) with JSON verdict", err, out.String())
	}

	// Multi-agent text summary + combined findings table + --fail-on block exits 1 on BLOCK.
	rMulti := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[0] == "git" {
				if slices.Contains(args, "rev-parse") {
					if slices.Contains(args, "HEAD^{commit}") {
						return runner.CommandResult{ReturnCode: 1}, nil
					}
					return runner.CommandResult{Stdout: repo + "\n"}, nil
				}
				return runner.CommandResult{Stdout: ""}, nil
			}
			for i, a := range args {
				if a == "--agent" && i+1 < len(args) && args[i+1] == "fmind-review-security" {
					return runner.CommandResult{Stdout: `{"status":"SUCCESS","finished_reason":null,"denied_actions":[],"structured_output":{"verdict":"BLOCK","summary":"critical vuln","findings":[{"severity":"P0","id":"S-1","rule":"SEC1","loc":"auth.go:5","conf":"high","issue":"bypass","evidence":"e","fix":"f"}]}}`}, nil
				}
			}
			return runner.CommandResult{Stdout: `{"status":"SUCCESS","finished_reason":null,"denied_actions":[],"structured_output":{"verdict":"PASS","summary":"clean","findings":[]}}`}, nil
		},
	}
	out.Reset()
	err = review.Run(t.Context(), newState(home, rMulti, &out), review.Options{
		Mode: "code", Agents: []string{"code", "security"}, SkipContextCheck: true, FailOn: "block", Cwd: repo,
	})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("multi-agent --fail-on block expected SilentExitError(1), got %v", err)
	}
	for _, want := range []string{"BLOCK review (2 agents)", "AGENT", "fmind-review-code", "fmind-review-security", "S-1", "bypass"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in multi-agent text summary:\n%s", want, out.String())
		}
	}

	// --dry-run (code and factcheck, text and JSON) never executes agy.
	rDry := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[0] == "git" {
				if slices.Contains(args, "rev-parse") {
					if slices.Contains(args, "HEAD^{commit}") {
						return runner.CommandResult{ReturnCode: 1}, nil
					}
					return runner.CommandResult{Stdout: repo + "\n"}, nil
				}
				if slices.Contains(args, "diff") {
					return runner.CommandResult{Stdout: "diff --git a/x b/x\n"}, nil
				}
				return runner.CommandResult{Stdout: ""}, nil
			}
			t.Fatalf("agy must not run during --dry-run: %v", args)
			return runner.CommandResult{}, nil
		},
	}
	out.Reset()
	if err := review.Run(t.Context(), newState(home, rDry, &out), review.Options{
		Mode: "code", Agents: []string{"code", "security"}, SkipContextCheck: true, DryRun: true, AsJSON: true, Cwd: repo,
	}); err != nil {
		t.Fatalf("code dry-run json failed: %v", err)
	}
	var dryDoc struct {
		Mode          string     `json:"mode"`
		ReviewMode    string     `json:"review_mode"`
		EvidenceBytes int        `json:"evidence_bytes"`
		Commands      [][]string `json:"commands"`
	}
	if uerr := json.Unmarshal(out.Bytes(), &dryDoc); uerr != nil || dryDoc.Mode != "dry_run" || dryDoc.ReviewMode != "code" || dryDoc.EvidenceBytes == 0 || len(dryDoc.Commands) != 2 {
		t.Fatalf("unexpected code dry-run json: err=%v doc=%+v raw=%s", uerr, dryDoc, out.String())
	}

	extract := filepath.Join(t.TempDir(), "extract.md")
	if err := os.WriteFile(extract, []byte("# Facts\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := review.Run(t.Context(), newState(home, rDry, &out), review.Options{
		Mode: "factcheck", Extract: extract, DryRun: true,
	}); err != nil {
		t.Fatalf("factcheck dry-run text failed: %v", err)
	}
	if !strings.Contains(out.String(), "dry-run review (factcheck)") || !strings.Contains(out.String(), "fmind-review-factcheck") {
		t.Fatalf("unexpected factcheck dry-run text:\n%s", out.String())
	}
}

func TestCodeReviewBaselineDenyFloorAndSymlinkRejection(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(home); err == nil {
		home = resolved
	}
	repo := t.TempDir()
	r := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if slices.Contains(args, "rev-parse") {
				return runner.CommandResult{Stdout: repo + "\n"}, nil
			}
			if slices.Contains(args, "diff") {
				return runner.CommandResult{Stdout: "diff --git a/a b/a\n"}, nil
			}
			return runner.CommandResult{Stdout: ""}, nil
		},
	}

	// Absent ~/.gemini/antigravity-cli/settings.json still emits the full baseline deny floor.
	var out bytes.Buffer
	if err := review.Run(t.Context(), newState(home, r, &out), review.Options{
		Mode: "code", Agents: []string{"code"}, SkipContextCheck: true, DryRun: true, AsJSON: true, Cwd: repo,
	}); err != nil {
		t.Fatalf("code dry-run without settings.json failed: %v", err)
	}
	var dryDoc struct {
		Commands [][]string `json:"commands"`
	}
	if err := json.Unmarshal(out.Bytes(), &dryDoc); err != nil || len(dryDoc.Commands) != 1 {
		t.Fatalf("unexpected dry-run json: err=%v raw=%s", err, out.String())
	}
	var settingsJSON string
	for i := range len(dryDoc.Commands[0]) - 1 {
		if dryDoc.Commands[0][i] == "--settings" {
			settingsJSON = dryDoc.Commands[0][i+1]
		}
	}
	var settings struct {
		AllowNonWorkspaceAccess bool `json:"allowNonWorkspaceAccess"`
		Permissions             struct {
			Deny []string `json:"deny"`
		} `json:"permissions"`
	}
	if err := json.Unmarshal([]byte(settingsJSON), &settings); err != nil {
		t.Fatalf("invalid --settings json: %v (%s)", err, settingsJSON)
	}
	if settings.AllowNonWorkspaceAccess {
		t.Fatal("allowNonWorkspaceAccess must be false")
	}
	for _, want := range []string{"read_file(.env)", "read_file(.env.local)", "read_file(" + filepath.Join(home, ".ssh/id_ed25519") + ")"} {
		if !slices.Contains(settings.Permissions.Deny, want) {
			t.Fatalf("baseline deny missing %q: %v", want, settings.Permissions.Deny)
		}
	}

	// Symlinked settings.json fails closed.
	settingsPath := filepath.Join(home, ".gemini", "antigravity-cli", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "real-settings.json")
	if err := os.WriteFile(target, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, settingsPath); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := review.Run(t.Context(), newState(home, r, &out), review.Options{
		Mode: "code", Agents: []string{"code"}, SkipContextCheck: true, DryRun: true, Cwd: repo,
	}); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("expected symlink rejection for settings.json, got %v", err)
	}
}

func TestCodeModeRejectsFactcheckAndPreservesAgentAttribution(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		opts review.Options
	}{
		{"code_mode_factcheck", review.Options{Mode: "code", Agents: []string{"factcheck"}}},
		{"code_mode_factcheck_upper", review.Options{Mode: "code", Agents: []string{"FMIND-REVIEW-FACTCHECK"}}},
		{"empty_mode_factcheck", review.Options{Agents: []string{"fmind-review-factcheck"}}},
		{"mixed_code_and_factcheck", review.Options{Mode: "code", Agents: []string{"code", "factcheck"}}},
		{"allow_repo_mcp_factcheck", review.Options{Mode: "code", Agents: []string{"factcheck"}, AllowRepoMCP: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var out bytes.Buffer
			err := review.Run(t.Context(), newState(t.TempDir(), &testkit.FakeRunner{Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"}}, &out), tc.opts)
			if _, ok := errors.AsType[*errs.UsageError](err); !ok {
				t.Fatalf("expected *errs.UsageError for %s, got %T: %v", tc.name, err, err)
			}
		})
	}

	t.Run("spoofed_agent_field_overwritten", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		r := &testkit.FakeRunner{
			Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
			RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
				if args[0] == "git" {
					if slices.Contains(args, "rev-parse") {
						return runner.CommandResult{Stdout: repo + "\n"}, nil
					}
					return runner.CommandResult{}, nil
				}
				return runner.CommandResult{Stdout: `{"status":"SUCCESS","finished_reason":null,"denied_actions":[],"structured_output":{"verdict":"PASS","agent":"spoofed"}}`}, nil
			},
		}
		var out bytes.Buffer
		if err := review.Run(t.Context(), newState(t.TempDir(), r, &out), review.Options{
			Mode:             "code",
			Agents:           []string{"code", "security"},
			SkipContextCheck: true,
			AsJSON:           true,
			Cwd:              repo,
		}); err != nil {
			t.Fatalf("parallel review failed: %v", err)
		}
		var rep struct {
			Agents []struct {
				Agent string `json:"agent"`
			} `json:"agents"`
		}
		if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
			t.Fatal(err)
		}
		got := make([]string, len(rep.Agents))
		for i, a := range rep.Agents {
			got[i] = a.Agent
		}
		if diff := cmp.Diff([]string{"fmind-review-code", "fmind-review-security"}, got); diff != "" {
			t.Fatalf("agent attribution mismatch (-want +got):\n%s", diff)
		}
	})
}

func TestValidateAgentNamesAndStagedCustomSchema(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	for _, bad := range []string{"-flag", "dir/agent", `dir\agent`, "bad agent", strings.Repeat("a", 129)} {
		var out bytes.Buffer
		err := review.Run(t.Context(), newState(t.TempDir(), &testkit.FakeRunner{
			Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
		}, &out), review.Options{
			Mode:   "code",
			Agents: []string{bad},
			Cwd:    repo,
		})
		if _, ok := errors.AsType[*errs.UsageError](err); !ok {
			t.Fatalf("agent %q expected UsageError, got %v", bad, err)
		}
	}

	schemaDir := t.TempDir()
	schemaFile := filepath.Join(schemaDir, "custom.schema.json")
	const schemaBody = `{"type":"object","properties":{"verdict":{"type":"string"}}}`
	if err := os.WriteFile(schemaFile, []byte(schemaBody), 0o600); err != nil {
		t.Fatal(err)
	}
	var seenSchemaArg string
	var seenSchemaBytes string
	r := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[0] == "git" {
				if slices.Contains(args, "rev-parse") {
					if slices.Contains(args, "HEAD^{commit}") {
						return runner.CommandResult{ReturnCode: 1}, nil
					}
					return runner.CommandResult{Stdout: repo + "\n"}, nil
				}
				return runner.CommandResult{}, nil
			}
			for i := 0; i+1 < len(args); i++ {
				if args[i] == "--json-schema" {
					seenSchemaArg = args[i+1]
					b, rerr := os.ReadFile(seenSchemaArg)
					if rerr != nil {
						return runner.CommandResult{}, rerr
					}
					seenSchemaBytes = string(b)
				}
			}
			return runner.CommandResult{Stdout: `{"status":"SUCCESS","finished_reason":null,"denied_actions":[],"structured_output":{"verdict":"PASS"}}`}, nil
		},
	}
	var out bytes.Buffer
	if err := review.Run(t.Context(), newState(t.TempDir(), r, &out), review.Options{
		Mode:             "code",
		Schema:           schemaFile,
		SkipContextCheck: true,
		AsJSON:           true,
		Cwd:              repo,
	}); err != nil {
		t.Fatalf("review.Run with custom schema failed: %v", err)
	}
	if seenSchemaArg == "" || seenSchemaArg == schemaFile || filepath.Base(seenSchemaArg) != "review.schema.json" {
		t.Fatalf("expected staged schema inside workDir, got %q (orig %q)", seenSchemaArg, schemaFile)
	}
	if seenSchemaBytes != schemaBody {
		t.Fatalf("staged schema content = %q, want %q", seenSchemaBytes, schemaBody)
	}
}

func TestReviewJSONContractAndMultiAgentCustomSchema(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	home := t.TempDir()
	schemaFile := filepath.Join(t.TempDir(), "custom.json")
	if err := os.WriteFile(schemaFile, []byte(`{"type":"object","properties":{"verdict":{"type":"string"},"score":{"type":"integer"},"custom_note":{"type":"string"}},"required":["verdict"]}`), 0o600); err != nil {
		t.Fatal(err)
	}

	makeRunner := func(payloadFor func(agent string) string) *testkit.FakeRunner {
		return &testkit.FakeRunner{
			Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
			RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
				if args[0] == "git" {
					if slices.Contains(args, "rev-parse") {
						if slices.Contains(args, "HEAD^{commit}") {
							return runner.CommandResult{ReturnCode: 1}, nil
						}
						return runner.CommandResult{Stdout: repo + "\n"}, nil
					}
					return runner.CommandResult{Stdout: ""}, nil
				}
				agent := ""
				for i := 0; i+1 < len(args); i++ {
					if args[i] == "--agent" {
						agent = args[i+1]
					}
				}
				return runner.CommandResult{Stdout: payloadFor(agent)}, nil
			},
		}
	}

	// Non-quiet single-agent PASS JSON preserves required empty arrays and summary.
	rPass := makeRunner(func(string) string {
		return `{"status":"SUCCESS","finished_reason":null,"denied_actions":[],"structured_output":{"verdict":"PASS","summary":"clean","findings":[],"deletions":[],"unverified":[]}}`
	})
	var out bytes.Buffer
	if err := review.Run(t.Context(), newState(home, rPass, &out), review.Options{
		Mode: "code", SkipContextCheck: true, AsJSON: true, Cwd: repo,
	}); err != nil {
		t.Fatalf("single pass json failed: %v", err)
	}
	for _, want := range []string{`"verdict":"PASS"`, `"summary":"clean"`, `"findings":[]`, `"deletions":[]`, `"unverified":[]`} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("single PASS JSON missing %s: %s", want, out.String())
		}
	}

	// Non-quiet multi-agent PASS JSON preserves required empty arrays on every agent.
	out.Reset()
	if err := review.Run(t.Context(), newState(home, rPass, &out), review.Options{
		Mode: "code", Agents: []string{"code", "security"}, SkipContextCheck: true, AsJSON: true, Cwd: repo,
	}); err != nil {
		t.Fatalf("multi pass json failed: %v", err)
	}
	var multiPass struct {
		Verdict string           `json:"verdict"`
		Agents  []jsontext.Value `json:"agents"`
	}
	if err := json.Unmarshal(out.Bytes(), &multiPass); err != nil || len(multiPass.Agents) != 2 {
		t.Fatalf("unexpected multi pass json: err=%v out=%s", err, out.String())
	}
	for i, raw := range multiPass.Agents {
		s := string(raw)
		for _, want := range []string{`"summary":"clean"`, `"findings":[]`, `"deletions":[]`, `"unverified":[]`} {
			if !strings.Contains(s, want) {
				t.Fatalf("multi PASS agent[%d] missing %s: %s", i, want, s)
			}
		}
	}

	// Quiet JSON omits deletions, unverified, and finding evidence.
	rQuiet := makeRunner(func(string) string {
		return `{"status":"SUCCESS","finished_reason":null,"denied_actions":[],"structured_output":{"verdict":"REVISE","summary":"s","findings":[{"severity":"P1","id":"F1","rule":"R1","loc":"a.go:1","conf":"high","issue":"i","evidence":"secret-ev","fix":"fx"}],"deletions":["d.go"],"unverified":["u"]}}`
	})
	out.Reset()
	if err := review.Run(t.Context(), newState(home, rQuiet, &out), review.Options{
		Mode: "code", SkipContextCheck: true, AsJSON: true, Quiet: true, Cwd: repo,
	}); err != nil {
		t.Fatalf("quiet json failed: %v", err)
	}
	for _, forbid := range []string{`"deletions"`, `"unverified"`, `"evidence"`, "secret-ev"} {
		if strings.Contains(out.String(), forbid) {
			t.Fatalf("quiet JSON unexpectedly kept %s: %s", forbid, out.String())
		}
	}

	// Multi-agent custom --schema preserves extra fields and overwrites spoofed agent name.
	rCustom := makeRunner(func(agent string) string {
		if agent == "fmind-review-security" {
			return `{"status":"SUCCESS","finished_reason":null,"denied_actions":[],"structured_output":{"verdict":"PASS","agent":"spoofed","score":95,"custom_note":"ok"}}`
		}
		return `{"status":"SUCCESS","finished_reason":null,"denied_actions":[],"structured_output":{"verdict":"PASS","score":88,"custom_note":"lean"}}`
	})
	out.Reset()
	if err := review.Run(t.Context(), newState(home, rCustom, &out), review.Options{
		Mode: "code", Agents: []string{"code", "security"}, Schema: schemaFile, SkipContextCheck: true, AsJSON: true, Cwd: repo,
	}); err != nil {
		t.Fatalf("multi custom schema json failed: %v", err)
	}
	gotCustom := out.String()
	for _, want := range []string{`"score":95`, `"custom_note":"ok"`, `"agent":"fmind-review-security"`, `"score":88`, `"custom_note":"lean"`, `"agent":"fmind-review-code"`} {
		if !strings.Contains(gotCustom, want) {
			t.Fatalf("multi custom schema JSON missing %s: %s", want, gotCustom)
		}
	}
	if strings.Contains(gotCustom, "spoofed") {
		t.Fatalf("multi custom schema JSON kept spoofed agent: %s", gotCustom)
	}
}

func TestMultiHarnessPiCopilotLockfilesBaseUntrackedAndPartialMultiAgent(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	repo := filepath.Join(home, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}

	// Stage compiled Pi reviewer agent with YAML frontmatter.
	piAgentPath := filepath.Join(home, ".pi", "agent", "agents", "fmind-review-customrole.md")
	if err := os.MkdirAll(filepath.Dir(piAgentPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(piAgentPath, []byte("---\nname: fmind-review-customrole\ndescription: Custom role.\n---\n# Custom Audit Rubric\nCheck everything.\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// 1. Pi harness: dynamic alias, stripped frontmatter system prompt, read-only tools, fenced JSON output, lockfiles.diff & --base untracked files.
	var piArgs []string
	var stagedSystemPrompt string
	var filesContent string
	var lockDiffContent string
	rPi := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git", "pi": "/usr/bin/pi"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[0] == "git" {
				switch {
				case slices.Contains(args, "rev-parse"):
					return runner.CommandResult{Stdout: repo + "\n"}, nil
				case slices.Contains(args, "merge-base"):
					return runner.CommandResult{Stdout: "deadbeef\n"}, nil
				case slices.Contains(args, "--name-status"):
					return runner.CommandResult{Stdout: "M\tmain.go\n"}, nil
				case slices.Contains(args, "--others"):
					return runner.CommandResult{Stdout: "untracked.go\n"}, nil
				case slices.Contains(args, ":(glob)**/go.sum"):
					return runner.CommandResult{Stdout: "diff --git a/go.sum b/go.sum\n+mod v1.0.0\n"}, nil
				case slices.Contains(args, "diff"):
					return runner.CommandResult{Stdout: "diff --git a/main.go b/main.go\n+ok\n"}, nil
				default:
					return runner.CommandResult{Stdout: "main.go\n"}, nil
				}
			}
			piArgs = slices.Clone(args)
			for i, a := range args {
				if a == "--append-system-prompt" && i+1 < len(args) {
					if raw, err := os.ReadFile(args[i+1]); err == nil {
						stagedSystemPrompt = string(raw)
					}
					workDir := filepath.Dir(args[i+1])
					if raw, err := os.ReadFile(filepath.Join(workDir, "files.txt")); err == nil {
						filesContent = string(raw)
					}
					if raw, err := os.ReadFile(filepath.Join(workDir, "lockfiles.diff")); err == nil {
						lockDiffContent = string(raw)
					}
				}
			}
			return runner.CommandResult{Stdout: "```json\n{\"verdict\":\"PASS\",\"summary\":\"pi ok\",\"findings\":[]}\n```\n"}, nil
		},
	}
	var out bytes.Buffer
	if err := review.Run(t.Context(), newState(home, rPi, &out), review.Options{
		Harness: "pi", Mode: "code", Base: "origin/main", Agents: []string{"customrole"}, Effort: "none", SkipContextCheck: true, AsJSON: true, Cwd: repo,
	}); err != nil {
		t.Fatalf("pi review failed: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), `"verdict":"PASS"`) || !strings.Contains(out.String(), `"summary":"pi ok"`) {
		t.Fatalf("unexpected pi JSON output: %s", out.String())
	}
	joinedPi := strings.Join(piArgs, " ")
	for _, want := range []string{"--tools read,grep,find,ls", "--thinking off", "--no-mcp", "lockfiles.diff"} {
		if !strings.Contains(joinedPi, want) {
			t.Fatalf("pi args missing %q: %s", want, joinedPi)
		}
	}
	if strings.Contains(stagedSystemPrompt, "name: fmind-review-customrole") || !strings.Contains(stagedSystemPrompt, "# Custom Audit Rubric") {
		t.Fatalf("pi system prompt frontmatter not stripped properly: %q", stagedSystemPrompt)
	}
	if !strings.Contains(filesContent, "??\tuntracked.go") {
		t.Fatalf("expected untracked file in --base files.txt, got: %q", filesContent)
	}
	if !strings.Contains(lockDiffContent, "go.sum") {
		t.Fatalf("expected lockfiles.diff captured, got: %q", lockDiffContent)
	}

	// 2. Copilot harness: read-only tool policy, secret deny rules, strict JSON parsing, and factcheck rejection.
	var copilotArgs []string
	rCopilot := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git", "copilot": "/usr/bin/copilot"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[0] == "git" {
				if slices.Contains(args, "rev-parse") {
					if slices.Contains(args, "HEAD^{commit}") {
						return runner.CommandResult{ReturnCode: 1}, nil
					}
					return runner.CommandResult{Stdout: repo + "\n"}, nil
				}
				return runner.CommandResult{Stdout: ""}, nil
			}
			copilotArgs = slices.Clone(args)
			return runner.CommandResult{Stdout: `{"verdict":"REVISE","summary":"copilot found issue","findings":[]}`}, nil
		},
	}
	out.Reset()
	if err := review.Run(t.Context(), newState(home, rCopilot, &out), review.Options{
		Harness: "copilot", Mode: "code", Agents: []string{"security"}, Effort: "high", SkipContextCheck: true, AsJSON: true, Cwd: repo,
	}); err != nil {
		t.Fatalf("copilot review failed: %v\n%s", err, out.String())
	}
	joinedCopilot := strings.Join(copilotArgs, " ")
	for _, want := range []string{"--agent fmind-review-security", "--allow-tool read", "--deny-tool write", "--deny-tool shell", "--deny-tool url", "--deny-tool read(.env)", "--reasoning-effort high"} {
		if !strings.Contains(joinedCopilot, want) {
			t.Fatalf("copilot args missing %q: %s", want, joinedCopilot)
		}
	}
	if err := review.Run(t.Context(), newState(home, rCopilot, &out), review.Options{
		Harness: "copilot", Mode: "factcheck", Extract: "/tmp/x.md",
	}); err == nil || !strings.Contains(err.Error(), "only supported with --harness agy") {
		t.Fatalf("expected factcheck rejection on copilot, got %v", err)
	}

	// 3. Partial multi-agent preservation: one agent succeeds, one fails -> both reported, exit 1.
	rPartial := &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git", "agy": "/usr/bin/agy"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[0] == "git" {
				if slices.Contains(args, "rev-parse") {
					if slices.Contains(args, "HEAD^{commit}") {
						return runner.CommandResult{ReturnCode: 1}, nil
					}
					return runner.CommandResult{Stdout: repo + "\n"}, nil
				}
				return runner.CommandResult{Stdout: ""}, nil
			}
			for i, a := range args {
				if a == "--agent" && i+1 < len(args) && args[i+1] == "fmind-review-security" {
					return runner.CommandResult{ReturnCode: 1, Stderr: "upstream 503"}, nil
				}
			}
			return runner.CommandResult{Stdout: `{"status":"SUCCESS","finished_reason":null,"denied_actions":[],"structured_output":{"verdict":"REVISE","summary":"minor nits","findings":[]}}`}, nil
		},
	}
	out.Reset()
	err := review.Run(t.Context(), newState(home, rPartial, &out), review.Options{
		Mode: "code", Agents: []string{"code", "security"}, SkipContextCheck: true, AsJSON: true, Cwd: repo,
	})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("partial multi-agent expected SilentExitError(1), got %v", err)
	}
	var partialDoc struct {
		Verdict string               `json:"verdict"`
		Agents  []review.AgentReview `json:"agents"`
	}
	if uerr := json.Unmarshal(out.Bytes(), &partialDoc); uerr != nil {
		t.Fatalf("partial multi-agent JSON invalid: %v\n%s", uerr, out.String())
	}
	if partialDoc.Verdict != "REVISE" || len(partialDoc.Agents) != 2 || partialDoc.Agents[0].Verdict != "REVISE" || partialDoc.Agents[1].Verdict != "ERROR" || !strings.Contains(partialDoc.Agents[1].Error, "upstream 503") {
		t.Fatalf("unexpected partial multi-agent report: %+v", partialDoc)
	}

	// 4. Non-agy dot.yaml defaults (pi and copilot) apply when harness matches, and do not leak across harnesses.
	piCfgHome := t.TempDir()
	if err := os.MkdirAll(filepath.Join(piCfgHome, ".config"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(piCfgHome, ".pi", "agent", "agents"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(piCfgHome, ".pi", "agent", "agents", "fmind-review-code.md"), []byte("# Rubric\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(piCfgHome, ".config", "dot.yaml"), []byte("review:\n  harness: pi\n  model: sonnet\n  effort: high\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	piArgs = nil
	out.Reset()
	if err := review.Run(t.Context(), newState(piCfgHome, rPi, &out), review.Options{
		Mode: "code", SkipContextCheck: true, AsJSON: true, Cwd: repo,
	}); err != nil {
		t.Fatalf("pi dot.yaml defaults failed: %v\n%s", err, out.String())
	}
	if got := strings.Join(piArgs, " "); !strings.Contains(got, "--model sonnet") || !strings.Contains(got, "--thinking high") {
		t.Fatalf("pi dot.yaml model/effort not applied: %s", got)
	}
	// Switching CLI --harness copilot does not inherit pi's model/effort from dot.yaml, and accepts effort=max.
	copilotArgs = nil
	out.Reset()
	if err := review.Run(t.Context(), newState(piCfgHome, rCopilot, &out), review.Options{
		Harness: "copilot", Mode: "code", Effort: "max", SkipContextCheck: true, AsJSON: true, Cwd: repo,
	}); err != nil {
		t.Fatalf("copilot override from pi dot.yaml failed: %v\n%s", err, out.String())
	}
	if got := strings.Join(copilotArgs, " "); strings.Contains(got, "--model sonnet") || !strings.Contains(got, "--reasoning-effort max") {
		t.Fatalf("unexpected copilot args when overriding pi dot.yaml: %s", got)
	}

	// 5. Dry-run replaces temp workDir with <workDir> placeholder.
	out.Reset()
	if err := review.Run(t.Context(), newState(home, rCopilot, &out), review.Options{
		Harness: "copilot", Mode: "code", Agents: []string{"code"}, SkipContextCheck: true, DryRun: true, AsJSON: true, Cwd: repo,
	}); err != nil {
		t.Fatalf("copilot dry-run failed: %v", err)
	}
	if !strings.Contains(out.String(), "<workDir>") || strings.Contains(out.String(), "agy-code-") {
		t.Fatalf("dry-run leaked temp workDir path: %s", out.String())
	}
}
