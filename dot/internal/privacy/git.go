package privacy

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/runner"
)

func runGit(ctx context.Context, r runner.Runner, root string, args []string, extraEnv map[string]string, input string) (runner.CommandResult, error) {
	unset := runner.LocalGitEnvVars()
	if len(args) >= 2 && args[0] == "diff" && args[1] == "--cached" {
		unset = runner.LocalGitDirEnvVars()
	}
	return runner.RunGit(ctx, r, root, runner.RunOptions{
		Env:      extraEnv,
		UnsetEnv: unset,
		Input:    input,
		Timeout:  gitTimeout,
		Check:    false,
	}, args...)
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

func detectGitWorktree(ctx context.Context, r runner.Runner, root string) (hasGit bool, errMsg string, cancelErr error) {
	res, err := runGit(ctx, r, root, []string{"rev-parse", "--is-inside-work-tree"}, nil, "")
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return false, "", cerr
		}
		return false, gitErr("rev-parse", err.Error()), nil
	}
	if res.ReturnCode == 0 {
		return strings.TrimSpace(res.Stdout) == "true", "", nil
	}
	if res.ReturnCode == 128 && strings.Contains(strings.ToLower(res.Stderr), notAGitRepoMsg) && !hasAncestorGit(fsx.EvalReal(root)) {
		return false, "", nil
	}
	return false, gitErr("rev-parse", gitDetail(res)), nil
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

func hasGitHead(ctx context.Context, r runner.Runner, root string) (hasHead bool, errMsg string, cancelErr error) {
	res, err := runGit(ctx, r, root, []string{"rev-parse", "--verify", "--quiet", "HEAD^{commit}"}, nil, "")
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return false, "", cerr
		}
		return false, gitErr("rev-parse HEAD", err.Error()), nil
	}
	if res.ReturnCode == 0 {
		return true, "", nil
	}
	if res.ReturnCode != 1 || strings.TrimSpace(res.Stderr) != "" {
		return false, gitErr("rev-parse HEAD", gitDetail(res)), nil
	}
	sym, err := runGit(ctx, r, root, []string{"symbolic-ref", "--quiet", "HEAD"}, nil, "")
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return false, "", cerr
		}
		return false, gitErr("rev-parse HEAD", err.Error()), nil
	}
	if sym.ReturnCode != 0 || strings.TrimSpace(sym.Stdout) == "" {
		return false, gitErr("rev-parse HEAD", gitDetail(sym)), nil
	}
	ref := strings.TrimSpace(sym.Stdout)
	show, err := runGit(ctx, r, root, []string{"show-ref", "--verify", "--quiet", ref}, nil, "")
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return false, "", cerr
		}
		return false, gitErr("rev-parse HEAD", err.Error()), nil
	}
	if show.ReturnCode != 1 || strings.TrimSpace(show.Stderr) != "" {
		detail := gitDetail(show)
		if show.ReturnCode == 0 && strings.TrimSpace(show.Stderr) == "" {
			detail = "corrupt ref"
		}
		return false, gitErr("rev-parse HEAD", detail), nil
	}
	return false, "", nil
}

func checkIdentityFields(prefix, role, email, name string, matcher tokenMatcher) []string {
	var findings []string
	if email != "" {
		local, dom, ok := strings.Cut(email, "@")
		if !ok || local == "" || dom == "" || !matcher.domains.isAllowed(dom) {
			findings = append(findings, fmt.Sprintf("%s: unapproved %s email %q; %s", prefix, role, email, matcher.domains.hint))
		} else if hits := matcher.find(email); len(hits) > 0 {
			findings = append(findings, fmt.Sprintf("%s: %s email contains local workstation identifier %q", prefix, role, hits[0]))
		}
	}
	if name != "" {
		if hits := matcher.find(name); len(hits) > 0 {
			findings = append(findings, fmt.Sprintf("%s: %s name contains local workstation identifier %q", prefix, role, hits[0]))
		}
	}
	return findings
}

