// Package skillcheck audits untrusted skill directories statically without executing code.
package skillcheck

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
)

// Options configures `dot check skill`.
type Options struct {
	Root   string
	AsJSON bool
	Quiet  bool
}

// SymlinkFinding records a symbolic link inside the audited directory.
type SymlinkFinding struct {
	Path   string `json:"path"`
	Target string `json:"target"`
}

// ExecFinding records an executable file outside top-level scripts/.
type ExecFinding struct {
	Path string `json:"path"`
	Mode string `json:"mode"`
}

// OrphanPYCFinding records Python bytecode without a matching source inside root.
type OrphanPYCFinding struct {
	Path           string `json:"path"`
	ExpectedSource string `json:"expected_source"`
}

// UnsafeCharFinding records an unsafe control, bidi, tag, or invisible rune.
type UnsafeCharFinding struct {
	Path      string `json:"path"`
	Line      int    `json:"line"`
	Col       int    `json:"col"`
	Codepoint string `json:"codepoint"`
	Kind      string `json:"kind"`
}

// RiskyPatternFinding records a static pattern or file hazard match.
type RiskyPatternFinding struct {
	Path    string `json:"path"`
	Line    int    `json:"line"`
	Rule    string `json:"rule"`
	Snippet string `json:"snippet"`
}

// UnscannedFinding records an entry that could not be fully decoded or inspected.
type UnscannedFinding struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// Findings groups all audit results by hazard category.
type Findings struct {
	Symlinks                  []SymlinkFinding      `json:"symlinks"`
	ExecutablesOutsideScripts []ExecFinding         `json:"executables_outside_scripts"`
	OrphanPYC                 []OrphanPYCFinding    `json:"orphan_pyc"`
	UnsafeChars               []UnsafeCharFinding   `json:"unsafe_chars"`
	RiskyPatterns             []RiskyPatternFinding `json:"risky_patterns"`
	UnscannedOrTruncated      []UnscannedFinding    `json:"unscanned_or_truncated"`
}

// Report is the structured result returned by AuditDirectory.
type Report struct {
	Root                 string   `json:"root"`
	FilesScanned         int      `json:"files_scanned"`
	SkippedBinaryOrLarge []string `json:"skipped_binary_or_large"`
	FindingCount         int      `json:"finding_count"`
	Findings             Findings `json:"findings"`
}

type ruleKey struct {
	line int
	rule string
}

type scanner struct {
	root         string
	rootFS       *os.Root
	findings     Findings
	filesScanned int
	stack        []string
}

func newFindings() Findings {
	return Findings{
		Symlinks:                  []SymlinkFinding{},
		ExecutablesOutsideScripts: []ExecFinding{},
		OrphanPYC:                 []OrphanPYCFinding{},
		UnsafeChars:               []UnsafeCharFinding{},
		RiskyPatterns:             []RiskyPatternFinding{},
		UnscannedOrTruncated:      []UnscannedFinding{},
	}
}

