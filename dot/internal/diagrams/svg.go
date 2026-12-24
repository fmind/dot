package diagrams

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	dotcli "github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
)

type runnerOptions = runner.RunOptions

const (
	svgNS       = "http://www.w3.org/2000/svg"
	minFontPX   = 12.0
	maxSVGBytes = 5 * 1024 * 1024
)

var (
	forbiddenSVGTags = map[string]bool{
		"script": true, "foreignobject": true, "iframe": true, "object": true, "embed": true,
		"handler": true, "animate": true, "set": true, "animatemotion": true, "animatetransform": true,
	}
	svgCSSPresentationAttrs = map[string]bool{
		"background": true, "background-image": true, "clip-path": true, "color-profile": true,
		"content": true, "cursor": true, "fill": true, "filter": true, "marker": true,
		"marker-end": true, "marker-mid": true, "marker-start": true, "mask": true,
		"mask-image": true, "offset-path": true, "shape-outside": true, "stroke": true,
	}
	unsafeDTDRE     = regexp.MustCompile(`(?i)<!(?:DOCTYPE|ENTITY)\b`)
	cssURLPrefixRE  = regexp.MustCompile(`(?i)url\(\s*['"]?\s*`)
	cssUnsafeWordRE = regexp.MustCompile(`(?i)\\|@import|@font-face|(?:(?:-webkit-)?image-set|src)\s*\(`)
	fontSizeDeclRE  = regexp.MustCompile(`(?i)font-size\s*:\s*([0-9.]+)(px|pt)?`)
	fontSizeAttrRE  = regexp.MustCompile(`(?i)^\s*([0-9.]+)(px|pt)?\s*$`)
	brandFontsRE    = regexp.MustCompile(`(?:,\s*)?["']?Google Sans(?: Text| Code)?["']?(?:\s*,\s*|\s*)`)
)

// SVGOptions configures `dot tool diagrams check-svg`.
type SVGOptions struct {
	Files     []string
	Width     float64
	RenderDir string
	AsJSON    bool
}

type svgFileReport struct {
	Path     string   `json:"path"`
	Passed   bool     `json:"passed"`
	Findings []string `json:"findings"`
	Rendered []string `json:"rendered,omitempty"`
}

func hasUnsafePI(text string) bool {
	idx := 0
	for {
		pos := strings.Index(text[idx:], "<?")
		if pos < 0 {
			return false
		}
		after := text[idx+pos+2:]
		low := strings.ToLower(after[:min(len(after), 5)])
		isXML := strings.HasPrefix(low, "xml") && len(low) > 3 &&
			(low[3] == ' ' || low[3] == '\t' || low[3] == '\r' || low[3] == '\n' || strings.HasPrefix(low[3:], "?>"))
		if !isXML {
			return true
		}
		idx += pos + 2
	}
}

func hasUnsafeNonFragmentURL(text string) bool {
	locs := cssURLPrefixRE.FindAllStringIndex(text, -1)
	for _, loc := range locs {
		if loc[1] >= len(text) || text[loc[1]] != '#' {
			return true
		}
	}
	return false
}

func hasUnsafeCSS(block string) bool {
	return cssUnsafeWordRE.MatchString(block) || hasUnsafeNonFragmentURL(block)
}

const maxViewBoxDim = 16384

func parseViewBox(raw string) (width, height float64, ok bool) {
	parts := strings.Fields(strings.ReplaceAll(raw, ",", " "))
	if len(parts) != 4 {
		return 0, 0, false
	}
	var vals [4]float64
	for i, p := range parts {
		v, err := strconv.ParseFloat(p, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, 0, false
		}
		vals[i] = v
	}
	if vals[2] <= 0 || vals[3] <= 0 || vals[2] > maxViewBoxDim || vals[3] > maxViewBoxDim {
		return 0, 0, false
	}
	return vals[2], vals[3], true
}

type svgNode struct {
	ns       string
	local    string
	attrs    []xml.Attr
	text     strings.Builder
	children []*svgNode
}

