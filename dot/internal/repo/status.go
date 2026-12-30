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

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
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
	Paths  []string
	AsJSON bool
	Quiet  bool
	Fetch  bool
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
	Stashes        int    `json:"stashes,omitzero"`
	Operation      string `json:"operation"`
	UpstreamGone   bool   `json:"upstream_gone,omitempty"`
	NeedsAttention bool   `json:"needs_attention"`
}

func (r StatusRecord) computeNeedsAttention() bool {
	return r.Error != "" || r.Dirty || r.Upstream == "" || r.UpstreamGone || r.Ahead > 0 || r.Behind > 0 || r.Stashes > 0 || r.Operation != ""
}

func readGitDirPointer(dir, dotGit string) string {
	info, err := os.Stat(dotGit)
	if err != nil {
		return ""
	}
	if info.IsDir() {
		return dotGit
	}
	if !info.Mode().IsRegular() {
		return ""
	}
	rootFS, err := os.OpenRoot(dir)
	if err != nil {
		return ""
	}
	defer func() { _ = rootFS.Close() }()
	raw, err := fsx.ReadRootFileBounded(rootFS, ".git", 8192)
	if err != nil {
		return ""
	}
	first, _, _ := strings.Cut(string(raw), "\n")
	after, ok := strings.CutPrefix(strings.TrimSpace(first), "gitdir:")
	if !ok {
		return ""
	}
	cand := strings.TrimSpace(after)
	if cand == "" {
		return ""
	}
	if !filepath.IsAbs(cand) {
		cand = fsx.EvalReal(filepath.Join(dir, cand))
	}
	if targetInfo, terr := os.Stat(cand); terr != nil || !targetInfo.IsDir() {
		return ""
	}
	return cand
}

func resolveGitDir(ctx context.Context, s *app.State, dir string, deadline time.Time) (string, error) {
	if gd := readGitDirPointer(dir, filepath.Join(dir, ".git")); gd != "" {
		return gd, nil
	}
	out, err := runGit(ctx, s, dir, []string{"rev-parse", "--absolute-git-dir"}, deadline)
	if err != nil {
		return "", err
	}
	gd := strings.TrimSpace(out)
	if gd == "" {
		return "", errors.New("git returned an empty metadata directory")
	}
	return gd, nil
}

func inspectOne(ctx context.Context, s *app.State, dir string, fetch bool) (StatusRecord, error) {
	rec := StatusRecord{
		Name:   filepath.Base(dir),
		Parent: filepath.Base(filepath.Dir(dir)),
		Path:   dir,
	}
	if fetch {
		if err := fetchRepo(ctx, s, dir, time.Now().Add(fetchTimeoutFor(s))); err != nil {
			if cerr := runner.CanceledErr(ctx, err); cerr != nil {
				return StatusRecord{}, cerr
			}
			rec.Error = err.Error()
			rec.NeedsAttention = true
			return rec, nil
		}
	}
	localDeadline := time.Now().Add(statusTimeoutFor(s))
	bi, err := readBranchStatus(ctx, s, dir, localDeadline)
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return StatusRecord{}, cerr
		}
		rec.Error = err.Error()
		rec.NeedsAttention = true
		return rec, nil
	}
	gd, err := resolveGitDir(ctx, s, dir, localDeadline)
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return StatusRecord{}, cerr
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
	upstreamGone := bi.upstream != "" && !bi.hasAB
	rec.Branch = bi.branch
	rec.Dirty = bi.dirty
	rec.Upstream = bi.upstream
	rec.Ahead = bi.ahead
	rec.Behind = bi.behind
	rec.Stashes = bi.stashes
	rec.Operation = op
	rec.UpstreamGone = upstreamGone
	rec.NeedsAttention = rec.computeNeedsAttention()
	return rec, nil
}

func writeStatusOutput(s *app.State, total int, visible []StatusRecord, failed, attn, onlyAttn bool, opts StatusOptions) error {
	remoteState := "cached"
	if opts.Fetch {
		remoteState = "fetched"
	}
	if opts.AsJSON {
		return report.WriteJSON(s.Stdout, struct {
			Repositories   []StatusRecord `json:"repositories"`
			Complete       bool           `json:"complete"`
			NeedsAttention bool           `json:"needs_attention"`
			RemoteState    string         `json:"remote_state"`
		}{
			Repositories:   visible,
			Complete:       !failed,
			NeedsAttention: attn,
			RemoteState:    remoteState,
		})
	}
	if total == 0 {
		_, err := io.WriteString(s.Stdout, "No repositories found in configured pull directories.\n")
		return err
	}
	if onlyAttn && len(visible) == 0 {
		return nil
	}
	return renderStatusTable(s, visible)
}

// RunStatus inspects and renders repository status across configured or explicit repositories.
func RunStatus(ctx context.Context, s *app.State, opts StatusOptions) error {
	if err := s.RequireTools([][]string{{"git"}}); err != nil {
		return err
	}
	cleanup := func() {}
	if opts.Fetch && !opts.AsJSON {
		cleanup = report.StatusLineMode(s.Stderr, "Fetching repositories...", s.EffectiveColorMode())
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
		failed = failed || r.Error != ""
		attn = attn || r.NeedsAttention
	}
	onlyAttn := opts.Quiet
	visible := results
	if onlyAttn {
		visible = make([]StatusRecord, 0)
		for _, r := range results {
			if r.NeedsAttention {
				visible = append(visible, r)
			}
		}
	}
	if err := writeStatusOutput(s, len(results), visible, failed, attn, onlyAttn, opts); err != nil {
		return err
	}
	if failed {
		if opts.AsJSON {
			return &errs.SilentExitError{Code: 1}
		}
		return errors.New("repository inspection is incomplete")
	}
	return nil
}

func statusNotes(item StatusRecord) string {
	if item.Error != "" {
		return item.Error
	}
	var notes []string
	if item.Upstream == "" {
		notes = append(notes, "no upstream")
	} else if item.UpstreamGone {
		notes = append(notes, "upstream gone")
	}
	if item.Stashes == 1 {
		notes = append(notes, "1 stash")
	} else if item.Stashes > 1 {
		notes = append(notes, fmt.Sprintf("%d stashes", item.Stashes))
	}
	if item.Operation != "" {
		notes = append(notes, item.Operation)
	}
	return strings.Join(notes, "; ")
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
	if item.Error != "" || item.Upstream == "" || item.UpstreamGone {
		ahead, behind = "-", "-"
	}
	noteStr := statusNotes(item)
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
		switch cell {
		case "clean":
			return "pass"
		case "dirty":
			return "warn"
		case "error":
			return "fail"
		default:
			return ""
		}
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

func renderStatusTable(s *app.State, visible []StatusRecord) error {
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
		ColorMode: s.EffectiveColorMode(),
		CellStyle: func(r, c int, cell string) string {
			return statusCellStyle(rows, r, c, cell)
		},
	})
}
