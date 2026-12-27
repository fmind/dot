// Package diffcheck audits Git diffs and untracked Go/Python files for weakened tests or lint/security gates.
package diffcheck

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/repo"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
)

const (
	gitTimeout       = 30 * time.Second
	maxDiffFileBytes = 16 << 20
)

// Options configures `dot check diff`.
type Options struct {
	Path   string
	Base   string
	Staged bool
	AsJSON bool
	Quiet  bool
}

// Finding records one test-weakening or gate-relaxation signal.
type Finding struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
}

// Report is the structured output of `dot check diff`.
type Report struct {
	Root         string    `json:"root"`
	Base         string    `json:"base"`
	ResolvedRef  string    `json:"resolved_ref"`
	Passed       bool      `json:"passed"`
	FindingCount int       `json:"finding_count"`
	Findings     []Finding `json:"findings,omitempty"`
}

func runGit(ctx context.Context, r runner.Runner, root string, timeout time.Duration, args ...string) (runner.CommandResult, error) {
	return runGitWithUnset(ctx, r, root, timeout, runner.LocalGitEnvVars(), args...)
}

func runGitWithUnset(ctx context.Context, r runner.Runner, root string, timeout time.Duration, unsetEnv []string, args ...string) (runner.CommandResult, error) {
	cmd := make([]string, 0, len(args)+9)
	cmd = append(cmd, "git", "-c", "core.fsmonitor=false", "-c", "core.untrackedCache=false", "-c", "core.pager=cat", "-C", root)
	cmd = append(cmd, args...)
	return r.Run(ctx, cmd, runner.RunOptions{
		UnsetEnv: unsetEnv,
		Timeout:  timeout,
		Check:    false,
	})
}

func resolveBase(ctx context.Context, r runner.Runner, root string, timeout time.Duration, explicit string) (base, resolved string) {
	base = strings.TrimSpace(explicit)
	if base == "" {
		if ghBase := strings.TrimSpace(os.Getenv("GITHUB_BASE_REF")); ghBase != "" {
			base = "origin/" + ghBase
		} else if res, err := runGit(ctx, r, root, timeout, "rev-parse", "--verify", "--quiet", "origin/main"); err == nil && res.ReturnCode == 0 {
			base = "origin/main"
		} else {
			base = "HEAD"
		}
	}
	if base == "HEAD" {
		return base, "HEAD"
	}
	if mb, err := runGit(ctx, r, root, timeout, "merge-base", base, "HEAD"); err == nil && mb.ReturnCode == 0 {
		if sha := strings.TrimSpace(mb.Stdout); sha != "" {
			return base, sha
		}
	}
	return base, base
}

func readRootFileBounded(rootFS *os.Root, rel string) ([]byte, error) {
	info, err := rootFS.Lstat(rel)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, syscall.ELOOP
	}
	if !info.Mode().IsRegular() {
		return nil, os.ErrNotExist
	}
	f, err := rootFS.OpenFile(rel, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, os.ErrNotExist
	}
	data, err := io.ReadAll(io.LimitReader(f, maxDiffFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxDiffFileBytes {
		return nil, fmt.Errorf("%s exceeds %d byte inspection limit", rel, maxDiffFileBytes)
	}
	return data, nil
}

func readChangedFile(ctx context.Context, r runner.Runner, root string, timeout time.Duration, rootFS *os.Root, rel string, staged bool) ([]byte, error) {
	if staged {
		res, err := runGitWithUnset(ctx, r, root, timeout, runner.LocalGitDirEnvVars(), "show", ":"+rel)
		if err != nil {
			return nil, err
		}
		if res.ReturnCode != 0 {
			if res.ReturnCode == 128 && strings.Contains(res.Stderr, "does not exist") {
				return nil, os.ErrNotExist
			}
			return nil, fmt.Errorf("git show :%s failed (exit %d): %s", rel, res.ReturnCode, runner.DiagnosticLine(res.Stderr, 160))
		}
		return []byte(res.Stdout), nil
	}
	return readRootFileBounded(rootFS, rel)
}

func inspectChangedReposFiles(ctx context.Context, r runner.Runner, root, resolved string, timeout time.Duration, rootFS *os.Root, s diffScanner, staged bool) ([]Finding, error) {
	goFindings, err := inspectChangedSourceFiles(ctx, r, root, timeout, rootFS, s.changedGoFiles, s.addedLines, staged, InspectGoSource)
	if err != nil {
		return nil, err
	}
	pyFindings, err := inspectChangedSourceFiles(ctx, r, root, timeout, rootFS, s.changedPyFiles, s.addedLines, staged, InspectPySource)
	if err != nil {
		return nil, err
	}
	cfgFindings, err := inspectChangedGolangciFiles(ctx, r, root, resolved, timeout, rootFS, s.changedConfigs, staged)
	if err != nil {
		return nil, err
	}
	out := make([]Finding, 0, len(goFindings)+len(pyFindings)+len(cfgFindings))
	out = append(out, goFindings...)
	out = append(out, pyFindings...)
	out = append(out, cfgFindings...)
	return out, nil
}

func inspectChangedSourceFiles(ctx context.Context, r runner.Runner, root string, timeout time.Duration, rootFS *os.Root, changed map[string]bool, addedLines map[string]map[int]bool, staged bool, inspect func(string, string, map[int]bool) []Finding) ([]Finding, error) {
	var out []Finding
	for _, rel := range slices.Sorted(maps.Keys(changed)) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		data, err := readChangedFile(ctx, r, root, timeout, rootFS, rel, staged)
		if err != nil {
			if cerr := runner.CanceledErr(ctx, err); cerr != nil {
				return nil, cerr
			}
			if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ELOOP) {
				continue
			}
			return nil, err
		}
		lines := addedLines[rel]
		if len(lines) == 0 {
			continue
		}
		out = append(out, inspect(rel, string(data), lines)...)
	}
	return out, nil
}

