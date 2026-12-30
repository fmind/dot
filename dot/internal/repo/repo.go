// Package repo discovers configured Git repositories and implements status and fast-forward pull.
package repo

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/runner"
)

const (
	pullTimeout   = 120 * time.Second
	statusTimeout = 30 * time.Second
	concurrency   = 16
)

var (
	statusBranchArgs = []string{"--no-optional-locks", "status", "--porcelain=v2", "--branch", "--show-stash"}
	gitEnv           = map[string]string{
		"GIT_TERMINAL_PROMPT": "0",
		"GIT_ASKPASS":         "",
		"SSH_ASKPASS_REQUIRE": "never",
	}
)

func fetchTimeoutFor(s *app.State) time.Duration {
	return s.TimeoutOr(pullTimeout)
}

func statusTimeoutFor(s *app.State) time.Duration {
	return s.TimeoutOr(statusTimeout)
}

func gitFailure(args []string, res runner.CommandResult) string {
	sub := "command"
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			sub = a
			break
		}
	}
	first := ""
	for line := range strings.SplitSeq(res.Stderr, "\n") {
		s := strings.TrimSpace(line)
		if strings.HasPrefix(s, "error:") || strings.HasPrefix(s, "fatal:") || strings.HasPrefix(s, "!") {
			first = s
			break
		}
	}
	src := first
	if src == "" {
		src = res.Stderr
	}
	if src == "" {
		src = res.Stdout
	}
	cause := runner.DiagnosticLine(src, 160)
	msg := fmt.Sprintf("git %s failed (%d)", sub, res.ReturnCode)
	if cause != "" {
		return msg + ": " + cause
	}
	return msg
}

func runGit(ctx context.Context, s *app.State, dir string, args []string, deadline time.Time) (string, error) {
	rem := time.Until(deadline)
	if rem <= 0 {
		return "", &errs.TimeoutError{Command: "git", Err: context.DeadlineExceeded}
	}
	res, err := runner.RunGit(ctx, s.Runner, "", runner.RunOptions{
		Dir:     dir,
		Env:     gitEnv,
		Timeout: rem,
		Check:   false,
	}, args...)
	if err != nil {
		return "", err
	}
	if res.ReturnCode != 0 {
		return "", errors.New(gitFailure(args, res))
	}
	return res.Stdout, nil
}

func fetchRepo(ctx context.Context, s *app.State, dir string, deadline time.Time) error {
	if _, err := runGit(ctx, s, dir, []string{"fetch", "--prune"}, deadline); err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return cerr
		}
		return fmt.Errorf("failed to fetch repository: %w", err)
	}
	return nil
}

// GitRoot resolves the top-level Git work tree root for cwd.
func GitRoot(ctx context.Context, s *app.State, cwd string) (string, error) {
	if err := s.RequireTools([][]string{{"git"}}); err != nil {
		return "", err
	}
	loc := cwd
	if loc == "" {
		loc = "current directory"
	}
	res, err := runner.RunGit(ctx, s.Runner, "", runner.RunOptions{
		Dir:     cwd,
		Timeout: statusTimeoutFor(s),
		Check:   false,
	}, "rev-parse", "--show-toplevel")
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return "", cerr
		}
		return "", fmt.Errorf("failed to inspect %s with git: %w", loc, err)
	}
	if res.ReturnCode != 0 {
		return "", &errs.NotGitWorkTreeError{Path: loc}
	}
	out := strings.TrimSpace(res.Stdout)
	if out == "" {
		return "", errors.New("git returned an empty repository root")
	}
	return out, nil
}

func sortRepos(paths []string) []string {
	unique := make([]string, 0, len(paths))
	seen := make(map[string]struct{}, len(paths))
	for _, p := range paths {
		if _, ok := seen[p]; !ok {
			seen[p] = struct{}{}
			unique = append(unique, p)
		}
	}
	slices.SortFunc(unique, func(a, b string) int {
		pa, pb := strings.ToLower(filepath.Base(filepath.Dir(a))), strings.ToLower(filepath.Base(filepath.Dir(b)))
		if c := strings.Compare(pa, pb); c != 0 {
			return c
		}
		na, nb := strings.ToLower(filepath.Base(a)), strings.ToLower(filepath.Base(b))
		if c := strings.Compare(na, nb); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	})
	return unique
}

