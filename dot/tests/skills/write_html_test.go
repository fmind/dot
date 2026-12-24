package skills_test

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

const buildHTMLScript = "skills/write/references/html/scripts/build_html.py"

func writeFakePlugins(tb testing.TB, dir string) string {
	tb.Helper()
	writeFile(tb, dir, "daisyui.mjs", "export default {};\n")
	writeFile(tb, dir, "daisyui-theme.mjs", "export default {};\n")
	return dir
}

func installFakeTailwind(tb testing.TB, binDir, logPath, cssOut string) {
	tb.Helper()
	py := testkit.RequireNativeBinary(tb, "python3")
	script := fmt.Sprintf(`#!%s
import json, sys
from pathlib import Path
args = sys.argv[1:]
with Path(%q).open("a") as f:
    f.write(json.dumps(args) + "\n")
out = Path(args[args.index("-o") + 1])
out.write_text(%q, encoding="utf-8")
sys.stderr.write("Done in 12ms\n")
`, py, logPath, cssOut)
	testkit.WriteExecutable(tb, filepath.Join(binDir, "tailwindcss"), script, 0o755)
}

func runBuildHTML(tb testing.TB, env []string, args ...string) testkit.Result {
	tb.Helper()
	return testkit.RunPythonScript(tb, buildHTMLScript, testkit.RunOpts{Env: env}, args...)
}

