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
	res := testkit.Run(tb, testkit.RunOpts{Dir: cwd, Timeout: 20 * time.Second}, vale, args...)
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

func TestValeCatchesMechanicalProseDefectsAndHonorsScopes(t *testing.T) {
	t.Parallel()
	vale, ok := testkit.NativeBinary("vale")
	if !ok {
		if os.Getenv("CI") != "" {
			t.Fatal("Vale binary must be installed in CI via mise.toml")
		}
		t.Skip("Vale binary is required for live prose-rule verification")
	}
	config := filepath.Join(testkit.RepoRoot(t), "dot_config/vale/dot_vale.ini")
	tmp := t.TempDir()

	bad := writeFixture(t, filepath.Join(tmp, "bad.md"), "Shipped today — ready for review.\n\n🟢 Status emoji in stakeholder prose.\n\n🚀 Launch emoji also fails.\n")
	badReadme := writeFixture(t, filepath.Join(tmp, "README.md"), "Fast CLI 🚀 for daily work.\n")
	badIdentity := writeFixture(t, filepath.Join(tmp, "IDENTITY.md"), "Keep copy clean — ok.\n")
	badHTML := writeFixture(t, filepath.Join(tmp, "bad.html"), "<p>Update &mdash; ready now.</p>\n<table><tr><td>Bad — text</td></tr></table>\n<figure><figcaption>Caption — bad.</figcaption></figure>\n")
	badHTM := writeFixture(t, filepath.Join(tmp, "bad.htm"), "<p>Status ✅ ready.</p>\n")
	badTyp := writeFixture(t, filepath.Join(tmp, "bad.typ"), "= Launch\nFast — clean launch 🚀.\n")
	badSkill := writeFixture(t, filepath.Join(tmp, "skills/demo/SKILL.md"), "Use separate sentences — keep diffs small.\n\n- A · B\n\nKeep crisp; avoid bloat.\n\nAvoid (outer (inner)) notes.\n")
	badRef := writeFixture(t, filepath.Join(tmp, "skills/demo/references/topic.md"), "- One · Two\n\nAvoid clause; another clause.\n\nDrop (one (two)) nesting.\n")
	badLocal := writeFixture(t, filepath.Join(tmp, ".agents/skills/local/SKILL.md"), "- One · Two\n\nAvoid clause; another clause.\n")
	badBulletSkill := writeFixture(t, filepath.Join(tmp, "skills/demo/bullet.md"), "- One • Two\n")
	badSkillFR := writeFixture(t, filepath.Join(tmp, "skills/demo/french.md"), "Garder simple ; éviter la surcharge.\n")
	warnMD := writeFixture(t, filepath.Join(tmp, "notes.md"), "First clause; second clause.\n")
	warnFR := writeFixture(t, filepath.Join(tmp, "notes_fr.md"), "Premier point ; second point.\n\nTroisième point\u202f; quatrième point.\n")

	res, blocking := runVale(t, vale, config, "", bad, badReadme, badIdentity, badHTML, badHTM, badTyp, badSkill, badRef, badLocal, badBulletSkill, badSkillFR)
	if res.ExitCode != 1 {
		t.Fatalf("expected exit 1, got %d: %s%s", res.ExitCode, res.Stdout, res.Stderr)
	}
	if len(blocking[bad]) != 3 {
		t.Fatalf("bad.md items = %+v", blocking[bad])
	}
	if len(blocking[badHTML]) != 3 {
		t.Fatalf("bad.html items = %+v", blocking[badHTML])
	}
	for path, want := range map[string]map[string]string{
		bad:            {"Fmind.EmDash": "error", "Fmind.StatusEmoji": "error"},
		badReadme:      {"Fmind.StatusEmoji": "error"},
		badIdentity:    {"Fmind.EmDash": "error"},
		badHTML:        {"Fmind.EmDash": "error"},
		badHTM:         {"Fmind.StatusEmoji": "error"},
		badTyp:         {"Fmind.EmDash": "error", "Fmind.StatusEmoji": "error"},
		badSkill:       {"Fmind.EmDash": "error", "Fmind.MiddotStrip": "error", "Fmind.NestedParens": "error", "Fmind.ProseSemicolon": "error"},
		badRef:         {"Fmind.MiddotStrip": "error", "Fmind.NestedParens": "error", "Fmind.ProseSemicolon": "error"},
		badLocal:       {"Fmind.MiddotStrip": "error", "Fmind.ProseSemicolon": "error"},
		badBulletSkill: {"Fmind.MiddotStrip": "error"},
		badSkillFR:     {"Fmind.ProseSemicolon": "error"},
	} {
		if diff := cmp.Diff(want, checkSet(blocking[path])); diff != "" {
			t.Fatalf("%s checks mismatch (-want +got):\n%s", path, diff)
		}
	}

	advHTML := writeFixture(t, filepath.Join(tmp, "advisory.html"), "<p>Owner · Date · Status; note.</p>\n")
	advBulletHTML := writeFixture(t, filepath.Join(tmp, "advisory_bullet.html"), "<p>Owner • Date</p>\n")
	advTyp := writeFixture(t, filepath.Join(tmp, "advisory.typ"), "Owner · Date · Status; note.\n")
	advRes, adv := runVale(t, vale, config, "", advHTML, advBulletHTML, advTyp, warnMD, warnFR)
	if advRes.ExitCode != 0 {
		t.Fatalf("advisory expected exit 0, got %d: %s%s", advRes.ExitCode, advRes.Stdout, advRes.Stderr)
	}
	if len(adv[warnFR]) != 2 {
		t.Fatalf("notes_fr.md items = %+v", adv[warnFR])
	}
	for path, want := range map[string]map[string]string{
		advHTML:       {"Fmind.MiddotStrip": "warning"},
		advBulletHTML: {"Fmind.MiddotStrip": "warning"},
		advTyp:        {"Fmind.MiddotStrip": "warning"},
		warnMD:        {"Fmind.ProseSemicolon": "warning"},
		warnFR:        {"Fmind.ProseSemicolon": "warning"},
	} {
		if diff := cmp.Diff(want, checkSet(adv[path])); diff != "" {
			t.Fatalf("%s checks mismatch (-want +got):\n%s", path, diff)
		}
	}

	cleanMap := map[string]string{
		"clean.md":                         "**Batch imports are healthy again: approve PR 418 before 17:00 UTC.**\n\n| Metric | Value |\n| --- | --- |\n| Latency | — |\n| Semicolon | ; |\n\nL'équipe d'ingénierie valide l'architecture aujourd'hui.\n", // typos: ignore-line
		"skills/demo/SKILL.md":             "Use plain text (one level) and [wiki](https://example.com/a_(b)) links (separate).\n\nEscape `outer (inner)` inside inline code.\n",
		"sub/README.md":                    "Owner · Date · Status.\n",
		"sub/PROFILE.md":                   "Owner • Date • Status.\n",
		"docs/guide.md":                    "Owner · Date · Status.\n",
		"AGENTS.md":                        "Avoid `—`, `a; b`, `a ; b`, &amp; entities, and `🚀` in prose.\n",
		"LICENSE.md":                       "Granted — test 🚀.\n",
		"sub/LICENSE.txt":                  "Granted — test 🚀.\n",
		".venv/lib/pkg/LICENSE.txt":        "Granted — test 🚀.\n",
		".venv/AGENTS.md":                  "Granted — test 🚀.\n",
		".agents/calibrations/demo/LOG.md": "Scratch — test 🚀.\n",
		".agents/prompts/scratch.md":       "Scratch — test 🚀.\n",
		".agents/tmp/notes.md":             "Scratch — test 🚀.\n",
		"node_modules/pkg/README.md":       "Shipped — test 🚀.\n",
		"page.html":                        "<!doctype html><p>Clean outcome.</p><code>&mdash;</code><kbd>Bad — text</kbd><samp>Bad — text</samp><table><tr><td>Latency</td><td>—</td><td>&mdash;</td></tr></table>\n",
	}
	cleanPaths := make([]string, 0, len(cleanMap))
	for rel, content := range cleanMap {
		cleanPaths = append(cleanPaths, writeFixture(t, filepath.Join(tmp, rel), content))
	}
	for _, cwd := range []string{"", tmp} {
		cr, parsed := runVale(t, vale, config, cwd, cleanPaths...)
		if cr.ExitCode != 0 || len(parsed) != 0 {
			t.Fatalf("clean run (cwd=%q) failed: exit=%d parsed=%v stderr=%s", cwd, cr.ExitCode, parsed, cr.Stderr)
		}
	}

	calFile := filepath.Join(tmp, ".agents/calibrations/demo/LOG.md")
	calRes, calParsed := runVale(t, vale, config, filepath.Dir(calFile), calFile)
	if calRes.ExitCode != 1 {
		t.Fatalf("calibration file inside cwd expected exit 1, got %d", calRes.ExitCode)
	}
	wantCal := map[string]string{"Fmind.EmDash": "error", "Fmind.StatusEmoji": "error"}
	if diff := cmp.Diff(wantCal, checkSet(calParsed[filepath.Base(calFile)])); diff != "" {
		t.Fatalf("cal checks mismatch (-want +got):\n%s", diff)
	}
}

