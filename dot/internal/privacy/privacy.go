package privacy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/state"
)

// Schema is the versioned JSON schema identifier for `dot privacy --json`.
const Schema = "dot.privacy/v1"

const (
	gitTimeout      = 30 * time.Second
	concurrency     = 8
	maxTextBlobSize = 32 * 1024 * 1024
	notAGitRepoMsg  = "not a git repository (or any"
)

var (
	skipPaths = map[string]struct{}{
		"dot_config/mise/mise.lock": {}, "dot_config/nvim/lazy-lock.json": {},
		"mise.lock": {}, "package-lock.json": {}, "pnpm-lock.yaml": {}, "tests/uv.lock": {}, "uv.lock": {},
	}
	skipPrefixes = []string{".mise/locks/", "dot_config/mise/exact_locks/"}
)

// Options configures `dot privacy`.
type Options struct {
	Paths  []string
	Staged bool
	AsJSON bool
	Quiet  bool
}

// TargetResult records privacy findings for one scanned directory or repository.
type TargetResult struct {
	Path     string   `json:"path"`
	Passed   bool     `json:"passed"`
	Findings []string `json:"findings"`
}

func isSkippedRel(rel string) bool {
	if _, ok := skipPaths[rel]; ok {
		return true
	}
	for _, pre := range skipPrefixes {
		if strings.HasPrefix(rel, pre) {
			return true
		}
	}
	return false
}

func evalReal(p string) string {
	return fsx.EvalReal(p)
}

func runGit(ctx context.Context, r runner.Runner, root string, args []string, extraEnv map[string]string, input string) (runner.CommandResult, error) {
	env := map[string]string{"LC_ALL": "C"}
	maps.Copy(env, extraEnv)
	unset := runner.LocalGitEnvVars()
	if len(args) >= 2 && args[0] == "diff" && args[1] == "--cached" {
		unset = runner.LocalGitDirEnvVars()
	}
	cmd := append([]string{"git", "-C", root}, args...)
	return r.Run(ctx, cmd, runner.RunOptions{Env: env, UnsetEnv: unset, Input: input, Timeout: gitTimeout, Check: false})
}

func gitErr(action, detail string) string {
	return "git " + action + " failed (" + detail + "); fix repository state before publishing"
}

func gitDetail(res runner.CommandResult) string {
	if d := runner.DiagnosticLine(res.Stderr, 160); d != "" {
		return d
	}
	return fmt.Sprintf("exit %d", res.ReturnCode)
}

func detectGitWorktree(ctx context.Context, r runner.Runner, root string) (bool, string) {
	res, err := runGit(ctx, r, root, []string{"rev-parse", "--is-inside-work-tree"}, nil, "")
	if err != nil {
		return false, gitErr("rev-parse", err.Error())
	}
	if res.ReturnCode == 0 {
		return strings.TrimSpace(res.Stdout) == "true", ""
	}
	if res.ReturnCode == 128 && strings.Contains(strings.ToLower(res.Stderr), notAGitRepoMsg) && !hasAncestorGit(evalReal(root)) {
		return false, ""
	}
	return false, gitErr("rev-parse", gitDetail(res))
}

func hasAncestorGit(dir string) bool {
	cur := dir
	for {
		if _, err := os.Lstat(filepath.Join(cur, ".git")); err == nil {
			return true
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return false
		}
		cur = parent
	}
}