// AuditDirectory inspects all entries under root without following symlinks or executing code.
func AuditDirectory(ctx context.Context, root string) (Report, error) {
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return Report{}, err
	}
	resolvedRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		resolvedRoot = absRoot
	}
	rootFS, err := os.OpenRoot(resolvedRoot)
	if err != nil {
		return Report{}, err
	}
	defer func() { _ = rootFS.Close() }()

	s := &scanner{
		root:     resolvedRoot,
		rootFS:   rootFS,
		findings: newFindings(),
		stack:    []string{"."},
	}
	for len(s.stack) > 0 {
		if err := ctx.Err(); err != nil {
			return Report{}, err
		}
		cur := s.stack[len(s.stack)-1]
		s.stack = s.stack[:len(s.stack)-1]
		f, err := s.rootFS.Open(cur)
		if err != nil {
			s.addUnscanned(cur, "unreadable directory ("+err.Error()+")")
			continue
		}
		entries, err := f.ReadDir(-1)
		_ = f.Close()
		if err != nil {
			s.addUnscanned(cur, "unreadable directory ("+err.Error()+")")
			continue
		}
		slices.SortFunc(entries, func(a, b os.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
		var subdirs []string
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return Report{}, err
			}
			child := entry.Name()
			if cur != "." {
				child = cur + "/" + child
			}
			if sub := s.auditEntry(child); sub != "" {
				subdirs = append(subdirs, sub)
			}
		}
		// Push in reverse so LIFO pops subdirectories in ascending alphabetical order.
		for _, sub := range slices.Backward(subdirs) {
			s.stack = append(s.stack, sub)
		}
	}
	skipped := make([]string, len(s.findings.UnscannedOrTruncated))
	for i, item := range s.findings.UnscannedOrTruncated {
		skipped[i] = item.Path
	}
	count := len(s.findings.Symlinks) +
		len(s.findings.ExecutablesOutsideScripts) +
		len(s.findings.OrphanPYC) +
		len(s.findings.UnsafeChars) +
		len(s.findings.RiskyPatterns) +
		len(s.findings.UnscannedOrTruncated)
	return Report{
		Root:                 resolvedRoot,
		FilesScanned:         s.filesScanned,
		SkippedBinaryOrLarge: skipped,
		FindingCount:         count,
		Findings:             s.findings,
	}, nil
}

func (s *scanner) addUnscanned(rel, reason string) {
	s.findings.UnscannedOrTruncated = append(s.findings.UnscannedOrTruncated, UnscannedFinding{Path: rel, Reason: reason})
}

func (s *scanner) addRisky(rel string, line int, rule, snippet string) {
	s.findings.RiskyPatterns = append(s.findings.RiskyPatterns, RiskyPatternFinding{
		Path:    rel,
		Line:    line,
		Rule:    rule,
		Snippet: sanitizeSnippet(snippet),
	})
}

func (s *scanner) auditEntry(rel string) string {
	info, err := s.rootFS.Lstat(rel)
	if err != nil {
		s.addUnscanned(rel, "unreadable entry ("+err.Error()+")")
		return ""
	}
	mode := info.Mode()
	if mode&os.ModeSymlink != 0 {
		target, err := s.rootFS.Readlink(rel)
		if err != nil {
			s.addUnscanned(rel, "unreadable symlink ("+err.Error()+")")
			return ""
		}
		s.findings.Symlinks = append(s.findings.Symlinks, SymlinkFinding{Path: rel, Target: target})
		return ""
	}
	if strings.EqualFold(path.Base(rel), ".git") {
		s.addRisky(rel, 0, "git_metadata_present", "strip .git metadata before trusting or installing an external skill")
		return ""
	}
	if info.IsDir() {
		return rel
	}
	if !mode.IsRegular() {
		s.addUnscanned(rel, "non-regular filesystem entry")
		return ""
	}
	s.auditRegularEntry(rel, mode)
	return ""
}

func (s *scanner) expectedPySource(pycRel string) (relSource string, insideRoot bool) {
	dir := path.Dir(pycRel)
	base := path.Base(pycRel)
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if dir != "." && path.Base(dir) == "__pycache__" {
		modName, _, _ := strings.Cut(stem, ".")
		parent := path.Dir(dir)
		if parent == "." {
			return modName + ".py", true
		}
		return parent + "/" + modName + ".py", true
	}
	if dir == "." && path.Base(s.root) == "__pycache__" {
		modName, _, _ := strings.Cut(stem, ".")
		return filepath.Join(filepath.Dir(s.root), modName+".py"), false
	}
	if dir == "." {
		return stem + ".py", true
	}
	return dir + "/" + stem + ".py", true
}

