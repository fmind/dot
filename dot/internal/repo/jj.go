package repo

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/state"
)

type jjStatus struct {
	branch      branchInfo
	operation   string
	changeID    string
	emptyDesc   bool
	localBm     string
	upstreamRev string
	upstreamBm  string
}

func isJJColocated(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, ".jj"))
	return err == nil && info.IsDir()
}

func jjExact(s string) string {
	escaped := strings.ReplaceAll(s, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `"`, `\"`)
	return `exact:"` + escaped + `"`
}

func jjFailure(args []string, res runner.CommandResult) string {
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
		if strings.HasPrefix(s, "Error:") || strings.HasPrefix(s, "error:") || strings.HasPrefix(s, "fatal:") {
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
	msg := fmt.Sprintf("jj %s failed (%d)", sub, res.ReturnCode)
	if cause != "" {
		return msg + ": " + cause
	}
	return msg
}

func runJJ(ctx context.Context, s *state.State, dir string, args []string, deadline time.Time) (string, error) {
	rem := time.Until(deadline)
	if rem <= 0 {
		return "", errs.New(errs.CodeTimeout, "repository operation timed out")
	}
	full := append([]string{"jj", "--no-pager", "--color=never"}, args...)
	res, err := s.Runner.Run(ctx, full, runner.RunOptions{
		Dir:      dir,
		Env:      gitEnv,
		UnsetEnv: runner.LocalGitEnvVars(),
		Timeout:  rem,
		Check:    false,
	})
	if err != nil {
		return "", err
	}
	if res.ReturnCode != 0 {
		return "", errs.New(errs.CodeRuntime, jjFailure(args, res))
	}
	return res.Stdout, nil
}

func runJJRead(ctx context.Context, s *state.State, dir, revset, tmpl string, deadline time.Time) (string, error) {
	return runJJ(ctx, s, dir, []string{"--ignore-working-copy", "log", "--no-graph", "-r", revset, "-T", tmpl}, deadline)
}

func fetchJJRepo(ctx context.Context, s *state.State, dir string, deadline time.Time) error {
	if _, err := runJJ(ctx, s, dir, []string{"git", "fetch"}, deadline); err != nil {
		if errors.Is(err, context.Canceled) {
			return err
		}
		return errs.Wrap(errs.CodeRuntime, "failed to fetch repository: "+err.Error(), err)
	}
	return nil
}

func firstCSV(s string) string {
	for part := range strings.SplitSeq(strings.TrimSpace(s), ",") {
		if v := strings.TrimSpace(part); v != "" {
			return v
		}
	}
	return ""
}

func parseRemoteBookmarkRef(raw string) (rev, name, display string) {
	items := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == '\n' })
	chosen := ""
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" || !strings.Contains(item, "@") {
			continue
		}
		if strings.HasSuffix(item, "@origin") {
			chosen = item
			break
		}
		if chosen == "" {
			chosen = item
		}
	}
	if chosen == "" {
		return "", "", ""
	}
	bm, remote, ok := strings.Cut(chosen, "@")
	if !ok || bm == "" || remote == "" {
		return "", "", ""
	}
	return chosen, bm, remote + "/" + bm
}

func jjRemoteRevset(rev string) string {
	bm, remote, ok := strings.Cut(rev, "@")
	if !ok {
		return rev
	}
	return "remote_bookmarks(" + jjExact(bm) + ", " + jjExact(remote) + ")"
}