func hasGitHead(ctx context.Context, r runner.Runner, root string) (bool, string) {
	res, err := runGit(ctx, r, root, []string{"rev-parse", "--verify", "--quiet", "HEAD^{commit}"}, nil, "")
	if err != nil {
		return false, gitErr("rev-parse HEAD", err.Error())
	}
	if res.ReturnCode == 0 {
		return true, ""
	}
	if res.ReturnCode != 1 || strings.TrimSpace(res.Stderr) != "" {
		return false, gitErr("rev-parse HEAD", gitDetail(res))
	}
	sym, err := runGit(ctx, r, root, []string{"symbolic-ref", "--quiet", "HEAD"}, nil, "")
	if err != nil {
		return false, gitErr("rev-parse HEAD", err.Error())
	}
	if sym.ReturnCode != 0 || strings.TrimSpace(sym.Stdout) == "" {
		return false, gitErr("rev-parse HEAD", gitDetail(sym))
	}
	ref := strings.TrimSpace(sym.Stdout)
	show, err := runGit(ctx, r, root, []string{"show-ref", "--verify", "--quiet", ref}, nil, "")
	if err != nil {
		return false, gitErr("rev-parse HEAD", err.Error())
	}
	if show.ReturnCode != 1 || strings.TrimSpace(show.Stderr) != "" {
		detail := gitDetail(show)
		if show.ReturnCode == 0 && strings.TrimSpace(show.Stderr) == "" {
			detail = "corrupt ref"
		}
		return false, gitErr("rev-parse HEAD", detail)
	}
	rp, err := runGit(ctx, r, root, []string{"rev-parse", "--git-path", ref}, nil, "")
	if err != nil {
		return false, gitErr("rev-parse HEAD", err.Error())
	}
	if rp.ReturnCode != 0 || strings.TrimSpace(rp.Stdout) == "" {
		return false, gitErr("rev-parse HEAD", gitDetail(rp))
	}
	relRef := strings.TrimSpace(rp.Stdout)
	fullRef := relRef
	if !filepath.IsAbs(fullRef) {
		fullRef = filepath.Join(root, relRef)
	}
	if _, err := os.Lstat(fullRef); err == nil {
		return false, gitErr("rev-parse HEAD", "corrupt ref")
	}
	return false, ""
}

func checkIdentityFields(prefix, role, email, name string, tokens []string) []string {
	var findings []string
	if email != "" {
		local, dom, ok := strings.Cut(email, "@")
		if !ok || local == "" || dom == "" || !IsAllowedEmailDomain(dom) {
			findings = append(findings, fmt.Sprintf("%s: unapproved %s email %q; use fmind.dev, fmind.ai, or github.com", prefix, role, email))
		} else if hits := findTokens(email, tokens); len(hits) > 0 {
			findings = append(findings, fmt.Sprintf("%s: %s email contains local workstation identifier %q", prefix, role, hits[0]))
		}
	}
	if name != "" {
		if hits := findTokens(name, tokens); len(hits) > 0 {
			findings = append(findings, fmt.Sprintf("%s: %s name contains local workstation identifier %q", prefix, role, hits[0]))
		}
	}
	return findings
}

func scanPendingGitIdentity(ctx context.Context, r runner.Runner, root string, tokens []string, home string) []string {
	var extra map[string]string
	if home != "" {
		extra = map[string]string{"HOME": home}
	}
	var findings []string
	for _, spec := range [][2]string{{"author", "GIT_AUTHOR_IDENT"}, {"committer", "GIT_COMMITTER_IDENT"}} {
		role, envVar := spec[0], spec[1]
		res, err := runGit(ctx, r, root, []string{"var", envVar}, extra, "")
		if err != nil {
			findings = append(findings, gitErr("var "+envVar, err.Error()))
			continue
		}
		if res.ReturnCode != 0 {
			low := strings.ToLower(res.Stderr)
			if res.ReturnCode == 128 && (strings.Contains(low, "identity unknown") || strings.Contains(low, "unable to auto-detect")) {
				continue
			}
			findings = append(findings, gitErr("var "+envVar, gitDetail(res)))
			continue
		}
		head, _, ok := strings.CutLast(strings.TrimSpace(res.Stdout), ">")
		if !ok {
			findings = append(findings, gitErr("var "+envVar, "unexpected git var output"))
			continue
		}
		name, email, ok2 := strings.CutLast(head, "<")
		if !ok2 {
			findings = append(findings, gitErr("var "+envVar, "unexpected git var output"))
			continue
		}
		findings = append(findings, checkIdentityFields("git staged identity", role, strings.TrimSpace(email), strings.TrimSpace(name), tokens)...)
	}
	return findings
}