func (s *scanner) auditRegularEntry(rel string, mode os.FileMode) {
	parts := strings.Split(rel, "/")
	parentParts := parts[:len(parts)-1]
	inTopScripts := len(parentParts) > 0 && parentParts[0] == "scripts"
	if mode&0o111 != 0 && !inTopScripts {
		s.findings.ExecutablesOutsideScripts = append(s.findings.ExecutablesOutsideScripts, ExecFinding{
			Path: rel,
			Mode: fmt.Sprintf("0o%o", mode.Perm()),
		})
	}
	nameLow := strings.ToLower(path.Base(rel))
	suffixLow := strings.ToLower(path.Ext(nameLow))
	if suffixLow == ".pyc" || suffixLow == ".pyo" {
		s.auditBytecode(rel)
		return
	}
	if isAutoExecPath(nameLow, suffixLow, parentParts) {
		s.addRisky(rel, 0, "auto_exec_or_hook_file", "auto-executed or harness-loaded config file: "+rel)
	}
	extra := extraRulesFor(nameLow, suffixLow)
	if s.inspectRegularFile(rel, extra) {
		s.filesScanned++
	}
}

func (s *scanner) auditBytecode(rel string) {
	expected, insideRoot := s.expectedPySource(rel)
	if !insideRoot {
		s.findings.OrphanPYC = append(s.findings.OrphanPYC, OrphanPYCFinding{Path: rel, ExpectedSource: expected})
		return
	}
	if info, statErr := s.rootFS.Lstat(expected); statErr == nil && info.Mode().IsRegular() {
		s.addUnscanned(rel, "compiled Python bytecode (.pyc/.pyo) is unverified binary code and can diverge from source")
		return
	}
	s.findings.OrphanPYC = append(s.findings.OrphanPYC, OrphanPYCFinding{Path: rel, ExpectedSource: expected})
}

func (s *scanner) openRegularNoFollow(rel string) (*os.File, os.FileInfo, error) {
	f, err := s.rootFS.OpenFile(rel, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		_ = f.Close()
		return nil, nil, os.ErrInvalid
	}
	return f, info, nil
}

func (s *scanner) inspectRegularFile(rel string, extra []lineRule) bool {
	f, info, err := s.openRegularNoFollow(rel)
	if err != nil {
		s.addUnscanned(rel, "unreadable file ("+err.Error()+")")
		return false
	}
	defer func() { _ = f.Close() }()
	size := info.Size()
	if size > maxFileBytes {
		reason := fmt.Sprintf("exceeds %d bytes (%d bytes); requires manual inspection", maxFileBytes, size)
		if errNote := s.scanOversizedFile(f, rel, size, extra); errNote != "" {
			reason += "; " + errNote
		}
		s.addUnscanned(rel, reason)
		return false
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxFileBytes+1))
	if err != nil {
		s.addUnscanned(rel, "unreadable file ("+err.Error()+")")
		return false
	}
	if len(raw) > maxFileBytes {
		s.addUnscanned(rel, fmt.Sprintf("exceeds %d bytes (%d+ bytes); grew during scan", maxFileBytes, len(raw)))
		s.scanRiskyBytes(rel, raw[:min(len(raw), headTailBytes)], extra, false)
		return false
	}
	if !utf8.Valid(raw) {
		s.addUnscanned(rel, "non-UTF-8 or binary content requires manual inspection")
		s.scanRiskyBytes(rel, raw, extra, false)
		return false
	}
	s.scanTextFile(rel, string(raw), extra)
	return true
}

func (s *scanner) scanOversizedFile(f *os.File, rel string, size int64, extra []lineRule) string {
	head := make([]byte, headTailBytes)
	hn, herr := io.ReadFull(f, head)
	if herr != nil && !errors.Is(herr, io.EOF) && !errors.Is(herr, io.ErrUnexpectedEOF) {
		return "failed reading oversized file head (" + herr.Error() + ")"
	}
	tailOffset := max(0, size-headTailBytes)
	if _, serr := f.Seek(tailOffset, io.SeekStart); serr != nil {
		return "failed seeking oversized file tail (" + serr.Error() + ")"
	}
	tail := make([]byte, headTailBytes)
	tn, terr := io.ReadFull(f, tail)
	if terr != nil && !errors.Is(terr, io.EOF) && !errors.Is(terr, io.ErrUnexpectedEOF) {
		return "failed reading oversized file tail (" + terr.Error() + ")"
	}
	s.scanRiskyBytes(rel, head[:hn], extra, false)
	s.scanRiskyBytes(rel, tail[:tn], extra, true)
	return ""
}

