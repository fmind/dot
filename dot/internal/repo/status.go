package repo

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/state"
)

var gitOps = []struct {
	marker string
	label  string
}{
	{"rebase-merge", "rebase"},
	{"rebase-apply", "rebase"},
	{"MERGE_HEAD", "merge"},
	{"CHERRY_PICK_HEAD", "cherry-pick"},
	{"REVERT_HEAD", "revert"},
}

// StatusOptions configures `dot status`.
type StatusOptions struct {
	Paths          []string
	AsJSON         bool
	Quiet          bool
	NeedsAttention bool
	Fetch          bool
}

// StatusRecord captures branch, upstream, cleanliness, and in-progress git operation for one repository.
type StatusRecord struct {
	Name           string `json:"name"`
	Parent         string `json:"parent"`
	Branch         string `json:"branch"`
	Dirty          bool   `json:"dirty"`
	Error          string `json:"error,omitempty"`
	Path           string `json:"path"`
	Upstream       string `json:"upstream"`
	Ahead          int    `json:"ahead"`
	Behind         int    `json:"behind"`
	Operation      string `json:"operation"`
	NeedsAttention bool   `json:"needs_attention"`
}

func (r StatusRecord) computeNeedsAttention() bool {
	return r.Error != "" || r.Dirty || r.Upstream == "" || r.Ahead > 0 || r.Behind > 0 || r.Operation != ""
}

func resolveGitDir(ctx context.Context, s *state.State, dir string, deadline time.Time) (string, error) {
	dotGit := filepath.Join(dir, ".git")
	if info, err := os.Stat(dotGit); err == nil {
		if info.IsDir() {
			return dotGit, nil
		}
		if info.Mode().IsRegular() {
			// #nosec G304 -- reading .git pointer file inside discovered repo.
			if raw, err := os.ReadFile(dotGit); err == nil {
				first, _, _ := strings.Cut(string(raw), "\n")
				if after, ok := strings.CutPrefix(strings.TrimSpace(first), "gitdir:"); ok {
					cand := strings.TrimSpace(after)
					if cand != "" {
						if filepath.IsAbs(cand) {
							return cand, nil
						}
						return fsx.EvalReal(filepath.Join(dir, cand)), nil
					}
				}
			}
		}
	}
	out, err := runGit(ctx, s, dir, []string{"rev-parse", "--absolute-git-dir"}, deadline)
	if err != nil {
		return "", err
	}
	gd := strings.TrimSpace(out)
	if gd == "" {
		return "", errs.New(errs.CodeRuntime, "Git returned an empty metadata directory")
	}
	return gd, nil
}

func inspectOne(ctx context.Context, s *state.State, dir string, fetch bool) (StatusRecord, error) {
	rec := StatusRecord{
		Name:   filepath.Base(dir),
		Parent: filepath.Base(filepath.Dir(dir)),
		Path:   dir,
	}
	if fetch {
		if err := fetchRepo(ctx, s, dir, time.Now().Add(pullTimeout)); err != nil {
			if errors.Is(err, context.Canceled) || ctx.Err() != nil {
				return StatusRecord{}, context.Canceled
			}
			rec.Error = err.Error()
			rec.NeedsAttention = true
			return rec, nil
		}
	}
	localDeadline := time.Now().Add(statusTimeout)
	bi, err := readBranchStatus(ctx, s, dir, localDeadline)
	if err != nil {
		if errors.Is(err, context.Canceled) || ctx.Err() != nil {
			return StatusRecord{}, context.Canceled
		}
		rec.Error = err.Error()
		rec.NeedsAttention = true
		return rec, nil
	}
	gd, err := resolveGitDir(ctx, s, dir, localDeadline)
	if err != nil {
		if errors.Is(err, context.Canceled) || ctx.Err() != nil {
			return StatusRecord{}, context.Canceled
		}
		rec.Error = err.Error()
		rec.NeedsAttention = true
		return rec, nil
	}
	op := ""
	for _, item := range gitOps {
		if _, err := os.Stat(filepath.Join(gd, item.marker)); err == nil {
			op = item.label
			break
		}
	}
	if op == "" && bi.upstream != "" && !bi.hasAB {
		op = "upstream gone"
	}
	rec.Branch = bi.branch
	rec.Dirty = bi.dirty
	rec.Upstream = bi.upstream
	rec.Ahead = bi.ahead
	rec.Behind = bi.behind
	rec.Operation = op
	rec.NeedsAttention = rec.computeNeedsAttention()
	return rec, nil
}