func scanGitCommits(ctx context.Context, r runner.Runner, root string, tokens []string) []string {
	hasHead, headErr := hasGitHead(ctx, r, root)
	if headErr != "" {
		return []string{headErr}
	}
	if !hasHead {
		return nil
	}
	res, err := runGit(ctx, r, root, []string{"log", "-z", "HEAD", "--format=tformat:%h%x00%ae%x00%ce%x00%an%x00%cn%x00%B"}, nil, "")
	if err != nil {
		return []string{gitErr("log", err.Error())}
	}
	if res.ReturnCode != 0 {
		return []string{gitErr("log", gitDetail(res))}
	}
	if res.Stdout == "" {
		return nil
	}
	if !strings.HasSuffix(res.Stdout, "\x00") {
		return []string{gitErr("log", "unexpected git log output")}
	}
	fields := strings.Split(res.Stdout[:len(res.Stdout)-1], "\x00")
	if len(fields)%6 != 0 {
		return []string{gitErr("log", "unexpected git log output")}
	}
	var findings []string
	for i := 0; i < len(fields); i += 6 {
		sha, ae, ce, an, cn, body := fields[i], fields[i+1], fields[i+2], fields[i+3], fields[i+4], fields[i+5]
		pre := "git commit " + sha
		findings = append(findings, checkIdentityFields(pre, "author", ae, an, tokens)...)
		findings = append(findings, checkIdentityFields(pre, "committer", ce, cn, tokens)...)
		for _, hit := range findEmails(body) {
			if !IsAllowedEmailDomain(hit.domain) {
				findings = append(findings, fmt.Sprintf("%s: commit message contains unapproved email %q; use fmind.dev, fmind.ai, or github.com", pre, hit.full))
			}
		}
		for _, tok := range findTokens(body, tokens) {
			findings = append(findings, fmt.Sprintf("%s: commit message contains local workstation identifier %q", pre, tok))
		}
	}
	return findings
}

func binaryStagedPaths(ctx context.Context, r runner.Runner, root string) (map[string]struct{}, string) {
	res, err := runGit(ctx, r, root, []string{"diff", "--cached", "--numstat", "-z", "--no-renames", "--relative", "--", "."}, nil, "")
	if err != nil {
		return nil, gitErr("diff --cached --numstat", err.Error())
	}
	if res.ReturnCode != 0 {
		return nil, gitErr("diff --cached --numstat", gitDetail(res))
	}
	out := make(map[string]struct{})
	for rec := range strings.SplitSeq(res.Stdout, "\x00") {
		if strings.HasPrefix(rec, "-\t-\t") {
			out[rec[4:]] = struct{}{}
		}
	}
	return out, ""
}

func scanStagedBlobs(ctx context.Context, r runner.Runner, root string, blobs [][2]string, tokens []string) []string {
	if len(blobs) == 0 {
		return nil
	}
	shaOrder, grouped := groupStagedBlobs(blobs)
	var stdinBuf strings.Builder
	for _, sha := range shaOrder {
		stdinBuf.WriteString(sha + "\n")
	}
	meta, err := runGit(ctx, r, root, []string{"cat-file", "--batch-check"}, nil, stdinBuf.String())
	if err != nil {
		return []string{gitErr("cat-file --batch-check", err.Error())}
	}
	if meta.ReturnCode != 0 {
		return []string{gitErr("cat-file --batch-check", gitDetail(meta))}
	}
	lines := strings.Split(strings.TrimSuffix(meta.Stdout, "\n"), "\n")
	if len(lines) != len(shaOrder) {
		return []string{gitErr("cat-file --batch-check", "unexpected output line count")}
	}
	var binaryPaths map[string]struct{}
	if hasOversizedBlob(lines) {
		var numErr string
		binaryPaths, numErr = binaryStagedPaths(ctx, r, root)
		if numErr != "" {
			return []string{numErr}
		}
	}
	var findings []string
	for i, sha := range shaOrder {
		findings = append(findings, inspectStagedBlob(ctx, r, root, sha, lines[i], grouped[sha], binaryPaths, tokens)...)
	}
	return findings
}