func (s *scanner) scanRiskyBytes(rel string, raw []byte, extra []lineRule, unknownLine bool) {
	text := string(bytesToASCII(raw))
	rules := baseRules
	if len(extra) > 0 {
		rules = slices.Concat(baseRules, extra)
	}
	lines := splitTextLines(text)
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		lineNo := i + 1
		if unknownLine {
			lineNo = 0
		}
		for _, r := range rules {
			if r.match(line) {
				s.addRisky(rel, lineNo, r.name, line)
			}
		}
	}
}

func bytesToASCII(raw []byte) []byte {
	out := make([]byte, len(raw))
	for i, b := range raw {
		if b < 0x80 {
			out[i] = b
		} else {
			out[i] = '?'
		}
	}
	return out
}

func isSafeASCIIUnsafeCheck(s string) bool {
	for i := range len(s) {
		b := s[i]
		if b >= 0x7F || (b < 0x20 && b != '\t' && b != '\n' && b != '\r') {
			return false
		}
	}
	return true
}

func (s *scanner) scanLineUnsafeChars(rel string, lineNo int, line string, highHits, vsHits int) (newHigh, newVS int) {
	if (highHits >= maxUnsafeCharsPerFile && vsHits >= maxUnsafeCharsPerFile) || isSafeASCIIUnsafeCheck(line) {
		return highHits, vsHits
	}
	runes := []rune(line)
	for idx, r := range runes {
		kind := report.UnsafeCharKind(r)
		if kind == "" || report.IsBenignEmojiVS16(runes, idx) {
			continue
		}
		if kind == "variation_selector" {
			if vsHits >= maxUnsafeCharsPerFile {
				continue
			}
			vsHits++
		} else {
			if highHits >= maxUnsafeCharsPerFile {
				continue
			}
			highHits++
		}
		s.findings.UnsafeChars = append(s.findings.UnsafeChars, UnsafeCharFinding{
			Path:      rel,
			Line:      lineNo,
			Col:       idx + 1,
			Codepoint: fmt.Sprintf("U+%04X", r),
			Kind:      kind,
		})
	}
	return highHits, vsHits
}

func isPythonInterpreterName(base string) bool {
	if base == "python" || base == "python3" || base == "python3t" {
		return true
	}
	if rest, ok := strings.CutPrefix(base, "python3."); ok && rest != "" {
		for _, r := range rest {
			if (r < '0' || r > '9') && r != 't' {
				return false
			}
		}
		return true
	}
	return false
}

func skipEnvPrefix(fields []string) int {
	i := 0
	if i >= len(fields) || strings.ToLower(filepath.Base(fields[i])) != "env" {
		return i
	}
	i++
	for i < len(fields) {
		tok := fields[i]
		if tok == "--" {
			return i + 1
		}
		if tok == "-u" || tok == "-C" || tok == "--unset" || tok == "--chdir" {
			i += 2
			continue
		}
		if strings.HasPrefix(tok, "-") || strings.Contains(tok, "=") {
			i++
			continue
		}
		break
	}
	return i
}

func uvRunTargetsPython(args []string) bool {
	for i := 0; i < len(args); i++ {
		tok := args[i]
		if tok == "--script" {
			return true
		}
		if tok == "--" {
			i++
			if i >= len(args) {
				return false
			}
			cmd := strings.ToLower(filepath.Base(args[i]))
			return isPythonInterpreterName(cmd) || strings.HasSuffix(cmd, ".py") || strings.HasSuffix(cmd, ".pyw")
		}
		if strings.HasPrefix(tok, "-") {
			if (tok == "--with" || tok == "--python" || tok == "-p" || tok == "--directory" || tok == "--project" || tok == "--from" || tok == "--index") && i+1 < len(args) {
				i++
			}
			continue
		}
		cmd := strings.ToLower(filepath.Base(tok))
		return isPythonInterpreterName(cmd) || strings.HasSuffix(cmd, ".py") || strings.HasSuffix(cmd, ".pyw")
	}
	return false
}

