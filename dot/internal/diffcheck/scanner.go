package diffcheck

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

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
	changedConfigs   map[string]string
	renameFrom       string
	renameTo         string
}

func newDiffScanner() diffScanner {
	return diffScanner{
		findings:         []Finding{},
		counts:           map[string]*assertCount{},
		removedHardening: map[string]map[string]string{},
		addedLines:       map[string]map[int]bool{},
		changedGoFiles:   map[string]bool{},
		changedPyFiles:   map[string]bool{},
		changedConfigs:   map[string]string{},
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
		oldPath := s.curOld
		if oldPath == "" {
			oldPath = s.cur
		}
		s.changedConfigs[s.cur] = oldPath
	}
	if isGoFile(s.cur) {
		s.changedGoFiles[s.cur] = true
	}
	if isPyFile(s.cur) {
		s.changedPyFiles[s.cur] = true
	}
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
		s.curOld, s.cur, s.inHunk, s.newLine, s.renameFrom, s.renameTo = "", "", false, 0, "", ""
	case !s.inHunk && strings.HasPrefix(line, "rename from "):
		s.renameFrom = unquoteGitPath(strings.TrimPrefix(line, "rename from "))
		s.curOld = s.renameFrom
	case !s.inHunk && strings.HasPrefix(line, "rename to "):
		s.renameTo = unquoteGitPath(strings.TrimPrefix(line, "rename to "))
		s.cur = s.renameTo
		if isGateConfig(s.renameFrom) != "" && isGateConfig(s.renameTo) == "" {
			s.findings = append(s.findings, Finding{
				Path:   s.renameTo,
				Kind:   "gate_weakening",
				Detail: "renamed gate config away: " + s.renameFrom + " -> " + s.renameTo,
			})
		} else if isGateConfig(s.renameTo) == "golangci" {
			s.changedConfigs[s.renameTo] = s.renameFrom
		}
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
		if isGoFile(s.cur) || isPyFile(s.cur) {
			s.recordAddedLine(s.cur, s.newLine)
		}
		s.inspectAdded(line[1:])
		s.newLine++
	}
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
	}
	if isTrivyScanFile(s.cur) && trivyIgnoreRe.MatchString(stripShellLine(body)) {
		s.findings = append(s.findings, Finding{Path: s.cur, Kind: "lint_suppression", Detail: "+" + trimmed})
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
