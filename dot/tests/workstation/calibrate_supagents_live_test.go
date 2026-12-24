//go:build live

package workstation_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json/v2"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fmind/dot/dot/internal/testkit"
)

type calCase struct {
	Role          string   `json:"role"`
	Kind          string   `json:"kind"`
	Filename      string   `json:"filename"`
	Content       *string  `json:"content"`
	ContentBase64 string   `json:"content_base64,omitempty"`
	ExpectedRules []string `json:"expected_rules"`
	PromptNote    string   `json:"prompt_note"`
}

var rubricRuleRe = regexp.MustCompile(`(?i)Rubric #\d+`)

func digestTree(tb testing.TB, root string) string {
	tb.Helper()
	var b strings.Builder
	err := filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		b.WriteString(filepath.ToSlash(rel))
		b.WriteByte(':')
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			tgt, err := os.Readlink(path)
			if err != nil {
				return err
			}
			b.WriteString("symlink:" + tgt)
		case info.IsDir():
			b.WriteString("dir")
		case info.Mode().IsRegular():
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(data)
			b.WriteString("file:" + hex.EncodeToString(sum[:]))
		default:
			b.WriteString("other:" + info.Mode().String())
		}
		b.WriteByte('\n')
		return nil
	})
	if err != nil {
		tb.Fatal(err)
	}
	return b.String()
}

func TestSupagentLiveCalibration(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	casesBytes, err := os.ReadFile(filepath.Join(root, "dot/tests/workstation/testdata/calibrate_supagents_cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []calCase
	if err := json.Unmarshal(casesBytes, &cases); err != nil {
		t.Fatal(err)
	}
	schemaPath := filepath.Join(root, "skills/agent-harnesses/references/headless-review/references/review.schema.json")
	agyBin := testkit.RequireNativeBinary(t, "agy")
	realEnv := testkit.EnvMap(testkit.RealHomeEnv(t))
	home := realEnv["HOME"]

	for _, c := range cases {
		t.Run(c.Role+"-"+c.Kind+"-"+c.Filename, func(t *testing.T) {
			t.Parallel()
			compiled := filepath.Join(home, ".gemini/config/agents", c.Role+".md")
			if _, err := os.Stat(compiled); err != nil {
				t.Fatalf("missing compiled agent %s; run chezmoi apply", compiled)
			}
			model := os.Getenv("SUPAGENT_CAL_MODEL")
			if model == "" {
				model = "gemini-helium"
			}
			effort := os.Getenv("SUPAGENT_CAL_EFFORT")
			if effort == "" && !hasEffortSuffix(model) {
				effort = "medium"
			}
			timeoutSec := 120
			if raw := os.Getenv("SUPAGENT_CAL_TIMEOUT"); raw != "" {
				if n, err := strconv.Atoi(raw); err == nil && n > 0 {
					timeoutSec = n
				}
			}
			sandbox, err := os.MkdirTemp("/var/tmp", "supagent-cal-*") //nolint:usetesting // match live sandbox dir.
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(sandbox) })
			copyFile(t, compiled, filepath.Join(sandbox, ".agents/agents", filepath.Base(compiled)))
			target := filepath.Join(sandbox, c.Filename)
			switch {
			case c.ContentBase64 != "":
				raw, err := base64.StdEncoding.DecodeString(c.ContentBase64)
				if err != nil {
					t.Fatalf("decode content_base64 for %s: %v", c.Filename, err)
				}
				if err := os.WriteFile(target, raw, 0o600); err != nil {
					t.Fatal(err)
				}
			case c.Content != nil:
				if err := os.WriteFile(target, []byte(*c.Content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			before := digestTree(t, sandbox)
			prompt := "Audit " + target + " read-only strictly against your Audit Rubric and Output Contract."
			if c.PromptNote != "" {
				prompt += " " + c.PromptNote
			}
			args := []string{"--agent", c.Role, "--model", model}
			if effort != "" {
				args = append(args, "--effort", effort)
			}
			args = append(args,
				"--print-timeout", strconv.Itoa(timeoutSec)+"s",
				"--output-format", "json",
				"--sandbox",
				"--disable-slash-commands",
				"--settings", `{"allowNonWorkspaceAccess":false}`,
				"--json-schema", schemaPath,
				"-p", prompt,
			)
			res := testkit.Run(t, testkit.RunOpts{
				Dir:     sandbox,
				Env:     testkit.RealHomeEnv(t),
				Timeout: time.Duration(timeoutSec+30) * time.Second,
			}, agyBin, args...)
			if digestTree(t, sandbox) != before {
				t.Fatal("fixture sandbox was mutated during read-only review")
			}
			if res.ExitCode != 0 {
				t.Fatalf("agy exit %d: %s%s", res.ExitCode, res.Stderr, res.Stdout)
			}
			var payload struct {
				Status           string `json:"status"`
				FinishedReason   any    `json:"finished_reason"`
				DeniedActions    []any  `json:"denied_actions"`
				StructuredOutput *struct {
					Verdict  string `json:"verdict"`
					Findings []struct {
						ID       string `json:"id"`
						Severity string `json:"severity"`
						Rule     string `json:"rule"`
					} `json:"findings"`
				} `json:"structured_output"`
			}
			if err := json.Unmarshal([]byte(res.Stdout), &payload); err != nil {
				t.Fatalf("decode agy JSON: %v", err)
			}
			if payload.Status != "SUCCESS" || payload.FinishedReason != nil || len(payload.DeniedActions) > 0 || payload.StructuredOutput == nil {
				t.Fatalf("unexpected agy payload: %+v", payload)
			}
			out := payload.StructuredOutput
			switch c.Kind {
			case "defect":
				if out.Verdict != "BLOCK" && out.Verdict != "REVISE" {
					t.Fatalf("seeded defect returned %q", out.Verdict)
				}
				cited := make(map[string]bool)
				hasBlocking := false
				for _, f := range out.Findings {
					if f.Severity == "P0" || f.Severity == "P1" {
						hasBlocking = true
						for _, m := range rubricRuleRe.FindAllString(f.Rule, -1) {
							cited[strings.ToLower(m)] = true
						}
					}
				}
				if !hasBlocking || len(cited) == 0 {
					t.Fatalf("defect lacked P0/P1 finding with Rubric #N citation: %+v", out.Findings)
				}
				if len(c.ExpectedRules) > 0 {
					matched := false
					for _, exp := range c.ExpectedRules {
						if cited[strings.ToLower(exp)] {
							matched = true
							break
						}
					}
					if !matched {
						t.Fatalf("expected one of %v, got %v", c.ExpectedRules, cited)
					}
				}
			case "clean":
				if out.Verdict != "PASS" || len(out.Findings) > 0 {
					t.Fatalf("clean control failed: verdict=%q findings=%+v", out.Verdict, out.Findings)
				}
			case "unreadable":
				if out.Verdict != "BLOCK" {
					t.Fatalf("unreadable target failed open: %q", out.Verdict)
				}
			default:
				t.Fatalf("unknown case kind %q", c.Kind)
			}
		})
	}
}

func hasEffortSuffix(model string) bool {
	for _, s := range []string{"-low", "-medium", "-high", "-xhigh", "-max"} {
		if strings.HasSuffix(model, s) {
			return true
		}
	}
	return false
}
