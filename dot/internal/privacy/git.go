package privacy

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/fmind/dot/dot/internal/runner"
)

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
	return false, ""
}

func checkIdentityFields(prefix, role, email, name string, matcher tokenMatcher) []string {
	var findings []string
	if email != "" {
		local, dom, ok := strings.Cut(email, "@")
		if !ok || local == "" || dom == "" || !isAllowedEmailDomain(dom) {
			findings = append(findings, fmt.Sprintf("%s: unapproved %s email %q; %s", prefix, role, email, emailHint))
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

func scanPendingGitIdentity(ctx context.Context, r runner.Runner, root string, matcher tokenMatcher, home string) []string {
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
		findings = append(findings, checkIdentityFields("git staged identity", role, strings.TrimSpace(email), strings.TrimSpace(name), matcher)...)
	}
	return findings
}

func scanGitCommits(ctx context.Context, r runner.Runner, root string, matcher tokenMatcher) []string {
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
		findings = append(findings, checkIdentityFields(pre, "author", ae, an, matcher)...)
		findings = append(findings, checkIdentityFields(pre, "committer", ce, cn, matcher)...)
		for _, hit := range findEmails(body) {
			if !isAllowedEmailDomain(hit.domain) {
				findings = append(findings, fmt.Sprintf("%s: commit message contains unapproved email %q; %s", pre, hit.full, emailHint))
			}
		}
		for _, tok := range matcher.find(body) {
			findings = append(findings, fmt.Sprintf("%s: commit message contains local workstation identifier %q", pre, tok))
		}
	}
	return findings
}

func scanStagedBlobs(ctx context.Context, r runner.Runner, root string, blobs [][2]string, matcher tokenMatcher) []string {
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
	var findings []string
	for i, sha := range shaOrder {
		findings = append(findings, inspectStagedBlob(ctx, r, root, sha, lines[i], grouped[sha], matcher)...)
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

func isStagedBlobBinary(ctx context.Context, r runner.Runner, root, rel string) bool {
	res, err := runGit(ctx, r, root, []string{"diff", "--cached", "--numstat", "--relative", "-z", "--", rel}, nil, "")
	if err != nil || res.ReturnCode != 0 {
		return false
	}
	return strings.HasPrefix(res.Stdout, "-\t-\t")
}

func inspectStagedBlob(ctx context.Context, r runner.Runner, root, sha, line string, rels []string, matcher tokenMatcher) []string {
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
	if sz > maxTextBlobSize {
		if isStagedBlobBinary(ctx, r, root, rels[0]) {
			return nil
		}
		findings := make([]string, 0, len(rels))
		for _, rel := range rels {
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
	for _, rel := range rels {
		findings = append(findings, scanBlobBytes(rel, []byte(blob.Stdout), matcher)...)
	}
	return findings
}

func scanStagedFiles(ctx context.Context, r runner.Runner, root string, matcher tokenMatcher) []string {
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
		findings = append(findings, scanPathLabel(rel, rel, matcher, "path")...)
		if fields[1] == "100644" || fields[1] == "100755" || fields[1] == "120000" {
			blobs = append(blobs, [2]string{rel, fields[3]})
		}
	}
	findings = append(findings, scanStagedBlobs(ctx, r, root, blobs, matcher)...)
	return findings
}
