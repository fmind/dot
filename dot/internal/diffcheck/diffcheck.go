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

	"github.com/fmind/dot/dot/internal/app"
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

	pyLintCfgBadRe  = regexp.MustCompile(`\b(?:ignore|per-file-ignores)\s*=`)
	secCfgBadRe     = regexp.MustCompile(`^\s*(?:-\s*(?:id|regex|path|cve|GHSA-)|allowlist\b|ignore\b|disable\b)`)
	betterleaksBadR = regexp.MustCompile(`\b(?:prefilter|filter|regexes|paths|stopwords|commits)\s*=|\buseDefault\s*=\s*false\b`)
	arbitreBadRe    = regexp.MustCompile(`:\s*off\b`)
	lefthookBadRe   = regexp.MustCompile(`\bskip:\s*true\b|--no-verify\b|\|\|\s*true\b`)
	miseBadRe       = regexp.MustCompile(`\blocked\s*=\s*false\b|\blocked_require_checksum\s*=\s*false\b|\bminimum_release_age\s*=\s*"0[a-z]*"|\b(?:minimum_release_age_excludes|trust_policy_excludes)\s*=`)
	miseLockTrueRe  = regexp.MustCompile(`^\s*locked\s*=\s*true(?:\s|$|#)`)
	miseSumTrueRe   = regexp.MustCompile(`^\s*locked_require_checksum\s*=\s*true(?:\s|$|#)`)
	miseAgeKeyRe    = regexp.MustCompile(`^\s*minimum_release_age\s*=\s*"`)
	blDefaultTrueRe = regexp.MustCompile(`^\s*useDefault\s*=\s*true(?:\s|$|#)`)
	tyBadRe         = regexp.MustCompile(`=\s*"ignore"(?:\s|$|#)`)
	shellcheckBadRe = regexp.MustCompile(`#\s*shellcheck\s+disable=`)
	trivyIgnoreRe   = regexp.MustCompile(`#\s*trivy:ignore\b`)
)

