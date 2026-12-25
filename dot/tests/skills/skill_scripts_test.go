package skills_test

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

func runPyScript(tb testing.TB, relPath string, env []string, stdin string, args ...string) testkit.Result {
	tb.Helper()
	py := testkit.RequireNativeBinary(tb, "python3")
	script := filepath.Join(testkit.RepoRoot(tb), relPath)
	cmdArgs := append([]string{"-I", script}, args...)
	if env == nil {
		env = testkit.BaseEnv(tb, tb.TempDir())
	}
	return testkit.Run(tb, testkit.RunOpts{Env: env, Stdin: stdin}, py, cmdArgs...)
}

func TestEstimateCheckEstimateScript(t *testing.T) {
	t.Parallel()
	const rel = "skills/estimate/scripts/check_estimate.py"
	validSpec := `{
		"tasks": [
			{"id": "d1", "phase": "build", "p10": "2", "p50": "4", "p90": "8"},
			{"id": "o1", "phase": "ops", "p10": "0.5", "p50": "1", "p90": "2", "category": "overhead"}
		],
		"pricing": {"rate": "1000", "currency": "EUR", "tax_rate": "0.20", "discount_pct": "10", "contingency_pct": "5"}
	}`
	res := runPyScript(t, rel, nil, validSpec, "-", "--json")
	if res.ExitCode != 0 {
		t.Fatalf("valid estimate failed: %+v", res)
	}
	var rep struct {
		OK         bool `json:"ok"`
		EffortDays struct {
			OverheadSharePct string `json:"overhead_share_pct"`
			RSSCombined      struct {
				P90 string `json:"p90"`
			} `json:"rss_combined"`
		} `json:"effort_days"`
		Pricing struct {
			TotalExclTax string `json:"total_excl_tax"`
			TotalInclTax string `json:"total_incl_tax"`
		} `json:"pricing"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &rep); err != nil {
		t.Fatal(err)
	}
	if !rep.OK || rep.EffortDays.OverheadSharePct != "20.00" || rep.Pricing.TotalExclTax != "4725.00" || rep.Pricing.TotalInclTax != "5670.00" {
		t.Fatalf("unexpected estimate report: %+v", rep)
	}

	// Violations exit 1 with ok=false.
	badOvh := `{"tasks":[{"id":"d1","phase":"p1","p10":1,"p50":2,"p90":3}],"pricing":{"rate":100,"currency":"EUR"}}`
	if r := runPyScript(t, rel, nil, badOvh, "-", "--json"); r.ExitCode != 1 || !strings.Contains(r.Stdout, "Overhead share") {
		t.Fatalf("overhead violation unexpected: %+v", r)
	}

	// Unknown key, NaN, and symlink rejected.
	for _, tc := range []struct {
		raw, want string
	}{
		{`{"tasks":[],"pricing":{},"extra":1}`, "tasks"},
		{`{"tasks":[{"id":"a","phase":"p","p10":1,"p50":2,"p90":3,"bad":1}],"pricing":{"rate":1,"currency":"EUR"}}`, "unknown key"},
		{`{"tasks":[{"id":"a","phase":"p","p10":"NaN","p50":2,"p90":3}],"pricing":{"rate":1,"currency":"EUR"}}`, "finite"},
	} {
		if r := runPyScript(t, rel, nil, tc.raw, "-"); r.ExitCode != 1 || !strings.Contains(r.Stderr, tc.want) {
			t.Fatalf("bad spec %s unexpected: %+v", tc.raw, r)
		}
	}
	tmp := t.TempDir()
	realFile := writeFile(t, tmp, "spec.json", validSpec)
	link := filepath.Join(tmp, "link.json")
	if err := os.Symlink(realFile, link); err != nil {
		t.Fatal(err)
	}
	if r := runPyScript(t, rel, nil, "", link); r.ExitCode != 1 || !strings.Contains(r.Stderr, "symlink") {
		t.Fatalf("symlink should fail: %+v", r)
	}

	// Huge decimal multiplication overflows cleanly without Python traceback.
	overflow := `{"tasks":[{"id":"d1","phase":"p1","p10":"1e19","p50":"2e19","p90":"4e19"}],"pricing":{"rate":"1e20","currency":"EUR"}}`
	if r := runPyScript(t, rel, nil, overflow, "-"); r.ExitCode != 1 || !strings.Contains(r.Stderr, "overflow") || strings.Contains(r.Stderr, "Traceback") {
		t.Fatalf("overflow spec unexpected: %+v", r)
	}
	if os.Geteuid() != 0 {
		unreadable := writeFile(t, tmp, "no-read.json", validSpec)
		if err := os.Chmod(unreadable, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(unreadable, 0o600) })
		if r := runPyScript(t, rel, nil, "", unreadable); r.ExitCode != 1 || !strings.Contains(r.Stderr, "cannot read") || strings.Contains(r.Stderr, "Traceback") {
			t.Fatalf("unreadable spec unexpected: %+v", r)
		}
	}
}

func TestEstimateTCOScript(t *testing.T) {
	t.Parallel()
	const rel = "skills/estimate/scripts/tco.py"
	scenario := `{
		"p90_spike_mult": "1.5",
		"one_time_items": [{"name": "backfill", "amount": "500.00"}],
		"cloud_items": [{"name": "db", "unit_price": "100.00", "units": 1}],
		"llm_workloads": [{
			"name": "zero-hit-cache",
			"turns": 1,
			"base_input_tokens": 1000000,
			"output_tokens": 0,
			"cache_hit_ratio": "0",
			"cache_write_mult": "1.25",
			"cache_read_mult": "0.10",
			"input_per_1m": "10.00",
			"output_per_1m": "0",
			"requests_per_month": 1
		}]
	}`
	res := runPyScript(t, rel, nil, scenario, "-", "--months", "2", "--json")
	if res.ExitCode != 0 {
		t.Fatalf("tco failed: %+v", res)
	}
	var rep struct {
		LLMWorkloads []struct {
			CacheEnabled    bool   `json:"cache_enabled"`
			EffectiveMult   string `json:"effective_input_multiplier"`
			CacheNetSavings string `json:"monthly_cache_net_savings_usd"`
		} `json:"llm_workloads"`
		Totals struct {
			OneTimeTotal    string `json:"one_time_total_usd"`
			HorizonTotal    string `json:"horizon_total_usd"`
			P90HorizonTotal string `json:"p90_horizon_total_usd"`
		} `json:"totals"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &rep); err != nil {
		t.Fatal(err)
	}
	if !rep.LLMWorkloads[0].CacheEnabled || rep.LLMWorkloads[0].EffectiveMult != "1.2500" || rep.LLMWorkloads[0].CacheNetSavings != "-2.50" {
		t.Fatalf("llm = %+v", rep.LLMWorkloads[0])
	}
	if rep.Totals.OneTimeTotal != "500.00" || rep.Totals.HorizonTotal != "725.00" || rep.Totals.P90HorizonTotal != "837.50" {
		t.Fatalf("totals = %+v", rep.Totals)
	}

	// Closed-form 500k turns compaction.
	big := `{"llm_workloads":[{"name":"big","turns":500000,"base_input_tokens":100,"turn_growth_tokens":10,"compaction_cap_tokens":1000,"input_per_1m":"1","output_per_1m":"0","requests_per_month":1}]}`
	if r := runPyScript(t, rel, nil, big, "-", "--months", "120", "--json"); r.ExitCode != 0 || !strings.Contains(r.Stdout, `"499959050"`) {
		t.Fatalf("big loop failed: %+v", r)
	}

	// Usage error on --months 0, plus invalid inputs and symlink rejection.
	if r := runPyScript(t, rel, nil, "{}", "-", "--months", "0"); r.ExitCode != 2 {
		t.Fatalf("expected exit 2 on --months 0, got %+v", r)
	}
	for _, tc := range []struct{ raw, want string }{
		{`{"extra":1}`, "unknown key"},
		{`{"cloud_items":[{"name":"db","unit_price":"NaN","units":1}]}`, "finite"},
		{`{"cloud_items":[{"name":"db","unit_price":1,"units":1,"monthly_growth":"-2"}]}`, "db.monthly_growth"},
	} {
		if r := runPyScript(t, rel, nil, tc.raw, "-"); r.ExitCode != 1 || !strings.Contains(r.Stderr, tc.want) {
			t.Fatalf("bad scenario %s unexpected: %+v", tc.raw, r)
		}
	}
	tmp := t.TempDir()
	realFile := writeFile(t, tmp, "s.json", "{}")
	link := filepath.Join(tmp, "link.json")
	if err := os.Symlink(realFile, link); err != nil {
		t.Fatal(err)
	}
	if r := runPyScript(t, rel, nil, "", link); r.ExitCode != 1 || !strings.Contains(r.Stderr, "symlink") {
		t.Fatalf("symlink should fail: %+v", r)
	}

	// Tiny turn_growth_tokens below cap must not trigger DivisionImpossible.
	tinyGrowth := `{"llm_workloads":[{"name":"tiny","turns":2,"base_input_tokens":0,"turn_growth_tokens":"1e-49","compaction_cap_tokens":100,"input_per_1m":"1","output_per_1m":"0","requests_per_month":1}]}`
	if r := runPyScript(t, rel, nil, tinyGrowth, "-", "--json"); r.ExitCode != 0 || strings.Contains(r.Stderr, "Traceback") {
		t.Fatalf("tiny turn_growth_tokens failed: %+v", r)
	}
	if os.Geteuid() != 0 {
		unreadable := writeFile(t, tmp, "no-read.json", "{}")
		if err := os.Chmod(unreadable, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(unreadable, 0o600) })
		if r := runPyScript(t, rel, nil, "", unreadable); r.ExitCode != 1 || !strings.Contains(r.Stderr, "cannot read") || strings.Contains(r.Stderr, "Traceback") {
			t.Fatalf("unreadable scenario unexpected: %+v", r)
		}
	}
}

