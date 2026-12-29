package repo

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"time"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
)

// PullOptions configures `dot pull`.
type PullOptions struct {
	Paths  []string
	DryRun bool
	AsJSON bool
	Quiet  bool
}

// PullResult records the outcome of fast-forward pulling one Git repository.
type PullResult struct {
	Path       string `json:"path"`
	Branch     string `json:"branch"`
	Commits    int    `json:"commits,omitempty"`
	Ahead      int    `json:"ahead,omitempty"`
	Dirty      bool   `json:"dirty,omitempty"`
	NoUpstream bool   `json:"no_upstream,omitempty"`
	Error      string `json:"error,omitempty"`
	Skipped    string `json:"skipped,omitempty"`
}

func applyPullStep(ctx context.Context, s *app.State, dir string, dryRun bool, res *PullResult) error {
	localDeadline := time.Now().Add(statusTimeoutFor(s))
	bi, err := readBranchStatus(ctx, s, dir, localDeadline)
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return cerr
		}
		res.Error = err.Error()
		return nil
	}
	res.Branch, res.Dirty = bi.branch, bi.dirty
	if bi.dirty {
		res.Skipped = "dirty worktree"
		return nil
	}
	if bi.upstream == "" {
		res.NoUpstream = true
		return nil
	}
	if !bi.hasAB {
		res.Skipped = "upstream gone"
		return nil
	}
	if bi.ahead > 0 && bi.behind > 0 {
		res.Ahead = bi.ahead
		res.Error = fmt.Sprintf("diverged from upstream (%d ahead, %d behind); merge or rebase it yourself", bi.ahead, bi.behind)
		return nil
	}
	if dryRun {
		res.Ahead = bi.ahead
		if bi.behind > 0 {
			res.Skipped = fmt.Sprintf("dry-run (would pull %d)", bi.behind)
		}
		return nil
	}
	if bi.behind > 0 {
		if _, err := runGit(ctx, s, dir, []string{"merge", "--ff-only", "@{u}"}, localDeadline); err != nil {
			if cerr := runner.CanceledErr(ctx, err); cerr != nil {
				return cerr
			}
			res.Error = err.Error()
			return nil
		}
	}
	res.Commits, res.Ahead = bi.behind, bi.ahead
	return nil
}

func pullOne(ctx context.Context, s *app.State, dir string, dryRun bool) (PullResult, error) {
	res := PullResult{Path: dir}
	if dryRun {
		if err := applyPullStep(ctx, s, dir, true, &res); err != nil {
			return PullResult{}, err
		}
		return res, nil
	}
	bi, err := readBranchStatus(ctx, s, dir, time.Now().Add(statusTimeoutFor(s)))
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return PullResult{}, cerr
		}
		res.Error = err.Error()
		return res, nil
	}
	res.Branch, res.Dirty = bi.branch, bi.dirty
	if bi.dirty {
		res.Skipped = "dirty worktree"
		return res, nil
	}
	if bi.upstream == "" {
		res.NoUpstream = true
		return res, nil
	}
	if err := fetchRepo(ctx, s, dir, time.Now().Add(fetchTimeoutFor(s))); err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return PullResult{}, cerr
		}
		res.Error = err.Error()
		return res, nil
	}
	if err := applyPullStep(ctx, s, dir, false, &res); err != nil {
		return PullResult{}, err
	}
	return res, nil
}

func pullActionable(r PullResult) bool {
	return r.Error != "" || r.Skipped != "" || r.NoUpstream || r.Commits > 0 || r.Ahead > 0
}

func pullStatusMessage(count int, dryRun bool) string {
	if dryRun {
		return fmt.Sprintf("Previewing %d repositories...", count)
	}
	return fmt.Sprintf("Pulling %d repositories...", count)
}

