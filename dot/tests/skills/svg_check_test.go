package skills_test

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/fmind/dot/dot/internal/testkit"
)

const (
	svgCheckScript = "skills/diagrams-as-code/references/svg/scripts/check_svg.py"
	svgTemplateRel = "skills/diagrams-as-code/references/svg/templates/illustration.svg"
)

func svgVariant(tb testing.TB, dir, old, repl string) string {
	tb.Helper()
	data, err := os.ReadFile(filepath.Join(testkit.RepoRoot(tb), svgTemplateRel))
	if err != nil {
		tb.Fatal(err)
	}
	if !strings.Contains(string(data), old) {
		tb.Fatalf("template missing %q", old)
	}
	return writeFile(tb, dir, "concept.svg", strings.Replace(string(data), old, repl, 1))
}

func runSVGCheck(tb testing.TB, env []string, args ...string) testkit.Result {
	tb.Helper()
	return testkit.RunPythonScript(tb, svgCheckScript, testkit.RunOpts{Env: env, Timeout: 90 * time.Second}, args...)
}

func TestSVGTemplatePasses(t *testing.T) {
	t.Parallel()
	tmpl := filepath.Join(testkit.RepoRoot(t), svgTemplateRel)
	if res := runSVGCheck(t, testkit.BaseEnv(t, t.TempDir()), tmpl); res.ExitCode != 0 {
		t.Fatalf("SVG template failed: %+v", res)
	}
}

func TestSVGGuideViolationsAndRelativeFontSizes(t *testing.T) {
	t.Parallel()
	violations := []struct{ name, old, repl, want string }{
		{"role", `role="img" `, "", `role="img"`},
		{"desc-id", `<desc id="desc">`, `<desc id="other">`, "missing id 'desc'"},
		{"aria-labelledby", `aria-labelledby="title desc"`, `aria-labelledby="card"`, "<title> needs an id referenced"},
		{"desc-missing-id", `<desc id="desc">`, "<desc>", "<desc> needs an id referenced"},
		{"small-font", "font-size: 12px;", "font-size: 10px;", "font-size 10px"},
		{"bad-font", "font-size: 12px;", "font-size: 1.2.3px;", "invalid font-size"},
		{"image-href", "</defs>", `</defs><image href="https://example.com/a.png"/>`, "external or raster"},
		{"script", "</defs>", "</defs><script>alert(1)</script>", "<script>"},
		{"import", "<style>\ntext", `<style>@import url("https://fonts.example/x.css");` + "\ntext", "imports"},
		{"width", `viewBox="0 0 960 420"`, `viewBox="0 0 800 420"`, "expected 960"},
		{"unclosed", "</svg>", "", "well-formed"},
	}
	for _, tc := range violations {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			p := svgVariant(t, tmp, tc.old, tc.repl)
			res := runSVGCheck(t, testkit.BaseEnv(t, tmp), p)
			if res.ExitCode != 1 || !strings.Contains(res.Stdout, tc.want) {
				t.Fatalf("%s expected %q, got %+v", tc.name, tc.want, res)
			}
		})
	}
	for _, size := range []string{"0.8em", "1.5rem", "120%", "10pt"} {
		tmp := t.TempDir()
		p := svgVariant(t, tmp, "font-size: 12px;", "font-size: "+size+";")
		if r := runSVGCheck(t, testkit.BaseEnv(t, tmp), p); r.ExitCode != 0 {
			t.Fatalf("relative font %s failed: %+v", size, r)
		}
	}
}

