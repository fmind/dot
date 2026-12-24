package htmlbundle_test

import (
	"bytes"
	"errors"
	stdhtml "html"
	"os"
	"path/filepath"
	"slices"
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

	// Tailwind failure returns trailing root-cause error without writing output and redacts secrets.
	fr.RunFn = func([]string, runner.RunOptions) (runner.CommandResult, error) {
		return runner.CommandResult{
			Stderr:     "≈ tailwindcss v4.1.0\n\nError: unknown utility class with token=sk-abcdefghijklmnopqrstuvwxyz1234\n",
			ReturnCode: 1,
		}, nil
	}
	if err := htmlbundle.RunBundle(t.Context(), st, htmlbundle.BundleOptions{
		Body:   body,
		Output: filepath.Join(tmp, "fail.html"),
		Theme:  "neutral",
	}); err == nil || !strings.Contains(err.Error(), "unknown utility class") || strings.Contains(err.Error(), "sk-abcdefghijklmnopqrstuvwxyz1234") {
		t.Fatalf("expected tailwind trailing redacted error, got %v", err)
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

func TestAuditHTMLCSSImportFunctionURLAndEdgeCases(t *testing.T) {
	t.Parallel()

	t.Run("bypass_regression_escaped_url_in_image_set", func(t *testing.T) {
		t.Parallel()
		doc := `<!doctype html><style>.a{background-image:image-set(u\72 l("data:image/png;base64,AA==") 1x, "https://attacker.example/evil.png" 2x)}</style>`
		findings := htmlbundle.AuditHTML(doc, 0)
		if !strings.Contains(strings.Join(findings, "\n"), "attacker.example/evil.png") {
			t.Fatalf("expected attacker.example/evil.png finding, got %v", findings)
		}
	})

	t.Run("read_function_url_and_image_set", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			name string
			doc  string
			want []string
		}{
			{
				name: "import_quoted",
				doc:  `<!doctype html><style>@import u\72 l("https://attacker.example/quoted.css");</style>`,
				want: []string{"attacker.example/quoted.css"},
			},
			{
				name: "import_comment_and_layer",
				doc:  `<!doctype html><style>@import u\72 l(/* c */ "https://attacker.example/comment.css" layer(base));</style>`,
				want: []string{"attacker.example/comment.css"},
			},
			{
				name: "import_nested_parens",
				doc:  `<!doctype html><style>@import u\72 l(https://attacker.example/nested(1).css);</style>`,
				want: []string{"attacker.example/nested(1)"},
			},
			{
				name: "import_quoted_nested_parens",
				doc:  `<!doctype html><style>@import u\72 l("https://attacker.example/nested(1).css");</style>`,
				want: []string{"attacker.example/nested(1).css"},
			},
			{
				name: "import_unterminated_unquoted",
				doc:  `<!doctype html><style>@import u\72 l(https://attacker.example/eof`,
				want: []string{"attacker.example/eof"},
			},
			{
				name: "background_unterminated_quoted",
				doc:  `<!doctype html><style>.a{background:u\72 l("https://attacker.example/q-eof"`,
				want: []string{"attacker.example/q-eof"},
			},
			{
				name: "background_mixed_prefix_before_string",
				doc:  `<!doctype html><style>.a{background:u\72 l(prefix "https://attacker.example/mixed.png")}</style>`,
				want: []string{"attacker.example/mixed.png"},
			},
			{
				name: "image_set_fn_and_url",
				doc:  `<!doctype html><style>.a{background-image:image-set(u\72 l("https://attacker.example/is-fn.png") 1x, url(https://attacker.example/is-url.png) 2x)}</style>`,
				want: []string{"attacker.example/is-fn.png", "attacker.example/is-url.png"},
			},
			{
				name: "image_set_nested_parens",
				doc:  `<!doctype html><style>.a{background-image:image-set((x) "https://attacker.example/is-paren.png" 1x)}</style>`,
				want: []string{"attacker.example/is-paren.png"},
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				joined := strings.Join(htmlbundle.AuditHTML(tc.doc, 0), "\n")
				for _, want := range tc.want {
					if !strings.Contains(joined, want) {
						t.Fatalf("missing %q in findings: %q", want, joined)
					}
				}
			})
		}
		if f := htmlbundle.AuditHTML(`<!doctype html><style>.a{background-image:image-set(`, 0); len(f) != 0 {
			t.Fatalf("unterminated image-set( should not emit findings or panic, got %v", f)
		}
	})

	t.Run("malformed_imports", func(t *testing.T) {
		t.Parallel()
		for name, tc := range map[string]struct {
			doc  string
			want string
		}{
			"bare":                   {`<!doctype html><style>@import https://attacker.example/bare.css;</style>`, "attacker.example/bare.css"},
			"comment":                {`<!doctype html><style>@import https://attacker.example/c/*skip*/.css}</style>`, "attacker.example/c.css"},
			"newline":                {`<!doctype html><style>@import https://attacker.example/eol` + "\nbody{color:#000}</style>", "attacker.example/eol"},
			"func":                   {`<!doctype html><style>@import foo(https://attacker.example/fn.css);</style>`, "foo(https://attacker.example/fn.css)"},
			"supports_hash_bypass":   {`<!doctype html><style>@supports (--a:@import #y){body{background:url(https://attacker.example/exfil.png);}}</style>`, "attacker.example/exfil.png"},
			"var_fallback_bypass":    {`<!doctype html><div style="--x:no-repeat;background:var(--x,@import #y) url(https://attacker.example/exfil.png);">hi</div>`, "attacker.example/exfil.png"},
			"hash_then_url_sameline": {`<!doctype html><style>@import #y url(https://attacker.example/exfil.png);</style>`, "attacker.example/exfil.png"},
			"var_after_data_url":     {`<!doctype html><style>div{background:var(--x, @import #y url("data:image/png;base64,AA==")) , url(https://attacker.example/after-url.png);}</style>`, "attacker.example/after-url.png"},
			"repeated_import_no_dos": {`<!doctype html><style>` + strings.Repeat("@import x ", 50_000) + `url(https://attacker.example/deep.png)</style>`, "attacker.example/deep.png"},
		} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				joined := strings.Join(htmlbundle.AuditHTML(tc.doc, 0), "\n")
				if !strings.Contains(joined, tc.want) {
					t.Fatalf("missing %q in findings: %q", tc.want, joined)
				}
			})
		}
		for name, doc := range map[string]string{
			"semicolon": `<!doctype html><style>@import ;</style>`,
			"brace":     `<!doctype html><style>@import }</style>`,
			"eof":       `<!doctype html><style>@import`,
		} {
			t.Run("clean_"+name, func(t *testing.T) {
				t.Parallel()
				if f := htmlbundle.AuditHTML(doc, 0); len(f) != 0 {
					t.Fatalf("expected 0 findings for %s, got %v", name, f)
				}
			})
		}
	})

	t.Run("meta_refresh_srcset_and_size_commas", func(t *testing.T) {
		t.Parallel()
		metaCases := []struct {
			name string
			doc  string
			want string
		}{
			{"single_quoted", `<!doctype html><meta http-equiv="refresh" content="0; url='https://attacker.example/sq'">`, "attacker.example/sq"},
			{"double_quoted", `<!doctype html><meta http-equiv="refresh" content='0; url="https://attacker.example/dq"'>`, "attacker.example/dq"},
			{"bare_no_timeout", `<!doctype html><meta http-equiv="refresh" content="https://attacker.example/bare">`, "attacker.example/bare"},
		}
		for _, tc := range metaCases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				joined := strings.Join(htmlbundle.AuditHTML(tc.doc, 0), "\n")
				if !strings.Contains(joined, tc.want) {
					t.Fatalf("missing %q in findings: %q", tc.want, joined)
				}
			})
		}
		if f := htmlbundle.AuditHTML(`<!doctype html><meta http-equiv="refresh" content="">`, 0); len(f) != 0 {
			t.Fatalf("empty meta refresh should be clean, got %v", f)
		}

		srcsetJoined := strings.Join(htmlbundle.AuditHTML(`<!doctype html><img srcset="https://attacker.example/a.png,https://attacker.example/b.png">`, 0), "\n")
		if !strings.Contains(srcsetJoined, "attacker.example/a.png") || !strings.Contains(srcsetJoined, "attacker.example/b.png") {
			t.Fatalf("expected both srcset URLs flagged, got %q", srcsetJoined)
		}

		doc1k := "<!doctype html><p>" + strings.Repeat("a", 1024) + "</p>"
		if joined := strings.Join(htmlbundle.AuditHTML(doc1k, 1000), "\n"); !strings.Contains(joined, "1,000") {
			t.Fatalf("expected formatted 1,000 limit in findings, got %q", joined)
		}
		doc100k := "<!doctype html><p>" + strings.Repeat("a", 100024) + "</p>"
		if joined := strings.Join(htmlbundle.AuditHTML(doc100k, 100000), "\n"); !strings.Contains(joined, "100,000") {
			t.Fatalf("expected formatted 100,000 limit in findings, got %q", joined)
		}
	})
}