func parseSVGTree(text string) (*svgNode, error) {
	dec := xml.NewDecoder(strings.NewReader(text))
	var stack []*svgNode
	var root *svgNode
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			node := &svgNode{ns: t.Name.Space, local: t.Name.Local, attrs: t.Attr}
			if len(stack) == 0 {
				root = node
			} else {
				parent := stack[len(stack)-1]
				parent.children = append(parent.children, node)
			}
			stack = append(stack, node)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text.Write(t)
			}
		}
	}
	if root == nil {
		return nil, errors.New("no root element")
	}
	return root, nil
}

func attrVal(node *svgNode, name string) (string, bool) {
	for _, a := range node.attrs {
		if a.Name.Space == "" && a.Name.Local == name {
			return a.Value, true
		}
	}
	return "", false
}

func iterText(node *svgNode) string {
	var b strings.Builder
	var walk func(*svgNode)
	walk = func(n *svgNode) {
		b.WriteString(n.text.String())
		for _, ch := range n.children {
			walk(ch)
		}
	}
	walk(node)
	return b.String()
}

func collectIDCounts(root *svgNode) (map[string]int, []string) {
	idCounts := make(map[string]int)
	var idOrder []string
	var walk func(*svgNode)
	walk = func(n *svgNode) {
		if id, ok := attrVal(n, "id"); ok && id != "" {
			if idCounts[id] == 0 {
				idOrder = append(idOrder, id)
			}
			idCounts[id]++
		}
		for _, ch := range n.children {
			walk(ch)
		}
	}
	walk(root)
	return idCounts, idOrder
}

func checkTitleDesc(root *svgNode, labeled []string) []string {
	var problems []string
	for _, name := range []string{"title", "desc"} {
		var found *svgNode
		for _, ch := range root.children {
			if ch.ns == svgNS && ch.local == name {
				found = ch
				break
			}
		}
		if found == nil || strings.TrimSpace(iterText(found)) == "" {
			problems = append(problems, fmt.Sprintf("missing non-empty <%s> as a direct child of <svg>", name))
			continue
		}
		id, _ := attrVal(found, "id")
		if id == "" || !slices.Contains(labeled, id) {
			problems = append(problems, fmt.Sprintf("<%s> needs an id referenced by aria-labelledby", name))
		}
	}
	return problems
}

func checkRootA11y(root *svgNode, expectedWidth float64) []string {
	var problems []string
	vb, _ := attrVal(root, "viewBox")
	w, _, okVB := parseViewBox(vb)
	if !okVB {
		problems = append(problems, "missing or invalid viewBox")
	} else if expectedWidth > 0 && w != expectedWidth {
		problems = append(problems, fmt.Sprintf("viewBox width is %g, expected %g", w, expectedWidth))
	}
	if role, _ := attrVal(root, "role"); role != "img" {
		problems = append(problems, `root <svg> needs role="img"`)
	}
	idCounts, idOrder := collectIDCounts(root)
	for _, id := range idOrder {
		if idCounts[id] > 1 {
			problems = append(problems, fmt.Sprintf("duplicate id '%s'", id))
		}
	}
	ariaRaw, _ := attrVal(root, "aria-labelledby")
	labeled := strings.Fields(ariaRaw)
	problems = append(problems, checkTitleDesc(root, labeled)...)
	if len(labeled) == 0 {
		problems = append(problems, "root <svg> needs aria-labelledby pointing at its <title> and <desc>")
	}
	for _, ref := range labeled {
		if idCounts[ref] == 0 {
			problems = append(problems, fmt.Sprintf("aria-labelledby references missing id '%s'", ref))
		}
	}
	return problems
}

func stripCtrlAndSpaces(s string) string {
	var b strings.Builder
	for i := range len(s) {
		if s[i] > 0x20 {
			b.WriteByte(s[i])
		}
	}
	return strings.ToLower(b.String())
}