func writeFakeIsolationChrome(tb testing.TB, dir string) string {
	tb.Helper()
	py := testkit.RequireNativeBinary(tb, "python3")
	script := "#!" + py + "\n" + `import json, sys
from pathlib import Path
args = sys.argv[1:]
assert "--password-store=basic" in args
assert "--host-resolver-rules=MAP * ~NOTFOUND" in args
assert "--no-proxy-server" in args
profile = Path(next(a.split("=", 1)[1] for a in args if a.startswith("--user-data-dir=")))
prefs = json.loads((profile / "Default" / "Preferences").read_text())
assert prefs["profile"]["default_content_setting_values"]["javascript"] == 2
shot = next(a.split("=", 1)[1] for a in args if a.startswith("--screenshot="))
src = Path(args[-1].removeprefix("file://"))
Path(shot).write_bytes(src.read_bytes())
`
	return testkit.WriteExecutable(tb, filepath.Join(dir, "chrome"), script, 0o700)
}

func TestDiagramsCheckSVGScript(t *testing.T) {
	t.Parallel()
	const rel = "skills/diagrams-as-code/scripts/check_svg.py"
	tmpl := filepath.Join(testkit.RepoRoot(t), "skills/diagrams-as-code/references/svg/templates/illustration.svg")
	if r := runPyScript(t, rel, nil, "", tmpl); r.ExitCode != 0 || !strings.Contains(r.Stdout, ": ok") {
		t.Fatalf("template check failed: %+v", r)
	}
	raw, err := os.ReadFile(tmpl)
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	for _, tc := range []struct{ name, content, want string }{
		{"doctype", "<!DOCTYPE svg [<!ENTITY x 'y'>]>\n" + string(raw), "DOCTYPE"},
		{"pi", "<?xml-stylesheet type='text/xsl' href='x'?>\n" + string(raw), "processing instruction"},
		{"script", strings.Replace(string(raw), "</defs>", "</defs><script>alert(1)</script>", 1), "<script>"},
		{"onload", strings.Replace(string(raw), "</svg>", `<g onload="void 0"/></svg>`, 1), "onload"},
		{"js_href", strings.Replace(string(raw), "</svg>", `<a href="javascript:void(0)"/></svg>`, 1), "javascript:"},
		{"small_font", strings.Replace(string(raw), "font-size: 12px;", "font-size: 10px;", 1), "font-size 10px"},
		{"bad_width", strings.Replace(string(raw), `viewBox="0 0 960 420"`, `viewBox="0 0 800 420"`, 1), "expected 960"},
	} {
		p := writeFile(t, tmp, tc.name+".svg", tc.content)
		if r := runPyScript(t, rel, nil, "", p); r.ExitCode != 1 || !strings.Contains(r.Stdout, tc.want) {
			t.Fatalf("%s expected %q, got %+v", tc.name, tc.want, r)
		}
	}
	link := filepath.Join(tmp, "link.svg")
	if err := os.Symlink(tmpl, link); err != nil {
		t.Fatal(err)
	}
	if r := runPyScript(t, rel, nil, "", link); r.ExitCode != 1 || !strings.Contains(r.Stdout, "symlink") {
		t.Fatalf("symlink SVG should fail: %+v", r)
	}

	chrome := writeFakeIsolationChrome(t, tmp)
	outDir := filepath.Join(tmp, "shots")
	env := testkit.BaseEnv(t, tmp, "CHROME="+chrome)
	if r := runPyScript(t, rel, env, "", tmpl, "--render", outDir); r.ExitCode != 0 {
		t.Fatalf("render failed: %+v", r)
	}
	brand, _ := os.ReadFile(filepath.Join(outDir, "illustration.png"))
	fb, _ := os.ReadFile(filepath.Join(outDir, "illustration.fallback.png"))
	if !strings.Contains(string(brand), "Google Sans") || strings.Contains(string(fb), "Google Sans") {
		t.Fatalf("brand/fallback font stripping failed")
	}

	// Comment-breakout payload must not survive into fallback SVG sent to Chrome.
	breakout := strings.Replace(string(raw), "</svg>", `<!-- -Google Sans-><foreignObject width="100" height="100"><iframe xmlns="http://www.w3.org/1999/xhtml" src="file:///etc/passwd"/></foreignObject><!-Google Sans- --></svg>`, 1)
	breakoutPath := writeFile(t, tmp, "breakout.svg", breakout)
	if r := runPyScript(t, rel, env, "", breakoutPath, "--render", outDir); r.ExitCode != 0 {
		t.Fatalf("breakout render failed: %+v", r)
	}
	breakoutFB, _ := os.ReadFile(filepath.Join(outDir, "breakout.fallback.png"))
	if strings.Contains(string(breakoutFB), "<foreignObject") || strings.Contains(string(breakoutFB), "file://") {
		t.Fatalf("comment-breakout payload leaked into fallback SVG: %s", string(breakoutFB))
	}

	// Oversized SVG is rejected cleanly before loading full contents.
	bigPath := filepath.Join(tmp, "huge.svg")
	f, err := os.Create(bigPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(5*1024*1024 + 1); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	_ = f.Close()
	if r := runPyScript(t, rel, nil, "", bigPath); r.ExitCode != 1 || !strings.Contains(r.Stdout, "bytes limit") {
		t.Fatalf("oversized SVG unexpected: %+v", r)
	}

	// xml:space and xml:lang attributes survive --render re-serialization without namespace errors.
	xmlAttrSVG := strings.Replace(string(raw), "</svg>", `<text x="10" y="20" font-size="14" xml:space="preserve" xml:lang="en">hi</text></svg>`, 1)
	xmlAttrPath := writeFile(t, tmp, "xmlattr.svg", xmlAttrSVG)
	if r := runPyScript(t, rel, env, "", xmlAttrPath, "--render", outDir); r.ExitCode != 0 {
		t.Fatalf("xml attribute render failed: %+v", r)
	}
	xmlAttrFB, _ := os.ReadFile(filepath.Join(outDir, "xmlattr.fallback.png"))
	if !strings.Contains(string(xmlAttrFB), `xml:space="preserve"`) || !strings.Contains(string(xmlAttrFB), `xml:lang="en"`) {
		t.Fatalf("xml attributes lost in fallback SVG: %s", string(xmlAttrFB))
	}
	xmlBaseSVG := strings.Replace(string(raw), "</svg>", `<g xml:base="https://evil.example/"><text x="10" y="20" font-size="14">hi</text></g></svg>`, 1)
	xmlBasePath := writeFile(t, tmp, "xmlbase.svg", xmlBaseSVG)
	if r := runPyScript(t, rel, env, "", xmlBasePath, "--render", outDir); r.ExitCode == 0 || !strings.Contains(r.Stderr+r.Stdout, "unsupported namespace") {
		t.Fatalf("xml:base should be rejected during render: %+v", r)
	}

	// Symlinked --render directory is refused.
	targetDir := t.TempDir()
	symlinkDir := filepath.Join(tmp, "render-link")
	if err := os.Symlink(targetDir, symlinkDir); err != nil {
		t.Fatal(err)
	}
	if r := runPyScript(t, rel, env, "", tmpl, "--render", symlinkDir); r.ExitCode != 1 || !strings.Contains(r.Stderr, "symlink") {
		t.Fatalf("symlink render dir should fail: %+v", r)
	}
}