func resolveJJUpstream(ctx context.Context, s *state.State, dir, gitUpstream, localBm string, deadline time.Time) (rev, name, display string, err error) {
	const bmTmpl = `remote_bookmarks.map(|b| b.name() ++ "@" ++ b.remote()).join(",") ++ "\n"`
	if gitUpstream != "" {
		if remote, bm, ok := strings.Cut(gitUpstream, "/"); ok && remote != "" && bm != "" {
			out, qerr := runJJRead(ctx, s, dir, "remote_bookmarks("+jjExact(bm)+", "+jjExact(remote)+")", bmTmpl, deadline)
			if qerr != nil {
				return "", "", "", qerr
			}
			r, n, d := parseRemoteBookmarkRef(out)
			return r, n, d, nil
		}
		return "", "", "", nil
	}
	if localBm != "" {
		out, qerr := runJJRead(ctx, s, dir, "remote_bookmarks("+jjExact(localBm)+")", bmTmpl, deadline)
		if qerr != nil {
			return "", "", "", qerr
		}
		if r, n, d := parseRemoteBookmarkRef(out); r != "" {
			return r, n, d, nil
		}
	}
	out, qerr := runJJRead(ctx, s, dir, "trunk()", bmTmpl, deadline)
	if qerr != nil {
		return "", "", "", qerr
	}
	r, n, d := parseRemoteBookmarkRef(out)
	return r, n, d, nil
}

func countJJRevs(ctx context.Context, s *state.State, dir, revset string, deadline time.Time) (int, error) {
	out, err := runJJRead(ctx, s, dir, revset, `"x"`, deadline)
	if err != nil {
		return 0, err
	}
	return strings.Count(out, "x"), nil
}

func readJJStatus(ctx context.Context, s *state.State, dir string, deadline time.Time) (jjStatus, error) {
	var st jjStatus
	gitInfo, err := readBranchStatus(ctx, s, dir, deadline)
	if err != nil {
		return st, err
	}

	atOut, err := runJJRead(ctx, s, dir, "@", `change_id.short(8) ++ "\t" ++ empty ++ "\t" ++ if(description == "", "0", "1") ++ "\t" ++ local_bookmarks.map(|b| b.name()).join(",")`, deadline)
	if err != nil {
		return st, err
	}
	fields := strings.Split(strings.TrimSuffix(atOut, "\n"), "\t")
	if len(fields) != 4 {
		return st, errs.New(errs.CodeRuntime, "failed to parse jj working copy status")
	}
	st.changeID = fields[0]
	atEmpty := fields[1] == "true"
	st.emptyDesc = fields[2] == "0"
	st.localBm = firstCSV(fields[3])
	if st.localBm == "" {
		parentOut, perr := runJJRead(ctx, s, dir, "@-", `local_bookmarks.map(|b| b.name()).join(",")`, deadline)
		if perr == nil {
			st.localBm = firstCSV(parentOut)
		}
	}

	conflictsOut, err := runJJRead(ctx, s, dir, "mutable() & conflicts()", `"x"`, deadline)
	if err != nil {
		return st, err
	}
	if strings.Contains(conflictsOut, "x") {
		st.operation = "conflict"
	}

	upRev, upBm, upDisplay, err := resolveJJUpstream(ctx, s, dir, gitInfo.upstream, st.localBm, deadline)
	if err != nil {
		return st, err
	}
	st.upstreamRev = upRev
	st.upstreamBm = upBm

	info := branchInfo{
		dirty: gitInfo.dirty || !atEmpty,
	}
	if upRev != "" {
		upExpr := jjRemoteRevset(upRev)
		ahead, aerr := countJJRevs(ctx, s, dir, upExpr+"..@-", deadline)
		if aerr != nil {
			return st, aerr
		}
		behind, berr := countJJRevs(ctx, s, dir, "@-.."+upExpr, deadline)
		if berr != nil {
			return st, berr
		}
		info.upstream = upDisplay
		info.hasAB = true
		info.ahead = ahead
		info.behind = behind
	} else if gitInfo.upstream != "" {
		info.upstream = gitInfo.upstream
		if st.operation == "" {
			st.operation = "upstream gone"
		}
	}

	switch {
	case st.localBm != "":
		info.branch = st.localBm
	case st.upstreamBm != "" && info.ahead == 0:
		info.branch = st.upstreamBm
	default:
		info.branch = st.changeID
	}
	st.branch = info
	return st, nil
}

