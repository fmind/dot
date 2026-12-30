// Package privacy scans files, staged Git blobs, and history for private identifiers and tokens.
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
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
)

const (
	gitTimeout      = 30 * time.Second
	maxTextBlobSize = 32 * 1024 * 1024
	notAGitRepoMsg  = "not a git repository (or any"
)

func scanConcurrency() int {
	return min(max(runtime.GOMAXPROCS(0)*2, 8), 16)
}

var (
	skipLockBaseNames = map[string]struct{}{
		"Cargo.lock": {}, "bun.lock": {}, "go.sum": {}, "lazy-lock.json": {},
		"mise.lock": {}, "package-lock.json": {}, "pnpm-lock.yaml": {},
		"uv.lock": {}, "yarn.lock": {},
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
	if _, ok := skipLockBaseNames[filepath.Base(rel)]; ok {
		return true
	}
	for _, pre := range skipPrefixes {
		if strings.HasPrefix(rel, pre) {
			return true
		}
	}
	return false
}

func acquireFD(ctx context.Context, fdSem chan struct{}) (func(), error) {
	if fdSem == nil {
		return func() {}, nil
	}
	select {
	case fdSem <- struct{}{}:
		return func() { <-fdSem }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func openVerifiedRegularFile(ctx context.Context, rootFS *os.Root, rel string, linfo fs.FileInfo, fdSem chan struct{}) (*os.File, func(), []string, error) {
	release, err := acquireFD(ctx, fdSem)
	if err != nil {
		return nil, nil, nil, err
	}
	f, err := rootFS.OpenFile(rel, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		release()
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil, nil, nil
		}
		return nil, nil, []string{fmt.Sprintf("%s: unreadable file (%v)", rel, err)}, nil
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		release()
		return nil, nil, []string{fmt.Sprintf("%s: unreadable file (%v)", rel, err)}, nil
	}
	if !os.SameFile(linfo, info) {
		_ = f.Close()
		release()
		return nil, nil, []string{rel + ": file replaced during scan"}, nil
	}
	if !info.Mode().IsRegular() {
		_ = f.Close()
		release()
		return nil, nil, nil, nil
	}
	return f, release, nil, nil
}

func scanRegularFile(ctx context.Context, rootFS *os.Root, rel string, matcher tokenMatcher, fdSem chan struct{}) ([]string, error) {
	linfo, lerr := rootFS.Lstat(rel)
	if lerr != nil {
		if errors.Is(lerr, os.ErrNotExist) {
			return nil, nil
		}
		return []string{fmt.Sprintf("%s: unreadable file (%v)", rel, lerr)}, nil
	}
	if linfo.Mode()&os.ModeSymlink != 0 {
		target, rerr := rootFS.Readlink(rel)
		if rerr != nil {
			return []string{fmt.Sprintf("%s: unreadable symlink (%v)", rel, rerr)}, nil
		}
		return scanPathLabel(rel, target, matcher, "symlink target"), nil
	}
	if !linfo.Mode().IsRegular() {
		return nil, nil
	}
	f, release, findings, err := openVerifiedRegularFile(ctx, rootFS, rel, linfo, fdSem)
	if err != nil || f == nil {
		return findings, err
	}
	defer release()
	defer func() { _ = f.Close() }()
	head := make([]byte, 8192)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return []string{fmt.Sprintf("%s: unreadable file (%v)", rel, err)}, nil
	}
	head = head[:n]
	if bytes.IndexByte(head, 0) >= 0 {
		return nil, nil
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return scanTextWith(rel, strings.ToValidUTF8(string(head), "\uFFFD"), matcher), nil
	}
	var buf bytes.Buffer
	if linfo.Size() > int64(n) && linfo.Size() <= maxTextBlobSize {
		buf.Grow(int(linfo.Size()))
	}
	buf.Write(head)
	if _, err := io.Copy(&buf, io.LimitReader(f, int64(maxTextBlobSize-n+1))); err != nil {
		return []string{fmt.Sprintf("%s: unreadable file (%v)", rel, err)}, nil
	}
	if buf.Len() > maxTextBlobSize {
		return []string{rel + ": file exceeds size limit"}, nil
	}
	return scanTextWith(rel, strings.ToValidUTF8(buf.String(), "\uFFFD"), matcher), nil
}

func walkNonGitFiles(ctx context.Context, root string) (rels, errsOut []string, err error) {
	walkErr := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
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
	if walkErr != nil {
		return nil, nil, walkErr
	}
	slices.Sort(rels)
	return rels, errsOut, nil
}

func scanWorktreeFiles(ctx context.Context, root string, rels []string, matcher tokenMatcher, fdSem chan struct{}) ([]string, error) {
	active := make([]string, 0, len(rels))
	for _, rel := range rels {
		if !isSkippedRel(rel) {
			active = append(active, rel)
		}
	}
	if len(active) == 0 {
		return nil, nil
	}
	rootFS, err := os.OpenRoot(root)
	if err != nil {
		return []string{fmt.Sprintf("%s: unreadable directory (%v)", root, err)}, nil
	}
	defer func() { _ = rootFS.Close() }()
	perFile, err := runner.RunParallel(ctx, scanConcurrency(), active, func(c context.Context, rel string) ([]string, error) {
		if cerr := c.Err(); cerr != nil {
			return nil, cerr
		}
		hits := scanPathLabel(rel, rel, matcher, "path")
		fileHits, ferr := scanRegularFile(c, rootFS, rel, matcher, fdSem)
		if ferr != nil {
			return nil, ferr
		}
		return append(hits, fileHits...), nil
	})
	if err != nil {
		return nil, err
	}
	var out []string
	for _, hits := range perFile {
		out = append(out, hits...)
	}
	return out, nil
}

func scanRoot(ctx context.Context, root string, matcher tokenMatcher, r runner.Runner, staged bool, home string, fdSem chan struct{}) ([]string, error) {
	if cerr := ctx.Err(); cerr != nil {
		return nil, cerr
	}
	var findings []string
	hasGit, gitErrMsg, cerr := detectGitWorktree(ctx, r, root)
	if cerr != nil {
		return nil, cerr
	}
	if gitErrMsg != "" {
		return dedupeSort(append(findings, gitErrMsg)), nil
	}
	if staged {
		if !hasGit {
			return dedupeSort(append(findings, report.DisplayPathInHome(root, home)+": --staged requires a Git repository")), nil
		}
		var stagedHits, idHits []string
		g, gctx := errgroup.WithContext(ctx)
		g.Go(func() error {
			var err error
			stagedHits, err = scanStagedFiles(gctx, r, root, matcher)
			return err
		})
		g.Go(func() error {
			var err error
			idHits, err = scanPendingGitIdentity(gctx, r, root, matcher, home)
			return err
		})
		if err := g.Wait(); err != nil {
			return nil, err
		}
		findings = append(findings, stagedHits...)
		findings = append(findings, idHits...)
		return dedupeSort(findings), nil
	}
	var rels, listErrs []string
	if hasGit {
		var err error
		rels, listErrs, err = listGitWorktreeFiles(ctx, r, root)
		if err != nil {
			return nil, err
		}
	} else {
		var err error
		rels, listErrs, err = walkNonGitFiles(ctx, root)
		if err != nil {
			return nil, err
		}
	}
	findings = append(findings, listErrs...)
	slices.Sort(rels)
	if !hasGit {
		fileHits, err := scanWorktreeFiles(ctx, root, rels, matcher, fdSem)
		if err != nil {
			return nil, err
		}
		return dedupeSort(append(findings, fileHits...)), nil
	}
	var fileHits, commitHits []string
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		var err error
		fileHits, err = scanWorktreeFiles(gctx, root, rels, matcher, fdSem)
		return err
	})
	g.Go(func() error {
		var err error
		commitHits, err = scanGitCommits(gctx, r, root, matcher)
		return err
	})
	if err := g.Wait(); err != nil {
		return nil, err
	}
	findings = append(findings, fileHits...)
	findings = append(findings, commitHits...)
	return dedupeSort(findings), nil
}