func inspectChangedGolangciFiles(ctx context.Context, r runner.Runner, root, resolved string, timeout time.Duration, rootFS *os.Root, changed map[string]bool, staged bool) ([]Finding, error) {
	var out []Finding
	for _, rel := range slices.Sorted(maps.Keys(changed)) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		curBytes, err := readChangedFile(ctx, r, root, timeout, rootFS, rel, staged)
		if err != nil {
			if cerr := runner.CanceledErr(ctx, err); cerr != nil {
				return nil, cerr
			}
			if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ELOOP) {
				continue
			}
			return nil, err
		}
		baseBytes, err := readBaseGitFile(ctx, r, root, resolved, timeout, rel)
		if err != nil {
			return nil, err
		}
		out = append(out, CompareGolangciYAML(rel, baseBytes, curBytes)...)
	}
	return out, nil
}

func readBaseGitFile(ctx context.Context, r runner.Runner, root, resolved string, timeout time.Duration, rel string) ([]byte, error) {
	if resolved == "" {
		return nil, nil
	}
	baseRes, gerr := runGit(ctx, r, root, timeout, "show", resolved+":"+rel)
	if gerr != nil {
		if cerr := runner.CanceledErr(ctx, gerr); cerr != nil {
			return nil, cerr
		}
		return nil, fmt.Errorf("git show %s:%s failed: %w", resolved, rel, gerr)
	}
	if baseRes.ReturnCode == 0 {
		return []byte(baseRes.Stdout), nil
	}
	if strings.Contains(baseRes.Stderr, "exists on disk, but not in") || strings.Contains(baseRes.Stderr, "does not exist in") {
		return nil, nil
	}
	return nil, fmt.Errorf("git show %s:%s failed (exit %d): %s", resolved, rel, baseRes.ReturnCode, runner.DiagnosticLine(baseRes.Stderr, 160))
}