func TestSVGGeometryXMLAndExecutableAttributesFailBeforeRender(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	chromeLog := filepath.Join(tmp, "chrome.called")
	fakeChrome := testkit.WriteExecutable(t, filepath.Join(tmp, "chrome"), "#!/bin/sh\ntouch "+shellSingleQuote(chromeLog)+"\nexit 99\n", 0o700)
	env := testkit.BaseEnv(t, tmp, "CHROME="+fakeChrome)

	for _, vb := range []string{"0 0 960 NaN", "0 0 960 inf", "0 0 960 0", "0 0 960 -1", "inf 0 960 420", "text 0 960 420"} {
		p := svgVariant(t, t.TempDir(), `viewBox="0 0 960 420"`, `viewBox="`+vb+`"`)
		if r := runSVGCheck(t, env, p, "--render", filepath.Join(tmp, "shots")); r.ExitCode != 1 || !strings.Contains(r.Stdout, "invalid viewBox") {
			t.Fatalf("bad viewBox %q unexpected: %+v", vb, r)
		}
	}
	tmplBytes, _ := os.ReadFile(filepath.Join(testkit.RepoRoot(t), svgTemplateRel))
	for _, tc := range []struct{ prefix, want string }{
		{`<?xml-stylesheet type="text/xsl" href="data:application/xml,x"?>` + "\n", "processing instruction"},
		{`<!DOCTYPE svg [<!ENTITY xxe "bad">]>` + "\n", "DOCTYPE"},
	} {
		p := writeFile(t, t.TempDir(), "bad.svg", tc.prefix+string(tmplBytes))
		if r := runSVGCheck(t, env, p, "--render", filepath.Join(tmp, "shots")); r.ExitCode != 1 || !strings.Contains(r.Stdout, tc.want) {
			t.Fatalf("xml %s unexpected: %+v", tc.want, r)
		}
	}
	for _, tc := range []struct{ markup, want string }{
		{`<g onload="void 0"/>`, "event-handler attribute 'onload'"},
		{`<g onclick="void 0"/>`, "event-handler attribute 'onclick'"},
		{`<g ONLOAD="void 0"/>`, "event-handler attribute 'ONLOAD'"},
		{`<a href="javascript:void(0)"/>`, "javascript: URL"},
		{`<a href=" &#x09;JaVa&#x0A;ScRiPt:void(0)"/>`, "javascript: URL"},
		{`<a href="j&#97;vascript:void(0)"/>`, "javascript: URL"},
		{`<x:script xmlns:x="http://www.w3.org/1999/xhtml">alert(1)</x:script>`, "non-SVG namespace"},
		{`<a href="vbscript:msgbox(1)"/>`, "vbscript: URL"},
		{`<a href="data:text/html,&lt;script&gt;alert(1)&lt;/script&gt;"/>`, "data: URL"},
		{`<rect><animate attributeName="href" to="javascript:alert(1)"/></rect>`, "<animate>"},
		{`<rect><set attributeName="onmouseover" to="alert(1)"/></rect>`, "<set>"},
		{`<rect style="background:url(https://evil.example/a.png)"/>`, "style attribute"},
		{`<rect fill="url(https://evil.example/x.svg#g)"/>`, "non-fragment URL"},
		{`<pattern href="https://evil.example/p.svg#p"/>`, "loads 'https://evil.example/p.svg#p'"},
		{`<a href="file:///etc/passwd"/>`, "file: URL"},
	} {
		p := svgVariant(t, t.TempDir(), "</svg>", tc.markup+"</svg>")
		if r := runSVGCheck(t, env, p, "--render", filepath.Join(tmp, "shots")); r.ExitCode != 1 || !strings.Contains(r.Stdout, tc.want) {
			t.Fatalf("markup %s expected %q, got %+v", tc.markup, tc.want, r)
		}
	}
	nonUTF8 := filepath.Join(tmp, "latin1.svg")
	_ = os.WriteFile(nonUTF8, []byte("<?xml version=\"1.0\" encoding=\"iso-8859-1\"?>\n<svg>\xe9</svg>\n"), 0o600)
	if r := runSVGCheck(t, env, nonUTF8, "--render", filepath.Join(tmp, "shots")); r.ExitCode != 1 || !strings.Contains(r.Stdout, "not valid UTF-8") {
		t.Fatalf("latin1 SVG unexpected: %+v", r)
	}
	if _, err := os.Stat(chromeLog); err == nil {
		t.Fatal("invalid SVGs must never launch browser")
	}
}

