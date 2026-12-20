package repo

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/state"
)

// JSON schema identifiers for `dot pull --json` and `dot status --json`.
const (
	PullSchema   = "dot.pull/v1"
	StatusSchema = "dot.status/v1"
)

const (
	pullTimeout   = 120 * time.Second
	statusTimeout = 30 * time.Second
	concurrency   = 16
)

var (
	statusBranchArgs = []string{"--no-optional-locks", "status", "--porcelain=v2", "--branch"}
	gitEnv           = map[string]string{
		"GIT_TERMINAL_PROMPT": "0",
		"GIT_ASKPASS":         "",
		"SSH_ASKPASS_REQUIRE": "never",
	}
	gitOps = []struct {
		marker string
		label  string
	}{
		{"rebase-merge", "rebase"},
		{"rebase-apply", "rebase"},
		{"MERGE_HEAD", "merge"},
		{"CHERRY_PICK_HEAD", "cherry-pick"},
		{"REVERT_HEAD", "revert"},
	}
)

// PullOptions configures `dot pull`.
type PullOptions struct {
	Paths  []string
	AsJSON bool
	Quiet  bool
}

// StatusOptions configures `dot status`.
type StatusOptions struct {
	Paths          []string
	AsJSON         bool
	Quiet          bool
	NeedsAttention bool
	Fetch          bool
}

