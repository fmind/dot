package htmlbundle

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	stdhtml "html"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	dotcli "github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
)

var (
	daisyUIPluginFiles = []string{"daisyui.mjs", "daisyui-theme.mjs"}
	closeScriptRE      = regexp.MustCompile(`(?i)</(script)`)
	closeStyleRE       = regexp.MustCompile(`(?i)</(style)`)
	daisyThemePluginRE = regexp.MustCompile(`@plugin\s+["']daisyui/theme["']`)
	themeNameRE        = regexp.MustCompile(`\bname\s*:\s*["']([A-Za-z0-9_-]+)["']`)
)

// BundleOptions configures `dot tool html bundle`.
type BundleOptions struct {
	Body       string
	Output     string
	Title      string
	Lang       string
	Theme      string
	Scan       []string
	HeadFile   string
	ScriptFile string
	ExtraCSS   string
	DaisyUIDir string
	MaxBytes   int
	AsJSON     bool
}

// CheckOptions configures `dot tool html check`.
type CheckOptions struct {
	Source   string
	MaxBytes int
	AsJSON   bool
}

// BundleReport is the JSON output emitted by `dot tool html bundle`.
type BundleReport struct {
	OK       bool     `json:"ok"`
	Output   string   `json:"output"`
	Theme    string   `json:"theme"`
	Bytes    int      `json:"bytes,omitempty"`
	CSSBytes int      `json:"css_bytes,omitempty"`
	Findings []string `json:"findings"`
	Error    string   `json:"error,omitempty"`
}

// CheckReport is the JSON output emitted by `dot tool html check`.
type CheckReport struct {
	OK       bool     `json:"ok"`
	Source   string   `json:"source"`
	Bytes    int      `json:"bytes"`
	Findings []string `json:"findings"`
	Error    string   `json:"error,omitempty"`
}

func validateInputFile(path, label string) (string, error) {
	resolved, err := fsx.RejectSymlinkChain(path, label)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s must be an existing non-symlink file: %s", label, path)
	}
	return resolved, nil
}

func readUTF8File(path string) (string, error) {
	//nolint:gosec // G304: path validated by validateInputFile against symlinks.
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(data) {
		return "", fmt.Errorf("file is not valid UTF-8: %s", path)
	}
	return string(data), nil
}