func scanUntracked(ctx context.Context, r runner.Runner, timeout time.Duration, rootFS *os.Root, root string) ([]Finding, error) {
	res, err := runGit(ctx, r, root, timeout, "ls-files", "-z", "-o", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	if res.ReturnCode != 0 {
		return nil, fmt.Errorf("git ls-files failed (exit %d)", res.ReturnCode)
	}
	var findings []Finding
	for rel := range strings.SplitSeq(res.Stdout, "\x00") {
		if rel == "" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !isGoFile(rel) && !isPyFile(rel) && !isShellFile(rel) && !isTrivyScanFile(rel) && isGateConfig(rel) == "" {
			continue
		}
		data, rerr := readRootFileBounded(rootFS, rel)
		if rerr != nil {
			if errors.Is(rerr, os.ErrNotExist) || errors.Is(rerr, syscall.ELOOP) {
				continue
			}
			return nil, fmt.Errorf("read untracked file %s: %w", rel, rerr)
		}
		findings = append(findings, ScanUntrackedTest(rel, string(data))...)
	}
	return findings, nil
}

func writeText(st *app.State, rep Report, quiet bool) error {
	if rep.Passed {
		if quiet {
			return nil
		}
		_, err := fmt.Fprintf(st.Stdout, "%s diff check clean (%s)\n", report.Style("PASS", "pass", st.UseColor(st.Stdout)), rep.Base)
		return err
	}
	if quiet {
		for _, f := range rep.Findings {
			if _, err := fmt.Fprintf(st.Stdout, "%s [%s] %s\n", f.Path, f.Kind, f.Detail); err != nil {
				return err
			}
		}
		return nil
	}
	rows := make([][]string, len(rep.Findings))
	for i, f := range rep.Findings {
		rows[i] = []string{f.Path, f.Kind, f.Detail}
	}
	return report.WriteTable(st.Stdout, []string{"PATH", "KIND", "DETAIL"}, rows, report.TableOptions{
		ColorMode: st.EffectiveColorMode(),
		CellStyle: func(_, c int, _ string) string {
			switch c {
			case 0:
				return "bold"
			case 1:
				return "warn"
			default:
				return ""
			}
		},
	})
}

// Run executes `dot check diff` against a repository root without running tests.
func Run(ctx context.Context, st *app.State, opts Options) error {
	if opts.Staged && strings.TrimSpace(opts.Base) != "" {
		return errs.NewUsage("cannot combine --staged with --base")
	}
	if strings.HasPrefix(strings.TrimSpace(opts.Base), "-") {
		return errs.NewUsage("invalid --base ref: must not start with '-'")
	}
	target := opts.Path
	if target == "" {
		target = "."
	}
	root, err := repo.GitRoot(ctx, st, target)
	if err != nil {
		return err
	}
	timeout := st.TimeoutOr(gitTimeout)
	var base, resolved string
	var diffArgs []string
	diffUnset := runner.LocalGitEnvVars()
	if opts.Staged {
		base = "staged"
		if headRes, herr := runGit(ctx, st.Runner, root, timeout, "rev-parse", "--verify", "--quiet", "HEAD"); herr == nil && headRes.ReturnCode == 0 {
			resolved = "HEAD"
		}
		diffUnset = runner.LocalGitDirEnvVars()
		diffArgs = []string{
			"-c", "core.quotepath=false",
			"-c", "diff.mnemonicprefix=false",
			"-c", "diff.noprefix=false",
			"diff", "--cached", "-U0", "--no-ext-diff", "--no-textconv",
		}
	} else {
		base, resolved = resolveBase(ctx, st.Runner, root, timeout, opts.Base)
		diffArgs = []string{
			"-c", "core.quotepath=false",
			"-c", "diff.mnemonicprefix=false",
			"-c", "diff.noprefix=false",
			"diff", "-U0", "--no-ext-diff", "--no-textconv", resolved,
		}
	}
	diffRes, err := runGitWithUnset(ctx, st.Runner, root, timeout, diffUnset, diffArgs...)
	if err != nil {
		return err
	}
	if diffRes.ReturnCode != 0 {
		return fmt.Errorf("git diff failed (exit %d): %s", diffRes.ReturnCode, runner.DiagnosticLine(diffRes.Stderr, 160))
	}
	rootFS, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer func() { _ = rootFS.Close() }()
	scanner := scanDiff(diffRes.Stdout)
	findings := scanner.findings
	changedFindings, err := inspectChangedReposFiles(ctx, st.Runner, root, resolved, timeout, rootFS, scanner, opts.Staged)
	if err != nil {
		return err
	}
	findings = append(findings, changedFindings...)
	if !opts.Staged {
		untracked, err := scanUntracked(ctx, st.Runner, timeout, rootFS, root)
		if err != nil {
			return err
		}
		findings = append(findings, untracked...)
	}
	rep := Report{
		Root:         root,
		Base:         base,
		ResolvedRef:  resolved,
		Passed:       len(findings) == 0,
		FindingCount: len(findings),
		Findings:     findings,
	}
	if opts.AsJSON {
		if err := report.WriteJSON(st.Stdout, rep); err != nil {
			return err
		}
	} else if err := writeText(st, rep, opts.Quiet); err != nil {
		return err
	}
	if !rep.Passed {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}
