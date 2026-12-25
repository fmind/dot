// Package diffcheck audits Git diffs and untracked Go/Python files for weakened tests or lint/security gates.
package diffcheck

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/repo"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
)

const gitTimeout = 30 * time.Second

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

func runGit(ctx context.Context, r runner.Runner, root string, args ...string) (runner.CommandResult, error) {
	return runGitWithUnset(ctx, r, root, runner.LocalGitEnvVars(), args...)
}

func runGitWithUnset(ctx context.Context, r runner.Runner, root string, unsetEnv []string, args ...string) (runner.CommandResult, error) {
	cmd := make([]string, 0, len(args)+9)
	cmd = append(cmd, "git", "-c", "core.fsmonitor=false", "-c", "core.untrackedCache=false", "-c", "core.pager=cat", "-C", root)
	cmd = append(cmd, args...)
	return r.Run(ctx, cmd, runner.RunOptions{
		UnsetEnv: unsetEnv,
		Timeout:  gitTimeout,
		Check:    false,
	})
}

func resolveBase(ctx context.Context, r runner.Runner, root, explicit string) (base, resolved string) {
	base = strings.TrimSpace(explicit)
	if base == "" {
		if ghBase := strings.TrimSpace(os.Getenv("GITHUB_BASE_REF")); ghBase != "" {
			base = "origin/" + ghBase
		} else if res, err := runGit(ctx, r, root, "rev-parse", "--verify", "--quiet", "origin/main"); err == nil && res.ReturnCode == 0 {
			base = "origin/main"
		} else {
			base = "HEAD"
		}
	}
	if base == "HEAD" {
		return base, "HEAD"
	}
	if mb, err := runGit(ctx, r, root, "merge-base", base, "HEAD"); err == nil && mb.ReturnCode == 0 {
		if sha := strings.TrimSpace(mb.Stdout); sha != "" {
			return base, sha
		}
	}
	return base, base
}

func readChangedFile(ctx context.Context, r runner.Runner, root string, rootFS *os.Root, rel string, staged bool) ([]byte, error) {
	if staged {
		res, err := runGitWithUnset(ctx, r, root, runner.LocalGitDirEnvVars(), "show", ":"+rel)
		if err != nil {
			return nil, err
		}
		if res.ReturnCode != 0 {
			return nil, os.ErrNotExist
		}
		return []byte(res.Stdout), nil
	}
	return rootFS.ReadFile(rel)
}

func inspectChangedReposFiles(ctx context.Context, r runner.Runner, root, resolved string, rootFS *os.Root, s diffScanner, staged bool) []Finding {
	var out []Finding
	goPaths := make([]string, 0, len(s.changedGoFiles))
	for p := range s.changedGoFiles {
		goPaths = append(goPaths, p)
	}
	slices.Sort(goPaths)
	for _, rel := range goPaths {
		data, err := readChangedFile(ctx, r, root, rootFS, rel, staged)
		if err != nil {
			continue
		}
		lines := s.addedLines[rel]
		if len(lines) == 0 {
			continue
		}
		out = append(out, InspectGoSource(rel, string(data), lines)...)
	}
	pyPaths := make([]string, 0, len(s.changedPyFiles))
	for p := range s.changedPyFiles {
		pyPaths = append(pyPaths, p)
	}
	slices.Sort(pyPaths)
	for _, rel := range pyPaths {
		data, err := readChangedFile(ctx, r, root, rootFS, rel, staged)
		if err != nil {
			continue
		}
		lines := s.addedLines[rel]
		if len(lines) == 0 {
			continue
		}
		out = append(out, InspectPySource(rel, string(data), lines)...)
	}
	cfgPaths := make([]string, 0, len(s.changedConfigs))
	for p := range s.changedConfigs {
		cfgPaths = append(cfgPaths, p)
	}
	slices.Sort(cfgPaths)
	for _, rel := range cfgPaths {
		curBytes, err := readChangedFile(ctx, r, root, rootFS, rel, staged)
		if err != nil {
			continue
		}
		var baseBytes []byte
		if resolved != "" {
			if baseRes, gerr := runGit(ctx, r, root, "show", resolved+":"+rel); gerr == nil && baseRes.ReturnCode == 0 {
				baseBytes = []byte(baseRes.Stdout)
			}
		}
		out = append(out, CompareGolangciYAML(rel, baseBytes, curBytes)...)
	}
	return out
}

func scanUntracked(ctx context.Context, r runner.Runner, rootFS *os.Root, root string) ([]Finding, error) {
	res, err := runGit(ctx, r, root, "ls-files", "-z", "-o", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	if res.ReturnCode != 0 {
		return nil, fmt.Errorf("git ls-files failed (exit %d)", res.ReturnCode)
	}
	var findings []Finding
	for raw := range bytes.SplitSeq([]byte(res.Stdout), []byte{0}) {
		if len(raw) == 0 {
			continue
		}
		rel := string(raw)
		if !isGoFile(rel) && !isPyFile(rel) && !isShellFile(rel) && !isTrivyScanFile(rel) && isGateConfig(rel) == "" {
			continue
		}
		info, lerr := rootFS.Lstat(rel)
		if lerr != nil || !info.Mode().IsRegular() {
			continue
		}
		data, rerr := rootFS.ReadFile(rel)
		if rerr != nil {
			if errors.Is(rerr, os.ErrNotExist) {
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
	var base, resolved string
	var diffArgs []string
	diffUnset := runner.LocalGitEnvVars()
	if opts.Staged {
		base = "staged"
		if headRes, herr := runGit(ctx, st.Runner, root, "rev-parse", "--verify", "--quiet", "HEAD"); herr == nil && headRes.ReturnCode == 0 {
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
		base, resolved = resolveBase(ctx, st.Runner, root, opts.Base)
		diffArgs = []string{
			"-c", "core.quotepath=false",
			"-c", "diff.mnemonicprefix=false",
			"-c", "diff.noprefix=false",
			"diff", "-U0", "--no-ext-diff", "--no-textconv", resolved,
		}
	}
	diffRes, err := runGitWithUnset(ctx, st.Runner, root, diffUnset, diffArgs...)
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
	findings = append(findings, inspectChangedReposFiles(ctx, st.Runner, root, resolved, rootFS, scanner, opts.Staged)...)
	if !opts.Staged {
		untracked, err := scanUntracked(ctx, st.Runner, rootFS, root)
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