// RunPull fetches and fast-forwards configured or explicit repositories concurrently.
func RunPull(ctx context.Context, s *app.State, opts PullOptions) error {
	if err := s.RequireTools([][]string{{"git"}}); err != nil {
		return err
	}
	repos, err := FindGitRepositories(ctx, s, opts.Paths)
	if err != nil {
		return err
	}
	cleanup := func() {}
	if len(repos) > 0 && !opts.AsJSON {
		cleanup = report.StatusLineMode(s.Stderr, pullStatusMessage(len(repos), opts.DryRun), s.EffectiveColorMode())
	}
	results, err := runner.RunParallel(ctx, concurrency, repos, func(c context.Context, dir string) (PullResult, error) {
		return pullOne(c, s, dir, opts.DryRun)
	})
	cleanup()
	if err != nil {
		return err
	}
	failures := 0
	for _, r := range results {
		if r.Error != "" {
			failures++
		}
	}
	visible := results
	if visible == nil {
		visible = make([]PullResult, 0)
	}
	if opts.Quiet {
		visible = make([]PullResult, 0)
		for _, r := range results {
			if pullActionable(r) {
				visible = append(visible, r)
			}
		}
	}
	if opts.AsJSON {
		if err := report.WriteJSON(s.Stdout, struct {
			Passed       bool         `json:"passed"`
			Repositories []PullResult `json:"repositories"`
		}{
			Passed:       failures == 0,
			Repositories: visible,
		}); err != nil {
			return err
		}
		if failures > 0 {
			return &errs.SilentExitError{Code: 1}
		}
		return nil
	}
	if len(results) == 0 {
		_, err := io.WriteString(s.Stdout, "No git repositories found in configured pull directories.\n")
		return err
	}
	if opts.Quiet && len(visible) == 0 {
		_, err := fmt.Fprintf(s.Stdout, "All %d repositories are up to date.\n", len(results))
		return err
	}
	if err := renderPullTable(s, visible); err != nil {
		return err
	}
	if failures > 0 {
		return fmt.Errorf("failed to pull %d repositories", failures)
	}
	return nil
}

func pullCellStyle(rows [][]string, r, c int, cell string) string {
	switch c {
	case 0:
		return "bold"
	case 1:
		if cell == "-" {
			return "dim"
		}
		return "accent"
	case 2:
		switch cell {
		case "ok":
			return "pass"
		case "skipped":
			return "warn"
		case "error":
			return "fail"
		default:
			return ""
		}
	case 3:
		if cell == "0" {
			return "dim"
		}
		return "pass"
	case 4:
		if cell == "0" {
			return "dim"
		}
		return "accent"
	default:
		if rows[r][2] == "error" {
			return "fail"
		}
		return "dim"
	}
}

func renderPullTable(s *app.State, results []PullResult) error {
	rows := make([][]string, 0, len(results))
	hasDetail := false
	for _, item := range results {
		repoLabel := filepath.Base(filepath.Dir(item.Path)) + "/" + filepath.Base(item.Path)
		branch := item.Branch
		if branch == "" {
			branch = "-"
		}
		status, detail := "ok", ""
		switch {
		case item.Error != "":
			status, detail = "error", item.Error
		case item.Skipped != "" || item.NoUpstream:
			status = "skipped"
			detail = item.Skipped
			if detail == "" {
				detail = "no upstream"
			}
		}
		if detail != "" {
			hasDetail = true
		}
		rows = append(rows, []string{repoLabel, branch, status, strconv.Itoa(item.Commits), strconv.Itoa(item.Ahead), detail})
	}
	headers := []string{"REPO", "BRANCH", "RESULT", "PULLED", "AHEAD"}
	if hasDetail {
		headers = append(headers, "DETAIL")
	} else {
		for i := range rows {
			rows[i] = rows[i][:5]
		}
	}
	return report.WriteTable(s.Stdout, headers, rows, report.TableOptions{
		RightCols: []int{3, 4},
		ColorMode: s.EffectiveColorMode(),
		CellStyle: func(r, c int, cell string) string {
			return pullCellStyle(rows, r, c, cell)
		},
	})
}