func shebangTargetsPython(firstLine string) bool {
	rest, ok := strings.CutPrefix(firstLine, "#!")
	if !ok {
		return false
	}
	fields := strings.Fields(rest)
	i := skipEnvPrefix(fields)
	if i >= len(fields) {
		return false
	}
	base := strings.ToLower(filepath.Base(fields[i]))
	if isPythonInterpreterName(base) {
		return true
	}
	if base != "uv" {
		return false
	}
	for j := i + 1; j < len(fields); j++ {
		tok := fields[j]
		if tok == "run" {
			return uvRunTargetsPython(fields[j+1:])
		}
		if strings.HasPrefix(tok, "-") {
			if (tok == "--directory" || tok == "--project" || tok == "--config-file" || tok == "--cache-dir" || tok == "--color") && j+1 < len(fields) {
				j++
			}
			continue
		}
		return false
	}
	return false
}

func isPythonSource(rel string, lines []string) bool {
	ext := strings.ToLower(filepath.Ext(rel))
	if ext == ".py" || ext == ".pyw" {
		return true
	}
	switch ext {
	case ".md", ".markdown", ".txt", ".rst", ".json", ".yaml", ".yml", ".toml", ".html", ".htm", ".xml", ".csv":
		return false
	}
	return len(lines) > 0 && shebangTargetsPython(lines[0])
}

func (s *scanner) scanTextFile(rel, text string, extra []lineRule) {
	rules := baseRules
	if len(extra) > 0 {
		rules = slices.Concat(baseRules, extra)
	}
	seen := make(map[ruleKey]bool)
	lines := splitTextLines(text)
	normLines := make([]string, len(lines))
	for i, line := range lines {
		normLines[i] = normalizeIdentifierRunes(line)
	}
	isPython := isPythonSource(rel, lines)
	var pyTokens []pyToken
	var pyTruncated bool
	var docLines map[int]bool
	if isPython {
		pyTokens, pyTruncated = tokenizePython(strings.Join(normLines, "\n"))
		if pyTruncated {
			s.addUnscanned(rel, "python f-string nesting depth exceeded")
		}
		docLines = pythonDocstringLines(pyTokens)
	}
	highHits, vsHits := 0, 0
	for i, line := range lines {
		lineNo := i + 1
		normLine := normLines[i]
		highHits, vsHits = s.scanLineUnsafeChars(rel, lineNo, line, highHits, vsHits)
		if hasMixedScriptHomoglyph(line) {
			seen[ruleKey{lineNo, "mixed_script_homoglyph"}] = true
			s.addRisky(rel, lineNo, "mixed_script_homoglyph", line)
		}
		inDoc := isPython && docLines[lineNo]
		for _, r := range rules {
			if inDoc && r.name == "eval_or_exec" {
				continue
			}
			matcher := r.match
			if isPython && !pyTruncated && r.name == "eval_or_exec" {
				// Token-level findUnsafeYAMLLoadCalls owns Python yaml.load inspection when tokenization completes.
				matcher = evalBaseRE.MatchString
			}
			if matcher(normLine) || (normLine != line && matcher(line)) {
				seen[ruleKey{lineNo, r.name}] = true
				s.addRisky(rel, lineNo, r.name, line)
			}
		}
	}
	s.scanMultilineRemoteImages(rel, normLines, seen)
	s.scanMultilineRisks(rel, normLines, isPython, pyTruncated, pyTokens, docLines, rules, seen)
}