func TestSVGRenderWithFakeChromeAndRegressions(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	chrome := testkit.WriteFakeChrome(t, filepath.Join(tmp, "chrome"), nil, true)
	out := filepath.Join(tmp, "shots")
	existing := writeFile(t, out, "illustration.fallback.svg", "user-owned SVG")
	res := runSVGCheck(t, testkit.BaseEnv(t, tmp, "CHROME="+chrome), filepath.Join(testkit.RepoRoot(t), svgTemplateRel), "--render", out)
	if res.ExitCode != 0 || !strings.Contains(res.Stdout, "rendered") {
		t.Fatalf("render failed: %+v", res)
	}
	brand, _ := os.ReadFile(filepath.Join(out, "illustration.png"))
	fb, _ := os.ReadFile(filepath.Join(out, "illustration.fallback.png"))
	ex, _ := os.ReadFile(existing)
	if !strings.Contains(string(brand), "Google Sans") || strings.Contains(string(fb), "Google Sans") || string(ex) != "user-owned SVG" {
		t.Fatalf("render outputs unexpected: brand=%v fb=%v ex=%q", strings.Contains(string(brand), "Google Sans"), strings.Contains(string(fb), "Google Sans"), string(ex))
	}

	// Failed render preserves previous screenshots.
	failChrome := testkit.WriteExecutable(t, filepath.Join(tmp, "fail-chrome"), "#!/bin/sh\nexit 0\n", 0o700)
	prevBrand := writeFile(t, out, "illustration.png", "prev-brand")
	prevFB := writeFile(t, out, "illustration.fallback.png", "prev-fb")
	if r := runSVGCheck(t, testkit.BaseEnv(t, tmp, "CHROME="+failChrome), filepath.Join(testkit.RepoRoot(t), svgTemplateRel), "--render", out); r.ExitCode == 0 {
		t.Fatal("missing screenshot output must fail")
	}
	if b, _ := os.ReadFile(prevBrand); string(b) != "prev-brand" {
		t.Fatal("previous brand screenshot overwritten")
	}
	if b, _ := os.ReadFile(prevFB); string(b) != "prev-fb" {
		t.Fatal("previous fallback screenshot overwritten")
	}

	// Missing file, invalid CHROME, dir-as-CHROME, duplicate stems, and negative --width.
	if r := runSVGCheck(t, testkit.BaseEnv(t, tmp), filepath.Join(tmp, "absent.svg")); r.ExitCode != 1 || !strings.Contains(r.Stdout, "file not found") {
		t.Fatalf("missing file unexpected: %+v", r)
	}
	if r := runSVGCheck(t, testkit.BaseEnv(t, tmp, "CHROME="+filepath.Join(tmp, "no-chrome")), filepath.Join(testkit.RepoRoot(t), svgTemplateRel), "--render", out); r.ExitCode != 1 || !strings.Contains(r.Stderr, "CHROME") {
		t.Fatalf("bad CHROME unexpected: %+v", r)
	}
	dirChrome := filepath.Join(tmp, "dir-chrome")
	_ = os.Mkdir(dirChrome, 0o755)
	if r := runSVGCheck(t, testkit.BaseEnv(t, tmp, "CHROME="+dirChrome), filepath.Join(testkit.RepoRoot(t), svgTemplateRel), "--render", out); r.ExitCode != 1 || !strings.Contains(r.Stderr, "CHROME") {
		t.Fatalf("dir CHROME unexpected: %+v", r)
	}
	body := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 960 540" role="img" aria-labelledby="t d"><title id="t">T</title><desc id="d">D</desc></svg>`
	f1 := writeFile(t, tmp, "a/fig.svg", body)
	f2 := writeFile(t, tmp, "b/fig.svg", body)
	if r := runSVGCheck(t, testkit.BaseEnv(t, tmp, "CHROME="+chrome), f1, f2, "--render", out); r.ExitCode != 1 || !strings.Contains(strings.ToLower(r.Stderr), "duplicate") {
		t.Fatalf("duplicate stems should fail: %+v", r)
	}
	if r := runSVGCheck(t, testkit.BaseEnv(t, tmp), f1, "--width", "-1"); r.ExitCode != 2 {
		t.Fatalf("negative --width should exit 2: %+v", r)
	}
	regFile := writeFile(t, tmp, "not-a-dir", "keep\n")
	if r := runSVGCheck(t, testkit.BaseEnv(t, tmp, "CHROME="+chrome), f1, "--render", regFile); r.ExitCode != 1 || !strings.Contains(r.Stderr, "render error:") {
		t.Fatalf("regular-file --render should report render error: %+v", r)
	}
}

func TestSVGBrowserIsolationMatchesDirectChromeOnCleanTemplate(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "darwin" {
		t.Skip("headless Chrome screenshots hang on macOS CI runners")
	}
	var chromeBin string
	for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser"} {
		if p, ok := testkit.NativeBinary(name); ok {
			chromeBin = p
			break
		}
	}
	if chromeBin == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("Chrome/Chromium must be available on Linux CI for direct-SVG browser checks")
		}
		t.Skip("Chrome/Chromium unavailable")
	}
	testkit.AcquireHeavy(t)
	tmp := t.TempDir()
	clean := filepath.Join(tmp, "illustration.svg")
	copyFile(t, filepath.Join(testkit.RepoRoot(t), svgTemplateRel), clean)
	out := filepath.Join(tmp, "shots")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	browserEnv := testkit.BaseEnv(t, tmp, "CHROME="+chromeBin)
	res := runSVGCheck(t, browserEnv, clean, "--render", out)
	if res.ExitCode != 0 {
		t.Fatalf("real chrome render failed: %+v", res)
	}
	directShot := filepath.Join(tmp, "direct.png")
	profile := filepath.Join(tmp, "profile")
	if err := os.MkdirAll(profile, 0o755); err != nil {
		t.Fatal(err)
	}
	dr := testkit.Run(t, testkit.RunOpts{Env: browserEnv, Timeout: 60 * time.Second}, chromeBin,
		"--headless=new", "--password-store=basic", "--hide-scrollbars", "--disable-gpu",
		"--no-proxy-server", "--user-data-dir="+profile, "--window-size=960,420",
		"--screenshot="+directShot, "file://"+clean,
	)
	if dr.ExitCode != 0 {
		t.Fatalf("direct chrome failed: %+v", dr)
	}
	got, err := os.ReadFile(filepath.Join(out, "illustration.png"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(directShot)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("isolated check_svg render differs from direct Chrome pixels on clean template")
	}
}