func groupStagedBlobs(blobs [][2]string) ([]string, map[string][]string) {
	slices.SortFunc(blobs, func(a, b [2]string) int {
		if c := strings.Compare(a[0], b[0]); c != 0 {
			return c
		}
		return strings.Compare(a[1], b[1])
	})
	grouped := make(map[string][]string)
	var shaOrder []string
	for _, b := range blobs {
		rel, sha := b[0], b[1]
		if _, seen := grouped[sha]; !seen {
			shaOrder = append(shaOrder, sha)
		}
		grouped[sha] = append(grouped[sha], rel)
	}
	return shaOrder, grouped
}

func hasOversizedBlob(lines []string) bool {
	for _, line := range lines {
		parts := strings.Fields(line)
		if len(parts) == 3 && parts[1] == "blob" {
			if sz, err := strconv.Atoi(parts[2]); err == nil && sz > maxTextBlobSize {
				return true
			}
		}
	}
	return false
}

func inspectStagedBlob(ctx context.Context, r runner.Runner, root, sha, line string, rels []string, binaryPaths map[string]struct{}, tokens []string) []string {
	if strings.HasSuffix(line, " missing") {
		findings := make([]string, 0, len(rels))
		for _, rel := range rels {
			findings = append(findings, rel+": unreadable staged blob (missing)")
		}
		return findings
	}
	parts := strings.Fields(line)
	if len(parts) != 3 || parts[1] != "blob" {
		return []string{rels[0] + ": unreadable staged blob (unexpected git cat-file header)"}
	}
	sz, err := strconv.Atoi(parts[2])
	if err != nil {
		return []string{rels[0] + ": unreadable staged blob (unexpected git cat-file header)"}
	}
	if sz == 0 {
		return nil
	}
	var nonBin []string
	for _, rel := range rels {
		if _, isBin := binaryPaths[rel]; !isBin {
			nonBin = append(nonBin, rel)
		}
	}
	if len(nonBin) == 0 {
		return nil
	}
	if sz > maxTextBlobSize {
		findings := make([]string, 0, len(nonBin))
		for _, rel := range nonBin {
			findings = append(findings, rel+": staged text blob exceeds size limit")
		}
		return findings
	}
	blob, err := runGit(ctx, r, root, []string{"cat-file", "blob", sha}, nil, "")
	if err != nil {
		return []string{gitErr("cat-file blob", err.Error())}
	}
	if blob.ReturnCode != 0 {
		return []string{gitErr("cat-file blob", gitDetail(blob))}
	}
	var findings []string
	for _, rel := range nonBin {
		findings = append(findings, ScanBlobBytes(rel, []byte(blob.Stdout), tokens)...)
	}
	return findings
}

func scanStagedFiles(ctx context.Context, r runner.Runner, root string, tokens []string) []string {
	diff, err := runGit(ctx, r, root, []string{"diff", "--cached", "--raw", "--no-abbrev", "--no-renames", "--relative", "--diff-filter=AMT", "-z", "--", "."}, nil, "")
	if err != nil {
		return []string{gitErr("diff --cached", err.Error())}
	}
	if diff.ReturnCode != 0 {
		return []string{gitErr("diff --cached", gitDetail(diff))}
	}
	if diff.Stdout == "" {
		return nil
	}
	if !strings.HasSuffix(diff.Stdout, "\x00") {
		return []string{gitErr("diff --cached", "unexpected raw diff output")}
	}
	toks := strings.Split(diff.Stdout, "\x00")
	if len(toks)%2 != 1 {
		return []string{gitErr("diff --cached", "unexpected raw diff output")}
	}
	var findings []string
	var blobs [][2]string
	for i := 0; i < len(toks)-1; i += 2 {
		meta, rel := toks[i], toks[i+1]
		if !strings.HasPrefix(meta, ":") || rel == "" {
			return []string{gitErr("diff --cached", "unexpected raw diff output")}
		}
		fields := strings.Fields(meta[1:])
		if len(fields) != 5 || (fields[4] != "A" && fields[4] != "M" && fields[4] != "T") {
			return []string{gitErr("diff --cached", "unexpected raw diff output")}
		}
		if isSkippedRel(rel) {
			continue
		}
		findings = append(findings, ScanPathLabel(rel, rel, tokens, "path")...)
		if fields[1] == "100644" || fields[1] == "100755" || fields[1] == "120000" {
			blobs = append(blobs, [2]string{rel, fields[3]})
		}
	}
	findings = append(findings, scanStagedBlobs(ctx, r, root, blobs, tokens)...)
	return findings
}