// RunStatus inspects and renders repository status across configured or explicit repositories.
func RunStatus(ctx context.Context, s *state.State, opts StatusOptions) error {
	if err := s.RequireTools([][]string{{"git"}}); err != nil {
		return err
	}
	cleanup := func() {}
	if opts.Fetch && !opts.AsJSON {
		cleanup = report.StatusLine(s.Stderr, "Fetching repositories...", s.NoColor)
	}
	repos, err := FindGitRepositories(ctx, s, opts.Paths)
	if err != nil {
		cleanup()
		return err
	}
	results, err := runner.RunParallel(ctx, concurrency, repos, func(c context.Context, dir string) (StatusRecord, error) {
		return inspectOne(c, s, dir, opts.Fetch)
	})
	cleanup()
	if err != nil {
		return err
	}
	failed, attn := false, false
	for _, r := range results {
		if r.Error != "" {
			failed = true
		}
		if r.NeedsAttention {
			attn = true
		}
	}
	onlyAttn := opts.NeedsAttention || opts.Quiet
	visible := results
	if onlyAttn {
		visible = make([]StatusRecord, 0)
		for _, r := range results {
			if r.NeedsAttention {
				visible = append(visible, r)
			}
		}
	}
	remoteState := "cached"
	if opts.Fetch {
		remoteState = "fetched"
	}
	if opts.AsJSON {
		if err := report.WriteJSON(s.Stdout, struct {
			Schema         string         `json:"schema"`
			Repositories   []StatusRecord `json:"repositories"`
			Complete       bool           `json:"complete"`
			NeedsAttention bool           `json:"needs_attention"`
			RemoteState    string         `json:"remote_state"`
		}{
			Schema:         StatusSchema,
			Repositories:   visible,
			Complete:       !failed,
			NeedsAttention: attn,
			RemoteState:    remoteState,
		}); err != nil {
			return err
		}
	} else if len(results) == 0 {
		_, _ = io.WriteString(s.Stdout, "No repositories found in configured pull directories.\n")
	} else if onlyAttn && len(visible) == 0 {
		_, _ = fmt.Fprintf(s.Stdout, "All %d repositories are clean and in sync.\n", len(results))
	} else if err := renderStatusTable(s, visible); err != nil {
		return err
	}
	if failed {
		return errs.New(errs.CodeRuntime, "repository inspection is incomplete")
	}
	return nil
}

func statusRow(item StatusRecord) (row []string, hasNote bool) {
	branch := item.Branch
	if branch == "" {
		branch = "-"
	}
	stateLbl := "clean"
	if item.Error != "" {
		stateLbl = "error"
	} else if item.Dirty {
		stateLbl = "dirty"
	}
	ahead, behind := strconv.Itoa(item.Ahead), strconv.Itoa(item.Behind)
	if item.Error != "" || item.Upstream == "" || item.Operation == "upstream gone" {
		ahead, behind = "-", "-"
	}
	var notes []string
	if item.Error != "" {
		notes = []string{item.Error}
	} else {
		if item.Upstream == "" {
			notes = append(notes, "no upstream")
		}
		if item.Operation != "" {
			notes = append(notes, item.Operation)
		}
	}
	noteStr := strings.Join(notes, "; ")
	return []string{item.Parent + "/" + item.Name, branch, stateLbl, ahead, behind, noteStr}, noteStr != ""
}

func statusCellStyle(rows [][]string, r, c int, cell string) string {
	switch c {
	case 0:
		return "bold"
	case 1:
		if cell == "-" {
			return "dim"
		}
		return "accent"
	case 2:
		return map[string]string{"clean": "pass", "dirty": "warn", "error": "fail"}[cell]
	case 3:
		if cell == "0" || cell == "-" {
			return "dim"
		}
		return "accent"
	case 4:
		if cell == "0" || cell == "-" {
			return "dim"
		}
		return "warn"
	default:
		if rows[r][2] == "error" {
			return "fail"
		}
		return "warn"
	}
}

func renderStatusTable(s *state.State, visible []StatusRecord) error {
	rows := make([][]string, 0, len(visible))
	hasNotes := false
	for _, item := range visible {
		row, noted := statusRow(item)
		if noted {
			hasNotes = true
		}
		rows = append(rows, row)
	}
	headers := []string{"REPO", "BRANCH", "STATE", "AHEAD", "BEHIND"}
	if hasNotes {
		headers = append(headers, "NOTES")
	} else {
		for i := range rows {
			rows[i] = rows[i][:5]
		}
	}
	return report.WriteTable(s.Stdout, headers, rows, report.TableOptions{
		RightCols: []int{3, 4},
		NoColor:   s.NoColor,
		Clip:      true,
		CellStyle: func(r, c int, cell string) string {
			return statusCellStyle(rows, r, c, cell)
		},
	})
}
