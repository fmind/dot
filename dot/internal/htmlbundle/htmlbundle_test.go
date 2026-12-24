package htmlbundle_test

import (
	"bytes"
	"errors"
	stdhtml "html"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pgregory.net/rapid"

	dotcli "github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/htmlbundle"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func TestStripCSSCommentsAndBuildDocument(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"plain comment", "a{/*x*/}b", "a{ }b"},
		{"string comment", `a{content:"/*";background:url(x);content:"*/"}`, `a{content:"/*";background:url(x);content:"*/"}`},
		{"unquoted url comment", "a{background:url(data:,/*);b:1/* */}", "a{background:url(data:,/*);b:1 }"},
		{"escaped url", `a{background:u\72 l(data:,/*);b:url(x)}`, `a{background:u\72 l(data:,/*);b:url(x)}`},
		{"dimension token", `a{--x:1\20 url(a" ) /* ");b:url(x)}`, `a{--x:1\20 url(a" ) /* ");b:url(x)}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := htmlbundle.StripCSSComments(tc.in); got != tc.want {
				t.Fatalf("StripCSSComments(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
	doc := htmlbundle.BuildDocument("<p>Hi</p>", "T <1>", "en", "neutral", "</style>.a{}", htmlbundle.NeutralFavicon, "", "x = '</script><!--'")
	if !strings.Contains(doc, "&lt;1&gt;") || !strings.Contains(doc, `<\/style>`) || !strings.Contains(doc, `<\/script>`) || !strings.Contains(doc, `<\!--`) {
		t.Fatalf("BuildDocument escaping failed:\n%s", doc)
	}
}

func TestAuditHTMLDepthLimitAndEdgeCases(t *testing.T) {
	t.Parallel()
	deep := `<img src="https://evil.example/deep.png">`
	for range 10 {
		deep = `<iframe srcdoc="` + stdhtml.EscapeString(deep) + `"></iframe>`
	}
	findings := htmlbundle.AuditHTML("<!doctype html><html><body>"+deep+"</body></html>", htmlbundle.DefaultMaxBytes)
	if !strings.Contains(strings.Join(findings, "\n"), "exceeds max nesting depth") {
		t.Fatalf("expected nesting depth finding, got %v", findings)
	}
	if f := htmlbundle.AuditHTML(`<!doctype html><html><head><link rel="icon" href="data:image/svg+xml,x"></head><body></body></html>`, 0); len(f) != 0 {
		t.Fatalf("expected clean doc, got %v", f)
	}
	if f := htmlbundle.AuditHTML(`<!doctype html><html><head><link rel="stylesheet" href="data:text/css,a{}"></head><body></body></html>`, 0); len(f) == 0 {
		t.Fatal("expected stylesheet data URI finding")
	}
	if f := htmlbundle.AuditHTML("<!doctype html><html><body><!-- <!doctype html> --><script>const x='<!doctype html>';</script></body></html>", 0); len(f) != 0 {
		t.Fatalf("comment/script doctype must not count, got %v", f)
	}
	// Release-gate P0 regressions: self-closing <style/>, <svg><style|title>, @import leading space, srcset parens.
	for name, doc := range map[string]string{
		"self_closing_style":           `<!doctype html><html><head><style/>body{background:url(https://attacker.example/beacon)}</style></head><body></body></html>`,
		"svg_style_comment":            `<!doctype html><svg><style><!--</style>-->body{background:url(https://attacker.example/beacon)}</style></svg>`,
		"svg_title_script":             `<!doctype html><svg><title><script src="https://attacker.example/x.js"></script></title></svg>`,
		"svg_title_img":                `<!doctype html><svg><title><img src="https://attacker.example/x.png"></title></svg>`,
		"import_leading_space":         `<!doctype html><style>@import " https://attacker.example/exfil.css";</style>`,
		"srcset_paren_comma":           `<!doctype html><img srcset="data:image/gif;base64,R0lGODlhAQABAAAAACw= (,data:),https://attacker.example/beacon.png">`,
		"imageset_link_parens":         `<!doctype html><link rel="icon" imagesrcset="data:image/png;base64,AA== (,data:image/),https://attacker.example/beacon.png">`,
		"noscript_external_img":        `<!doctype html><noscript><img src="https://attacker.example/noscript.png"></noscript>`,
		"srcset_nested_parens":         `<!doctype html><img srcset="data:image/gif;base64,R0lGODlhAQABAAAAACw= ((x),https://attacker.example/beacon.png">`,
		"imagesrcset_nested_parens":    `<!doctype html><link rel="icon" imagesrcset="data:image/png;base64,AA== ((),https://attacker.example/beacon.png">`,
		"css_comment_hex_import":       `<!doctype html><style>@impor\74/*x*/\75 rl(https://attacker.example/exfil.css);</style>`,
		"css_comment_hex_url":          `<!doctype html><div style="background:re\64/*x*/\75 rl(https://attacker.example/beacon.png)">x</div>`,
		"inline_svg_mask_url":          `<!doctype html><svg><rect width="10" height="10" mask="url(https://attacker.example/beacon.png)"/></svg>`,
		"inline_svg_mask_escape":       `<!doctype html><svg><rect width="10" height="10" mask="\75 rl(https://attacker.example/beacon.png)"/></svg>`,
		"inline_svg_smil_set":          `<!doctype html><svg><image width="10" height="10"><set attributeName="href" to="https://attacker.example/beacon.png"/></image></svg>`,
		"inline_svg_smil_animate_vals": `<!doctype html><svg><image width="10" height="10"><animate attributeName="xlink:href" values="#ok;https://attacker.example/beacon.png"/></image></svg>`,
		"inline_svg_smil_mask_css":     `<!doctype html><svg><rect width="10" height="10"><set attributeName="mask" to="\75 rl(https://attacker.example/beacon.png)"/></rect></svg>`,
		"inline_svg_gradient_href":     `<!doctype html><svg><linearGradient href="https://attacker.example/evil.svg#g1"/></svg>`,
	} {
		if f := htmlbundle.AuditHTML(doc, 0); !strings.Contains(strings.Join(f, "\n"), "attacker.example") {
			t.Fatalf("%s bypassed AuditHTML: %v", name, f)
		}
	}
	if f := htmlbundle.AuditHTML(`<!doctype html><svg><defs><linearGradient id="g1"/><linearGradient id="g2" href="#g1"/></defs><rect width="10" height="10" fill="url(#g1)" mask="url(#m1)"><animate attributeName="opacity" from="0" to="1"/></rect></svg>`, 0); len(f) != 0 {
		t.Fatalf("clean inline SVG must pass AuditHTML, got %v", f)
	}
	var manyIframes strings.Builder
	manyIframes.WriteString("<!doctype html><html><body>")
	for i := range 70 {
		manyIframes.WriteString(`<iframe srcdoc="<p>`)
		manyIframes.WriteString(strings.Repeat("x", i%5+1))
		manyIframes.WriteRune(rune('a' + (i % 26)))
		manyIframes.WriteRune(rune('0' + (i / 26)))
		manyIframes.WriteString(`</p>"></iframe>`)
	}
	manyIframes.WriteString("</body></html>")
	if f := htmlbundle.AuditHTML(manyIframes.String(), 0); !strings.Contains(strings.Join(f, "\n"), "exceeds max nested iframe count") {
		t.Fatalf("expected nested iframe count limit finding, got %v", f)
	}
	deep8 := `<img src="https://attacker.example/deep8.png">`
	for range 8 {
		deep8 = `<iframe srcdoc="` + stdhtml.EscapeString(deep8) + `"></iframe>`
	}
	deep8Joined := strings.Join(htmlbundle.AuditHTML("<!doctype html><html><body>"+deep8+"</body></html>", 0), "\n")
	if !strings.Contains(deep8Joined, "attacker.example") || strings.Contains(deep8Joined, "exceeds max nesting depth") {
		t.Fatalf("8-deep srcdoc must catch inner URL without depth limit error, got %q", deep8Joined)
	}
	if f := htmlbundle.AuditHTML(`<!doctype html><style>.x{color:#000 !important}@important{}</style>`, 0); len(f) != 0 {
		t.Fatalf("@important must not trigger @import finding: %v", f)
	}
}

func TestRunBundleAndCheckUnit(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	body := filepath.Join(tmp, "body.html")
	if err := os.WriteFile(body, []byte("<p>Hello</p>\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	customTheme := filepath.Join(tmp, "custom.css")
	if err := os.WriteFile(customTheme, []byte(`@plugin "daisyui/theme" { name: "acme"; }`), 0o600); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(tmp, "out", "index.html")
	fr := &testkit.FakeRunner{
		WhichFn: func(name string) (string, bool) {
			return "/fake/" + name, name == "tailwindcss-extra"
		},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			for i := range len(args) - 1 {
				if args[i] == "-o" {
					_ = os.WriteFile(args[i+1], []byte(".p{margin:0}"), 0o600)
				}
			}
			return runner.CommandResult{}, nil
		},
	}
	var out, errBuf bytes.Buffer
	st := dotcli.New("", true, strings.NewReader(""), &out, &errBuf)
	st.Runner = fr
	if err := htmlbundle.RunBundle(t.Context(), st, htmlbundle.BundleOptions{Body: body, Output: outPath, MaxBytes: -1}); err == nil {
		t.Fatal("expected usage error for negative --max-bytes in RunBundle")
	} else if _, ok := errors.AsType[*errs.UsageError](err); !ok {
		t.Fatalf("expected *errs.UsageError, got %T", err)
	}
	if err := htmlbundle.RunCheck(st, htmlbundle.CheckOptions{Source: outPath, MaxBytes: -1}); err == nil {
		t.Fatal("expected usage error for negative --max-bytes in RunCheck")
	} else if _, ok := errors.AsType[*errs.UsageError](err); !ok {
		t.Fatalf("expected *errs.UsageError, got %T", err)
	}
	if err := htmlbundle.RunBundle(t.Context(), st, htmlbundle.BundleOptions{
		Body:   body,
		Output: outPath,
		Theme:  customTheme,
		AsJSON: true,
	}); err != nil {
		t.Fatalf("RunBundle custom theme failed: %v", err)
	}
	if !strings.Contains(out.String(), `"theme":"acme"`) {
		t.Fatalf("expected acme theme, got %s", out.String())
	}
	out.Reset()
	errBuf.Reset()
	if err := htmlbundle.RunCheck(st, htmlbundle.CheckOptions{Source: outPath, AsJSON: false}); err != nil {
		t.Fatalf("RunCheck clean failed: %v", err)
	}
	if !strings.Contains(out.String(), "ok: true") {
		t.Fatalf("expected ok: true, got %s", out.String())
	}

	// Failing RunCheck with non-JSON writes stderr and returns SilentExitError(1).
	badFile := filepath.Join(tmp, "bad.html")
	if err := os.WriteFile(badFile, []byte("<html><body><a ping=\"https://evil.example/p\">x</a></body></html>"), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	err := htmlbundle.RunCheck(st, htmlbundle.CheckOptions{Source: badFile, AsJSON: false})
	se, ok := errors.AsType[*errs.SilentExitError](err)
	if !ok || se.ExitCode() != 1 || !strings.Contains(errBuf.String(), "Error:") {
		t.Fatalf("expected SilentExitError(1) with stderr, got err=%v stderr=%q", err, errBuf.String())
	}

	// Tailwind failure returns error without writing output.
	fr.RunFn = func([]string, runner.RunOptions) (runner.CommandResult, error) {
		return runner.CommandResult{Stderr: "boom", ReturnCode: 1}, nil
	}
	if err := htmlbundle.RunBundle(t.Context(), st, htmlbundle.BundleOptions{
		Body:   body,
		Output: filepath.Join(tmp, "fail.html"),
		Theme:  "neutral",
	}); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected tailwind failure error, got %v", err)
	}

	// Custom theme pointing at symlink fails closed.
	symTheme := filepath.Join(tmp, "sym.css")
	_ = os.Symlink(customTheme, symTheme)
	if err := htmlbundle.RunBundle(t.Context(), st, htmlbundle.BundleOptions{
		Body:   body,
		Output: filepath.Join(tmp, "symout.html"),
		Theme:  symTheme,
	}); err == nil || !strings.Contains(strings.ToLower(err.Error()), "symlink") {
		t.Fatalf("expected symlink theme error, got %v", err)
	}
}

func TestStripCSSCommentsPropertyNoPanicAndCatchesExternalURL(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(rt *rapid.T) {
		s := rapid.StringOf(rapid.RuneFrom([]rune("abcurl/*'\"\\()\n\r\f;:,0123456789abcdefABCDEF{}@ "))).Draw(rt, "css")
		_ = htmlbundle.StripCSSComments(s)
		slug := rapid.StringMatching(`[a-z0-9]{2,8}`).Draw(rt, "slug")
		doc := `<!doctype html><html><head><style>` + s + `; .z{background:url(https://evil.example/` + slug + `.png)}</style></head><body></body></html>`
		_ = htmlbundle.AuditHTML(doc, 0)
	})
}

func FuzzAuditHTML(f *testing.F) {
	f.Add("<!doctype html><html><body><p>ok</p></body></html>")
	f.Add(`<!doctype html><html><head><style>@\69 ` + `m` + `port "https://evil.example/a.css";</style></head><body></body></html>`)
	f.Add(`<!doctype html><html><body><iframe srcdoc='<img src="https://evil.example/f.png">'></iframe></body></html>`)
	f.Fuzz(func(_ *testing.T, input string) {
		_ = htmlbundle.AuditHTML(input, htmlbundle.DefaultMaxBytes)
	})
}
