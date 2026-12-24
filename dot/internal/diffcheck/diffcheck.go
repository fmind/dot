// Package diffcheck audits Git diffs and untracked Go/Python files for weakened tests or lint/security gates.
package diffcheck

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	dotcli "github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/repo"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
)

const gitTimeout = 30 * time.Second

var (
	hunkHeaderRe = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,\d+)? @@`)
	goTestBadRe  = regexp.MustCompile(`\bt\.Skip(?:f|Now)?\s*\(|//\s*nolint\b`)
	goNolintRe   = regexp.MustCompile(`//\s*nolint\b`)
	goAssertRe   = regexp.MustCompile(`\b(?:t\.(?:Error|Errorf|Fatal|Fatalf)|cmp\.Diff|assert\.|require\.)\s*\(?`)

	pyTestBadRe = regexp.MustCompile(`\bpytest\.(?:skip|mark\.skip|mark\.xfail)\b|#\s*(?:noqa|type:\s*ignore|pragma:\s*no\s*cover)\b`)
	pyProdBadRe = regexp.MustCompile(`#\s*(?:noqa|type:\s*ignore|pragma:\s*no\s*cover)\b`)
	pyAssertRe  = regexp.MustCompile(`^\s*assert\s+`)

	goLintCfgBadRe  = regexp.MustCompile(`(?:\b(?:disable-all|exclude-rules|skip-dirs|skip-files|path-except)\b|\bdefault:\s*(?:none|fast)\b|\ballow-unused:\s*true\b|\brequire-(?:explanation|specific):\s*false\b)`)
	pyLintCfgBadRe  = regexp.MustCompile(`\b(?:ignore|per-file-ignores)\s*=`)
	secCfgBadRe     = regexp.MustCompile(`^\s*(?:-\s*(?:id|regex|path|cve|GHSA-)|allowlist\b|ignore\b|disable\b)`)
	betterleaksBadR = regexp.MustCompile(`\b(?:prefilter|filter|regexes|paths|stopwords|commits)\s*=|\buseDefault\s*=\s*false\b`)
	arbitreBadRe    = regexp.MustCompile(`:\s*off\b`)
)

// Options configures `dot check diff`.
type Options struct {
	Path   string
	Base   string
	AsJSON bool
	Quiet  bool
}

// Finding records one test-weakening or gate-relaxation signal.
type Finding struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
}

// Report is the structured output of `dot check diff`.
type Report struct {
	Root         string    `json:"root"`
	Base         string    `json:"base"`
	ResolvedRef  string    `json:"resolved_ref"`
	Passed       bool      `json:"passed"`
	FindingCount int       `json:"finding_count"`
	Findings     []Finding `json:"findings"`
}

func isGoFile(p string) bool {
	return strings.HasSuffix(p, ".go")
}

func isGoTestFile(p string) bool {
	return strings.HasSuffix(p, "_test.go")
}

func isPyFile(p string) bool {
	return strings.HasSuffix(filepath.Base(p), ".py")
}

func isPyTestFile(p string) bool {
	base := filepath.Base(p)
	if !strings.HasSuffix(base, ".py") {
		return false
	}
	return strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.py") || strings.Contains("/"+filepath.ToSlash(p), "/tests/")
}

func isGateConfig(p string) string {
	base := filepath.Base(p)
	slash := filepath.ToSlash(p)
	switch {
	case base == ".golangci.yml" || base == ".golangci.yaml":
		return "golangci"
	case base == "ruff.toml" || base == "pyproject.toml":
		return "ruff"
	case base == ".betterleaks.toml":
		return "betterleaks"
	case slash == ".github/arbitre.yaml" || strings.HasSuffix(slash, "/.github/arbitre.yaml"):
		return "arbitre"
	case base == ".trivyignore" || base == ".trivyignore.yaml":
		return "security"
	default:
		return ""
	}
}

type assertCount struct {
	removed int
	added   int
}

type diffScanner struct {
	curOld         string
	cur            string
	inHunk         bool
	newLine        int
	skipGoLine     bool
	skipGolangci   bool
	findings       []Finding
	counts         map[string]*assertCount
	addedLines     map[string]map[int]bool
	changedGoFiles map[string]bool
	changedConfigs map[string]bool
}

