package contextbudget_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/contextbudget"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
)

type recordedCall struct {
	args []string
	opts runner.RunOptions
}

type fakeLoadsRunner struct {
	bins  map[string]string
	runFn func(args []string, opts runner.RunOptions) (runner.CommandResult, error)
	calls []recordedCall
}

func (f *fakeLoadsRunner) Which(cmd string) (string, bool) {
	p, ok := f.bins[cmd]
	return p, ok
}

func (f *fakeLoadsRunner) Run(_ context.Context, args []string, opts runner.RunOptions) (runner.CommandResult, error) {
	f.calls = append(f.calls, recordedCall{args: slices.Clone(args), opts: opts})
	if f.runFn != nil {
		return f.runFn(args, opts)
	}
	return runner.CommandResult{}, nil
}

func (*fakeLoadsRunner) Interactive(context.Context, []string, runner.InteractiveOptions) (int, error) {
	return 0, nil
}

func (*fakeLoadsRunner) RequiresTTY() bool { return false }

func TestRunLoadsAggregatesHarnessesRespectsRunnerAndGitEnv(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	skillsDir := filepath.Join(home, ".agents", "skills")
	today := time.Now().UTC().Format(time.DateOnly)
	oldDate := "2020-01-15"

	writeFile(t, filepath.Join(skillsDir, "alpha", "SKILL.md"), "---\nname: alpha\ndescription: Alpha.\n---\n")
	writeFile(t, filepath.Join(skillsDir, "beta", "SKILL.md"), "---\nname: beta\ndescription: Beta.\ncreated: \""+today+"\"\n---\n")
	writeFile(t, filepath.Join(skillsDir, "gamma", "SKILL.md"), "---\nname: gamma\ndescription: Gamma.\n---\n")
	writeFile(t, filepath.Join(skillsDir, "delta", "SKILL.md"), "---\nname: delta\ndescription: Delta.\n---\n")

	// Agy transcripts: parent + child grouped into 1 session, plus a cyclic pair, plus an old session.
	agyDir := filepath.Join(home, ".gemini", "antigravity-cli")
	writeFile(t, filepath.Join(agyDir, "conversation_summaries.db"), "stub-db")
	writeFile(t, filepath.Join(agyDir, "brain", "parent-1", ".system_generated", "logs", "transcript.jsonl"),
		"not json\n"+
			"{\"tool_calls\":[{\"name\":\"read_file\",\"args\":{\"Path\":\"/x/skills/alpha/SKILL.md\"}}]}\n"+
			"{\"tool_calls\":[{\"name\":\"view_file\",\"args\":{\"Path\":\"/x/skills/alpha/references/a.md\"}},{\"name\":\"run_command\",\"args\":{\"cmd\":\"skills/gamma/SKILL.md\"}}]}\n")
	writeFile(t, filepath.Join(agyDir, "brain", "child-1", ".system_generated", "logs", "transcript_full.jsonl"),
		"{\"tool_calls\":[{\"name\":\"read_file\",\"args\":{\"Path\":\"/x/skills/alpha/SKILL.md\",\"note\":\"\xff\"}}]}\n")
	// Cyclic pair (cyc-a <-> cyc-b) must terminate cleanly without hanging.
	writeFile(t, filepath.Join(agyDir, "brain", "cyc-a", ".system_generated", "logs", "transcript.jsonl"),
		"{\"tool_calls\":[{\"name\":\"read_file\",\"args\":{\"Path\":\"/x/skills/gamma/SKILL.md\"}}]}\n")
	// Stale agy session older than window should be excluded.
	stalePath := filepath.Join(agyDir, "brain", "stale-1", ".system_generated", "logs", "transcript.jsonl")
	writeFile(t, stalePath, "{\"tool_calls\":[{\"name\":\"read_file\",\"args\":{\"Path\":\"/x/skills/delta/SKILL.md\"}}]}\n")
	staleTime := time.Now().Add(-45 * 24 * time.Hour)
	if err := os.Chtimes(stalePath, staleTime, staleTime); err != nil {
		t.Fatal(err)
	}

	// Copilot sessions: one normal session loading alpha + gamma, one audit session loading 3 skills (excluded when audit=3).
	copRoot := filepath.Join(home, ".copilot", "session-state")
	writeFile(t, filepath.Join(copRoot, "s1", "events.jsonl"),
		"{\"type\":\"tool.execution_start\",\"data\":{\"toolName\":\"view\",\"arguments\":{\"path\":\"/h/skills/alpha/SKILL.md\"}}}\n"+
			"{\"type\":\"assistant.message\",\"data\":{\"toolRequests\":[{\"name\":\"read_file\",\"args\":{\"path\":\"/h/skills/gamma/scripts/run.py\"}}]}}\n")
	writeFile(t, filepath.Join(copRoot, "audit-session", "events.jsonl"),
		"{\"type\":\"tool.execution_start\",\"data\":{\"toolName\":\"read\",\"arguments\":{\"path\":\"skills/alpha/SKILL.md\"}}}\n"+
			"{\"type\":\"tool.execution_start\",\"data\":{\"toolName\":\"read\",\"arguments\":{\"path\":\"skills/beta/SKILL.md\"}}}\n"+
			"{\"type\":\"tool.execution_start\",\"data\":{\"toolName\":\"read\",\"arguments\":{\"path\":\"skills/gamma/SKILL.md\"}}}\n")

	// Pi session with nested message.content and top-level content.
	piRoot := filepath.Join(home, ".pi", "agent", "sessions", "proj")
	writeFile(t, filepath.Join(piRoot, "session1.jsonl"),
		"{\"type\":\"message\",\"message\":{\"content\":[{\"type\":\"toolCall\",\"name\":\"read\",\"arguments\":{\"path\":\"skills/alpha/SKILL.md\"}}]}}\n"+
			"{\"type\":\"message\",\"content\":[{\"type\":\"toolCall\",\"name\":\"read\",\"arguments\":{\"path\":\"skills/unknown/SKILL.md\"}}]}}\n")

	resolvedSkills, err := filepath.EvalSymlinks(skillsDir)
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(resolvedSkills)

	fr := &fakeLoadsRunner{
		bins: map[string]string{
			"sqlite3": "/fake/sqlite3",
			"git":     "/fake/git",
		},
		runFn: func(args []string, opts runner.RunOptions) (runner.CommandResult, error) {
			switch args[0] {
			case "/fake/sqlite3":
				return runner.CommandResult{
					Stdout: `[{"conversation_id":"child-1","parent_conversation_id":"parent-1"},{"conversation_id":"cyc-a","parent_conversation_id":"cyc-b"},{"conversation_id":"cyc-b","parent_conversation_id":"cyc-a"}]`,
				}, nil
			case "/fake/git":
				for _, key := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
					if !slices.Contains(opts.UnsetEnv, key) {
						t.Errorf("git call missing UnsetEnv %q: %v", key, opts.UnsetEnv)
					}
				}
				if slices.Contains(args, "--show-toplevel") {
					return runner.CommandResult{Stdout: repoRoot + "\n"}, nil
				}
				return runner.CommandResult{
					Stdout: oldDate + "\nskills/alpha/SKILL.md\nskills/beta/SKILL.md\nskills/delta/SKILL.md\n",
				}, nil
			default:
				return runner.CommandResult{}, errors.New("unexpected command: " + args[0])
			}
		},
	}

	var jsonOut bytes.Buffer
	s := cli.New("", true, strings.NewReader(""), &jsonOut, &bytes.Buffer{})
	s.Home = home
	s.Runner = fr

	if err := contextbudget.RunLoads(t.Context(), s, contextbudget.LoadOptions{
		Days:   30,
		Audit:  3,
		AsJSON: true,
	}); err != nil {
		t.Fatalf("RunLoads JSON failed: %v", err)
	}

	var rep contextbudget.SkillLoadsReport
	if err := json.Unmarshal(jsonOut.Bytes(), &rep); err != nil {
		t.Fatalf("unmarshal report: %v\n%s", err, jsonOut.String())
	}
	if rep.Schema != contextbudget.SkillLoadsSchema || rep.Days != 30 {
		t.Fatalf("unexpected header: %+v", rep)
	}
	// Sessions: agy(parent-1+child-1 = 1, cyc-a = 1), copilot(s1 = 1, audit = 1), pi(session1 = 1) => 5 total, 1 audit excluded.
	if rep.Sessions != 5 || rep.AuditSessionsExcluded != 1 {
		t.Fatalf("sessions=%d audits=%d, want 5/1 (rep=%+v)", rep.Sessions, rep.AuditSessionsExcluded, rep)
	}
	byName := make(map[string]contextbudget.SkillLoadRow, len(rep.Skills))
	for _, r := range rep.Skills {
		byName[r.Skill] = r
	}
	// alpha: agy(parent+child=1) + copilot(s1=1) + pi(1) = 3; gamma: agy(cyc-a=1) + copilot(s1=1) = 2; beta=0, delta=0.
	if byName["alpha"].Loads != 3 || byName["gamma"].Loads != 2 || byName["beta"].Loads != 0 || byName["delta"].Loads != 0 {
		t.Fatalf("unexpected load counts: %+v", byName)
	}
	// beta has frontmatter created=today (overriding oldDate from git) => is_new=true; delta has oldDate => is_new=false.
	if byName["beta"].Created == nil || *byName["beta"].Created != today || !byName["beta"].IsNew {
		t.Fatalf("beta created metadata = %+v, want %s / is_new=true", byName["beta"], today)
	}
	if byName["delta"].Created == nil || *byName["delta"].Created != oldDate || byName["delta"].IsNew {
		t.Fatalf("delta created metadata = %+v, want %s / is_new=false", byName["delta"], oldDate)
	}
	// Verify sqlite3 and git were actually invoked via s.Runner (not direct exec.Command).
	if len(fr.calls) < 3 {
		t.Fatalf("expected runner calls for sqlite3 + git rev-parse + git log, got %d", len(fr.calls))
	}

	// Text rendering includes sorted counts and unloaded new tag.
	var textOut bytes.Buffer
	sText := cli.New("", true, strings.NewReader(""), &textOut, &bytes.Buffer{})
	sText.Home = home
	sText.Runner = fr
	if err := contextbudget.RunLoads(t.Context(), sText, contextbudget.LoadOptions{Days: 30, Audit: 3}); err != nil {
		t.Fatalf("RunLoads text failed: %v", err)
	}
	gotText := textOut.String()
	for _, want := range []string{
		"Skill loads over 30 days · sessions: 5 · audits excluded: 1",
		"alpha  3",
		"gamma  2",
		"No observed load (2): beta(new:" + today + ") delta",
	} {
		if !strings.Contains(gotText, want) {
			t.Fatalf("text output missing %q:\n%s", want, gotText)
		}
	}
}

