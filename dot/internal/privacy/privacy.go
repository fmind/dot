package privacy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
)

const (
	gitTimeout      = 30 * time.Second
	concurrency     = 8
	maxTextBlobSize = 32 * 1024 * 1024
	notAGitRepoMsg  = "not a git repository (or any"
)

var (
	skipPaths = map[string]struct{}{
		"dot_config/mise/mise.lock": {}, "dot_config/nvim/lazy-lock.json": {},
		"mise.lock": {}, "package-lock.json": {}, "pnpm-lock.yaml": {}, "uv.lock": {},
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

func scanRegularFile(p, rel string, matcher tokenMatcher) []string {
	info, err := os.Lstat(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return []string{fmt.Sprintf("%s: unreadable file (%v)", rel, err)}
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(p)
		if err != nil {
			return []string{fmt.Sprintf("%s: unreadable symlink (%v)", rel, err)}
		}
		return scanPathLabel(rel, target, matcher, "symlink target")
	}
	if !info.Mode().IsRegular() {
		return nil
	}
	f, err := os.Open(p) //nolint:gosec // G304: scans regular worktree file after Lstat symlink check.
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
	return scanBlobBytes(rel, raw, matcher)
}

func walkNonGitFiles(root string) (rels, errsOut []string) {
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

func listGitWorktreeFiles(ctx context.Context, r runner.Runner, root string) (rels, findings []string) {
	listed, err := runGit(ctx, r, root, []string{"ls-files", "-coz", "--exclude-standard"}, nil, "")
	if err != nil {
		return nil, []string{gitErr("ls-files", err.Error())}
	}
	if listed.ReturnCode != 0 {
		return nil, []string{gitErr("ls-files", gitDetail(listed))}
	}
	for item := range strings.SplitSeq(listed.Stdout, "\x00") {
		if item != "" {
			rels = append(rels, item)
		}
	}
	return rels, nil
}

func scanRoot(ctx context.Context, root string, matcher tokenMatcher, tokenErrs []string, r runner.Runner, staged bool, home string) []string {
	findings := slices.Clone(tokenErrs)
	hasGit, gitErrMsg := detectGitWorktree(ctx, r, root)
	if gitErrMsg != "" {
		return dedupeSort(append(findings, gitErrMsg))
	}
	if staged {
		if !hasGit {
			return dedupeSort(append(findings, report.DisplayPath(root)+": --staged requires a Git repository"))
		}
		findings = append(findings, scanStagedFiles(ctx, r, root, matcher)...)
		findings = append(findings, scanPendingGitIdentity(ctx, r, root, matcher, home)...)
		return dedupeSort(findings)
	}
	var rels, listErrs []string
	if hasGit {
		rels, listErrs = listGitWorktreeFiles(ctx, r, root)
	} else {
		rels, listErrs = walkNonGitFiles(root)
	}
	findings = append(findings, listErrs...)
	slices.Sort(rels)
	for _, rel := range rels {
		if isSkippedRel(rel) {
			continue
		}
		findings = append(findings, scanPathLabel(rel, rel, matcher, "path")...)
		findings = append(findings, scanRegularFile(filepath.Join(root, rel), rel, matcher)...)
	}
	if hasGit {
		findings = append(findings, scanGitCommits(ctx, r, root, matcher)...)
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
func Run(ctx context.Context, s *cli.State, opts Options) error {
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
	matcher := compileTokens(tokens)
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
		findings := scanRoot(c, resolved, matcher, tokenErrs, s.Runner, opts.Staged, home)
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

func writePrivacyReport(s *cli.State, shown []TargetResult, passed, asJSON bool) error {
	if asJSON {
		return report.WriteJSON(s.Stdout, struct {
			Passed  bool           `json:"passed"`
			Targets []TargetResult `json:"targets"`
		}{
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
		if _, err := io.WriteString(s.Stdout, "\n"+report.Style(report.DisplayPath(e.Path), "fail", color)+"\n"); err != nil {
			return err
		}
		for _, f := range e.Findings {
			if _, err := io.WriteString(s.Stdout, "  "+f+"\n"); err != nil {
				return err
			}
		}
	}
	return nil
}