// Options configures `dot check diff`.
type Options struct {
	Path   string
	Base   string
	Staged bool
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
	Findings     []Finding `json:"findings,omitempty"`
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

func isShellFile(p string) bool {
	base := filepath.Base(p)
	slash := filepath.ToSlash(p)
	for _, ext := range []string{".sh", ".bash", ".zsh", ".ksh"} {
		if strings.HasSuffix(base, ext) {
			return true
		}
	}
	if strings.HasPrefix(base, "run_") && strings.HasSuffix(base, ".sh.tmpl") {
		return true
	}
	return slash == "configs/shell.yaml" || strings.HasSuffix(slash, "/configs/shell.yaml")
}

func isTrivyScanFile(p string) bool {
	base := filepath.Base(p)
	if base == "Dockerfile" || strings.HasPrefix(base, "Dockerfile.") {
		return true
	}
	for _, ext := range []string{".tf", ".yml", ".yaml"} {
		if strings.HasSuffix(base, ext) {
			return true
		}
	}
	return false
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
	case base == "lefthook.yml" || base == "lefthook.yaml" || base == ".lefthook.yml" || base == ".lefthook.yaml":
		return "lefthook"
	case base == "mise.toml" || base == ".mise.toml":
		return "mise"
	case base == "ty.toml":
		return "ty"
	case base == ".trivyignore":
		return "trivyignore"
	case base == ".trivyignore.yaml":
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
	curOld           string
	cur              string
	inHunk           bool
	newLine          int
	findings         []Finding
	counts           map[string]*assertCount
	removedHardening map[string]map[string]string
	addedLines       map[string]map[int]bool
	changedGoFiles   map[string]bool
	changedPyFiles   map[string]bool
	changedConfigs   map[string]bool
}

func newDiffScanner() diffScanner {
	return diffScanner{
		findings:         []Finding{},
		counts:           map[string]*assertCount{},
		removedHardening: map[string]map[string]string{},
		addedLines:       map[string]map[int]bool{},
		changedGoFiles:   map[string]bool{},
		changedPyFiles:   map[string]bool{},
		changedConfigs:   map[string]bool{},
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
	return strings.TrimPrefix(unquoteGitPath(strings.TrimSuffix(raw, "\t")), prefix)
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
	if isPyFile(s.cur) {
		s.changedPyFiles[s.cur] = true
	}
}

func hardeningKey(cfgKind, body string) string {
	trimmed := strings.TrimSpace(body)
	if strings.HasPrefix(trimmed, "#") {
		return ""
	}
	switch cfgKind {
	case "mise":
		switch {
		case miseLockTrueRe.MatchString(body):
			return "locked"
		case miseSumTrueRe.MatchString(body):
			return "locked_require_checksum"
		case miseAgeKeyRe.MatchString(body) && !miseBadRe.MatchString(body):
			return "minimum_release_age"
		}
	case "betterleaks":
		if blDefaultTrueRe.MatchString(body) {
			return "useDefault"
		}
	}
	return ""
}

func (s *diffScanner) recordRemovedHardening(body string) {
	key := hardeningKey(isGateConfig(s.cur), body)
	if key == "" {
		return
	}
	byKey := s.removedHardening[s.cur]
	if byKey == nil {
		byKey = map[string]string{}
		s.removedHardening[s.cur] = byKey
	}
	byKey[key] = strings.TrimSpace(body)
}

func (s *diffScanner) clearRestoredHardening(cfgKind, body string) {
	key := hardeningKey(cfgKind, body)
	if key == "" {
		return
	}
	if byKey := s.removedHardening[s.cur]; byKey != nil {
		delete(byKey, key)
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
		s.recordRemovedHardening(body)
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

func stripPyCodeOnly(line string) string {
	stripped, _ := stripPyLineStatefulMode(line, "", false)
	return stripped
}

func stripShellLine(line string) string {
	var b strings.Builder
	b.Grow(len(line))
	for i := 0; i < len(line); {
		if line[i] == '#' {
			b.WriteString(line[i:])
			return b.String()
		}
		if q := line[i]; q == '"' || q == '\'' {
			b.WriteByte(q)
			b.WriteByte(q)
			i = skipQuoted(line, i, q, q == '"')
			continue
		}
		b.WriteByte(line[i])
		i++
	}
	return b.String()
}

func (s *diffScanner) inspectAdded(body string) {
	trimmed := strings.TrimSpace(body)
	if isGoFile(s.cur) {
		if isGoTestFile(s.cur) && goAssertRe.MatchString(stripGoCodeOnly(body)) {
			s.bump(s.cur, true)
		}
		return
	}
	if isPyFile(s.cur) {
		if isPyTestFile(s.cur) && pyAssertRe.MatchString(stripPyCodeOnly(body)) {
			s.bump(s.cur, true)
		}
		return
	}
	if isShellFile(s.cur) && shellcheckBadRe.MatchString(stripShellLine(body)) {
		s.findings = append(s.findings, Finding{Path: s.cur, Kind: "lint_suppression", Detail: "+" + trimmed})
		return
	}
	if isTrivyScanFile(s.cur) && trivyIgnoreRe.MatchString(stripShellLine(body)) {
		s.findings = append(s.findings, Finding{Path: s.cur, Kind: "lint_suppression", Detail: "+" + trimmed})
		return
	}
	s.inspectGateConfigLine(body, trimmed)
}

func (s *diffScanner) inspectGateConfigLine(body, trimmed string) {
	if strings.HasPrefix(trimmed, "#") {
		return
	}
	cfgKind := isGateConfig(s.cur)
	s.clearRestoredHardening(cfgKind, body)
	switch cfgKind {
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
	case "lefthook":
		if lefthookBadRe.MatchString(body) {
			s.findings = append(s.findings, Finding{Path: s.cur, Kind: "gate_weakening", Detail: "+" + trimmed})
		}
	case "mise":
		if miseBadRe.MatchString(body) {
			s.findings = append(s.findings, Finding{Path: s.cur, Kind: "gate_weakening", Detail: "+" + trimmed})
		}
	case "ty":
		if tyBadRe.MatchString(body) {
			s.findings = append(s.findings, Finding{Path: s.cur, Kind: "gate_weakening", Detail: "+" + trimmed})
		}
	case "trivyignore":
		if trimmed != "" {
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

func (s *diffScanner) finalizeRemovedHardening() {
	paths := make([]string, 0, len(s.removedHardening))
	for p := range s.removedHardening {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	for _, p := range paths {
		byKey := s.removedHardening[p]
		keys := make([]string, 0, len(byKey))
		for k := range byKey {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			s.findings = append(s.findings, Finding{
				Path:   p,
				Kind:   "gate_weakening",
				Detail: "-" + byKey[k],
			})
		}
	}
}

func scanDiff(diffText string) diffScanner {
	s := newDiffScanner()
	for line := range strings.SplitSeq(diffText, "\n") {
		s.feed(strings.TrimSuffix(line, "\r"))
	}
	s.finalizeRemovedHardening()
	s.finalizeAssertions()
	return s
}

// InspectPySource inspects Python source with stateful triple-quoted string tracking.
// When addedLines is nil, all lines in the file are inspected (for untracked files).
func InspectPySource(rel, content string, addedLines map[int]bool) []Finding {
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
		lineNo := i + 1
		line = strings.TrimSuffix(line, "\r")
		var stripped string
		stripped, openDelim = stripPyLineStateful(line, openDelim)
		if shouldInspectLine(lineNo, addedLines) && re.MatchString(stripped) {
			out = append(out, Finding{
				Path:   rel,
				Kind:   kind,
				Detail: fmt.Sprintf("L%d: %s", lineNo, strings.TrimSpace(line)),
			})
		}
	}
	return out
}

func scanUntrackedGateLines(rel, content string) []Finding {
	cfgKind := isGateConfig(rel)
	if cfgKind == "" {
		return nil
	}
	if cfgKind == "golangci" {
		return CompareGolangciYAML(rel, nil, []byte(content))
	}
	tmp := diffScanner{cur: rel, findings: []Finding{}}
	for line := range strings.SplitSeq(content, "\n") {
		body := strings.TrimSuffix(line, "\r")
		tmp.inspectGateConfigLine(body, strings.TrimSpace(body))
	}
	return tmp.findings
}

func scanUntrackedPattern(rel, content string, re *regexp.Regexp) []Finding {
	var out []Finding
	for i, line := range strings.Split(content, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if re.MatchString(stripShellLine(line)) {
			out = append(out, Finding{
				Path:   rel,
				Kind:   "lint_suppression",
				Detail: fmt.Sprintf("L%d: %s", i+1, strings.TrimSpace(line)),
			})
		}
	}
	return out
}

// ScanUntrackedTest scans one untracked Go, Python, shell, Trivy-scanned, or gate-config file.
func ScanUntrackedTest(rel, content string) []Finding {
	if isGoFile(rel) {
		return InspectGoSource(rel, content, nil)
	}
	if isPyFile(rel) {
		return InspectPySource(rel, content, nil)
	}
	var out []Finding
	if isShellFile(rel) {
		out = append(out, scanUntrackedPattern(rel, content, shellcheckBadRe)...)
	}
	if isTrivyScanFile(rel) {
		out = append(out, scanUntrackedPattern(rel, content, trivyIgnoreRe)...)
	}
	if isGateConfig(rel) != "" {
		out = append(out, scanUntrackedGateLines(rel, content)...)
	}
	return out
}

func runGit(ctx context.Context, r runner.Runner, root string, args ...string) (runner.CommandResult, error) {
	cmd := make([]string, 0, len(args)+9)
	cmd = append(cmd, "git", "-c", "core.fsmonitor=false", "-c", "core.untrackedCache=false", "-c", "core.pager=cat", "-C", root)
	cmd = append(cmd, args...)
	return r.Run(ctx, cmd, runner.RunOptions{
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

func readChangedFile(ctx context.Context, r runner.Runner, root string, rootFS *os.Root, rel string, staged bool) ([]byte, error) {
	if staged {
		res, err := runGit(ctx, r, root, "show", ":"+rel)
		if err != nil {
			return nil, err
		}
		if res.ReturnCode != 0 {
			return nil, os.ErrNotExist
		}
		return []byte(res.Stdout), nil
	}
	return rootFS.ReadFile(rel)
}

func inspectChangedReposFiles(ctx context.Context, r runner.Runner, root, resolved string, rootFS *os.Root, s diffScanner, staged bool) []Finding {
	var out []Finding
	goPaths := make([]string, 0, len(s.changedGoFiles))
	for p := range s.changedGoFiles {
		goPaths = append(goPaths, p)
	}
	slices.Sort(goPaths)
	for _, rel := range goPaths {
		data, err := readChangedFile(ctx, r, root, rootFS, rel, staged)
		if err != nil {
			continue
		}
		lines := s.addedLines[rel]
		if len(lines) == 0 {
			continue
		}
		out = append(out, InspectGoSource(rel, string(data), lines)...)
	}
	pyPaths := make([]string, 0, len(s.changedPyFiles))
	for p := range s.changedPyFiles {
		pyPaths = append(pyPaths, p)
	}
	slices.Sort(pyPaths)
	for _, rel := range pyPaths {
		data, err := readChangedFile(ctx, r, root, rootFS, rel, staged)
		if err != nil {
			continue
		}
		lines := s.addedLines[rel]
		if len(lines) == 0 {
			continue
		}
		out = append(out, InspectPySource(rel, string(data), lines)...)
	}
	cfgPaths := make([]string, 0, len(s.changedConfigs))
	for p := range s.changedConfigs {
		cfgPaths = append(cfgPaths, p)
	}
	slices.Sort(cfgPaths)
	for _, rel := range cfgPaths {
		curBytes, err := readChangedFile(ctx, r, root, rootFS, rel, staged)
		if err != nil {
			continue
		}
		var baseBytes []byte
		if resolved != "" {
			if baseRes, gerr := runGit(ctx, r, root, "show", resolved+":"+rel); gerr == nil && baseRes.ReturnCode == 0 {
				baseBytes = []byte(baseRes.Stdout)
			}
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
		if !isGoFile(rel) && !isPyFile(rel) && !isShellFile(rel) && !isTrivyScanFile(rel) && isGateConfig(rel) == "" {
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

func writeText(st *app.State, rep Report, quiet bool) error {
	if rep.Passed {
		if quiet {
			return nil
		}
		_, err := fmt.Fprintf(st.Stdout, "%s diff check clean (%s)\n", report.Style("PASS", "pass", st.UseColor(st.Stdout)), rep.Base)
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
		ColorMode: st.EffectiveColorMode(),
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
func Run(ctx context.Context, st *app.State, opts Options) error {
	if opts.Staged && strings.TrimSpace(opts.Base) != "" {
		return errs.NewUsage("cannot combine --staged with --base")
	}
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
	var base, resolved string
	var diffArgs []string
	if opts.Staged {
		base = "staged"
		if headRes, herr := runGit(ctx, st.Runner, root, "rev-parse", "--verify", "--quiet", "HEAD"); herr == nil && headRes.ReturnCode == 0 {
			resolved = "HEAD"
		}
		diffArgs = []string{
			"-c", "core.quotepath=false",
			"-c", "diff.mnemonicprefix=false",
			"-c", "diff.noprefix=false",
			"diff", "--cached", "-U0", "--no-ext-diff", "--no-textconv",
		}
	} else {
		base, resolved = resolveBase(ctx, st.Runner, root, opts.Base)
		diffArgs = []string{
			"-c", "core.quotepath=false",
			"-c", "diff.mnemonicprefix=false",
			"-c", "diff.noprefix=false",
			"diff", "-U0", "--no-ext-diff", "--no-textconv", resolved,
		}
	}
	diffRes, err := runGit(ctx, st.Runner, root, diffArgs...)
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
	scanner := scanDiff(diffRes.Stdout)
	findings := scanner.findings
	findings = append(findings, inspectChangedReposFiles(ctx, st.Runner, root, resolved, rootFS, scanner, opts.Staged)...)
	if !opts.Staged {
		untracked, err := scanUntracked(ctx, st.Runner, rootFS, root)
		if err != nil {
			return err
		}
		findings = append(findings, untracked...)
	}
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