func newDiffScanner(skipGoLine, skipGolangci bool) diffScanner {
	return diffScanner{
		skipGoLine:     skipGoLine,
		skipGolangci:   skipGolangci,
		findings:       []Finding{},
		counts:         map[string]*assertCount{},
		addedLines:     map[string]map[int]bool{},
		changedGoFiles: map[string]bool{},
		changedConfigs: map[string]bool{},
	}
}

func (s *diffScanner) bump(path string, isAdd bool) {
	c := s.counts[path]
	if c == nil {
		c = &assertCount{}
		s.counts[path] = c
	}
	if isAdd {
		c.added++
	} else {
		c.removed++
	}
}

func (s *diffScanner) recordAddedLine(path string, line int) {
	lines := s.addedLines[path]
	if lines == nil {
		lines = map[int]bool{}
		s.addedLines[path] = lines
	}
	lines[line] = true
}

func unquoteGitPath(raw string) string {
	if len(raw) >= 2 && raw[0] == '"' && raw[len(raw)-1] == '"' {
		if unquoted, err := strconv.Unquote(raw); err == nil {
			return unquoted
		}
	}
	return raw
}

func stripDiffPrefix(raw, prefix string) string {
	return strings.TrimPrefix(unquoteGitPath(raw), prefix)
}

func (s *diffScanner) feedHeaderPlus(raw string) {
	if raw == "/dev/null" {
		s.cur = s.curOld
		if isGateConfig(s.cur) != "" {
			s.findings = append(s.findings, Finding{
				Path:   s.cur,
				Kind:   "gate_weakening",
				Detail: "deleted gate config: " + s.cur,
			})
		}
		return
	}
	s.cur = stripDiffPrefix(raw, "b/")
	if isGateConfig(s.cur) == "golangci" {
		s.changedConfigs[s.cur] = true
	}
	if isGoFile(s.cur) {
		s.changedGoFiles[s.cur] = true
	}
}

func (s *diffScanner) feed(line string) {
	switch {
	case strings.HasPrefix(line, "diff --git "):
		s.curOld, s.cur, s.inHunk, s.newLine = "", "", false, 0
	case !s.inHunk && strings.HasPrefix(line, "--- "):
		p := stripDiffPrefix(line[4:], "a/")
		if p == "/dev/null" {
			s.curOld = ""
		} else {
			s.curOld = p
		}
	case !s.inHunk && strings.HasPrefix(line, "+++ "):
		s.feedHeaderPlus(line[4:])
	case strings.HasPrefix(line, "@@ "):
		s.inHunk = true
		if m := hunkHeaderRe.FindStringSubmatch(line); m != nil {
			s.newLine, _ = strconv.Atoi(m[1])
		}
	case s.inHunk && strings.HasPrefix(line, "-"):
		body := line[1:]
		if (isGoTestFile(s.cur) && goAssertRe.MatchString(stripGoCodeOnly(body))) || (isPyTestFile(s.cur) && pyAssertRe.MatchString(stripPyCodeOnly(body))) {
			s.bump(s.cur, false)
		}
	case s.inHunk && strings.HasPrefix(line, "+"):
		s.recordAddedLine(s.cur, s.newLine)
		s.inspectAdded(line[1:])
		s.newLine++
	}
}

func skipQuoted(s string, start int, quote byte, allowEscape bool) int {
	for i := start + 1; i < len(s); i++ {
		if allowEscape && s[i] == '\\' && i+1 < len(s) {
			i++
			continue
		}
		if s[i] == quote {
			return i + 1
		}
	}
	return len(s)
}

func stripGoLineMode(line string, keepComment bool) string {
	var b strings.Builder
	b.Grow(len(line))
	for i := 0; i < len(line); {
		if strings.HasPrefix(line[i:], "//") {
			if keepComment {
				b.WriteString(line[i:])
			}
			return b.String()
		}
		if q := line[i]; q == '"' || q == '\'' || q == '`' {
			b.WriteByte(q)
			b.WriteByte(q)
			i = skipQuoted(line, i, q, q != '`')
			continue
		}
		b.WriteByte(line[i])
		i++
	}
	return b.String()
}

func stripGoLine(line string) string {
	return stripGoLineMode(line, true)
}

func stripGoCodeOnly(line string) string {
	return stripGoLineMode(line, false)
}