// PullResult records the outcome of fast-forward pulling one Git repository.
type PullResult struct {
	Path       string `json:"path"`
	Branch     string `json:"branch"`
	Commits    int    `json:"commits"`
	Ahead      int    `json:"ahead"`
	Dirty      bool   `json:"dirty"`
	NoUpstream bool   `json:"no_upstream"`
	Error      string `json:"error"`
	Skipped    string `json:"skipped"`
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

func runGit(ctx context.Context, s *state.State, dir string, args []string, deadline time.Time) (string, error) {
	rem := time.Until(deadline)
	if rem <= 0 {
		return "", errs.New(errs.CodeTimeout, "repository operation timed out")
	}
	res, err := s.Runner.Run(ctx, append([]string{"git"}, args...), runner.RunOptions{
		Dir:     dir,
		Env:     gitEnv,
		Timeout: rem,
		Check:   false,
	})
	if err != nil {
		return "", err
	}
	if res.ReturnCode != 0 {
		return "", errs.New(errs.CodeRuntime, gitFailure(args, res))
	}
	return res.Stdout, nil
}

func fetchRepo(ctx context.Context, s *state.State, dir string, deadline time.Time) error {
	if _, err := runGit(ctx, s, dir, []string{"fetch", "--prune"}, deadline); err != nil {
		return errs.Wrap(errs.CodeRuntime, "failed to fetch repository: "+err.Error(), err)
	}
	return nil
}

// GitRoot resolves the top-level Git work tree root for cwd.
func GitRoot(ctx context.Context, s *state.State, cwd string) (string, error) {
	if err := s.RequireTools([][]string{{"git"}}); err != nil {
		return "", err
	}
	loc := cwd
	if loc == "" {
		loc = "current directory"
	}
	res, err := s.Runner.Run(ctx, []string{"git", "rev-parse", "--show-toplevel"}, runner.RunOptions{
		Dir:     cwd,
		Timeout: statusTimeout,
		Check:   false,
	})
	if err != nil {
		return "", errs.Wrap(errs.CodeRuntime, fmt.Sprintf("failed to inspect %s with git: %v", loc, err), err)
	}
	if res.ReturnCode != 0 {
		return "", &errs.NotGitWorkTreeError{Path: loc}
	}
	out := strings.TrimSpace(res.Stdout)
	if out == "" {
		return "", errs.New(errs.CodeRuntime, "git returned an empty repository root")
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

func evalReal(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	if r, err := filepath.EvalSymlinks(abs); err == nil {
		return r
	}
	return abs
}

// FindGitRepositories resolves explicit paths or direct Git children of configured pull.directories.
func FindGitRepositories(ctx context.Context, s *state.State, paths []string) ([]string, error) {
	if len(paths) > 0 {
		resolved, err := runner.RunParallel(ctx, concurrency, paths, func(c context.Context, p string) (string, error) {
			root, err := GitRoot(c, s, config.ExpandPath(p, s.HomeDir()))
			if err != nil {
				return "", err
			}
			return evalReal(root), nil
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
		root := evalReal(config.ExpandPath(configured, s.HomeDir()))
		if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
			found = append(found, root)
			continue
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, errs.New(errs.CodeRuntime, fmt.Sprintf("failed to inspect repository workspace %s: %v", root, err))
		}
		for _, e := range entries {
			cand := filepath.Join(root, e.Name())
			info, err := os.Lstat(cand)
			if err != nil {
				if os.IsNotExist(err) {
					continue
				}
				return nil, errs.New(errs.CodeRuntime, fmt.Sprintf("failed to inspect repository %s: %v", cand, err))
			}
			if !info.IsDir() {
				continue
			}
			if _, err := os.Stat(filepath.Join(cand, ".git")); err == nil {
				found = append(found, cand)
			}
		}
	}
	return sortRepos(found), nil
}

type branchInfo struct {
	branch   string
	dirty    bool
	upstream string
	hasAB    bool
	ahead    int
	behind   int
}

func readBranchStatus(ctx context.Context, s *state.State, dir string, deadline time.Time) (branchInfo, error) {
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
		k, v, _ := strings.Cut(line[2:], " ")
		switch k {
		case "branch.oid":
			oid = strings.TrimSpace(v)
		case "branch.head":
			info.branch = strings.TrimSpace(v)
		case "branch.upstream":
			info.upstream = strings.TrimSpace(v)
		case "branch.ab":
			counts = strings.Fields(v)
		}
	}
	if info.branch == "" {
		return info, errs.New(errs.CodeRuntime, "failed to parse branch status")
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
		return info, errs.New(errs.CodeRuntime, "failed to parse upstream counts")
	}
	a, err1 := strconv.Atoi(counts[0][1:])
	b, err2 := strconv.Atoi(counts[1][1:])
	if err1 != nil || err2 != nil {
		return info, errs.New(errs.CodeRuntime, "failed to parse upstream count")
	}
	info.hasAB, info.ahead, info.behind = true, a, b
	return info, nil
}

func pullOne(ctx context.Context, s *state.State, dir string) PullResult {
	res := PullResult{Path: dir}
	bi, err := readBranchStatus(ctx, s, dir, time.Now().Add(statusTimeout))
	if err != nil {
		res.Error = err.Error()
		return res
	}
	res.Branch, res.Dirty = bi.branch, bi.dirty
	if bi.dirty {
		res.Skipped = "dirty worktree"
		return res
	}
	if bi.upstream == "" {
		res.NoUpstream = true
		return res
	}
	if err := fetchRepo(ctx, s, dir, time.Now().Add(pullTimeout)); err != nil {
		res.Error = err.Error()
		return res
	}
	localDeadline := time.Now().Add(statusTimeout)
	bi, err = readBranchStatus(ctx, s, dir, localDeadline)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	res.Branch, res.Dirty = bi.branch, bi.dirty
	if bi.dirty {
		res.Skipped = "dirty worktree"
		return res
	}
	if bi.upstream == "" || !bi.hasAB {
		res.NoUpstream = true
		return res
	}
	if bi.ahead > 0 && bi.behind > 0 {
		res.Ahead = bi.ahead
		res.Error = fmt.Sprintf("diverged from upstream (%d ahead, %d behind); merge or rebase it yourself", bi.ahead, bi.behind)
		return res
	}
	if bi.behind > 0 {
		if _, err := runGit(ctx, s, dir, []string{"merge", "--ff-only", "@{u}"}, localDeadline); err != nil {
			res.Error = err.Error()
			return res
		}
	}
	res.Commits, res.Ahead = bi.behind, bi.ahead
	return res
}

func pullActionable(r PullResult) bool {
	return r.Error != "" || r.Skipped != "" || r.NoUpstream || r.Commits > 0 || r.Ahead > 0
}

// RunPull fetches and fast-forwards configured or explicit repositories concurrently.
func RunPull(ctx context.Context, s *state.State, opts PullOptions) error {
	if err := s.RequireTools([][]string{{"git"}}); err != nil {
		return err
	}
	repos, err := FindGitRepositories(ctx, s, opts.Paths)
	if err != nil {
		return err
	}
	cleanup := func() {}
	if !opts.AsJSON && len(repos) > 0 {
		cleanup = report.StatusLine(s.Stderr, fmt.Sprintf("Pulling %d repositories...", len(repos)), s.NoColor)
	}
	results, err := runner.RunParallel(ctx, concurrency, repos, func(c context.Context, dir string) (PullResult, error) {
		return pullOne(c, s, dir), nil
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
			Schema       string       `json:"schema"`
			Complete     bool         `json:"complete"`
			Repositories []PullResult `json:"repositories"`
		}{
			Schema:       PullSchema,
			Complete:     failures == 0,
			Repositories: visible,
		}); err != nil {
			return err
		}
		if failures > 0 {
			return errs.New(errs.CodeRuntime, "pull completed with repository errors")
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
		return errs.New(errs.CodeRuntime, fmt.Sprintf("failed to pull %d repositories", failures))
	}
	return nil
}

func renderPullTable(s *state.State, results []PullResult) error {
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
		NoColor:   s.NoColor,
		Clip:      true,
		CellStyle: func(r, c int, cell string) string {
			switch c {
			case 0:
				return "bold"
			case 1:
				if cell == "-" {
					return "dim"
				}
				return "accent"
			case 2:
				return map[string]string{"ok": "pass", "skipped": "warn", "error": "fail"}[cell]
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
		},
	})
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
						return evalReal(filepath.Join(dir, cand)), nil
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

func inspectOne(ctx context.Context, s *state.State, dir string, fetch bool) StatusRecord {
	rec := StatusRecord{
		Name:   filepath.Base(dir),
		Parent: filepath.Base(filepath.Dir(dir)),
		Path:   dir,
	}
	if fetch {
		if err := fetchRepo(ctx, s, dir, time.Now().Add(pullTimeout)); err != nil {
			rec.Error = err.Error()
			rec.NeedsAttention = true
			return rec
		}
	}
	localDeadline := time.Now().Add(statusTimeout)
	bi, err := readBranchStatus(ctx, s, dir, localDeadline)
	if err != nil {
		rec.Error = err.Error()
		rec.NeedsAttention = true
		return rec
	}
	gd, err := resolveGitDir(ctx, s, dir, localDeadline)
	if err != nil {
		rec.Error = err.Error()
		rec.NeedsAttention = true
		return rec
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
	return rec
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
		return inspectOne(c, s, dir, opts.Fetch), nil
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

func renderStatusTable(s *state.State, visible []StatusRecord) error {
	rows := make([][]string, 0, len(visible))
	hasNotes := false
	for _, item := range visible {
		repoLabel := item.Parent + "/" + item.Name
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
		if noteStr != "" {
			hasNotes = true
		}
		rows = append(rows, []string{repoLabel, branch, stateLbl, ahead, behind, noteStr})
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
		},
	})
}
