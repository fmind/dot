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
	installFakeTailwind(t, binDir, logPath, ".btn{background:#1f2937}")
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