func scanPendingGitIdentity(ctx context.Context, r runner.Runner, root string, matcher tokenMatcher, home string) ([]string, error) {
	var extra map[string]string
	if home != "" {
		extra = map[string]string{"HOME": home}
	}
	var findings []string
	for _, spec := range [][2]string{{"author", "GIT_AUTHOR_IDENT"}, {"committer", "GIT_COMMITTER_IDENT"}} {
		role, envVar := spec[0], spec[1]
		res, err := runGit(ctx, r, root, []string{"var", envVar}, extra, "")
		if err != nil {
			if cerr := runner.CanceledErr(ctx, err); cerr != nil {
				return nil, cerr
			}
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
		findings = append(findings, checkIdentityFields("git staged identity", role, strings.TrimSpace(email), strings.TrimSpace(name), matcher)...)
	}
	return findings, nil
}

func scanGitCommits(ctx context.Context, r runner.Runner, root string, matcher tokenMatcher) ([]string, error) {
	hasHead, headErr, cerr := hasGitHead(ctx, r, root)
	if cerr != nil {
		return nil, cerr
	}
	if headErr != "" {
		return []string{headErr}, nil
	}
	if !hasHead {
		return nil, nil
	}
	res, err := runGit(ctx, r, root, []string{"log", "-z", "HEAD", "--format=tformat:%h%x00%ae%x00%ce%x00%an%x00%cn%x00%B"}, nil, "")
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return nil, cerr
		}
		return []string{gitErr("log", err.Error())}, nil
	}
	if res.ReturnCode != 0 {
		return []string{gitErr("log", gitDetail(res))}, nil
	}
	if res.Stdout == "" {
		return nil, nil
	}
	if !strings.HasSuffix(res.Stdout, "\x00") {
		return []string{gitErr("log", "unexpected git log output")}, nil
	}
	fields := strings.Split(res.Stdout[:len(res.Stdout)-1], "\x00")
	if len(fields)%6 != 0 {
		return []string{gitErr("log", "unexpected git log output")}, nil
	}
	var findings []string
	for i := 0; i < len(fields); i += 6 {
		sha, ae, ce, an, cn, body := fields[i], fields[i+1], fields[i+2], fields[i+3], fields[i+4], fields[i+5]
		pre := "git commit " + sha
		findings = append(findings, checkIdentityFields(pre, "author", ae, an, matcher)...)
		findings = append(findings, checkIdentityFields(pre, "committer", ce, cn, matcher)...)
		for _, hit := range findEmails(body) {
			if !matcher.domains.isAllowed(hit.domain) {
				findings = append(findings, fmt.Sprintf("%s: commit message contains unapproved email %q; %s", pre, hit.full, matcher.domains.hint))
			}
		}
		for _, tok := range matcher.find(body) {
			findings = append(findings, fmt.Sprintf("%s: commit message contains local workstation identifier %q", pre, tok))
		}
	}
	return findings, nil
}

const maxBatchBlobBytes = 32 << 20

type stagedBlobMeta struct {
	sha  string
	rels []string
	size int
}

func partitionStagedBlobs(shaOrder []string, grouped map[string][]string, lines []string, maxBlob int) (findings []string, oversized, small []stagedBlobMeta) {
	for i, sha := range shaOrder {
		rels := grouped[sha]
		line := lines[i]
		if strings.HasSuffix(line, " missing") {
			for _, rel := range rels {
				findings = append(findings, rel+": unreadable staged blob (missing)")
			}
			continue
		}
		parts := strings.Fields(line)
		if len(parts) != 3 || parts[1] != "blob" {
			findings = append(findings, rels[0]+": unreadable staged blob (unexpected git cat-file header)")
			continue
		}
		sz, perr := strconv.Atoi(parts[2])
		if perr != nil || sz < 0 {
			findings = append(findings, rels[0]+": unreadable staged blob (unexpected git cat-file header)")
			continue
		}
		if sz == 0 {
			continue
		}
		item := stagedBlobMeta{sha: sha, rels: rels, size: sz}
		if sz > maxBlob {
			oversized = append(oversized, item)
		} else {
			small = append(small, item)
		}
	}
	return findings, oversized, small
}