func checkSingleAttr(tag string, a xml.Attr) []string {
	var problems []string
	name := a.Name.Local
	lowName := strings.ToLower(name)
	val := a.Value
	if strings.HasPrefix(lowName, "on") {
		problems = append(problems, fmt.Sprintf("<%s> has event-handler attribute '%s'; remove executable content", tag, name))
	}
	compact := stripCtrlAndSpaces(val)
	schemes := []string{"javascript", "vbscript"}
	if lowName == "href" {
		schemes = append(schemes, "data", "file")
	}
	badScheme := ""
	for _, s := range schemes {
		if strings.HasPrefix(compact, s+":") {
			badScheme = s
			break
		}
	}
	switch {
	case badScheme != "":
		problems = append(problems, fmt.Sprintf("<%s> has a %s: URL in '%s'; remove executable or data URI content", tag, badScheme, name))
	case lowName == "href" && !strings.EqualFold(tag, "a") && strings.TrimSpace(val) != "" && !strings.HasPrefix(strings.TrimSpace(val), "#"):
		trimmed := strings.TrimSpace(val)
		if len(trimmed) > 60 {
			trimmed = trimmed[:60]
		}
		problems = append(problems, fmt.Sprintf("<%s> loads '%s'; inline the shape instead of external or raster content", tag, trimmed))
	case (a.Name.Space != "" || lowName != "style") && hasUnsafeNonFragmentURL(val):
		problems = append(problems, fmt.Sprintf("<%s> attribute '%s' loads a non-fragment URL; use local #id references only", tag, name))
	case svgCSSPresentationAttrs[lowName] && hasUnsafeCSS(val):
		problems = append(problems, fmt.Sprintf("<%s> attribute '%s' uses unsafe CSS escapes or image-set; use local #id references only", tag, name))
	}
	return problems
}

func checkElementAttrs(tag string, node *svgNode) []string {
	problems := make([]string, 0, len(node.attrs))
	for _, a := range node.attrs {
		problems = append(problems, checkSingleAttr(tag, a)...)
	}
	return problems
}

func extractCSSFontSizes(css string) [][2]string {
	var out [][2]string
	matches := fontSizeDeclRE.FindAllStringSubmatchIndex(css, -1)
	for _, m := range matches {
		end := m[1]
		if end < len(css) {
			ch := css[end]
			if ch != ';' && ch != '}' && ch != '!' && ch != ' ' && ch != '\t' && ch != '\r' && ch != '\n' {
				// Relative unit like em, rem, % or trailing garbage.
				continue
			}
		}
		num := css[m[2]:m[3]]
		unit := ""
		if m[4] >= 0 {
			unit = css[m[4]:m[5]]
		}
		out = append(out, [2]string{num, unit})
	}
	return out
}

func collectElementCSSAndSizes(tag string, node *svgNode) (css string, sizes [][2]string, problems []string) {
	if strings.EqualFold(tag, "style") {
		styleText := iterText(node)
		if styleText != "" && hasUnsafeCSS(styleText) {
			problems = append(problems, "<style> imports, escapes, embeds fonts, or loads non-fragment URLs; <img> drops them")
		}
		css = styleText
	}
	for _, a := range node.attrs {
		if a.Name.Space != "" {
			continue
		}
		if strings.EqualFold(a.Name.Local, "style") && a.Value != "" {
			if hasUnsafeCSS(a.Value) {
				problems = append(problems, fmt.Sprintf("<%s> style attribute imports, escapes, embeds fonts, or loads non-fragment URLs; <img> drops them", tag))
			}
			if css != "" {
				css += "\n"
			}
			css += a.Value
		}
		if strings.EqualFold(a.Name.Local, "font-size") {
			if m := fontSizeAttrRE.FindStringSubmatch(a.Value); m != nil {
				sizes = append(sizes, [2]string{m[1], m[2]})
			}
		}
	}
	return css, append(extractCSSFontSizes(css), sizes...), problems
}

func checkElementStyles(tag string, node *svgNode) []string {
	_, sizes, problems := collectElementCSSAndSizes(tag, node)
	for _, sz := range sizes {
		num, err := strconv.ParseFloat(sz[0], 64)
		if err != nil {
			problems = append(problems, fmt.Sprintf("<%s> uses invalid font-size '%s'", tag, sz[0]))
			continue
		}
		px := num
		if strings.EqualFold(sz[1], "pt") {
			px = num * (4.0 / 3.0)
		}
		if px < minFontPX {
			problems = append(problems, fmt.Sprintf("<%s> uses font-size %gpx, below %gpx", tag, px, minFontPX))
		}
	}
	return problems
}