func stripPyLineStatefulMode(line, openDelim string, keepComment bool) (stripped, nextDelim string) {
	var b strings.Builder
	b.Grow(len(line))
	i := 0
	if openDelim != "" {
		idx := strings.Index(line, openDelim)
		if idx < 0 {
			return "", openDelim
		}
		i = idx + len(openDelim)
	}
	for i < len(line) {
		if line[i] == '#' {
			if keepComment {
				b.WriteString(line[i:])
			}
			return b.String(), ""
		}
		if strings.HasPrefix(line[i:], `"""`) || strings.HasPrefix(line[i:], "'''") {
			delim := line[i : i+3]
			end := strings.Index(line[i+3:], delim)
			if end < 0 {
				return b.String(), delim
			}
			i += 3 + end + 3
			continue
		}
		if q := line[i]; q == '"' || q == '\'' {
			b.WriteByte(q)
			b.WriteByte(q)
			i = skipQuoted(line, i, q, true)
			continue
		}
		b.WriteByte(line[i])
		i++
	}
	return b.String(), ""
}

func stripPyLineStateful(line, openDelim string) (stripped, nextDelim string) {
	return stripPyLineStatefulMode(line, openDelim, true)
}

func stripPyLine(line string) string {
	stripped, _ := stripPyLineStatefulMode(line, "", true)
	return stripped
}

func stripPyCodeOnly(line string) string {
	stripped, _ := stripPyLineStatefulMode(line, "", false)
	return stripped
}

func (s *diffScanner) inspectAdded(body string) {
	trimmed := strings.TrimSpace(body)
	if isGoFile(s.cur) {
		isTest := isGoTestFile(s.cur)
		if isTest && goAssertRe.MatchString(stripGoCodeOnly(body)) {
			s.bump(s.cur, true)
		}
		if s.skipGoLine {
			return
		}
		stripped := stripGoLine(body)
		if isTest && goTestBadRe.MatchString(stripped) {
			s.findings = append(s.findings, Finding{Path: s.cur, Kind: "test_suppression", Detail: "+" + trimmed})
		} else if !isTest && goNolintRe.MatchString(stripped) {
			s.findings = append(s.findings, Finding{Path: s.cur, Kind: "lint_suppression", Detail: "+" + trimmed})
		}
		return
	}
	if isPyFile(s.cur) {
		isTest := isPyTestFile(s.cur)
		if isTest && pyAssertRe.MatchString(stripPyCodeOnly(body)) {
			s.bump(s.cur, true)
		}
		stripped := stripPyLine(body)
		if isTest && pyTestBadRe.MatchString(stripped) {
			s.findings = append(s.findings, Finding{Path: s.cur, Kind: "test_suppression", Detail: "+" + trimmed})
		} else if !isTest && pyProdBadRe.MatchString(stripped) {
			s.findings = append(s.findings, Finding{Path: s.cur, Kind: "lint_suppression", Detail: "+" + trimmed})
		}
		return
	}
	s.inspectGateConfigLine(body, trimmed)
}

func (s *diffScanner) inspectGateConfigLine(body, trimmed string) {
	if strings.HasPrefix(trimmed, "#") {
		return
	}
	switch isGateConfig(s.cur) {
	case "golangci":
		if !s.skipGolangci && goLintCfgBadRe.MatchString(body) {
			s.findings = append(s.findings, Finding{Path: s.cur, Kind: "gate_weakening", Detail: "+" + trimmed})
		}
	case "ruff":
		if pyLintCfgBadRe.MatchString(body) {
			s.findings = append(s.findings, Finding{Path: s.cur, Kind: "gate_weakening", Detail: "+" + trimmed})
		}
	case "betterleaks":
		if secCfgBadRe.MatchString(body) || betterleaksBadR.MatchString(body) {
			s.findings = append(s.findings, Finding{Path: s.cur, Kind: "gate_weakening", Detail: "+" + trimmed})
		}
	case "arbitre":
		if secCfgBadRe.MatchString(body) || arbitreBadRe.MatchString(body) {
			s.findings = append(s.findings, Finding{Path: s.cur, Kind: "gate_weakening", Detail: "+" + trimmed})
		}
	case "security":
		if secCfgBadRe.MatchString(body) {
			s.findings = append(s.findings, Finding{Path: s.cur, Kind: "gate_weakening", Detail: "+" + trimmed})
		}
	}
}