func checkJJPullReady(st jjStatus, res *PullResult) bool {
	res.Branch, res.Dirty = st.branch.branch, st.branch.dirty
	if st.branch.dirty {
		res.Skipped = "dirty worktree"
		return false
	}
	if st.operation == "conflict" {
		res.Error = "repository has conflicts; resolve them before pulling"
		return false
	}
	if !st.emptyDesc {
		res.Skipped = "working copy has description"
		return false
	}
	if st.branch.upstream == "" {
		res.NoUpstream = true
		return false
	}
	return true
}

func recordJJStepErr(ctx context.Context, err error, res *PullResult) error {
	if errors.Is(err, context.Canceled) || ctx.Err() != nil {
		return context.Canceled
	}
	res.Error = err.Error()
	return nil
}

func fastForwardJJBookmark(ctx context.Context, s *state.State, dir string, st jjStatus, deadline time.Time) error {
	if st.localBm == "" || st.localBm != st.upstreamBm {
		return nil
	}
	upExpr := jjRemoteRevset(st.upstreamRev)
	bmExpr := "bookmarks(" + jjExact(st.localBm) + ")"
	bmBehind, err := countJJRevs(ctx, s, dir, bmExpr+".."+upExpr, deadline)
	if err != nil {
		return err
	}
	bmAhead, err := countJJRevs(ctx, s, dir, upExpr+".."+bmExpr, deadline)
	if err != nil {
		return err
	}
	if bmBehind > 0 && bmAhead == 0 {
		if _, err := runJJ(ctx, s, dir, []string{"bookmark", "set", st.localBm, "-r", upExpr}, deadline); err != nil {
			return err
		}
	}
	return nil
}

func applyJJPullStep(ctx context.Context, s *state.State, dir string, res *PullResult) error {
	localDeadline := time.Now().Add(statusTimeout)
	st, err := readJJStatus(ctx, s, dir, localDeadline)
	if err != nil {
		return recordJJStepErr(ctx, err, res)
	}
	if !checkJJPullReady(st, res) {
		return nil
	}
	if !st.branch.hasAB || st.upstreamRev == "" {
		res.Skipped = "upstream gone"
		return nil
	}
	if st.branch.ahead > 0 && st.branch.behind > 0 {
		res.Ahead = st.branch.ahead
		res.Error = fmt.Sprintf("diverged from upstream (%d ahead, %d behind); rebase it yourself", st.branch.ahead, st.branch.behind)
		return nil
	}
	if st.branch.behind > 0 {
		if err := fastForwardJJBookmark(ctx, s, dir, st, localDeadline); err != nil {
			return recordJJStepErr(ctx, err, res)
		}
		target := jjRemoteRevset(st.upstreamRev)
		if _, err := runJJ(ctx, s, dir, []string{"new", target}, localDeadline); err != nil {
			return recordJJStepErr(ctx, err, res)
		}
	}
	res.Commits, res.Ahead = st.branch.behind, st.branch.ahead
	return nil
}

func pullOneJJ(ctx context.Context, s *state.State, dir string) (PullResult, error) {
	res := PullResult{Path: dir}
	st, err := readJJStatus(ctx, s, dir, time.Now().Add(statusTimeout))
	if err != nil {
		if derr := recordJJStepErr(ctx, err, &res); derr != nil {
			return PullResult{}, derr
		}
		return res, nil
	}
	if !checkJJPullReady(st, &res) {
		return res, nil
	}
	if err := fetchJJRepo(ctx, s, dir, time.Now().Add(pullTimeout)); err != nil {
		if derr := recordJJStepErr(ctx, err, &res); derr != nil {
			return PullResult{}, derr
		}
		return res, nil
	}
	if err := applyJJPullStep(ctx, s, dir, &res); err != nil {
		return PullResult{}, err
	}
	return res, nil
}