func scanRegularFile(p, rel string, tokens []string) []string {
	info, err := os.Lstat(p)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return []string{fmt.Sprintf("%s: unreadable file (%v)", rel, err)}
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(p)
		if err != nil {
			return []string{fmt.Sprintf("%s: unreadable symlink (%v)", rel, err)}
		}
		return ScanPathLabel(rel, target, tokens, "symlink target")
	}
	if !info.Mode().IsRegular() {
		return nil
	}
	// #nosec G304 -- scanning files in explicitly targeted repository/directory.
	f, err := os.Open(p)
	if err != nil {
		return []string{fmt.Sprintf("%s: unreadable file (%v)", rel, err)}
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, 8192)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return []string{fmt.Sprintf("%s: unreadable file (%v)", rel, err)}
	}
	head = head[:n]
	if idx := bytes.IndexByte(head, 0); idx >= 0 {
		return nil
	}
	rest, err := io.ReadAll(io.LimitReader(f, int64(maxTextBlobSize-len(head)+1)))
	if err != nil {
		return []string{fmt.Sprintf("%s: unreadable file (%v)", rel, err)}
	}
	if len(head)+len(rest) > maxTextBlobSize {
		return []string{rel + ": file exceeds size limit"}
	}
	raw := make([]byte, len(head)+len(rest))
	copy(raw, head)
	copy(raw[len(head):], rest)
	return ScanBlobBytes(rel, raw, tokens)
}

func walkNonGitFiles(root string) ([]string, []string) {
	var rels, errsOut []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			errsOut = append(errsOut, fmt.Sprintf("%s: unreadable directory (%v)", p, err))
			return nil
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if d.IsDir() {
			return nil
		}
		rel, rerr := filepath.Rel(root, p)
		if rerr == nil {
			rels = append(rels, filepath.ToSlash(rel))
		}
		return nil
	})
	slices.Sort(rels)
	return rels, errsOut
}

func scanRoot(ctx context.Context, root string, tokens, tokenErrs []string, r runner.Runner, staged bool, home string) []string {
	findings := slices.Clone(tokenErrs)
	if staged {
		hasGit, gitErrMsg := detectGitWorktree(ctx, r, root)
		if gitErrMsg != "" {
			return dedupeSort(append(findings, gitErrMsg))
		}
		if !hasGit {
			return dedupeSort(append(findings, report.DisplayPath(root)+": --staged requires a Git repository"))
		}
		findings = append(findings, scanStagedFiles(ctx, r, root, tokens)...)
		findings = append(findings, scanPendingGitIdentity(ctx, r, root, tokens, home)...)
		return dedupeSort(findings)
	}
	hasGit, gitErrMsg := detectGitWorktree(ctx, r, root)
	if gitErrMsg != "" {
		return dedupeSort(append(findings, gitErrMsg))
	}
	var rels []string
	if hasGit {
		listed, err := runGit(ctx, r, root, []string{"ls-files", "-coz", "--exclude-standard"}, nil, "")
		if err != nil {
			findings = append(findings, gitErr("ls-files", err.Error()))
		} else if listed.ReturnCode != 0 {
			findings = append(findings, gitErr("ls-files", gitDetail(listed)))
		} else {
			for item := range strings.SplitSeq(listed.Stdout, "\x00") {
				if item != "" {
					rels = append(rels, item)
				}
			}
		}
	} else {
		var walkErrs []string
		rels, walkErrs = walkNonGitFiles(root)
		findings = append(findings, walkErrs...)
	}
	slices.Sort(rels)
	for _, rel := range rels {
		if isSkippedRel(rel) {
			continue
		}
		findings = append(findings, ScanPathLabel(rel, rel, tokens, "path")...)
		findings = append(findings, scanRegularFile(filepath.Join(root, rel), rel, tokens)...)
	}
	if hasGit {
		findings = append(findings, scanGitCommits(ctx, r, root, tokens)...)
	}
	return dedupeSort(findings)
}