func TestRunLoadsPythonFallbackBuildsValidFileURI(t *testing.T) {
	t.Parallel()

	home := filepath.Join(t.TempDir(), "user home")
	skillsDir := filepath.Join(home, "custom-skills")
	writeFile(t, filepath.Join(skillsDir, "solo", "SKILL.md"), "---\nname: solo\ndescription: Solo.\n---\n")

	agyDir := filepath.Join(home, ".gemini", "antigravity-cli")
	writeFile(t, filepath.Join(agyDir, "conversation_summaries.db"), "stub")
	writeFile(t, filepath.Join(agyDir, "brain", "p1", ".system_generated", "logs", "transcript.jsonl"),
		"{\"tool_calls\":[{\"name\":\"read_file\",\"args\":{\"Path\":\"skills/solo/SKILL.md\"}}]}\n")
	writeFile(t, filepath.Join(agyDir, "brain", "c1", ".system_generated", "logs", "transcript.jsonl"),
		"{\"tool_calls\":[{\"name\":\"read_file\",\"args\":{\"Path\":\"skills/solo/SKILL.md\"}}]}\n")

	var gotURI string
	fr := &fakeLoadsRunner{
		bins: map[string]string{"python3": "/fake/python3"},
		runFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if args[0] == "/fake/python3" && len(args) >= 6 {
				gotURI = args[4]
				return runner.CommandResult{
					Stdout: `[{"conversation_id":"c1","parent_conversation_id":"p1"}]`,
				}, nil
			}
			return runner.CommandResult{}, errors.New("unexpected command")
		},
	}

	var out bytes.Buffer
	s := cli.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	s.Runner = fr
	if err := contextbudget.RunLoads(t.Context(), s, contextbudget.LoadOptions{
		Days:   30,
		Skills: "~/custom-skills",
		Audit:  2,
	}); err != nil {
		t.Fatalf("RunLoads python fallback failed: %v", err)
	}
	if !strings.HasPrefix(gotURI, "file:/") || !strings.HasSuffix(gotURI, "?mode=ro") {
		t.Fatalf("python sqlite URI = %q, want file:/...?mode=ro", gotURI)
	}
	if strings.Contains(gotURI, "%2F") || !strings.Contains(gotURI, "user%20home/") {
		t.Fatalf("python sqlite URI corrupted path separators or spaces: %q", gotURI)
	}
	if !strings.Contains(out.String(), "sessions: 1") || !strings.Contains(out.String(), "No observed load (0): -") {
		t.Fatalf("unexpected python fallback output:\n%s", out.String())
	}
}