// FindGitRepositories resolves explicit paths or direct Git children of configured pull.directories.
func FindGitRepositories(ctx context.Context, s *app.State, paths []string) ([]string, error) {
	home, err := s.ResolveHome()
	if err != nil {
		return nil, err
	}
	if s.ConfigExplicit {
		if _, err := s.Config(); err != nil {
			return nil, err
		}
	}
	if len(paths) > 0 {
		resolved, err := runner.RunParallel(ctx, concurrency, paths, func(c context.Context, p string) (string, error) {
			root, err := GitRoot(c, s, fsx.ExpandPath(p, home))
			if err != nil {
				return "", err
			}
			return fsx.EvalReal(root), nil
		})
		if err != nil {
			return nil, err
		}
		return sortRepos(resolved), nil
	}
	cfg, err := s.Config()
	if err != nil {
		return nil, err
	}
	var found []string
	for _, configured := range cfg.Pull.Directories {
		expanded := fsx.ExpandPath(configured, home)
		var roots []string
		if strings.ContainsAny(expanded, "*?[") {
			matches, gerr := filepath.Glob(expanded)
			if gerr != nil {
				return nil, fmt.Errorf("invalid pull directory pattern %q: %w", configured, gerr)
			}
			for _, m := range matches {
				roots = append(roots, fsx.EvalReal(m))
			}
		} else {
			roots = []string{fsx.EvalReal(expanded)}
		}
		for _, root := range roots {
			repos, err := discoverWorkspaceRepos(root)
			if err != nil {
				return nil, err
			}
			found = append(found, repos...)
		}
	}
	return sortRepos(found), nil
}

func discoverWorkspaceRepos(root string) ([]string, error) {
	if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
		return []string{root}, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("failed to inspect repository %s: %w", root, err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to inspect repository workspace %s: %w", root, err)
	}
	var found []string
	for _, e := range entries {
		cand := filepath.Join(root, e.Name())
		ok, err := isGitChildDir(cand)
		if err != nil {
			return nil, err
		}
		if ok {
			found = append(found, cand)
		}
	}
	return found, nil
}

func isGitChildDir(cand string) (bool, error) {
	info, err := os.Stat(cand)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("failed to inspect repository %s: %w", cand, err)
	}
	if !info.IsDir() {
		return false, nil
	}
	if _, err := os.Stat(filepath.Join(cand, ".git")); err == nil {
		return true, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, fmt.Errorf("failed to inspect repository %s: %w", cand, err)
	}
	return false, nil
}

type branchInfo struct {
	branch   string
	dirty    bool
	upstream string
	hasAB    bool
	ahead    int
	behind   int
	stashes  int
}

func parseBranchHeader(info *branchInfo, line string, oid *string, counts *[]string) error {
	k, v, _ := strings.Cut(line[2:], " ")
	switch k {
	case "branch.oid":
		*oid = strings.TrimSpace(v)
	case "branch.head":
		info.branch = strings.TrimSpace(v)
	case "branch.upstream":
		info.upstream = strings.TrimSpace(v)
	case "branch.ab":
		*counts = strings.Fields(v)
	case "stash":
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || n < 0 {
			return errors.New("failed to parse stash count")
		}
		info.stashes = n
	}
	return nil
}

func readBranchStatus(ctx context.Context, s *app.State, dir string, deadline time.Time) (branchInfo, error) {
	out, err := runGit(ctx, s, dir, statusBranchArgs, deadline)
	if err != nil {
		return branchInfo{}, err
	}
	var info branchInfo
	var oid string
	var counts []string
	for line := range strings.SplitSeq(out, "\n") {
		if !strings.HasPrefix(line, "# ") {
			if strings.TrimSpace(line) != "" {
				info.dirty = true
			}
			continue
		}
		if err := parseBranchHeader(&info, line, &oid, &counts); err != nil {
			return info, err
		}
	}
	if info.branch == "" {
		return info, errors.New("failed to parse branch status")
	}
	if info.branch == "(detached)" {
		if oid != "" && oid != "(initial)" && len(oid) >= 7 {
			info.branch = oid[:7]
		} else {
			sha, err := runGit(ctx, s, dir, []string{"rev-parse", "--short", "HEAD"}, deadline)
			if err != nil {
				return info, err
			}
			info.branch = strings.TrimSpace(sha)
		}
	}
	if counts == nil {
		return info, nil
	}
	if len(counts) != 2 || !strings.HasPrefix(counts[0], "+") || !strings.HasPrefix(counts[1], "-") {
		return info, errors.New("failed to parse upstream counts")
	}
	a, err1 := strconv.Atoi(counts[0][1:])
	b, err2 := strconv.Atoi(counts[1][1:])
	if err1 != nil || err2 != nil || a < 0 || b < 0 {
		return info, errors.New("failed to parse upstream count")
	}
	info.hasAB, info.ahead, info.behind = true, a, b
	return info, nil
}