func (s *diffScanner) finalizeAssertions() {
	paths := make([]string, 0, len(s.counts))
	for p := range s.counts {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	for _, p := range paths {
		c := s.counts[p]
		if c.removed > c.added {
			s.findings = append(s.findings, Finding{
				Path:   p,
				Kind:   "assertion_drop",
				Detail: fmt.Sprintf("net assertion drop (%d removed, %d added)", c.removed, c.added),
			})
		}
	}
}

func scanDiff(diffText string, skipGoLine, skipGolangci bool) diffScanner {
	s := newDiffScanner(skipGoLine, skipGolangci)
	for line := range strings.SplitSeq(diffText, "\n") {
		s.feed(strings.TrimSuffix(line, "\r"))
	}
	s.finalizeAssertions()
	return s
}

// AnalyzeDiff scans a unified git diff for skipped tests, suppressions, relaxed configs, and net assertion drops.
func AnalyzeDiff(diffText string) []Finding {
	return scanDiff(diffText, false, false).findings
}

// ScanUntrackedTest scans one untracked Go or Python file for skips or lint suppressions.
func ScanUntrackedTest(rel, content string) []Finding {
	if isGoFile(rel) {
		return InspectGoSource(rel, content, nil)
	}
	if !isPyFile(rel) {
		return nil
	}
	isTest := isPyTestFile(rel)
	re := pyProdBadRe
	kind := "lint_suppression"
	if isTest {
		re = pyTestBadRe
		kind = "test_suppression"
	}
	var out []Finding
	openDelim := ""
	for i, line := range strings.Split(content, "\n") {
		line = strings.TrimSuffix(line, "\r")
		var stripped string
		stripped, openDelim = stripPyLineStateful(line, openDelim)
		if re.MatchString(stripped) {
			out = append(out, Finding{
				Path:   rel,
				Kind:   kind,
				Detail: fmt.Sprintf("L%d: %s", i+1, strings.TrimSpace(line)),
			})
		}
	}
	return out
}

func runGit(ctx context.Context, r runner.Runner, root string, args ...string) (runner.CommandResult, error) {
	return r.Run(ctx, append([]string{"git", "-C", root}, args...), runner.RunOptions{
		UnsetEnv: runner.LocalGitEnvVars(),
		Timeout:  gitTimeout,
		Check:    false,
	})
}

func resolveBase(ctx context.Context, r runner.Runner, root, explicit string) (base, resolved string) {
	base = strings.TrimSpace(explicit)
	if base == "" {
		if ghBase := strings.TrimSpace(os.Getenv("GITHUB_BASE_REF")); ghBase != "" {
			base = "origin/" + ghBase
		} else if res, err := runGit(ctx, r, root, "rev-parse", "--verify", "--quiet", "origin/main"); err == nil && res.ReturnCode == 0 {
			base = "origin/main"
		} else {
			base = "HEAD"
		}
	}
	if base == "HEAD" {
		return base, "HEAD"
	}
	if mb, err := runGit(ctx, r, root, "merge-base", base, "HEAD"); err == nil && mb.ReturnCode == 0 {
		if sha := strings.TrimSpace(mb.Stdout); sha != "" {
			return base, sha
		}
	}
	return base, base
}

func inspectChangedReposFiles(ctx context.Context, r runner.Runner, root, resolved string, rootFS *os.Root, s diffScanner) []Finding {
	var out []Finding
	goPaths := make([]string, 0, len(s.changedGoFiles))
	for p := range s.changedGoFiles {
		goPaths = append(goPaths, p)
	}
	slices.Sort(goPaths)
	for _, rel := range goPaths {
		data, err := rootFS.ReadFile(rel)
		if err != nil {
			continue
		}
		lines := s.addedLines[rel]
		if len(lines) == 0 {
			continue
		}
		out = append(out, InspectGoSource(rel, string(data), lines)...)
	}
	cfgPaths := make([]string, 0, len(s.changedConfigs))
	for p := range s.changedConfigs {
		cfgPaths = append(cfgPaths, p)
	}
	slices.Sort(cfgPaths)
	for _, rel := range cfgPaths {
		curBytes, err := rootFS.ReadFile(rel)
		if err != nil {
			continue
		}
		var baseBytes []byte
		if baseRes, gerr := runGit(ctx, r, root, "show", resolved+":"+rel); gerr == nil && baseRes.ReturnCode == 0 {
			baseBytes = []byte(baseRes.Stdout)
		}
		out = append(out, CompareGolangciYAML(rel, baseBytes, curBytes)...)
	}
	return out
}

func scanUntracked(ctx context.Context, r runner.Runner, rootFS *os.Root, root string) ([]Finding, error) {
	res, err := runGit(ctx, r, root, "ls-files", "-z", "-o", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	if res.ReturnCode != 0 {
		return nil, fmt.Errorf("git ls-files failed (exit %d)", res.ReturnCode)
	}
	var findings []Finding
	for raw := range bytes.SplitSeq([]byte(res.Stdout), []byte{0}) {
		if len(raw) == 0 {
			continue
		}
		rel := string(raw)
		if !isGoFile(rel) && !isPyFile(rel) {
			continue
		}
		info, lerr := rootFS.Lstat(rel)
		if lerr != nil || !info.Mode().IsRegular() {
			continue
		}
		data, rerr := rootFS.ReadFile(rel)
		if rerr != nil {
			if errors.Is(rerr, os.ErrNotExist) {
				continue
			}
			return nil, fmt.Errorf("read untracked file %s: %w", rel, rerr)
		}
		findings = append(findings, ScanUntrackedTest(rel, string(data))...)
	}
	return findings, nil
}

func writeText(st *dotcli.State, rep Report, quiet bool) error {
	if rep.Passed {
		_, err := fmt.Fprintf(st.Stdout, "%s diff check clean (%s)\n", report.Style("PASS", "pass", report.UseColor(st.Stdout, st.NoColor)), rep.Base)
		return err
	}
	if quiet {
		for _, f := range rep.Findings {
			if _, err := fmt.Fprintf(st.Stdout, "%s [%s] %s\n", f.Path, f.Kind, f.Detail); err != nil {
				return err
			}
		}
		return nil
	}
	rows := make([][]string, len(rep.Findings))
	for i, f := range rep.Findings {
		rows[i] = []string{f.Path, f.Kind, f.Detail}
	}
	return report.WriteTable(st.Stdout, []string{"PATH", "KIND", "DETAIL"}, rows, report.TableOptions{
		NoColor: st.NoColor,
		CellStyle: func(_, c int, _ string) string {
			switch c {
			case 0:
				return "bold"
			case 1:
				return "warn"
			default:
				return ""
			}
		},
	})
}

// Run executes `dot check diff` against a repository root without running tests.
func Run(ctx context.Context, st *dotcli.State, opts Options) error {
	if strings.HasPrefix(strings.TrimSpace(opts.Base), "-") {
		return errs.NewUsage("invalid --base ref: must not start with '-'")
	}
	target := opts.Path
	if target == "" {
		target = "."
	}
	root, err := repo.GitRoot(ctx, st, target)
	if err != nil {
		return err
	}
	base, resolved := resolveBase(ctx, st.Runner, root, opts.Base)
	diffRes, err := runGit(ctx, st.Runner, root,
		"-c", "core.quotepath=false",
		"-c", "diff.mnemonicprefix=false",
		"-c", "diff.noprefix=false",
		"diff", "-U0", "--no-ext-diff", "--no-textconv", resolved,
	)
	if err != nil {
		return err
	}
	if diffRes.ReturnCode != 0 {
		return fmt.Errorf("git diff failed (exit %d): %s", diffRes.ReturnCode, runner.DiagnosticLine(diffRes.Stderr, 160))
	}
	rootFS, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer func() { _ = rootFS.Close() }()
	scanner := scanDiff(diffRes.Stdout, true, true)
	findings := scanner.findings
	findings = append(findings, inspectChangedReposFiles(ctx, st.Runner, root, resolved, rootFS, scanner)...)
	untracked, err := scanUntracked(ctx, st.Runner, rootFS, root)
	if err != nil {
		return err
	}
	findings = append(findings, untracked...)
	rep := Report{
		Root:         root,
		Base:         base,
		ResolvedRef:  resolved,
		Passed:       len(findings) == 0,
		FindingCount: len(findings),
		Findings:     findings,
	}
	if opts.AsJSON {
		if err := report.WriteJSON(st.Stdout, rep); err != nil {
			return err
		}
	} else if err := writeText(st, rep, opts.Quiet); err != nil {
		return err
	}
	if !rep.Passed {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}