func jsonQuoteString(s string) (string, error) {
	b, err := json.Marshal(s)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func resolveTailwindMode(r runner.Runner, pluginDir string) (bin, resolvedDir string, err error) {
	if pluginDir != "" {
		resolved, evalErr := filepath.EvalSymlinks(pluginDir)
		if evalErr != nil {
			return "", "", fmt.Errorf("missing or invalid daisyUI plugin directory %s: %w", pluginDir, evalErr)
		}
		for _, name := range daisyUIPluginFiles {
			cand := filepath.Join(resolved, name)
			info, lerr := os.Lstat(cand)
			if lerr != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() || info.Size() == 0 {
				return "", "", fmt.Errorf("missing or invalid daisyUI plugin in %s: %s", resolved, name)
			}
		}
		twBin, ok := r.Which("tailwindcss")
		if !ok {
			return "", "", errors.New("tailwindcss not found on PATH; install standalone tailwindcss or omit --daisyui-dir with tailwindcss-extra")
		}
		return twBin, resolved, nil
	}
	extraBin, ok := r.Which("tailwindcss-extra")
	if !ok {
		return "", "", errors.New("tailwindcss-extra not found on PATH; pin github:dobicinaitis/tailwind-cli-extra in project mise.toml, or pass --daisyui-dir with standalone tailwindcss")
	}
	return extraBin, "", nil
}

func rewriteThemePlugin(css, pluginRef string) string {
	if pluginRef == "" {
		return css
	}
	return daisyThemePluginRE.ReplaceAllStringFunc(css, func(string) string {
		return pluginRef
	})
}

func resolveTheme(theme, daisyThemeMJS string) (name, cssBlock, fontRules, favicon string, err error) {
	pluginRef := ""
	if daisyThemeMJS != "" {
		quoted, qerr := jsonQuoteString(filepath.ToSlash(daisyThemeMJS))
		if qerr != nil {
			return "", "", "", "", qerr
		}
		pluginRef = "@plugin " + quoted
	}
	switch theme {
	case "fmind":
		twPath, daisyPath, ok := discoverFmindThemeFiles()
		if !ok {
			return "", "", "", "", errors.New("fmind theme CSS not found under ~/.agents/themes/{tailwind,daisyui}/fmind.css; run `chezmoi apply` or pass `--theme neutral`")
		}
		twCSS, rerr := readUTF8File(twPath)
		if rerr != nil {
			return "", "", "", "", rerr
		}
		daisyCSS, rerr := readUTF8File(daisyPath)
		if rerr != nil {
			return "", "", "", "", rerr
		}
		return "fmind", twCSS + "\n" + rewriteThemePlugin(daisyCSS, pluginRef), BaseRulesFmind, FmindFavicon, nil
	case "neutral":
		return "neutral", rewriteThemePlugin(NeutralTheme, pluginRef), BaseRulesNeutral, NeutralFavicon, nil
	default:
		customPath, verr := validateInputFile(theme, "--theme")
		if verr != nil {
			return "", "", "", "", fmt.Errorf("--theme must be 'fmind', 'neutral', or an existing non-symlink CSS file: %s", theme)
		}
		raw, rerr := readUTF8File(customPath)
		if rerr != nil {
			return "", "", "", "", rerr
		}
		themeName := "custom"
		if m := themeNameRE.FindStringSubmatch(StripCSSComments(raw)); len(m) == 2 {
			themeName = m[1]
		}
		return themeName, rewriteThemePlugin(raw, pluginRef), BaseRulesNeutral, NeutralFavicon, nil
	}
}

func compileCSS(ctx context.Context, r runner.Runner, scanPaths []string, theme, pluginDir, extraCSS string) (themeName, cssOut, favicon string, err error) {
	twBin, daisyDir, err := resolveTailwindMode(r, pluginDir)
	if err != nil {
		return "", "", "", err
	}
	daisyRef := `@plugin "daisyui"`
	daisyThemeMJS := ""
	if daisyDir != "" {
		quoted, qerr := jsonQuoteString(filepath.ToSlash(filepath.Join(daisyDir, "daisyui.mjs")))
		if qerr != nil {
			return "", "", "", qerr
		}
		daisyRef = "@plugin " + quoted
		daisyThemeMJS = filepath.Join(daisyDir, "daisyui-theme.mjs")
	}
	themeName, themeCSS, fontRules, favicon, err := resolveTheme(theme, daisyThemeMJS)
	if err != nil {
		return "", "", "", err
	}
	tmpDir, err := os.MkdirTemp("", "fmind-html-css-*")
	if err != nil {
		return "", "", "", err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	sources := make([]string, 0, len(scanPaths))
	for _, p := range scanPaths {
		quoted, qerr := jsonQuoteString(filepath.ToSlash(p))
		if qerr != nil {
			return "", "", "", qerr
		}
		sources = append(sources, "@source "+quoted+";")
	}
	inputCSS := filepath.Join(tmpDir, "input.css")
	outputCSS := filepath.Join(tmpDir, "output.css")
	cssInput := strings.Join([]string{
		`@import "tailwindcss" source(none);`,
		strings.Join(sources, "\n"),
		daisyRef + " {",
		"  themes: false;",
		"}",
		themeCSS,
		fontRules,
		CommonCSSRules,
		extraCSS,
	}, "\n")
	if err := os.WriteFile(inputCSS, []byte(cssInput), 0o600); err != nil {
		return "", "", "", err
	}
	res, runErr := r.Run(ctx, []string{twBin, "-i", inputCSS, "-o", outputCSS, "--minify"}, runner.RunOptions{
		Timeout: 120 * time.Second,
		Check:   false,
	})
	if runErr != nil {
		return "", "", "", fmt.Errorf("tailwind compilation failed: %w", runErr)
	}
	//nolint:gosec // G304: outputCSS is inside our freshly created temp dir.
	compiled, readErr := os.ReadFile(outputCSS)
	if res.ReturnCode != 0 || readErr != nil {
		detail := strings.Join(strings.Fields(firstNonEmpty(res.Stderr, res.Stdout)), " ")
		if len(detail) > 400 {
			detail = detail[len(detail)-400:]
		}
		return "", "", "", fmt.Errorf("tailwind compilation failed: %s", detail)
	}
	return themeName, string(compiled), favicon, nil
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func escapeInlineScript(scriptText string) string {
	escaped := closeScriptRE.ReplaceAllString(scriptText, `<\/$1`)
	return strings.ReplaceAll(escaped, "<!--", `<\!--`)
}

func escapeInlineStyle(cssText string) string {
	return closeStyleRE.ReplaceAllString(cssText, `<\/$1`)
}

// BuildDocument assembles one complete self-contained HTML5 document.
func BuildDocument(bodyHTML, title, lang, dataTheme, cssText, faviconURI, headHTML, scriptText string) string {
	parts := []string{
		"<!doctype html>",
		`<html lang="` + stdhtml.EscapeString(lang) + `" data-theme="` + stdhtml.EscapeString(dataTheme) + `">`,
		"<head>",
		`  <meta charset="utf-8">`,
		`  <meta name="viewport" content="width=device-width, initial-scale=1">`,
		`  <meta name="color-scheme" content="light">`,
		fmt.Sprintf("  <title>%s</title>", stdhtml.EscapeString(title)),
		`  <link rel="icon" href="` + stdhtml.EscapeString(faviconURI) + `">`,
		fmt.Sprintf("  <style>%s</style>", escapeInlineStyle(cssText)),
	}
	if h := strings.TrimSpace(headHTML); h != "" {
		parts = append(parts, h)
	}
	parts = append(parts, "</head>", "<body>", strings.TrimSpace(bodyHTML))
	if strings.TrimSpace(scriptText) != "" {
		parts = append(parts, fmt.Sprintf("<script>%s</script>", escapeInlineScript(scriptText)))
	}
	parts = append(parts, "</body>", "</html>", "")
	return strings.Join(parts, "\n")
}

func emitBundleReport(state *dotcli.State, rep BundleReport, asJSON bool) error {
	if asJSON {
		if err := report.WriteJSON(state.Stdout, rep); err != nil {
			return err
		}
	} else {
		_, _ = fmt.Fprintf(state.Stdout, "ok: %t\noutput: %s\ntheme: %s\n", rep.OK, rep.Output, rep.Theme)
		if rep.OK {
			_, _ = fmt.Fprintf(state.Stdout, "bytes: %d\ncss_bytes: %d\nfindings: []\n", rep.Bytes, rep.CSSBytes)
		} else {
			_, _ = fmt.Fprintf(state.Stdout, "findings: %v\nerror: %s\n", rep.Findings, rep.Error)
			_, _ = fmt.Fprintf(state.Stderr, "Error: %s\n", strings.Join(rep.Findings, "; "))
		}
	}
	if !rep.OK {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}

func emitCheckReport(state *dotcli.State, rep CheckReport, asJSON bool) error {
	if asJSON {
		if err := report.WriteJSON(state.Stdout, rep); err != nil {
			return err
		}
	} else {
		_, _ = fmt.Fprintf(state.Stdout, "ok: %t\nsource: %s\nbytes: %d\nfindings: %v\n", rep.OK, rep.Source, rep.Bytes, rep.Findings)
		if !rep.OK {
			_, _ = fmt.Fprintf(state.Stderr, "Error: %s\n", strings.Join(rep.Findings, "; "))
		}
	}
	if !rep.OK {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}

type validatedBundleInputs struct {
	bodyPath     string
	headPath     string
	scriptPath   string
	extraCSSPath string
	scanPaths    []string
	outPath      string
}

func validateBundleInputs(opts BundleOptions) (validatedBundleInputs, error) {
	bodyPath, err := validateInputFile(opts.Body, "body HTML file")
	if err != nil {
		return validatedBundleInputs{}, err
	}
	forbidden := map[string]struct{}{bodyPath: {}}
	scanPaths := []string{bodyPath}
	for _, s := range opts.Scan {
		sp, serr := validateInputFile(s, "--scan file")
		if serr != nil {
			return validatedBundleInputs{}, serr
		}
		scanPaths = append(scanPaths, sp)
		forbidden[sp] = struct{}{}
	}
	headPath, err := validateOptionalInput(opts.HeadFile, "--head-file", forbidden)
	if err != nil {
		return validatedBundleInputs{}, err
	}
	if headPath != "" {
		scanPaths = append(scanPaths, headPath)
	}
	scriptPath, err := validateOptionalInput(opts.ScriptFile, "--script-file", forbidden)
	if err != nil {
		return validatedBundleInputs{}, err
	}
	if scriptPath != "" {
		scanPaths = append(scanPaths, scriptPath)
	}
	extraCSSPath, err := validateOptionalInput(opts.ExtraCSS, "--extra-css", forbidden)
	if err != nil {
		return validatedBundleInputs{}, err
	}
	if opts.Theme != "fmind" && opts.Theme != "neutral" {
		if _, terr := validateOptionalInput(opts.Theme, "--theme", forbidden); terr != nil {
			return validatedBundleInputs{}, terr
		}
	}
	outPath, err := fsx.RejectSymlinkOutputPath(opts.Output, forbidden)
	if err != nil {
		return validatedBundleInputs{}, err
	}
	return validatedBundleInputs{
		bodyPath:     bodyPath,
		headPath:     headPath,
		scriptPath:   scriptPath,
		extraCSSPath: extraCSSPath,
		scanPaths:    scanPaths,
		outPath:      outPath,
	}, nil
}

func validateOptionalInput(raw, label string, forbidden map[string]struct{}) (string, error) {
	if raw == "" {
		return "", nil
	}
	p, err := validateInputFile(raw, label)
	if err != nil {
		return "", err
	}
	forbidden[p] = struct{}{}
	return p, nil
}

func readOptionalUTF8(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	return readUTF8File(path)
}

// RunBundle compiles Tailwind + daisyUI CSS, audits the assembled document, and writes it atomically.
func RunBundle(ctx context.Context, state *dotcli.State, opts BundleOptions) error {
	if opts.MaxBytes < 0 {
		return errs.NewUsage("--max-bytes must be >= 0")
	}
	if opts.Title == "" {
		opts.Title = "Interactive Brief"
	}
	if opts.Lang == "" {
		opts.Lang = "en"
	}
	if opts.Theme == "" {
		opts.Theme = "fmind"
	}
	in, err := validateBundleInputs(opts)
	if err != nil {
		return err
	}
	extraCSS, err := readOptionalUTF8(in.extraCSSPath)
	if err != nil {
		return err
	}
	themeName, compiledCSS, favicon, err := compileCSS(ctx, state.Runner, in.scanPaths, opts.Theme, opts.DaisyUIDir, extraCSS)
	if err != nil {
		return err
	}
	bodyHTML, err := readUTF8File(in.bodyPath)
	if err != nil {
		return err
	}
	headHTML, err := readOptionalUTF8(in.headPath)
	if err != nil {
		return err
	}
	scriptText, err := readOptionalUTF8(in.scriptPath)
	if err != nil {
		return err
	}
	doc := BuildDocument(bodyHTML, opts.Title, opts.Lang, themeName, compiledCSS, favicon, headHTML, scriptText)
	findings := AuditHTML(doc, opts.MaxBytes)
	if len(findings) > 0 {
		rep := BundleReport{
			OK:       false,
			Output:   in.outPath,
			Theme:    themeName,
			Findings: findings,
			Error:    "offline self-containment gate failed: " + strings.Join(findings, "; "),
		}
		return emitBundleReport(state, rep, opts.AsJSON)
	}
	if err := os.MkdirAll(filepath.Dir(in.outPath), 0o750); err != nil {
		return err
	}
	if err := fsx.WriteAtomicFile(in.outPath, []byte(doc), 0o600); err != nil {
		return err
	}
	return emitBundleReport(state, BundleReport{
		OK:       true,
		Output:   in.outPath,
		Theme:    themeName,
		Bytes:    len(doc),
		CSSBytes: len(compiledCSS),
		Findings: []string{},
	}, opts.AsJSON)
}

// RunCheck audits an existing standalone HTML file for strict offline self-containment.
func RunCheck(state *dotcli.State, opts CheckOptions) error {
	if opts.MaxBytes < 0 {
		return errs.NewUsage("--max-bytes must be >= 0")
	}
	htmlPath, err := validateInputFile(opts.Source, "HTML file")
	if err != nil {
		return err
	}
	//nolint:gosec // G304: htmlPath validated by validateInputFile against symlinks.
	f, err := os.Open(htmlPath)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, MaxCheckReadBytes+1))
	if err != nil {
		return err
	}
	if len(raw) > MaxCheckReadBytes {
		msg := fmt.Sprintf("document: size exceeds %s bytes read limit", report.FormatInt(MaxCheckReadBytes))
		return emitCheckReport(state, CheckReport{
			OK:       false,
			Source:   htmlPath,
			Bytes:    len(raw),
			Findings: []string{msg},
			Error:    msg,
		}, opts.AsJSON)
	}
	if !utf8.Valid(raw) {
		return fmt.Errorf("file is not valid UTF-8: %s", htmlPath)
	}
	findings := AuditHTML(string(raw), opts.MaxBytes)
	if findings == nil {
		findings = []string{}
	}
	return emitCheckReport(state, CheckReport{
		OK:       len(findings) == 0,
		Source:   htmlPath,
		Bytes:    len(raw),
		Findings: findings,
	}, opts.AsJSON)
}