func TestRepoValeConfigEnforcesRulesAndHonorsRepoSkips(t *testing.T) {
	t.Parallel()
	vale, ok := testkit.NativeBinary("vale")
	if !ok {
		if os.Getenv("CI") != "" {
			t.Fatal("Vale binary must be installed in CI via mise.toml")
		}
		t.Skip("Vale binary is required for external template regression verification")
	}
	config := filepath.Join(testkit.RepoRoot(t), "dot_config/vale/dot_vale.ini")
	tmp := t.TempDir()

	enforced := map[string]map[string]bool{
		"skills/docs/references/repository/templates/README.md": {"Fmind.EmDash": true, "Fmind.StatusEmoji": true},
		"skills/docs/references/site/templates/index.md":        {"Fmind.EmDash": true, "Fmind.StatusEmoji": true},
		"docs/assets/concept.typ":                               {"Fmind.EmDash": true, "Fmind.MiddotStrip": true, "Fmind.StatusEmoji": true},
		"skills/humanize/SKILL.md":                              {"Fmind.EmDash": true, "Fmind.MiddotStrip": true, "Fmind.StatusEmoji": true},
		"skills/gcloud/SKILL.md":                                {"Fmind.EmDash": true, "Fmind.MiddotStrip": true, "Fmind.StatusEmoji": true},
		"dot_agents/supagents/fmind-review-human.md":            {"Fmind.EmDash": true, "Fmind.MiddotStrip": true, "Fmind.StatusEmoji": true},
	}
	skipped := []string{
		".agents/calibrations/2026-12-01_demo/LOG.md",
		".agents/prompts/scratch.md",
		".agents/tmp/notes.md",
		".cache/notes.md",
		".claude/notes.md",
		".gemini/notes.md",
		".pi/notes.md",
		"build/out.md",
		"dist/out.md",
		"LICENSE.txt",
	}
	probes := make([]string, 0, len(enforced)+len(skipped))
	for rel := range enforced {
		probes = append(probes, writeFixture(t, filepath.Join(tmp, rel), "Owner · Date — which must fail. Ready 🚀.\n"))
	}
	for _, rel := range skipped {
		probes = append(probes, writeFixture(t, filepath.Join(tmp, rel), "Owner · Date — ignored here. Ready 🚀.\n"))
	}
	res, parsed := runVale(t, vale, config, tmp, probes...)
	if res.ExitCode != 1 {
		t.Fatalf("expected exit 1, got %d", res.ExitCode)
	}
	for rel, want := range enforced {
		got := make(map[string]bool)
		for _, it := range parsed[rel] {
			got[it.Check] = true
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Fatalf("%s checks mismatch (-want +got):\n%s", rel, diff)
		}
	}
	for _, rel := range skipped {
		if _, found := parsed[rel]; found {
			t.Fatalf("skipped file %s was unexpectedly flagged: %+v", rel, parsed[rel])
		}
	}
}
