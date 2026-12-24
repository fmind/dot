package review_test

import (
	"bytes"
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

	dotcli "github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/review"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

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
			err := review.Run(t.Context(), newState(t.TempDir(), &testkit.FakeRunner{Bins: map[string]string{"agy": "/usr/bin/agy"}}, &out), tc.opts)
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
	r := &testkit.FakeRunner{
		Bins: map[string]string{"agy": "/usr/bin/agy"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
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
		Bins: map[string]string{"agy": "/usr/bin/agy"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[0] == "git" {
				if slices.Contains(args, "rev-parse") {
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
		Bins: map[string]string{"agy": "/usr/bin/agy"},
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
		Bins: map[string]string{"agy": "/usr/bin/agy"},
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
	rDenied := &testkit.FakeRunner{
		Bins: map[string]string{"agy": "/usr/bin/agy"},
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
			r := &testkit.FakeRunner{
				Bins: map[string]string{"agy": "/usr/bin/agy"},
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
			err := review.Run(t.Context(), newState(t.TempDir(), &testkit.FakeRunner{Bins: map[string]string{"agy": "/usr/bin/agy"}}, &out), review.Options{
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
				Bins: map[string]string{"agy": "/usr/bin/agy"},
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
			Bins: map[string]string{"agy": "/usr/bin/agy"},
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
		Bins: map[string]string{"agy": "/usr/bin/agy"},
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
		Bins: map[string]string{"agy": "/usr/bin/agy"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[0] == "git" {
				if slices.Contains(args, "rev-parse") {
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
		Bins: map[string]string{"agy": "/usr/bin/agy"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[0] == "git" {
				if slices.Contains(args, "rev-parse") {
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
		Bins: map[string]string{"agy": "/usr/bin/agy"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[0] == "git" {
				if slices.Contains(args, "rev-parse") {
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
	if !sawCached || gotSchema != schemaPath {
		t.Fatalf("sawCached=%v gotSchema=%q (want true, %q)", sawCached, gotSchema, schemaPath)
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
		{"non_object", `["x"]`, "not a JSON object"},
		{"bad_status", `{"status":"ERROR"}`, `status is "ERROR"`},
		{"finished_reason", `{"status":"SUCCESS","finished_reason":"MAX_TOKENS"}`, "finished abnormally"},
		{"missing_output", `{"status":"SUCCESS","finished_reason":null}`, "structured_output.verdict"},
		{"invalid_verdict", `{"status":"SUCCESS","finished_reason":null,"structured_output":{"verdict":"MAYBE"}}`, "structured_output.verdict"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rBad := &testkit.FakeRunner{
				Bins: map[string]string{"agy": "/usr/bin/agy"},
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
				Bins: map[string]string{"agy": "/usr/bin/agy"},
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
			Bins: map[string]string{"agy": "/usr/bin/agy"},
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
			Bins: map[string]string{"agy": "/usr/bin/agy"},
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
			Bins: map[string]string{"agy": "/usr/bin/agy"},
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
		st := newState(t.TempDir(), &testkit.FakeRunner{Bins: map[string]string{"agy": "/usr/bin/agy"}}, &out)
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
