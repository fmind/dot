package skills_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

func runPyScript(tb testing.TB, env []string, args ...string) testkit.Result {
	tb.Helper()
	py := testkit.RequireNativeBinary(tb, "python3")
	script := filepath.Join(testkit.RepoRoot(tb), "skills/diagrams-as-code/scripts/check_svg.py")
	cmdArgs := append([]string{"-I", script}, args...)
	if env == nil {
		env = testkit.BaseEnv(tb, tb.TempDir())
	}
	return testkit.Run(tb, testkit.RunOpts{Env: env}, py, cmdArgs...)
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
	tmpl := filepath.Join(testkit.RepoRoot(t), "skills/diagrams-as-code/references/svg/templates/illustration.svg")
	if r := runPyScript(t, nil, tmpl); r.ExitCode != 0 || !strings.Contains(r.Stdout, ": ok") {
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
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := writeFile(t, t.TempDir(), tc.name+".svg", tc.content)
			if r := runPyScript(t, nil, p); r.ExitCode != 1 || !strings.Contains(r.Stdout, tc.want) {
				t.Fatalf("%s expected %q, got %+v", tc.name, tc.want, r)
			}
		})
	}
	link := filepath.Join(tmp, "link.svg")
	if err := os.Symlink(tmpl, link); err != nil {
		t.Fatal(err)
	}
	if r := runPyScript(t, nil, link); r.ExitCode != 1 || !strings.Contains(r.Stdout, "symlink") {
		t.Fatalf("symlink SVG should fail: %+v", r)
	}

	chrome := writeFakeIsolationChrome(t, tmp)
	outDir := filepath.Join(tmp, "shots")
	env := testkit.BaseEnv(t, tmp, "CHROME="+chrome)
	if r := runPyScript(t, env, tmpl, "--render", outDir); r.ExitCode != 0 {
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
	if r := runPyScript(t, env, breakoutPath, "--render", outDir); r.ExitCode != 0 {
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
	if r := runPyScript(t, nil, bigPath); r.ExitCode != 1 || !strings.Contains(r.Stdout, "bytes limit") {
		t.Fatalf("oversized SVG unexpected: %+v", r)
	}

	// xml:space and xml:lang attributes survive --render re-serialization without namespace errors.
	xmlAttrSVG := strings.Replace(string(raw), "</svg>", `<text x="10" y="20" font-size="14" xml:space="preserve" xml:lang="en">hi</text></svg>`, 1)
	xmlAttrPath := writeFile(t, tmp, "xmlattr.svg", xmlAttrSVG)
	if r := runPyScript(t, env, xmlAttrPath, "--render", outDir); r.ExitCode != 0 {
		t.Fatalf("xml attribute render failed: %+v", r)
	}
	xmlAttrFB, _ := os.ReadFile(filepath.Join(outDir, "xmlattr.fallback.png"))
	if !strings.Contains(string(xmlAttrFB), `xml:space="preserve"`) || !strings.Contains(string(xmlAttrFB), `xml:lang="en"`) {
		t.Fatalf("xml attributes lost in fallback SVG: %s", string(xmlAttrFB))
	}
	xmlBaseSVG := strings.Replace(string(raw), "</svg>", `<g xml:base="https://evil.example/"><text x="10" y="20" font-size="14">hi</text></g></svg>`, 1)
	xmlBasePath := writeFile(t, tmp, "xmlbase.svg", xmlBaseSVG)
	if r := runPyScript(t, nil, xmlBasePath); r.ExitCode == 0 || !strings.Contains(r.Stdout, "unsupported attribute namespace") {
		t.Fatalf("xml:base should be rejected statically without --render: %+v", r)
	}
	if r := runPyScript(t, nil, xmlBasePath, "--json"); r.ExitCode != 1 || !strings.Contains(r.Stdout, `"passed": false`) || !strings.Contains(r.Stdout, "unsupported attribute namespace") {
		t.Fatalf("--json xml:base output unexpected: %+v", r)
	}

	// Duplicate stems with --json emit structured JSON instead of plain stderr only.
	d1 := writeFile(t, filepath.Join(tmp, "a"), "dup.svg", string(raw))
	d2 := writeFile(t, filepath.Join(tmp, "b"), "dup.svg", string(raw))
	if r := runPyScript(t, env, d1, d2, "--render", outDir, "--json"); r.ExitCode != 1 || !strings.Contains(r.Stdout, `"passed": false`) || !strings.Contains(r.Stdout, "duplicate SVG stem") {
		t.Fatalf("duplicate stem --json output unexpected: %+v", r)
	}

	// Deep nesting fails cleanly without RecursionError.
	deep := strings.Replace(string(raw), "</svg>", strings.Repeat("<g>", 300)+strings.Repeat("</g>", 300)+"</svg>", 1)
	deepPath := writeFile(t, tmp, "deep.svg", deep)
	if r := runPyScript(t, nil, deepPath); r.ExitCode != 1 || strings.Contains(r.Stderr, "RecursionError") || !strings.Contains(r.Stdout, "max depth") {
		t.Fatalf("deep SVG nesting unexpected: %+v", r)
	}

	// CSS url()/@import and missing a11y attributes are rejected.
	for _, tc := range []struct{ name, content, want string }{
		{"css_url", strings.Replace(string(raw), "</defs>", `<style>.x { fill: url(https://evil.example/x.svg#a); }</style></defs>`, 1), "non-fragment URL"},
		{"css_import", strings.Replace(string(raw), "</defs>", `<style>@import "https://evil.example/a.css";</style></defs>`, 1), "imports"},
		{"missing_a11y", `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 960 420"></svg>`, `role="img"`},
		{"width_flag", strings.Replace(string(raw), `viewBox="0 0 960 420"`, `viewBox="0 0 640 420"`, 1), "expected 960"},
	} {
		p := writeFile(t, tmp, tc.name+".svg", tc.content)
		if r := runPyScript(t, nil, p); r.ExitCode != 1 || !strings.Contains(r.Stdout, tc.want) {
			t.Fatalf("%s expected %q, got %+v", tc.name, tc.want, r)
		}
	}
	widthPath := filepath.Join(tmp, "width_flag.svg")
	if r := runPyScript(t, nil, widthPath, "--width", "640"); r.ExitCode != 0 {
		t.Fatalf("--width 640 should accept 640 viewBox: %+v", r)
	}

	// Symlinked --render directory is refused.
	targetDir := t.TempDir()
	symlinkDir := filepath.Join(tmp, "render-link")
	if err := os.Symlink(targetDir, symlinkDir); err != nil {
		t.Fatal(err)
	}
	if r := runPyScript(t, env, tmpl, "--render", symlinkDir); r.ExitCode != 1 || !strings.Contains(r.Stderr, "symlink") {
		t.Fatalf("symlink render dir should fail: %+v", r)
	}
}