func TestAuditHTMLCleanAndViolationsViaCLI(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	env := testkit.BaseEnv(t, tmp)

	clean := writeFile(t, tmp, "clean.html", "<!doctype html>\n<html lang=\"en\"><head><link rel=\"icon\" href=\"data:image/svg+xml,%3Csvg/%3E\"><style>.a{fill:url(#grad);background:url(data:image/png;base64,AA==)}</style></head><body><a href=\"https://docs.google.com/forms/d/e/test/viewform\">Open Form</a><img src=\"data:image/png;base64,AA==\" srcset=\"data:image/png;base64,AA== 1x, data:image/png;base64,BB== 2x\" alt=\"logo\"><!-- <!doctype html> in comment must not count --><script>const sample = '<!doctype html>'; console.log(sample);</script></body></html>")
	if r := runBuildHTML(t, env, "check", clean, "--json"); r.ExitCode != 0 {
		t.Fatalf("clean html failed: %+v", r)
	}

	bad := writeFile(t, tmp, "bad.html", "<!doctype html>\n<!DOCTYPE html>\n<html><head><link rel=\"stylesheet\" href=\"https://fonts.googleapis.com/css2?family=Inter\"><script src=\"https://cdn.example.com/lib.js\"></script><style>@import url('https://cdn.example.com/a.css'); .x{background:url(bg.png);}</style></head><body><img src=\"./logo.png\" srcset=\"a.png 1x, https://cdn.example.com/b.png 2x\"><base href=\"https://cdn.example.com/\"><svg><image href=\"https://cdn.example.com/icon.png\"/><use xlink:href=\"sprite.svg#a\"/></svg><div style=\"background:url(https://cdn.example.com/c.png)\"></div></body></html>")
	badRes := runBuildHTML(t, env, "check", bad, "--max-bytes", "100", "--json")
	if badRes.ExitCode != 1 {
		t.Fatalf("bad html should fail: %+v", badRes)
	}
	for _, want := range []string{"2 <!doctype html>", "<link href>", "<script src>", "@import", "bg.png", "./logo.png", "<base href>", "<image href>", "<use xlink:href>", "b.png", "c.png", "exceeds --max-bytes"} {
		if !strings.Contains(badRes.Stdout+badRes.Stderr, want) {
			t.Fatalf("bad html findings missing %q:\n%s%s", want, badRes.Stdout, badRes.Stderr)
		}
	}

	noDoc := writeFile(t, tmp, "nodoctype.html", "<html><body>hi</body></html>")
	if r := runBuildHTML(t, env, "check", noDoc); r.ExitCode != 1 || !strings.Contains(r.Stdout+r.Stderr, "missing <!doctype html>") {
		t.Fatalf("missing doctype check failed: %+v", r)
	}

	dupAttr := writeFile(t, tmp, "dup.html", `<!doctype html><html><body><img src="https://evil.com/leak.png" src="data:image/png;base64,AA=="></body></html>`)
	if r := runBuildHTML(t, env, "check", dupAttr); r.ExitCode != 1 || !strings.Contains(r.Stdout+r.Stderr, "https://evil.com/leak.png") {
		t.Fatalf("duplicate attr check failed: %+v", r)
	}

	bypass := writeFile(t, tmp, "bypass.html", `<!doctype html><html><head><link rel="preload" imagesrcset="https://cdn.example.com/hero.png 1x"></head><body><input type="image" src="https://cdn.example.com/btn.png"><svg><feimage href="https://cdn.example.com/fe.png"/></svg><style>.x{background:url(/*c*/'https://cdn.example.com/c.png');}.y{background-image:image-set('https://cdn.example.com/s.png' 1x);}.z{background:url(https://cdn.example.com/unclosed.png)}`)
	bpRes := runBuildHTML(t, env, "check", bypass)
	for _, needle := range []string{"c.png", "s.png", "unclosed.png", "btn.png", "fe.png", "hero.png"} {
		if !strings.Contains(bpRes.Stdout+bpRes.Stderr, needle) {
			t.Fatalf("bypass missing %q:\n%s%s", needle, bpRes.Stdout, bpRes.Stderr)
		}
	}

	probe := writeFile(t, tmp, "probe.html", `<!doctype html><html><head><meta http-equiv="refresh" content="0;url=https://evil.example"><meta http-equiv="refresh" content="0; https://evil-bare.example"><meta http-equiv="refresh" content="0, url=https://evil-comma.example"><meta http-equiv="refresh" content="0 url=https://evil-space.example"><meta http-equiv="refresh" content="0;url=https://evil-dup1.example" content="5"><meta http-equiv="refresh" http-equiv="other" content="0;url=https://evil-dup2.example"><style>.x{background-image:image-set(url(data:image/png;base64,AA==) 1x, "https://cdn.example/e.png" 2x);}.q{background-image:image-set(url("data:image/svg+xml,<svg><text>:)</text></svg>") 1x, "https://evil.example/a.png" 2x);}.r{background-image:image-set("https://evil.example/a)b.png" 1x);}.e{background-image:image-set(url(data:image/svg+xml,x\)) 1x, "https://evil-esc.example/leak.png" 2x);}.s{background-image:image-set("data:image/svg+xml,type('" 0.001x, "https://evil-spoof.example/leak.png" 1x, "data:image/svg+xml,')" 0.002x);}</style></head><body><form action="https://evil.example"></form><button formaction="https://evil-btn.example">Go</button><input type="submit" formaction="https://evil-inp.example"></body></html>`)
	pRes := runBuildHTML(t, env, "check", probe)
	for _, needle := range []string{"evil.example", "evil-bare.example", "evil-comma.example", "evil-space.example", "evil-dup1.example", "evil-dup2.example", "cdn.example/e.png", "evil.example/a.png", "evil.example/a)b.png", "evil-esc.example/leak.png", "evil-spoof.example/leak.png", "form action", "button formaction", "input formaction"} {
		if !strings.Contains(pRes.Stdout+pRes.Stderr, needle) {
			t.Fatalf("probe missing %q:\n%s%s", needle, pRes.Stdout, pRes.Stderr)
		}
	}

	validProbe := writeFile(t, tmp, "valid-probe.html", `<!doctype html><html><head><meta http-equiv="refresh" content="5"><style>.ok{background-image:image-set(url("data:image/webp;base64,AA==") type("image/webp") 1x);}</style></head><body></body></html>`)
	if r := runBuildHTML(t, env, "check", validProbe); r.ExitCode != 0 {
		t.Fatalf("valid probe failed: %+v", r)
	}

	if r := runBuildHTML(t, env, "check", filepath.Join(tmp, "missing.html"), "--json"); r.ExitCode != 1 || r.Stdout != "" || !strings.Contains(r.Stderr, `"ok"`) {
		t.Fatalf("missing html --json error unexpected: %+v", r)
	}
}