func stripBrandFonts(svgText string) string {
	return brandFontsRE.ReplaceAllStringFunc(svgText, func(raw string) string {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, ",") && strings.HasSuffix(trimmed, ",") {
			return ", "
		}
		return ""
	})
}

// CheckSVGText validates SVG markup text against the guide rules without touching disk.
func CheckSVGText(text string, expectedWidth float64) (problems []string, width, height float64, okVB bool) {
	if hasUnsafePI(text) {
		problems = append(problems, "XML processing instruction (such as <?xml-stylesheet?>) is forbidden in SVG files")
	}
	if unsafeDTDRE.MatchString(text) {
		problems = append(problems, "<!DOCTYPE> or <!ENTITY> declaration is forbidden in SVG files")
	}
	if len(problems) > 0 {
		return problems, 0, 0, false
	}
	root, err := parseSVGTree(text)
	if err != nil {
		return []string{fmt.Sprintf("not well-formed XML: %v", err)}, 0, 0, false
	}
	if root.local != "svg" {
		return []string{fmt.Sprintf("root element is <%s>, not <svg>", root.local)}, 0, 0, false
	}
	if root.ns != svgNS {
		problems = append(problems, fmt.Sprintf("root <svg> needs xmlns=%q", svgNS))
	}
	problems = append(problems, checkRootA11y(root, expectedWidth)...)
	var walk func(*svgNode)
	walk = func(n *svgNode) {
		if n.ns != "" && n.ns != svgNS {
			problems = append(problems, fmt.Sprintf("<%s> uses non-SVG namespace '%s'; remove foreign XML content", n.local, n.ns))
		}
		if forbiddenSVGTags[strings.ToLower(n.local)] {
			problems = append(problems, fmt.Sprintf("<%s> is ignored or unsafe when the SVG is embedded through <img>", n.local))
		}
		problems = append(problems, checkElementAttrs(n.local, n)...)
		problems = append(problems, checkElementStyles(n.local, n)...)
		for _, ch := range n.children {
			walk(ch)
		}
	}
	walk(root)
	vb, _ := attrVal(root, "viewBox")
	width, height, okVB = parseViewBox(vb)
	return problems, width, height, okVB
}

func readSVGSource(path string) (string, []string) {
	raw, err := fsx.ReadRegularSafe(path, "SVG file", maxSVGBytes)
	if err != nil {
		switch {
		case errors.Is(err, os.ErrNotExist):
			return "", []string{"file not found"}
		case errors.Is(err, fsx.ErrSymlink):
			return "", []string{"refusing symlinked SVG file"}
		case errors.Is(err, fsx.ErrNotRegular):
			if info, statErr := os.Stat(path); statErr == nil && info.IsDir() {
				return "", []string{"expected a file, got a directory"}
			}
			return "", []string{"file not found"}
		default:
			return "", []string{fmt.Sprintf("unreadable file: %v", err)}
		}
	}
	if len(raw) > maxSVGBytes {
		return "", []string{fmt.Sprintf("file exceeds %d bytes limit", maxSVGBytes)}
	}
	if !utf8.Valid(raw) {
		return "", []string{"not valid UTF-8"}
	}
	return string(raw), nil
}

