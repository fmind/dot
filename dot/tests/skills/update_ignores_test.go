package skills_test

import (
	"encoding/json/v2"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

type ignorePattern struct {
	Line    int      `json:"line"`
	Status  string   `json:"status"`
	Notes   []string `json:"notes"`
	Matches int      `json:"matches"`
	Tracked int      `json:"tracked"`
}

type ignoreFileReport struct {
	File     string          `json:"file"`
	Warnings []string        `json:"warnings"`
	Patterns []ignorePattern `json:"patterns"`
}

type ignoreAuditReport struct {
	Root  string             `json:"root"`
	Files []ignoreFileReport `json:"files"`
}

func setupIgnoreRepo(tb testing.TB) (repo string, env []string) {
	tb.Helper()
	tmp := testkit.RealTempDir(tb)
	excludes := writeFile(tb, tmp, "global-ignore", ".DS_Store\n.claude/\n")
	cfg := writeFile(tb, tmp, "gitconfig", "[core]\n\texcludesFile = "+excludes+"\n")
	repo = filepath.Join(tmp, "repo")
	writeFile(tb, repo, "src/__pycache__/mod.cpython-314.pyc", "")
	writeFile(tb, repo, "src/app.py", "")
	writeFile(tb, repo, "uv.lock", "")
	writeFile(tb, repo, "keep.log", "")
	writeFile(tb, repo, ".venv/.gitignore", "*\n")
	writeFile(tb, repo, ".gitignore", "# Python\n__pycache__/\n.venv/\nnode_modules/\n__pycache__/\n.claude/\n*.log\n!keep.log\n")
	writeFile(tb, repo, ".ignore", "uv.lock\n__pycache__/\nmissing/\n")
	git := testkit.RequireNativeBinary(tb, "git")
	env = testkit.EnvWith(testkit.BaseEnv(tb, tmp), "GIT_CONFIG_GLOBAL="+cfg, "GIT_CONFIG_NOSYSTEM=1")
	for _, args := range [][]string{
		{"init", "-q", repo},
		{"-C", repo, "add", "src/app.py", "uv.lock", "keep.log", ".gitignore"},
	} {
		if res := testkit.Run(tb, testkit.RunOpts{Env: env}, git, args...); res.ExitCode != 0 {
			tb.Fatalf("git %v failed: %s", args, res.Stderr)
		}
	}
	return repo, env
}

func runIgnoreAudit(tb testing.TB, cwd string, env []string, args ...string) testkit.Result {
	tb.Helper()
	return testkit.RunPythonScript(tb, "skills/full-review/references/update-ignores/scripts/audit.py", testkit.RunOpts{
		Dir: cwd,
		Env: env,
	}, args...)
}

func decodeIgnoreAudit(tb testing.TB, res testkit.Result) ignoreAuditReport {
	tb.Helper()
	if res.ExitCode != 0 {
		tb.Fatalf("ignore audit failed (%d): %s%s", res.ExitCode, res.Stdout, res.Stderr)
	}
	var rep ignoreAuditReport
	if err := json.Unmarshal([]byte(res.Stdout), &rep); err != nil {
		tb.Fatalf("decode audit JSON: %v\nstdout=%s", err, res.Stdout)
	}
	return rep
}

func patternByLine(tb testing.TB, rep ignoreAuditReport, file string) map[int]ignorePattern {
	tb.Helper()
	for _, f := range rep.Files {
		if f.File == file {
			m := make(map[int]ignorePattern, len(f.Patterns))
			for _, p := range f.Patterns {
				m[p.Line] = p
			}
			return m
		}
	}
	tb.Fatalf("file %q not found in report %+v", file, rep.Files)
	return nil
}

func TestGitignorePatternsReportHitsShadowingAndGlobalDuplicates(t *testing.T) {
	t.Parallel()
	repo, env := setupIgnoreRepo(t)
	rep := decodeIgnoreAudit(t, runIgnoreAudit(t, repo, env, "--root", repo, "--json"))
	if len(rep.Files) != 1 || rep.Files[0].File != ".gitignore" {
		t.Fatalf("expected only .gitignore, got %+v", rep.Files)
	}
	lines := patternByLine(t, rep, ".gitignore")
	if lines[2].Status != "unused" || lines[3].Status != "used" || lines[4].Status != "unused" {
		t.Fatalf("unexpected statuses: %+v", lines)
	}
	if lines[5].Status != "used" || !slices.Equal(lines[5].Notes, []string{"duplicate of line 2"}) || lines[5].Matches != 1 {
		t.Fatalf("line 5 = %+v", lines[5])
	}
	if lines[6].Status != "unused" || !slices.Equal(lines[6].Notes, []string{"also in global excludes"}) {
		t.Fatalf("line 6 = %+v", lines[6])
	}
	if lines[7].Status != "unused" || lines[8].Status != "used" || lines[8].Tracked != 1 {
		t.Fatalf("lines 7/8 = %+v / %+v", lines[7], lines[8])
	}
}

func TestSearchIgnoreCountsTrackedHitsAndNegations(t *testing.T) {
	t.Parallel()
	repo, env := setupIgnoreRepo(t)
	rep := decodeIgnoreAudit(t, runIgnoreAudit(t, repo, env, "--root", filepath.Join(repo, "src"), "--json", filepath.Join(repo, ".ignore")))
	lines := patternByLine(t, rep, ".ignore")
	if lines[1].Status != "used" || lines[1].Tracked != 1 || lines[2].Status != "unused" || lines[3].Status != "unused" {
		t.Fatalf("unexpected .ignore lines: %+v", lines)
	}

	writeFile(t, repo, ".ignore", "uv.lock\n!.venv/\n*.py\n!src/app.py\n")
	negRep := decodeIgnoreAudit(t, runIgnoreAudit(t, repo, env, "--root", repo, "--json", filepath.Join(repo, ".ignore")))
	negLines := patternByLine(t, negRep, ".ignore")
	const note = "negation: re-includes for search; not measurable here"
	if negLines[2].Status != "n/a" || !slices.Equal(negLines[2].Notes, []string{note}) ||
		negLines[4].Status != "used" || !slices.Equal(negLines[4].Notes, []string{note}) ||
		len(negRep.Files[0].Warnings) != 0 {
		t.Fatalf("unexpected negations report: %+v", negRep.Files[0])
	}
}

func TestRelativeGlobalExcludesResolveFromRepositoryRoot(t *testing.T) {
	t.Parallel()
	repo, env := setupIgnoreRepo(t)
	writeFile(t, repo, "global.ignore", ".claude/\n")
	git := testkit.RequireNativeBinary(t, "git")
	if res := testkit.Run(t, testkit.RunOpts{Env: env}, git, "-C", repo, "config", "core.excludesFile", "global.ignore"); res.ExitCode != 0 {
		t.Fatalf("git config failed: %s", res.Stderr)
	}
	want := runIgnoreAudit(t, repo, env, "--root", repo, "--json").Stdout
	got := runIgnoreAudit(t, filepath.Join(repo, "src"), env, "--root", ".", "--json").Stdout
	if got != want {
		t.Fatalf("relative excludes mismatch:\ngot:  %s\nwant: %s", got, want)
	}
	if !strings.Contains(got, "also in global excludes") {
		t.Fatalf("expected global excludes note: %s", got)
	}
}

func TestNestedSearchIgnoreCLIAndRegressions(t *testing.T) {
	t.Parallel()
	repo, env := setupIgnoreRepo(t)
	nested := writeFile(t, repo, "src/.ignore", "/app.py\n")
	rep := decodeIgnoreAudit(t, runIgnoreAudit(t, repo, env, "--root", repo, "--json", nested))
	if len(rep.Files[0].Warnings) != 1 || !strings.Contains(rep.Files[0].Warnings[0], "resolve against the repository root, not src/") {
		t.Fatalf("unexpected nested warning: %+v", rep.Files[0])
	}
	if txt := runIgnoreAudit(t, repo, env, "--root", repo, nested); txt.ExitCode != 0 || !strings.Contains(txt.Stdout, "warning: nested .ignore") {
		t.Fatalf("nested warning text missing: %+v", txt)
	}

	appRep := decodeIgnoreAudit(t, runIgnoreAudit(t, repo, env, "--root", filepath.Join(repo, "src/app.py"), "--json"))
	if appRep.Root != repo {
		t.Fatalf("root = %q, want %q", appRep.Root, repo)
	}

	outside := t.TempDir()
	if r := runIgnoreAudit(t, outside, env, "--root", outside); r.ExitCode != 1 || !strings.Contains(r.Stderr, "Ignore audit error: git rev-parse failed") {
		t.Fatalf("outside repo error unexpected: %+v", r)
	}
	jsonErr := runIgnoreAudit(t, outside, env, "--root", outside, "--json")
	if jsonErr.ExitCode != 1 || jsonErr.Stdout != "" || (!strings.Contains(jsonErr.Stderr, `"ok": false`) && !strings.Contains(jsonErr.Stderr, `"ok":false`)) {
		t.Fatalf("outside repo --json error unexpected: %+v", jsonErr)
	}

	// Skip sample.gitignore and resolve relative file arg against --root.
	writeFile(t, repo, "sample.gitignore", "*.py\n")
	defRep := decodeIgnoreAudit(t, runIgnoreAudit(t, outside, env, "--root", repo, "--json"))
	if len(defRep.Files) != 1 || defRep.Files[0].File != ".gitignore" {
		t.Fatalf("sample.gitignore should be skipped: %+v", defRep.Files)
	}
	relRep := decodeIgnoreAudit(t, runIgnoreAudit(t, outside, env, "--root", repo, "--json", ".gitignore"))
	if len(relRep.Files) != 1 || relRep.Files[0].File != ".gitignore" {
		t.Fatalf("relative .gitignore failed: %+v", relRep.Files)
	}

	// External .gitignore emits warning rather than repo-internal unused patterns.
	extGI := writeFile(t, outside, ".gitignore", "*.log\n")
	extRep := decodeIgnoreAudit(t, runIgnoreAudit(t, repo, env, "--root", repo, "--json", extGI))
	if len(extRep.Files[0].Warnings) == 0 {
		t.Fatalf("expected warning for external .gitignore: %+v", extRep.Files[0])
	}

	// BOM and U+2028 handling via CLI against repo file.
	writeFile(t, repo, ".gitignore", "\xef\xbb\xbf# comment\nfoo\\\\ \nbar\\ \n# a\u2028b\nreal_pattern\n")
	bomRep := decodeIgnoreAudit(t, runIgnoreAudit(t, repo, env, "--root", repo, "--json"))
	bomLines := patternByLine(t, bomRep, ".gitignore")
	if _, ok := bomLines[2]; !ok {
		t.Fatalf("expected line 2 in BOM gitignore: %+v", bomLines)
	}
	if _, ok := bomLines[3]; !ok {
		t.Fatalf("expected line 3 in BOM gitignore: %+v", bomLines)
	}
	if _, ok := bomLines[5]; !ok {
		t.Fatalf("expected line 5 after U+2028 in gitignore: %+v", bomLines)
	}
}