func scanOversizedBlobs(ctx context.Context, r runner.Runner, root string, oversized []stagedBlobMeta) ([]string, error) {
	if len(oversized) == 0 {
		return nil, nil
	}
	perOver, oerr := runner.RunParallel(ctx, scanConcurrency(), oversized, func(c context.Context, item stagedBlobMeta) ([]string, error) {
		if isStagedBlobBinary(c, r, root, item.sha) {
			return nil, nil
		}
		if cerr := c.Err(); cerr != nil {
			return nil, cerr
		}
		hits := make([]string, 0, len(item.rels))
		for _, rel := range item.rels {
			hits = append(hits, rel+": staged text blob exceeds size limit")
		}
		return hits, nil
	})
	if oerr != nil {
		return nil, oerr
	}
	var findings []string
	for _, hits := range perOver {
		findings = append(findings, hits...)
	}
	return findings, nil
}

func scanStagedBlobsWithLimit(ctx context.Context, r runner.Runner, root string, blobs [][2]string, matcher tokenMatcher, maxBlob int) ([]string, error) {
	if len(blobs) == 0 {
		return nil, nil
	}
	shaOrder, grouped := groupStagedBlobs(blobs)
	var stdinBuf strings.Builder
	for _, sha := range shaOrder {
		stdinBuf.WriteString(sha + "\n")
	}
	meta, err := runGit(ctx, r, root, []string{"cat-file", "--batch-check"}, nil, stdinBuf.String())
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return nil, cerr
		}
		return []string{gitErr("cat-file --batch-check", err.Error())}, nil
	}
	if meta.ReturnCode != 0 {
		return []string{gitErr("cat-file --batch-check", gitDetail(meta))}, nil
	}
	lines := strings.Split(strings.TrimSuffix(meta.Stdout, "\n"), "\n")
	if len(lines) != len(shaOrder) {
		return []string{gitErr("cat-file --batch-check", "unexpected output line count")}, nil
	}
	findings, oversized, small := partitionStagedBlobs(shaOrder, grouped, lines, maxBlob)
	overHits, oerr := scanOversizedBlobs(ctx, r, root, oversized)
	if oerr != nil {
		return nil, oerr
	}
	findings = append(findings, overHits...)
	batchHits, berr := scanBatchedSmallBlobs(ctx, r, root, small, matcher)
	if berr != nil {
		return nil, berr
	}
	return append(findings, batchHits...), nil
}

func scanBatchedSmallBlobs(ctx context.Context, r runner.Runner, root string, small []stagedBlobMeta, matcher tokenMatcher) ([]string, error) {
	const batchHeaderOverhead = 64
	var findings []string
	for i := 0; i < len(small); {
		totalBytes := 0
		end := i
		for end < len(small) {
			itemCost := small[end].size + batchHeaderOverhead
			if end > i && totalBytes+itemCost > maxBatchBlobBytes {
				break
			}
			totalBytes += itemCost
			end++
		}
		chunk := small[i:end]
		i = end
		var batchIn strings.Builder
		for _, item := range chunk {
			batchIn.WriteString(item.sha + "\n")
		}
		res, err := runGit(ctx, r, root, []string{"cat-file", "--batch"}, nil, batchIn.String())
		if err != nil {
			if cerr := runner.CanceledErr(ctx, err); cerr != nil {
				return nil, cerr
			}
			findings = append(findings, gitErr("cat-file --batch", err.Error()))
			continue
		}
		if res.ReturnCode != 0 {
			findings = append(findings, gitErr("cat-file --batch", gitDetail(res)))
			continue
		}
		chunkHits := parseCatFileBatchOutput(res.Stdout, chunk, matcher)
		findings = append(findings, chunkHits...)
	}
	return findings, nil
}