func TestRunBundleTextOutput(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	cleanBody := filepath.Join(tmp, "clean.html")
	if err := os.WriteFile(cleanBody, []byte("<p>Hello</p>\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	badBody := filepath.Join(tmp, "bad.html")
	if err := os.WriteFile(badBody, []byte(`<img src="https://attacker.example/x.png">`), 0o600); err != nil {
		t.Fatal(err)
	}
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
	if err := htmlbundle.RunBundle(t.Context(), st, htmlbundle.BundleOptions{
		Body:   cleanBody,
		Output: filepath.Join(tmp, "clean-out.html"),
		Theme:  "neutral",
	}); err != nil {
		t.Fatalf("clean text RunBundle failed: %v", err)
	}
	for _, want := range []string{"ok: true", "bytes:", "findings: []"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in clean RunBundle text output:\n%s", want, out.String())
		}
	}

	out.Reset()
	errBuf.Reset()
	err := htmlbundle.RunBundle(t.Context(), st, htmlbundle.BundleOptions{
		Body:   badBody,
		Output: filepath.Join(tmp, "bad-out.html"),
		Theme:  "neutral",
	})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
	if !strings.Contains(out.String(), "findings:") || !strings.Contains(out.String(), "error:") || !strings.Contains(errBuf.String(), "Error:") {
		t.Fatalf("unexpected failing RunBundle text output: stdout=%q stderr=%q", out.String(), errBuf.String())
	}
}

func TestStripCSSCommentsPropertyNoPanicAndCatchesExternalURL(t *testing.T) {
	t.Parallel()
	closedChunks := []string{
		`/* comment */`,
		`a{content:"/*";}`,
		`a{content:'*/';}`,
		"a{content:\"\n;}",
		`a{background:url(data:,/*);}`,
		`a{background:u\72 l(data:,/*);}`,
		`a{--x:\\url(a" ) /* ");}`,
		`a{--y:1\20 url(a" ) /* ");}`,
		`a{content:\/*;}`,
		` `,
		"\n",
		"\r\n",
		"\f",
	}
	rapid.Check(t, func(rt *rapid.T) {
		s := rapid.StringOf(rapid.RuneFrom([]rune("abcurl/*'\"\\()\n\r\f;:,0123456789abcdefABCDEF{}@ "))).Draw(rt, "css")
		stripped := htmlbundle.StripCSSComments(s)
		if strings.ContainsAny(stripped, "\r\f") {
			rt.Fatalf("StripCSSComments left unnormalized line terminator in %q (input %q)", stripped, s)
		}
		_ = htmlbundle.AuditHTML(`<!doctype html><style>`+s+`</style>`, 0)

		prefixParts := rapid.SliceOfN(rapid.SampledFrom(closedChunks), 0, 12).Draw(rt, "prefix")
		prefix := strings.Join(prefixParts, "")
		if f := htmlbundle.AuditHTML(`<!doctype html><style>`+prefix+`</style>`, 0); len(f) != 0 {
			rt.Fatalf("unexpected false-positive findings for closed prefix %q: %v", prefix, f)
		}
		slug := rapid.StringMatching(`[a-z0-9]{2,8}`).Draw(rt, "slug")
		payloads := []string{
			`.z{background:url(https://evil.example/` + slug + `.png)}`,
			`.z{background:\75 rl(https://evil.example/` + slug + `.png)}`,
			`@import "https://evil.example/` + slug + `.css";`,
			`.z{background-image:image-set("https://evil.example/` + slug + `.png" 1x)}`,
		}
		payload := rapid.SampledFrom(payloads).Draw(rt, "payload")
		doc := "<!doctype html><style>" + prefix + "\n" + payload + "</style>"
		findings := htmlbundle.AuditHTML(doc, 0)
		want := "evil.example/" + slug
		if !strings.Contains(strings.Join(findings, "\n"), want) {
			rt.Fatalf("missed %q for prefix=%q payload=%q: %v", want, prefix, payload, findings)
		}
	})
}

func TestCSSLexerEdgeCases(t *testing.T) {
	t.Parallel()
	cleanCases := []struct {
		name string
		doc  string
	}{
		{"hash_token_url", `<!doctype html><style>.a{color:#url(https://evil.example/a.png)}</style>`},
		{"non_ident_at", `<!doctype html><style>@; @1 .a{color:#123}</style>`},
	}
	for _, tc := range cleanCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if f := htmlbundle.AuditHTML(tc.doc, 0); len(f) != 0 {
				t.Fatalf("expected 0 findings for %s, got %v", tc.name, f)
			}
		})
	}
	catchCases := []struct {
		name string
		doc  string
		want string
	}{
		{"plus_delim_url", `<!doctype html><style>.a{background:+url(https://attacker.example/plus.png)}</style>`, "attacker.example/plus.png"},
		{"escaped_newline_string", "<!doctype html><style>.a{content:\"a\\\nb/*\";background:url(https://attacker.example/esc-nl.png)}</style>", "attacker.example/esc-nl.png"},
		{"mixed_case_escaped_url", `<!doctype html><style>.a{background:U\52 L(https://attacker.example/upper.png)}</style>`, "attacker.example/upper.png"},
		{"cdo_before_url", `<!doctype html><style><!--url(https://attacker.example/cdo.png)--></style>`, "attacker.example/cdo.png"},
	}
	for _, tc := range catchCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			joined := strings.Join(htmlbundle.AuditHTML(tc.doc, 0), "\n")
			if !strings.Contains(joined, tc.want) {
				t.Fatalf("expected %q in findings for %s, got %q", tc.want, tc.name, joined)
			}
		})
	}
	if got := htmlbundle.StripCSSComments(`a{color:red}/* unclosed`); got != `a{color:red} ` {
		t.Fatalf("StripCSSComments unterminated comment = %q, want %q", got, `a{color:red} `)
	}
}

func FuzzAuditHTML(f *testing.F) {
	f.Add("<!doctype html><html><body><p>ok</p></body></html>")
	f.Add(`<!doctype html><html><head><style>@\69 ` + `m` + `port "https://evil.example/a.css";</style></head><body></body></html>`)
	f.Add(`<!doctype html><html><body><iframe srcdoc='<img src="https://evil.example/f.png">'></iframe></body></html>`)
	f.Fuzz(func(_ *testing.T, input string) {
		_ = htmlbundle.AuditHTML(input, htmlbundle.DefaultMaxBytes)
	})
}

func TestAuditHTMLRejectsFrameSrc(t *testing.T) {
	t.Parallel()
	for _, snippet := range []string{
		`<!doctype html><html><frameset><frame src="https://example.com/a.html"></frameset></html>`,
		`<!doctype html><html><frameset><frame src="data:text/html,hi"></frameset></html>`,
	} {
		findings := htmlbundle.AuditHTML(snippet, 0)
		if !slices.ContainsFunc(findings, func(s string) bool { return strings.Contains(s, "<frame src>") }) {
			t.Fatalf("expected <frame src> finding for %s, got %v", snippet, findings)
		}
	}
}