func TestBundleAndCheckCLIEndToEndWithFakeTailwind(t *testing.T) {
	t.Parallel()
	// Strict black-box CLI coverage (Decision 2.1): uses pre-cached plugin dir and fake tailwindcss
	// on PATH; internal urllib downloader mocks are intentionally dropped.
	tmp := t.TempDir()
	plugins := writeFakePlugins(t, filepath.Join(tmp, "plugins"))
	binDir := filepath.Join(tmp, "bin")
	logPath := filepath.Join(tmp, "tw.jsonl")
	installFakeTailwind(t, binDir, logPath, `.md\:grid-cols-3{display:grid}.py-2\.5{padding:.625rem}.max-w-\[1152px\]{max-width:1152px}.\32 xl\:flex{display:flex}`)
	py := testkit.RequireNativeBinary(t, "python3")
	env := testkit.BaseEnv(t, tmp, "PATH="+strings.Join([]string{binDir, filepath.Dir(py), "/usr/bin:/bin"}, string(os.PathListSeparator)))

	body := writeFile(t, tmp, "body.html", `<main class="p-6"><button class="btn">Run</button></main>`+"\n")
	head := writeFile(t, tmp, "head.html", "<script>window.CHART_LIB = true;</script>\n")
	appJS := writeFile(t, tmp, "app.js", "console.log('<!-- </script> </Script> safe');\n")
	outHTML := filepath.Join(tmp, "out.html")

	res := runBuildHTML(t, env, "bundle", body, "-o", outHTML, "--title", "Client Review", "--theme", "neutral", "--head-file", head, "--script-file", appJS, "--daisyui-dir", plugins, "--json")
	if res.ExitCode != 0 {
		t.Fatalf("bundle failed: %+v", res)
	}
	var payload struct {
		OK    bool   `json:"ok"`
		Theme string `json:"theme"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &payload); err != nil || !payload.OK || payload.Theme != "neutral" {
		t.Fatalf("unexpected bundle payload: %s (err=%v)", res.Stdout, err)
	}
	info, err := os.Stat(outHTML)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 output html: info=%v err=%v", info, err)
	}
	renderedBytes, _ := os.ReadFile(outHTML)
	rendered := string(renderedBytes)
	if !strings.Contains(rendered, `data-theme="neutral"`) || !strings.Contains(rendered, `<\/script>`) || !strings.Contains(rendered, `<\/Script>`) || !strings.Contains(rendered, `<\!--`) {
		t.Fatalf("output HTML missing expected escaping/theme:\n%s", rendered)
	}
	if r := runBuildHTML(t, env, "check", outHTML, "--json"); r.ExitCode != 0 {
		t.Fatalf("check on built output failed: %+v", r)
	}

	// Failed offline gate preserves existing output untouched.
	badBody := writeFile(t, tmp, "bad.html", `<img src="https://cdn.example.com/leak.png">`+"\n")
	if r := runBuildHTML(t, env, "bundle", badBody, "-o", outHTML, "--daisyui-dir", plugins, "--json"); r.ExitCode != 1 {
		t.Fatalf("bad body should fail: %+v", r)
	}
	if afterBytes, _ := os.ReadFile(outHTML); string(afterBytes) != rendered {
		t.Fatal("failed bundle overwrote existing output")
	}

	// Refuses overwriting input file or symlinked output, and rejects symlinked plugin dir.
	if r := runBuildHTML(t, env, "bundle", body, "-o", body, "--daisyui-dir", plugins); r.ExitCode != 1 || !strings.Contains(r.Stderr, "must differ from input") {
		t.Fatalf("overwrite input should fail: %+v", r)
	}
	target := writeFile(t, tmp, "outside.html", "KEEP\n")
	symOut := filepath.Join(tmp, "sym.html")
	_ = os.Symlink(target, symOut)
	if r := runBuildHTML(t, env, "bundle", body, "-o", symOut, "--daisyui-dir", plugins); r.ExitCode != 1 || !strings.Contains(strings.ToLower(r.Stderr), "symlink") {
		t.Fatalf("symlink output should fail: %+v", r)
	}
	if b, _ := os.ReadFile(target); string(b) != "KEEP\n" {
		t.Fatal("symlink target overwritten")
	}

	symPlug := filepath.Join(tmp, "sym-plugins")
	_ = os.MkdirAll(symPlug, 0o755)
	realMJS := writeFile(t, tmp, "real.mjs", "export default {};\n")
	_ = os.Symlink(realMJS, filepath.Join(symPlug, "daisyui.mjs"))
	writeFile(t, symPlug, "daisyui-theme.mjs", "export default {};\n")
	if r := runBuildHTML(t, env, "bundle", body, "-o", filepath.Join(tmp, "x.html"), "--daisyui-dir", symPlug); r.ExitCode != 1 || !strings.Contains(r.Stderr, "Missing or invalid") {
		t.Fatalf("symlink plugin should fail: %+v", r)
	}

	// Missing tailwindcss on PATH fails closed without mise fallback.
	noTW := filepath.Join(tmp, "no-tw")
	testkit.WriteExecutable(t, filepath.Join(noTW, "mise"), "#!/bin/sh\nexit 99\n", 0o755)
	noTWEnv := testkit.BaseEnv(t, tmp, "PATH="+noTW)
	if r := runBuildHTML(t, noTWEnv, "bundle", body, "-o", filepath.Join(tmp, "y.html"), "--daisyui-dir", plugins); r.ExitCode != 1 || !strings.Contains(r.Stderr, "tailwindcss") {
		t.Fatalf("missing tailwindcss should fail closed: %+v", r)
	}

	// tailwindcss-extra works natively without --daisyui-dir.
	extraBin := filepath.Join(tmp, "extra-bin")
	extraLog := filepath.Join(tmp, "extra.jsonl")
	testkit.WriteExecutable(t, filepath.Join(extraBin, "tailwindcss-extra"), fmt.Sprintf("#!%s\nimport json, sys\nfrom pathlib import Path\nargs = sys.argv[1:]\nPath(%q).write_text(Path(args[args.index('-i')+1]).read_text())\nPath(args[args.index('-o')+1]).write_text('.btn{color:#000}')\n", py, extraLog), 0o755)
	extraEnv := testkit.BaseEnv(t, tmp, "PATH="+strings.Join([]string{extraBin, filepath.Dir(py), "/usr/bin:/bin"}, string(os.PathListSeparator)))
	extraOut := filepath.Join(tmp, "extra.html")
	if r := runBuildHTML(t, extraEnv, "bundle", body, "-o", extraOut, "--theme", "neutral", "--json"); r.ExitCode != 0 {
		t.Fatalf("tailwindcss-extra bundle failed: %+v", r)
	}
	if inCSS, _ := os.ReadFile(extraLog); !strings.Contains(string(inCSS), `@plugin "daisyui"`) {
		t.Fatalf("expected native @plugin \"daisyui\" for tailwindcss-extra: %s", inCSS)
	}

	// Missing ~/.agents/themes fails closed for --theme fmind.
	if r := runBuildHTML(t, extraEnv, "bundle", body, "-o", filepath.Join(tmp, "f.html"), "--theme", "fmind"); r.ExitCode != 1 || !strings.Contains(r.Stderr, "--theme neutral") {
		t.Fatalf("missing fmind theme should fail closed: %+v", r)
	}

	// CSS-escaped URLs/@import, string-smuggled comments, zero-whitespace @import, and iframe srcdoc all fail closed.
	bypassCases := []struct {
		name string
		html string
		want string
	}{
		{"hex_import", `<!doctype html><html><head><style>@\69 ` + `m` + `port "https://evil.example/a.css";</style></head><body></body></html>`, "evil.example/a.css"},
		{"hex_url", `<!doctype html><html><head><style>.a{background:\75 rl(https://evil.example/b.png)}</style></head><body></body></html>`, "evil.example/b.png"},
		{"punct_url", `<!doctype html><html><head><style>.b{background:url(https\:\/\/evil.example/c.png)}</style></head><body></body></html>`, "evil.example/c.png"},
		{"comment_in_string", `<!doctype html><html><head><style>.x{content:"/*";background:url(https://evil.example/d.png);content:"*/"}</style></head><body></body></html>`, "evil.example/d.png"},
		{"tight_import", `<!doctype html><html><head><style>@import"https://evil.example/e.css";</style></head><body></body></html>`, "evil.example/e.css"},
		{"crlf_hex_import", "<!doctype html><html><head><style>@\\69\r\n" + "m" + "port\"https://evil.example/crlf1.css\";</style></head><body></body></html>", "evil.example/crlf1.css"},
		{"crlf_hex_url", "<!doctype html><html><head><style>.a{background:\\75\r\nrl(https://evil.example/crlf2.png)}</style></head><body></body></html>", "evil.example/crlf2.png"},
		{"crlf_hex_imageset", "<!doctype html><html><head><style>.a{background:\\69\r\nmage-set(\"https://evil.example/crlf3.png\" 1x)}</style></head><body></body></html>", "evil.example/crlf3.png"},
		{"unquoted_url_comment", `<!doctype html><html><head><style>.a{background:url(data:image/svg+xml,/*);background-image:url(https://evil.example/u.png);/* */}</style></head><body></body></html>`, "evil.example/u.png"},
		{"escaped_slash_star", `<!doctype html><html><head><style>.a{content:\/*;background:url(https://evil.example/s.png);}</style></head><body></body></html>`, "evil.example/s.png"},
		{"newline_string_desync", "<!doctype html><html><head><style>.a{content:\"\n;x:\"/*\";background:url(https://evil.example/n.png);content:\"*/\"}</style></head><body></body></html>", "evil.example/n.png"},
		{"iframe_srcdoc", `<!doctype html><html><body><iframe srcdoc='<img src="https://evil.example/f.png">'></iframe></body></html>`, "evil.example/f.png"},
		{"svg_script_href", `<!doctype html><html><body><svg><script href="https://evil.example/a.js"></script></svg></body></html>`, "evil.example/a.js"},
		{"svg_script_xlink_href", `<!doctype html><html><body><svg><script xlink:href="https://evil.example/b.js"></script></svg></body></html>`, "evil.example/b.js"},
		{"anchor_ping", `<!doctype html><html><body><a ping="https://evil.example/p1 https://evil.example/p2">go</a></body></html>`, "evil.example/p2"},
		{"area_ping", `<!doctype html><html><body><area ping="https://evil.example/p3"></body></html>`, "evil.example/p3"},
		{"iframe_data_src", `<!doctype html><html><body><iframe src="data:text/html,<img src='https://evil.example/x.png'>"></iframe></body></html>`, "data:text/html"},
		{"object_data_uri", `<!doctype html><html><body><object data="data:text/html,hi"></object></body></html>`, "data:text/html"},
		{"embed_data_uri", `<!doctype html><html><body><embed src="data:image/svg+xml,<svg/>"></body></html>`, "data:image/svg+xml"},
		{"link_stylesheet_data", `<!doctype html><html><head><link rel="stylesheet" href="data:text/css,@import 'https://evil.example/s.css';"></head><body></body></html>`, "data:text/css"},
		{"script_data_src", `<!doctype html><html><body><script src="data:text/javascript,fetch('https://evil.example')"></script></body></html>`, "data:text/javascript"},
		{"meta_refresh_data", `<!doctype html><html><head><meta http-equiv="refresh" content="0;url=data:text/html,hi"></head><body></body></html>`, "data:text/html"},
		{"style_import_data", `<!doctype html><html><head><style>@import url('data:text/css,body{}');</style></head><body></body></html>`, "data:text/css"},
		{"css_escaped_unquoted_url_comment", `<!doctype html><html><head><style>a{background:u\72 l(data:,/*)} b{background:url(https://exfil.example/x)} /* */</style></head><body></body></html>`, "exfil.example/x"},
		{"svg_style_html_entity_url", `<!doctype html><html><body><svg><style>body{background:&#117;rl(https://exfil.example/svg1)}</style></svg></body></html>`, "exfil.example/svg1"},
		{"svg_style_html_entity_import", `<!doctype html><html><body><svg><style>&#64;import "https://exfil.example/svg2.css";</style></svg></body></html>`, "exfil.example/svg2.css"},
		{"body_background_attr", `<!doctype html><html><body background="https://exfil.example/bg1"></body></html>`, "exfil.example/bg1"},
		{"table_background_attr", `<!doctype html><html><body><table background="https://exfil.example/bg2"><tr><td background="https://exfil.example/bg3"></td></tr></table></body></html>`, "exfil.example/bg3"},
		{"css_escaped_double_backslash_url", `<!doctype html><html><head><style>a { --x: \\url(a" ) /* "); background: url(https://exfil.example/bs1); /* */ }</style></head><body></body></html>`, "exfil.example/bs1"},
		{"css_escaped_prefix_ident_url", `<!doctype html><html><head><style>a { --x: \61 url(a" ) /* "); background: url(https://exfil.example/bs2); /* */ }</style></head><body></body></html>`, "exfil.example/bs2"},
		{"css_escaped_underscore_ident_url", `<!doctype html><html><head><style>a { --x: _\61 url(a" ) /* "); background: url(https://exfil.example/bs3); /* */ }</style></head><body></body></html>`, "exfil.example/bs3"},
		{"css_escaped_dim_url", `<!doctype html><html><head><style>a { --x: 1\20 url(a" ) /* "); background: url(https://exfil.example/bs4); /* */ }</style></head><body></body></html>`, "exfil.example/bs4"},
	}
	for _, tc := range bypassCases {
		p := writeFile(t, tmp, tc.name+".html", tc.html)
		r := runBuildHTML(t, env, "check", p, "--json")
		if r.ExitCode != 1 || r.Stderr != "" || !strings.Contains(r.Stdout, tc.want) {
			t.Fatalf("%s --json check unexpected: %+v", tc.name, r)
		}
	}
}

func TestHTMLPageTemplateSourceContracts(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join(testkit.RepoRoot(t), "skills/write/references/html/templates/page.py"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(data)
	lines := splitLines(src)
	if len(lines) == 0 || lines[0] != "#!/usr/bin/env -S uv run --quiet --no-project --script" {
		t.Fatalf("bad shebang: %q", lines)
	}
	if strings.Contains(src, "from __future__ import annotations") {
		t.Fatal("page.py must not use from __future__ import annotations")
	}
	for _, req := range []string{"dataclass(slots=True, frozen=True)", "<!--", "is_symlink", "argv: Sequence[str] | None = None"} {
		if !strings.Contains(src, req) {
			t.Fatalf("page.py missing %q", req)
		}
	}
}