func listGitWorktreeFiles(ctx context.Context, r runner.Runner, root string) (rels, findings []string, err error) {
	listed, err := runGit(ctx, r, root, []string{"ls-files", "-coz", "--exclude-standard"}, nil, "")
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return nil, nil, cerr
		}
		return nil, []string{gitErr("ls-files", err.Error())}, nil
	}
	if listed.ReturnCode != 0 {
		return nil, []string{gitErr("ls-files", gitDetail(listed))}, nil
	}
	for item := range strings.SplitSeq(listed.Stdout, "\x00") {
		if item != "" {
			rels = append(rels, item)
		}
	}
	return rels, nil, nil
}

func dedupeSort(items []string) []string {
	if len(items) == 0 {
		return []string{}
	}
	slices.Sort(items)
	return slices.Compact(items)
}

// Run executes `dot privacy` and writes table or JSON output.
func Run(ctx context.Context, s *app.State, opts Options) error {
	if cerr := ctx.Err(); cerr != nil {
		return cerr
	}
	targets := opts.Paths
	if len(targets) == 0 {
		targets = []string{"."}
	}
	rawHome, err := s.ResolveHome()
	if err != nil {
		return err
	}
	home := fsx.EvalReal(rawHome)
	tokens, domains, err := loadWorkstationPolicy(home, true, s.ConfigArg, !s.ConfigExplicit, s.Getenv)
	if err != nil {
		return err
	}
	matcher := compileTokensWithDomains(tokens, domains)
	fdSem := make(chan struct{}, min(scanConcurrency()*2, 32))
	results, err := runner.RunParallel(ctx, scanConcurrency(), targets, func(c context.Context, raw string) (TargetResult, error) {
		resolved := fsx.EvalReal(fsx.ExpandPath(raw, home))
		info, statErr := os.Stat(resolved)
		if statErr != nil || !info.IsDir() {
			return TargetResult{ //nolint:nilerr // missing directory is recorded as a target finding
				Path:     resolved,
				Passed:   false,
				Findings: []string{report.DisplayPathInHome(resolved, home) + ": directory not found"},
			}, nil
		}
		findings, scanErr := scanRoot(c, resolved, matcher, s.Runner, opts.Staged, home, fdSem)
		if scanErr != nil {
			return TargetResult{}, scanErr
		}
		return TargetResult{Path: resolved, Passed: len(findings) == 0, Findings: findings}, nil
	})
	if err != nil {
		return err
	}
	shown, passed := filterPrivacyResults(results, opts.Quiet)
	if err := writePrivacyReport(s, home, shown, passed, opts.AsJSON); err != nil {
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

func writePrivacyReport(s *app.State, home string, shown []TargetResult, passed, asJSON bool) error {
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
		rows[i] = []string{report.DisplayPathInHome(e.Path, home), st, strconv.Itoa(len(e.Findings))}
	}
	if err := report.WriteTable(s.Stdout, []string{"TARGET", "STATUS", "FINDINGS"}, rows, report.TableOptions{
		RightCols: []int{2},
		ColorMode: s.EffectiveColorMode(),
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
	color := s.UseColor(s.Stdout)
	for _, e := range shown {
		if e.Passed {
			continue
		}
		if _, err := io.WriteString(s.Stdout, "\n"+report.Style(report.SanitizeText(report.DisplayPathInHome(e.Path, home)), "fail", color)+"\n"); err != nil {
			return err
		}
		for _, f := range e.Findings {
			if _, err := io.WriteString(s.Stdout, "  "+report.SanitizeText(f)+"\n"); err != nil {
				return err
			}
		}
	}
	return nil
}