func collectRemoteImageRefs(lines []string) map[string]bool {
	remoteRefs := make(map[string]bool)
	for i, line := range lines {
		if m := mdRefImgDefRE.FindStringSubmatch(line); m != nil {
			remoteRefs[strings.ToLower(strings.TrimSpace(m[1]))] = true
			continue
		}
		if i+1 < len(lines) {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]:") {
				label := strings.TrimSpace(trimmed[1 : len(trimmed)-2])
				next := strings.TrimSpace(lines[i+1])
				if label != "" && (strings.HasPrefix(strings.ToLower(next), "http://") || strings.HasPrefix(strings.ToLower(next), "https://") || strings.HasPrefix(strings.ToLower(next), "<http://") || strings.HasPrefix(strings.ToLower(next), "<https://")) {
					remoteRefs[strings.ToLower(label)] = true
				}
			}
		}
	}
	return remoteRefs
}

func joinMultilineInlineImg(lines []string, start int) string {
	var b strings.Builder
	b.WriteString(lines[start])
	for j := start + 1; j < len(lines) && j <= start+5; j++ {
		b.WriteByte(' ')
		b.WriteString(strings.TrimSpace(lines[j]))
		if strings.Contains(lines[j], ")") {
			break
		}
	}
	return b.String()
}

func joinMultilineImgTag(lines []string, start int) string {
	var b strings.Builder
	b.WriteString(lines[start])
	for j := start + 1; j < len(lines) && j <= start+10; j++ {
		b.WriteByte(' ')
		b.WriteString(lines[j])
		if strings.Contains(lines[j], ">") {
			break
		}
	}
	return b.String()
}

func (s *scanner) addUniqueRisky(rel string, lineNo int, rule, snippet string, seen map[ruleKey]bool) {
	k := ruleKey{lineNo, rule}
	if !seen[k] {
		seen[k] = true
		s.addRisky(rel, lineNo, rule, snippet)
	}
}

func parseMDRefImgAt(line string, start int) (label string, next int, stop bool) {
	idx := strings.Index(line[start:], "![")
	if idx < 0 {
		return "", len(line), true
	}
	altStart := start + idx + 2
	closeRel := strings.IndexByte(line[altStart:], ']')
	if closeRel < 0 {
		return "", len(line), true
	}
	alt := strings.TrimSpace(line[altStart : altStart+closeRel])
	after := altStart + closeRel + 1
	if after < len(line) && line[after] == '(' {
		return "", after + 1, false
	}
	if after < len(line) && line[after] == '[' {
		refStart := after + 1
		if refEndRel := strings.IndexByte(line[refStart:], ']'); refEndRel >= 0 {
			ref := strings.TrimSpace(line[refStart : refStart+refEndRel])
			if ref == "" {
				ref = alt
			}
			return strings.ToLower(ref), refStart + refEndRel + 1, false
		}
	}
	return strings.ToLower(alt), after, false
}

func extractMDRefImgLabels(line string) []string {
	var labels []string
	for i := 0; i < len(line); {
		label, next, stop := parseMDRefImgAt(line, i)
		if label != "" {
			labels = append(labels, label)
		}
		if stop {
			break
		}
		i = next
	}
	return labels
}

func (s *scanner) scanMultilineRemoteImageLine(rel string, lines []string, i int, remoteRefs map[string]bool, seen map[ruleKey]bool) {
	line := lines[i]
	lineNo := i + 1
	if len(remoteRefs) > 0 {
		for _, label := range extractMDRefImgLabels(line) {
			if remoteRefs[label] {
				s.addUniqueRisky(rel, lineNo, "remote_image_exfil", line, seen)
			}
		}
	}
	if imgTagStartRE.MatchString(line) && !strings.Contains(line, ">") {
		joined := joinMultilineImgTag(lines, i)
		if imgTagSrcRE.MatchString(joined) {
			s.addUniqueRisky(rel, lineNo, "remote_image_exfil", joined, seen)
		}
	}
	if idx := strings.Index(line, "!["); idx >= 0 {
		rest := line[idx:]
		if strings.Contains(rest, "](") && !strings.Contains(rest, ")") {
			joined := joinMultilineInlineImg(lines, i)
			if remoteImgRE.MatchString(joined) {
				s.addUniqueRisky(rel, lineNo, "remote_image_exfil", joined, seen)
			}
		}
	}
}

