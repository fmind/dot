// Package diffcheck audits Git diffs and untracked Go/Python files for weakened tests or lint/security gates.
package diffcheck

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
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
	return runner.RunGit(ctx, r, root, runner.RunOptions{
		UnsetEnv: unsetEnv,
		Timeout:  timeout,
		Check:    false,
	}, args...)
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
	return fsx.ReadRootFileBounded(rootFS, rel, maxDiffFileBytes)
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
	cfgFindings, err := inspectChangedConfigFiles(ctx, r, root, resolved, timeout, rootFS, s.changedConfigs, staged, CompareGolangciYAML)
	if err != nil {
		return nil, err
	}
	blFindings, err := inspectChangedConfigFiles(ctx, r, root, resolved, timeout, rootFS, s.changedBetterleaks, staged, CompareBetterleaksTOML)
	if err != nil {
		return nil, err
	}
	miseFindings, err := inspectChangedConfigFiles(ctx, r, root, resolved, timeout, rootFS, s.changedMise, staged, CompareMiseTOML)
	if err != nil {
		return nil, err
	}
	out := make([]Finding, 0, len(goFindings)+len(pyFindings)+len(cfgFindings)+len(blFindings)+len(miseFindings))
	out = append(out, goFindings...)
	out = append(out, pyFindings...)
	out = append(out, cfgFindings...)
	out = append(out, blFindings...)
	out = append(out, miseFindings...)
	return out, nil
}

func isNonDanglingSymlink(root, rel string) bool {
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil
}

func handleSourceReadErr(ctx context.Context, root, rel string, staged bool, err error) (finding *Finding, skip bool, fatal error) {
	if cerr := runner.CanceledErr(ctx, err); cerr != nil {
		return nil, false, cerr
	}
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, fsx.ErrNotRegular) {
		return nil, true, nil
	}
	if errors.Is(err, syscall.ELOOP) || errors.Is(err, fsx.ErrSymlink) {
		if !staged && isNonDanglingSymlink(root, rel) {
			return &Finding{Path: rel, Kind: "gate_weakening", Detail: "symlinked source file"}, true, nil
		}
		return nil, true, nil
	}
	return nil, false, err
}

func inspectChangedSourceFiles(ctx context.Context, r runner.Runner, root string, timeout time.Duration, rootFS *os.Root, changed map[string]bool, addedLines map[string]map[int]bool, staged bool, inspect func(string, string, map[int]bool) []Finding) ([]Finding, error) {
	var out []Finding
	for _, rel := range slices.Sorted(maps.Keys(changed)) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		data, err := readChangedFile(ctx, r, root, timeout, rootFS, rel, staged)
		if err != nil {
			f, skip, ferr := handleSourceReadErr(ctx, root, rel, staged, err)
			if ferr != nil {
				return nil, ferr
			}
			if f != nil {
				out = append(out, *f)
			}
			if skip {
				continue
			}
		}
		lines := addedLines[rel]
		if len(lines) == 0 {
			continue
		}
		out = append(out, inspect(rel, string(data), lines)...)
	}
	return out, nil
}

func inspectChangedConfigFiles(ctx context.Context, r runner.Runner, root, resolved string, timeout time.Duration, rootFS *os.Root, changed map[string]string, staged bool, compare func(string, []byte, []byte) []Finding) ([]Finding, error) {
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
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if errors.Is(err, syscall.ELOOP) || errors.Is(err, fsx.ErrSymlink) || errors.Is(err, fsx.ErrNotRegular) {
				out = append(out, Finding{Path: rel, Kind: "gate_weakening", Detail: "symlinked or non-regular gate config"})
				continue
			}
			return nil, err
		}
		oldPath := changed[rel]
		if oldPath == "" {
			oldPath = rel
		}
		baseBytes, err := readBaseGitFile(ctx, r, root, resolved, timeout, oldPath)
		if err != nil {
			return nil, err
		}
		out = append(out, compare(rel, baseBytes, curBytes)...)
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

func handleUntrackedReadErr(root, rel string, rerr error) (finding *Finding, skip bool, fatal error) {
	if errors.Is(rerr, os.ErrNotExist) {
		return nil, true, nil
	}
	isSym := errors.Is(rerr, syscall.ELOOP) || errors.Is(rerr, fsx.ErrSymlink)
	if !isSym && !errors.Is(rerr, fsx.ErrNotRegular) {
		return nil, false, fmt.Errorf("read untracked file %s: %w", rel, rerr)
	}
	if isGateConfig(rel) != "" {
		return &Finding{Path: rel, Kind: "gate_weakening", Detail: "untracked symlinked or non-regular gate config"}, true, nil
	}
	if isSym && isNonDanglingSymlink(root, rel) {
		return &Finding{Path: rel, Kind: "gate_weakening", Detail: "untracked symlinked source file"}, true, nil
	}
	return nil, true, nil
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
		data, rerr := fsx.ReadRootFileBounded(rootFS, rel, maxDiffFileBytes)
		if rerr != nil {
			f, skip, ferr := handleUntrackedReadErr(root, rel, rerr)
			if ferr != nil {
				return nil, ferr
			}
			if f != nil {
				findings = append(findings, *f)
			}
			if skip {
				continue
			}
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

func prepareDiffArgs(ctx context.Context, st *app.State, root string, timeout time.Duration, opts Options) (base, resolved string, diffUnset, diffArgs []string) {
	diffUnset = runner.LocalGitEnvVars()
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
		return base, resolved, diffUnset, diffArgs
	}
	base, resolved = resolveBase(ctx, st.Runner, root, timeout, opts.Base)
	if resolved == "HEAD" {
		if headRes, herr := runGit(ctx, st.Runner, root, timeout, "rev-parse", "--verify", "--quiet", "HEAD"); herr == nil && headRes.ReturnCode != 0 {
			resolved = ""
		}
	}
	if resolved != "" {
		diffArgs = []string{
			"-c", "core.quotepath=false",
			"-c", "diff.mnemonicprefix=false",
			"-c", "diff.noprefix=false",
			"diff", "-U0", "--no-ext-diff", "--no-textconv", resolved,
		}
	} else {
		diffUnset = runner.LocalGitDirEnvVars()
		diffArgs = []string{
			"-c", "core.quotepath=false",
			"-c", "diff.mnemonicprefix=false",
			"-c", "diff.noprefix=false",
			"diff", "--cached", "-U0", "--no-ext-diff", "--no-textconv",
		}
	}
	return base, resolved, diffUnset, diffArgs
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
	base, resolved, diffUnset, diffArgs := prepareDiffArgs(ctx, st, root, timeout, opts)
	var diffStdout string
	if len(diffArgs) > 0 {
		diffRes, err := runGitWithUnset(ctx, st.Runner, root, timeout, diffUnset, diffArgs...)
		if err != nil {
			return err
		}
		if diffRes.ReturnCode != 0 {
			return fmt.Errorf("git diff failed (exit %d): %s", diffRes.ReturnCode, runner.DiagnosticLine(diffRes.Stderr, 160))
		}
		diffStdout = diffRes.Stdout
	}
	rootFS, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer func() { _ = rootFS.Close() }()
	scanner := scanDiff(diffStdout)
	findings := scanner.findings
	changedFindings, err := inspectChangedReposFiles(ctx, st.Runner, root, resolved, timeout, rootFS, scanner, opts.Staged || resolved == "")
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
		if opts.Quiet && rep.Passed {
			rep.Findings = nil
		}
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