func dedupeSort(items []string) []string {
	if len(items) == 0 {
		return []string{}
	}
	slices.Sort(items)
	return slices.Compact(items)
}

// Run executes `dot privacy` and writes table or JSON output.
func Run(ctx context.Context, s *state.State, opts Options) error {
	targets := opts.Paths
	if len(targets) == 0 {
		targets = []string{"."}
	}
	home := evalReal(s.HomeDir())
	tokens, err := WorkstationTokens(home, true, s.ConfigArg)
	var tokenErrs []string
	if err != nil {
		tokenErrs = []string{err.Error()}
	}
	results, err := runner.RunParallel(ctx, concurrency, targets, func(c context.Context, raw string) (TargetResult, error) {
		resolved := evalReal(config.ExpandPath(raw, home))
		info, statErr := os.Stat(resolved)
		if statErr != nil || !info.IsDir() {
			return TargetResult{ //nolint:nilerr // missing directory is recorded as a target finding
				Path:     resolved,
				Passed:   false,
				Findings: []string{report.DisplayPath(resolved) + ": directory not found"},
			}, nil
		}
		findings := scanRoot(c, resolved, tokens, tokenErrs, s.Runner, opts.Staged, home)
		if c.Err() != nil {
			return TargetResult{}, c.Err()
		}
		return TargetResult{Path: resolved, Passed: len(findings) == 0, Findings: findings}, nil
	})
	if err != nil {
		return err
	}
	shown, passed := filterPrivacyResults(results, opts.Quiet)
	if err := writePrivacyReport(s, shown, passed, opts.AsJSON); err != nil {
		return err
	}
	if !passed {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}

func filterPrivacyResults(results []TargetResult, quiet bool) (shown []TargetResult, passed bool) {
	passed = true
	if !quiet {
		for _, r := range results {
			if !r.Passed {
				passed = false
				break
			}
		}
		return results, passed
	}
	shown = make([]TargetResult, 0)
	for _, r := range results {
		if !r.Passed {
			passed = false
			shown = append(shown, r)
		}
	}
	return shown, passed
}

func writePrivacyReport(s *state.State, shown []TargetResult, passed, asJSON bool) error {
	if asJSON {
		return report.WriteJSON(s.Stdout, struct {
			Schema  string         `json:"schema"`
			Passed  bool           `json:"passed"`
			Targets []TargetResult `json:"targets"`
		}{
			Schema:  Schema,
			Passed:  passed,
			Targets: shown,
		})
	}
	if len(shown) == 0 {
		return nil
	}
	rows := make([][]string, len(shown))
	for i, e := range shown {
		st := "FAIL"
		if e.Passed {
			st = "PASS"
		}
		rows[i] = []string{report.DisplayPath(e.Path), st, strconv.Itoa(len(e.Findings))}
	}
	if err := report.WriteTable(s.Stdout, []string{"TARGET", "STATUS", "FINDINGS"}, rows, report.TableOptions{
		RightCols: []int{2},
		NoColor:   s.NoColor,
		CellStyle: func(_, c int, cell string) string {
			switch c {
			case 0:
				return "bold"
			case 1:
				if cell == "PASS" {
					return "pass"
				}
				return "fail"
			default:
				if cell == "0" {
					return "dim"
				}
				return "fail"
			}
		},
	}); err != nil {
		return err
	}
	color := report.UseColor(s.Stdout, s.NoColor)
	for _, e := range shown {
		if e.Passed {
			continue
		}
		_, _ = io.WriteString(s.Stdout, "\n"+report.Style(report.DisplayPath(e.Path), "fail", color)+"\n")
		for _, f := range e.Findings {
			_, _ = io.WriteString(s.Stdout, "  "+f+"\n")
		}
	}
	return nil
}