func parseCatFileBatchOutput(raw string, chunk []stagedBlobMeta, matcher tokenMatcher) []string {
	var findings []string
	pos := 0
	for _, item := range chunk {
		nl := strings.IndexByte(raw[pos:], '\n')
		if nl < 0 {
			return append(findings, item.rels[0]+": unreadable staged blob (truncated git cat-file --batch header)")
		}
		header := raw[pos : pos+nl]
		pos += nl + 1
		parts := strings.Fields(header)
		if len(parts) != 3 || parts[0] != item.sha || parts[1] != "blob" {
			return append(findings, item.rels[0]+": unreadable staged blob (unexpected git cat-file --batch header)")
		}
		sz, err := strconv.Atoi(parts[2])
		if err != nil || sz != item.size || pos+sz+1 > len(raw) || raw[pos+sz] != '\n' {
			return append(findings, item.rels[0]+": unreadable staged blob (truncated git cat-file --batch payload)")
		}
		content := raw[pos : pos+sz]
		pos += sz + 1
		for _, rel := range item.rels {
			findings = append(findings, scanBlobString(rel, content, matcher)...)
		}
	}
	return findings
}

func groupStagedBlobs(blobs [][2]string) ([]string, map[string][]string) {
	slices.SortFunc(blobs, func(a, b [2]string) int {
		return cmp.Or(cmp.Compare(a[0], b[0]), cmp.Compare(a[1], b[1]))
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

// isStagedBlobBinary sniffs the first 8 KiB of the actual Git blob object for NUL bytes,
// avoiding `.gitattributes` `-diff`/`binary` spoofing of `git diff --numstat`.
func isStagedBlobBinary(ctx context.Context, r runner.Runner, root, sha string) bool {
	res, err := runner.RunGit(ctx, r, root, runner.RunOptions{
		Timeout:              gitTimeout,
		StopAfterStdoutBytes: 8192,
		Check:                false,
	}, "cat-file", "blob", sha)
	if err != nil || res.ReturnCode != 0 {
		return false
	}
	head := res.Stdout
	if len(head) > 8192 {
		head = head[:8192]
	}
	return strings.IndexByte(head, 0) >= 0
}

func scanStagedFiles(ctx context.Context, r runner.Runner, root string, matcher tokenMatcher) ([]string, error) {
	return scanStagedFilesWithLimit(ctx, r, root, matcher, maxTextBlobSize)
}

func scanStagedFilesWithLimit(ctx context.Context, r runner.Runner, root string, matcher tokenMatcher, maxBlob int) ([]string, error) {
	diff, err := runGit(ctx, r, root, []string{"diff", "--cached", "--raw", "--no-abbrev", "--no-renames", "--relative", "--diff-filter=AMT", "-z", "--", "."}, nil, "")
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return nil, cerr
		}
		return []string{gitErr("diff --cached", err.Error())}, nil
	}
	if diff.ReturnCode != 0 {
		return []string{gitErr("diff --cached", gitDetail(diff))}, nil
	}
	if diff.Stdout == "" {
		return nil, nil
	}
	if !strings.HasSuffix(diff.Stdout, "\x00") {
		return []string{gitErr("diff --cached", "unexpected raw diff output")}, nil
	}
	toks := strings.Split(diff.Stdout, "\x00")
	if len(toks)%2 != 1 {
		return []string{gitErr("diff --cached", "unexpected raw diff output")}, nil
	}
	var findings []string
	var blobs [][2]string
	for i := 0; i < len(toks)-1; i += 2 {
		meta, rel := toks[i], toks[i+1]
		if !strings.HasPrefix(meta, ":") || rel == "" {
			return []string{gitErr("diff --cached", "unexpected raw diff output")}, nil
		}
		fields := strings.Fields(meta[1:])
		if len(fields) != 5 || (fields[4] != "A" && fields[4] != "M" && fields[4] != "T") {
			return []string{gitErr("diff --cached", "unexpected raw diff output")}, nil
		}
		if isSkippedRel(rel) {
			continue
		}
		findings = append(findings, scanPathLabel(rel, rel, matcher, "path")...)
		if fields[1] == "100644" || fields[1] == "100755" || fields[1] == "120000" {
			blobs = append(blobs, [2]string{rel, fields[3]})
		}
	}
	blobHits, err := scanStagedBlobsWithLimit(ctx, r, root, blobs, matcher, maxBlob)
	if err != nil {
		return nil, err
	}
	findings = append(findings, blobHits...)
	return findings, nil
}