func TestRunLoadsValidationAndErrorPaths(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	s := cli.New("", true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	s.Home = home
	s.Runner = &fakeLoadsRunner{}

	if _, ok := errors.AsType[*errs.UsageError](contextbudget.RunLoads(t.Context(), s, contextbudget.LoadOptions{Days: 0, Audit: 2})); !ok {
		t.Fatal("expected usage error for days=0")
	}
	if _, ok := errors.AsType[*errs.UsageError](contextbudget.RunLoads(t.Context(), s, contextbudget.LoadOptions{Days: 7, Audit: 1})); !ok {
		t.Fatal("expected usage error for audit=1")
	}
	if _, ok := errors.AsType[*errs.UsageError](contextbudget.RunLoads(t.Context(), s, contextbudget.LoadOptions{Days: 7, Audit: 2})); !ok {
		t.Fatal("expected usage error for missing/empty skills directory")
	}

	// Regular file instead of skills directory triggers unreadable error.
	notDir := filepath.Join(home, "not-a-dir")
	writeFile(t, notDir, "x")
	if err := contextbudget.RunLoads(t.Context(), s, contextbudget.LoadOptions{Days: 7, Audit: 2, Skills: notDir}); err == nil || !strings.Contains(err.Error(), "unreadable skills directory") {
		t.Fatalf("expected unreadable skills dir error, got %v", err)
	}
}
