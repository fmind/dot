package workstation_test

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/testkit"
)

type valeItem struct {
	Line     int    `json:"Line"`
	Check    string `json:"Check"`
	Severity string `json:"Severity"`
}

func runVale(tb testing.TB, vale, config, cwd string, targets ...string) (testkit.Result, map[string][]valeItem) {
	tb.Helper()
	args := make([]string, 0, len(targets)+4)
	args = append(args, "--no-global", "--config", config, "--output=JSON")
	for _, tgt := range targets {
		if cwd != "" {
			if rel, err := filepath.Rel(cwd, tgt); err == nil {
				args = append(args, rel)
				continue
			}
		}
		args = append(args, tgt)
	}
	res := testkit.Run(tb, testkit.RunOpts{Dir: cwd, Timeout: 60 * time.Second}, vale, args...)
	var parsed map[string][]valeItem
	if res.Stdout != "" {
		if err := json.Unmarshal([]byte(res.Stdout), &parsed); err != nil {
			tb.Fatalf("decode vale JSON: %v\nstdout=%s\nstderr=%s", err, res.Stdout, res.Stderr)
		}
	}
	return res, parsed
}

func writeFixture(tb testing.TB, path, content string) string {
	tb.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		tb.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		tb.Fatal(err)
	}
	return path
}

func checkSet(items []valeItem) map[string]string {
	m := make(map[string]string, len(items))
	for _, it := range items {
		m[it.Check] = it.Severity
	}
	return m
}

func TestValeConfigEnforcesAllRulesAndHonorsSkips(t *testing.T) {
	t.Parallel()
	testkit.AcquireHeavy(t)
	vale, ok := testkit.NativeBinary("vale")
	if !ok {
		if os.Getenv("CI") != "" {
			t.Fatal("Vale binary must be installed in CI via mise.toml")
		}
		t.Skip("Vale binary is required for live prose-rule verification")
	}
	config := filepath.Join(testkit.RepoRoot(t), "dot_config/vale/dot_vale.ini")
	tmp := t.TempDir()

	allErrors := map[string]string{
		"Fmind.EmDash":         "error",
		"Fmind.MiddotStrip":    "error",
		"Fmind.NestedParens":   "error",
		"Fmind.ProseSemicolon": "error",
	}
	badProse := "Owner · Date — bad; next (outer (inner)).\n"
	badHTML := "<p>Owner · Date &mdash; bad; next (outer (inner)).</p>\n"

	enforced := map[string]string{
		"README.md":                       badProse,
		"notes.mdx":                       badProse,
		"draft.txt":                       badProse,
		"email.html":                      badHTML,
		"page.htm":                        badHTML,
		"docs/assets/concept.typ":         badProse,
		"AGENTS.md":                       badProse,
		"skills/humanize/SKILL.md":        badProse,
		"skills/docs/templates/README.md": badProse,
		"dot_agents/supagents/fmind-review-human.md": badProse,
	}
	skipped := []string{
		".venv/lib/pkg/LICENSE.txt",
		".venv/AGENTS.md",
		"venv/notes.md",
		"node_modules/pkg/README.md",
		"vendor/pkg/README.md",
		"dist/out.md",
		"build/out.md",
		".cache/notes.md",
		".claude/notes.md",
		".gemini/notes.md",
		".pi/notes.md",
		".agents/LOCAL.md",
		".agents/calibrations/2026-12-01_demo/LOG.md",
		".agents/prompts/scratch.md",
		".agents/skills/local-demo/SKILL.md",
		".agents/tmp/notes.md",
		"LICENSE.md",
		"sub/LICENSE.txt",
	}

	probes := make([]string, 0, len(enforced)+len(skipped))
	for rel, content := range enforced {
		probes = append(probes, writeFixture(t, filepath.Join(tmp, rel), content))
	}
	for _, rel := range skipped {
		probes = append(probes, writeFixture(t, filepath.Join(tmp, rel), badProse))
	}

	for _, cwd := range []string{"", tmp} {
		res, parsed := runVale(t, vale, config, cwd, probes...)
		if res.ExitCode != 1 {
			t.Fatalf("cwd=%q expected exit 1, got %d: %s%s", cwd, res.ExitCode, res.Stdout, res.Stderr)
		}
		for rel := range enforced {
			key := rel
			if cwd == "" {
				key = filepath.Join(tmp, rel)
			}
			if diff := cmp.Diff(allErrors, checkSet(parsed[key])); diff != "" {
				t.Fatalf("cwd=%q %s checks mismatch (-want +got):\n%s", cwd, rel, diff)
			}
		}
		for _, rel := range skipped {
			key := rel
			if cwd == "" {
				key = filepath.Join(tmp, rel)
			}
			if _, found := parsed[key]; found {
				t.Fatalf("cwd=%q skipped file %s was unexpectedly flagged: %+v", cwd, rel, parsed[key])
			}
		}
	}

	cleanFiles := []string{
		writeFixture(t, filepath.Join(tmp, "clean.md"), "Batch imports are healthy again.\n"),
		writeFixture(t, filepath.Join(tmp, "clean.html"), "<!doctype html><p>Clean outcome.</p>\n"),
		writeFixture(t, filepath.Join(tmp, "clean.typ"), "= Launch\nClean outcome.\n"),
	}
	for _, cwd := range []string{"", tmp} {
		cr, parsed := runVale(t, vale, config, cwd, cleanFiles...)
		if cr.ExitCode != 0 || len(parsed) != 0 {
			t.Fatalf("clean run (cwd=%q) failed: exit=%d parsed=%v stderr=%s", cwd, cr.ExitCode, parsed, cr.Stderr)
		}
	}

	calFile := filepath.Join(tmp, ".agents/calibrations/2026-12-01_demo/LOG.md")
	calRes, calParsed := runVale(t, vale, config, filepath.Dir(calFile), calFile)
	if calRes.ExitCode != 1 {
		t.Fatalf("calibration file inside cwd expected exit 1, got %d", calRes.ExitCode)
	}
	if diff := cmp.Diff(allErrors, checkSet(calParsed[filepath.Base(calFile)])); diff != "" {
		t.Fatalf("cal checks mismatch (-want +got):\n%s", diff)
	}
}