func (s *scanner) scanMultilineRemoteImages(rel string, lines []string, seen map[ruleKey]bool) {
	remoteRefs := collectRemoteImageRefs(lines)
	for i := range lines {
		s.scanMultilineRemoteImageLine(rel, lines, i, remoteRefs, seen)
	}
}

func allLinesInDoc(docLines map[int]bool, startLine, endLine int) bool {
	for ln := startLine; ln <= endLine; ln++ {
		if !docLines[ln] {
			return false
		}
	}
	return true
}

func (s *scanner) recordPythonHits(rel string, pyTokens []pyToken, seen map[ruleKey]bool) {
	evalHits, b64Hits := findRiskyPythonCalls(pyTokens)
	for _, hit := range slices.Concat(findMultilineShellTrueCalls(pyTokens), findUnsafeYAMLLoadCalls(pyTokens), evalHits) {
		s.addUniqueRisky(rel, hit.line, "eval_or_exec", hit.snippet, seen)
	}
	for _, hit := range b64Hits {
		s.addUniqueRisky(rel, hit.line, "base64_decode", hit.snippet, seen)
	}
}

func (s *scanner) scanMultilineRisks(rel string, lines []string, isPython, pyTruncated bool, pyTokens []pyToken, docLines map[int]bool, rules []lineRule, seen map[ruleKey]bool) {
	for i := 0; i < len(lines); i++ {
		startLine := i + 1
		parts := []string{lines[i]}
		tail := lines[i]
		for lineHasShellContinuation(tail) && i+1 < len(lines) {
			trimmed := strings.TrimRight(parts[len(parts)-1], " \t")
			i++
			nxt := strings.TrimLeft(lines[i], " \t")
			if strings.HasSuffix(trimmed, `\`) {
				parts[len(parts)-1] = trimmed[:len(trimmed)-1]
			} else {
				parts[len(parts)-1] = trimmed + " "
			}
			parts = append(parts, nxt)
			tail = nxt
		}
		if i+1 <= startLine {
			continue
		}
		buf := strings.Join(parts, "")
		inDocAll := isPython && allLinesInDoc(docLines, startLine, i+1)
		for _, r := range rules {
			if inDocAll && r.name == "eval_or_exec" {
				continue
			}
			matcher := r.match
			if isPython && !pyTruncated && r.name == "eval_or_exec" {
				matcher = evalBaseRE.MatchString
			}
			if matcher(buf) {
				s.addUniqueRisky(rel, startLine, r.name, buf, seen)
			}
		}
	}
	if isPython {
		s.recordPythonHits(rel, pyTokens, seen)
	}
}

// FormatText formats a static skill audit report into human-readable lines.
func FormatText(r Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Static skill audit: %s\n", report.SanitizeText(r.Root))
	fmt.Fprintf(&b, "Files scanned: %d | Findings: %d\n", r.FilesScanned, r.FindingCount)
	writeCategory := func(name string, count int, write func()) {
		if count == 0 {
			return
		}
		fmt.Fprintf(&b, "\n[%s] (%d)\n", name, count)
		write()
	}
	f := r.Findings
	writeCategory("symlinks", len(f.Symlinks), func() {
		for _, it := range f.Symlinks {
			fmt.Fprintf(&b, "  - %s: target=%s\n", report.SanitizeText(it.Path), report.SanitizeText(it.Target))
		}
	})
	writeCategory("executables_outside_scripts", len(f.ExecutablesOutsideScripts), func() {
		for _, it := range f.ExecutablesOutsideScripts {
			fmt.Fprintf(&b, "  - %s: mode=%s\n", report.SanitizeText(it.Path), report.SanitizeText(it.Mode))
		}
	})
	writeCategory("orphan_pyc", len(f.OrphanPYC), func() {
		for _, it := range f.OrphanPYC {
			fmt.Fprintf(&b, "  - %s: expected_source=%s\n", report.SanitizeText(it.Path), report.SanitizeText(it.ExpectedSource))
		}
	})
	writeCategory("unsafe_chars", len(f.UnsafeChars), func() {
		for _, it := range f.UnsafeChars {
			fmt.Fprintf(&b, "  - %s: line=%d col=%d codepoint=%s kind=%s\n", report.SanitizeText(it.Path), it.Line, it.Col, report.SanitizeText(it.Codepoint), report.SanitizeText(it.Kind))
		}
	})
	writeCategory("risky_patterns", len(f.RiskyPatterns), func() {
		for _, it := range f.RiskyPatterns {
			fmt.Fprintf(&b, "  - %s: line=%d rule=%s snippet=%s\n", report.SanitizeText(it.Path), it.Line, report.SanitizeText(it.Rule), report.SanitizeText(it.Snippet))
		}
	})
	writeCategory("unscanned_or_truncated", len(f.UnscannedOrTruncated), func() {
		for _, it := range f.UnscannedOrTruncated {
			fmt.Fprintf(&b, "  - %s: reason=%s\n", report.SanitizeText(it.Path), report.SanitizeText(it.Reason))
		}
	})
	return b.String()
}

func writeQuietSkillJSON(w io.Writer, rep Report) error {
	type quietFindings struct {
		Symlinks                  []SymlinkFinding      `json:"symlinks,omitempty"`
		ExecutablesOutsideScripts []ExecFinding         `json:"executables_outside_scripts,omitempty"`
		OrphanPYC                 []OrphanPYCFinding    `json:"orphan_pyc,omitempty"`
		UnsafeChars               []UnsafeCharFinding   `json:"unsafe_chars,omitempty"`
		RiskyPatterns             []RiskyPatternFinding `json:"risky_patterns,omitempty"`
		UnscannedOrTruncated      []UnscannedFinding    `json:"unscanned_or_truncated,omitempty"`
	}
	var qf *quietFindings
	if rep.FindingCount > 0 {
		qf = &quietFindings{
			Symlinks:                  rep.Findings.Symlinks,
			ExecutablesOutsideScripts: rep.Findings.ExecutablesOutsideScripts,
			OrphanPYC:                 rep.Findings.OrphanPYC,
			UnsafeChars:               rep.Findings.UnsafeChars,
			RiskyPatterns:             rep.Findings.RiskyPatterns,
			UnscannedOrTruncated:      rep.Findings.UnscannedOrTruncated,
		}
	}
	return report.WriteJSON(w, struct {
		Root                 string         `json:"root"`
		FilesScanned         int            `json:"files_scanned"`
		SkippedBinaryOrLarge []string       `json:"skipped_binary_or_large,omitempty"`
		FindingCount         int            `json:"finding_count"`
		Findings             *quietFindings `json:"findings,omitempty"`
	}{
		Root:                 rep.Root,
		FilesScanned:         rep.FilesScanned,
		SkippedBinaryOrLarge: rep.SkippedBinaryOrLarge,
		FindingCount:         rep.FindingCount,
		Findings:             qf,
	})
}

func writeSkillReport(w io.Writer, rep Report, opts Options) error {
	if opts.AsJSON && opts.Quiet {
		return writeQuietSkillJSON(w, rep)
	}
	if opts.AsJSON {
		return report.WriteJSON(w, rep)
	}
	if opts.Quiet && rep.FindingCount == 0 {
		return nil
	}
	_, err := io.WriteString(w, FormatText(rep))
	return err
}

// Run executes `dot check skill`, writing text or JSON output and returning SilentExitError(1) on findings.
func Run(ctx context.Context, state *app.State, opts Options) error {
	info, err := os.Stat(opts.Root)
	if err != nil || !info.IsDir() {
		return errs.NewUsage("not a directory: " + opts.Root)
	}
	rep, err := AuditDirectory(ctx, opts.Root)
	if err != nil {
		return err
	}
	if err := writeSkillReport(state.Stdout, rep, opts); err != nil {
		return err
	}
	if rep.FindingCount > 0 {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}