func svgStem(path string) string {
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

func renderSVG(ctx context.Context, r runner.Runner, path, outDir, svgText string, w, h float64, hasSize bool) ([]string, error) {
	if !hasSize {
		w, h = 960, 540
	}
	binary, err := resolveChrome(r)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(outDir, 0o750); err != nil {
		return nil, err
	}
	tmpDir, err := os.MkdirTemp(outDir, ".svg-preview-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
	stem := svgStem(path)
	brandPath := filepath.Join(tmpDir, stem+".brand.svg")
	if err := os.WriteFile(brandPath, []byte(svgText), 0o600); err != nil {
		return nil, err
	}
	fallbackPath := filepath.Join(tmpDir, stem+".fallback.svg")
	if err := os.WriteFile(fallbackPath, []byte(stripBrandFonts(svgText)), 0o600); err != nil {
		return nil, err
	}
	type job struct {
		src  string
		name string
	}
	jobs := []job{{brandPath, stem}, {fallbackPath, stem + ".fallback"}}
	var finalPaths []string
	for _, j := range jobs {
		staged := filepath.Join(tmpDir, j.name+".png")
		if _, err := chromeScreenshot(ctx, r, j.src, staged, w, h, binary, filepath.Join(tmpDir, "profile-"+j.name)); err != nil {
			return nil, err
		}
		dest := filepath.Join(outDir, j.name+".png")
		if err := os.Rename(staged, dest); err != nil {
			return nil, err
		}
		finalPaths = append(finalPaths, dest)
	}
	return finalPaths, nil
}

func checkDuplicateStems(files []string) error {
	if len(files) <= 1 {
		return nil
	}
	counts := make(map[string]int, len(files))
	for _, p := range files {
		counts[svgStem(p)]++
	}
	var dupes []string
	for stem, c := range counts {
		if c > 1 {
			dupes = append(dupes, stem)
		}
	}
	if len(dupes) == 0 {
		return nil
	}
	slices.Sort(dupes)
	return fmt.Errorf("render error: duplicate SVG stem(s) would overwrite PNG output: %s", strings.Join(dupes, ", "))
}

func checkOneSVGFile(ctx context.Context, state *dotcli.State, p string, opts SVGOptions) (svgFileReport, error) {
	text, readErrs := readSVGSource(p)
	var problems []string
	var w, h float64
	var hasSize bool
	if len(readErrs) > 0 {
		problems = readErrs
	} else {
		problems, w, h, hasSize = CheckSVGText(text, opts.Width)
	}
	if len(problems) > 0 {
		if !opts.AsJSON {
			for _, prob := range problems {
				_, _ = fmt.Fprintf(state.Stdout, "%s: %s\n", p, prob)
			}
		}
		return svgFileReport{Path: p, Passed: false, Findings: problems}, nil
	}
	rec := svgFileReport{Path: p, Passed: true, Findings: []string{}}
	if !opts.AsJSON {
		_, _ = fmt.Fprintf(state.Stdout, "%s: ok\n", p)
	}
	if opts.RenderDir == "" {
		return rec, nil
	}
	shots, err := renderSVG(ctx, state.Runner, p, opts.RenderDir, text, w, h, hasSize)
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return rec, cerr
		}
		rec.Passed = false
		rec.Findings = []string{"render error: " + err.Error()}
		if !opts.AsJSON {
			_, _ = fmt.Fprintf(state.Stderr, "%s: render error: %v\n", p, err)
		}
		return rec, nil
	}
	rec.Rendered = shots
	if !opts.AsJSON {
		for _, shot := range shots {
			_, _ = fmt.Fprintf(state.Stdout, "%s: rendered %s\n", p, shot)
		}
	}
	return rec, nil
}

// RunCheckSVG executes `dot tool diagrams check-svg`.
func RunCheckSVG(ctx context.Context, state *dotcli.State, opts SVGOptions) error {
	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width < 0 {
		return errs.NewUsage("--width must be a finite number >= 0")
	}
	if len(opts.Files) == 0 {
		return errs.NewUsage("expected at least one SVG file")
	}
	if opts.RenderDir != "" {
		if err := checkDuplicateStems(opts.Files); err != nil {
			return err
		}
	}
	failed := false
	reports := make([]svgFileReport, 0, len(opts.Files))
	for _, p := range opts.Files {
		rec, err := checkOneSVGFile(ctx, state, p, opts)
		if err != nil {
			return err
		}
		if !rec.Passed {
			failed = true
		}
		reports = append(reports, rec)
	}
	if opts.AsJSON {
		if err := report.WriteJSON(state.Stdout, struct {
			Passed bool            `json:"passed"`
			Files  []svgFileReport `json:"files"`
		}{
			Passed: !failed,
			Files:  reports,
		}); err != nil {
			return err
		}
	}
	if failed {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}
