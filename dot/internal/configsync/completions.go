package configsync

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/miseutil"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
)

const (
	completionTimeout       = 30 * time.Second
	completionConcurrency   = 8
	managedCompletionHeader = "# managed-by: dot\n"
)

// CompletionsOptions configures `dot sync completions`.
type CompletionsOptions struct {
	Check  bool
	AsJSON bool
	Quiet  bool
}

// CompletionResult records generating or validating one tool's Fish completion script.
type CompletionResult struct {
	Tool   string `json:"tool"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

type completionSpec struct {
	tool string
	args []string
	pkg  string
}

var completionSpecs = []completionSpec{
	{tool: "bf", args: []string{"completion", "fish"}},
	{tool: "colima", args: []string{"completion", "fish"}},
	{tool: "copilot", args: []string{"completion", "fish"}},
	{tool: "databricks", args: []string{"completion", "fish"}},
	{tool: "dot", args: []string{"completion", "fish"}},
	{tool: "fmind", args: []string{"completion", "fish"}},
	{tool: "fnox", args: []string{"completion", "fish"}},
	{tool: "genie", args: []string{"completion", "fish"}},
	{tool: "golangci-lint", args: []string{"completion", "fish"}},
	{tool: "limactl", args: []string{"completion", "fish"}},
	{tool: "supagents", args: []string{"completion", "fish"}},
	{tool: "trivy", args: []string{"completion", "fish"}},
	{tool: "witr", args: []string{"completion", "fish"}},
	{tool: "yq", args: []string{"completion", "fish"}},
	{tool: "ast-grep", args: []string{"completions", "fish"}},
	{tool: "doggo", args: []string{"completions", "fish"}},
	{tool: "dprint", args: []string{"completions", "fish"}},
	{tool: "rg", args: []string{"--generate", "complete-fish"}},
	{tool: "xh", args: []string{"--generate", "complete-fish"}},
	{tool: "atuin", args: []string{"gen-completions", "--shell", "fish"}},
	{tool: "bat", args: []string{"--completion", "fish"}},
	{tool: "fd", args: []string{"--gen-completions", "fish"}},
	{tool: "tree-sitter", args: []string{"complete", "--shell", "fish"}},
	{tool: "ty", args: []string{"generate-shell-completion", "fish"}},
	{tool: "usage", args: []string{"--completions", "fish"}},
	{tool: "ya", pkg: "yazi"},
	{tool: "yazi", pkg: "yazi"},
}

func stripDirFromPath(pathList, dropDir string) string {
	if pathList == "" || dropDir == "" {
		return pathList
	}
	target := fsx.EvalReal(dropDir)
	var kept []string
	for dir := range strings.SplitSeq(pathList, string(os.PathListSeparator)) {
		if dir == "" || fsx.EvalReal(dir) == target {
			continue
		}
		kept = append(kept, dir)
	}
	return strings.Join(kept, string(os.PathListSeparator))
}

func resolveCompletionPath(ctx context.Context, s *app.State, home string, timeout time.Duration) (pathEnv, miseBin string, err error) {
	cur := s.Getenv("PATH")
	miseBin, ok := s.Runner.Which("mise")
	if !ok {
		return cur, "", nil
	}
	res, err := s.Runner.Run(ctx, []string{miseBin, "-C", home, "bin-paths"}, runner.RunOptions{
		Dir:      home,
		UnsetEnv: miseutil.ConfigUnsetEnv,
		Timeout:  timeout,
		Check:    false,
	})
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return "", "", cerr
		}
		return "", "", fmt.Errorf("mise bin-paths failed: %w", err)
	}
	if res.ReturnCode != 0 {
		return "", "", errors.New(completionDetail("mise bin-paths", res))
	}
	// Active mise tools come from `mise bin-paths`. Exclude shims so inactive or retired shims are skipped.
	base := stripDirFromPath(cur, miseutil.ShimsDir(home, s.Getenv))
	misePath := miseutil.ParseBinPaths(res.Stdout)
	if misePath == "" {
		return base, miseBin, nil
	}
	if base != "" {
		return misePath + string(os.PathListSeparator) + base, miseBin, nil
	}
	return misePath, miseBin, nil
}

func lookupCompletionTool(tool, home, pathEnv, miseBin string) (string, bool) {
	if tool == "dot" {
		if exe, err := os.Executable(); err == nil && filepath.Base(exe) == "dot" && fsx.IsExecutableRegular(exe) {
			return exe, true
		}
		localDot := filepath.Join(home, ".local", "bin", "dot")
		if fsx.IsExecutableRegular(localDot) {
			return localDot, true
		}
		return "", false
	}
	cand, ok := fsx.LookInPath(tool, pathEnv)
	if !ok {
		return "", false
	}
	if miseBin != "" && fsx.EvalReal(cand) == fsx.EvalReal(miseBin) {
		return "", false
	}
	return cand, true
}

func combineCompletionOutput(res runner.CommandResult) string {
	se := strings.TrimSpace(res.Stderr)
	so := strings.TrimSpace(res.Stdout)
	switch {
	case se != "" && so != "":
		return se + "\n" + so
	case se != "":
		return se
	default:
		return so
	}
}

func completionDetail(label string, res runner.CommandResult) string {
	detail := runner.DiagnosticBlock(combineCompletionOutput(res), 6, 400)
	if detail == "" {
		return fmt.Sprintf("%s exited %d", label, res.ReturnCode)
	}
	return fmt.Sprintf("%s exited %d: %s", label, res.ReturnCode, strings.ReplaceAll(detail, "\n", " | "))
}

type pkgFishLoader struct {
	once   sync.Once
	files  map[string][]byte
	errMsg string
	err    error
}

func (l *pkgFishLoader) read(ctx context.Context, r runner.Runner, pkg, tool, home, pathEnv string, timeout time.Duration) ([]byte, string, error) {
	l.once.Do(func() {
		l.files, l.errMsg, l.err = loadPkgFishFiles(ctx, r, pkg, home, pathEnv, timeout)
	})
	if l.err != nil {
		return nil, "", l.err
	}
	if l.errMsg != "" {
		return nil, l.errMsg, nil
	}
	want := tool + ".fish"
	data, ok := l.files[want]
	if !ok {
		return nil, "missing " + want + " in package " + pkg, nil
	}
	return data, "", nil
}

func loadPkgFishFiles(ctx context.Context, r runner.Runner, pkg, home, pathEnv string, timeout time.Duration) (map[string][]byte, string, error) {
	miseBin, ok := r.Which("mise")
	if !ok {
		return nil, "mise not found on PATH", nil
	}
	res, err := r.Run(ctx, []string{miseBin, "-C", home, "where", pkg}, runner.RunOptions{
		Dir:      home,
		Env:      map[string]string{"PATH": pathEnv},
		UnsetEnv: miseutil.ConfigUnsetEnv,
		Timeout:  timeout,
		Check:    false,
	})
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return nil, "", cerr
		}
		return nil, err.Error(), nil
	}
	if res.ReturnCode != 0 {
		return nil, completionDetail("mise where "+pkg, res), nil
	}
	pkgDir := strings.TrimSpace(res.Stdout)
	if pkgDir == "" {
		return nil, "empty mise where output for " + pkg, nil
	}
	pkgRoot, err := os.OpenRoot(pkgDir)
	if err != nil {
		return nil, err.Error(), nil
	}
	defer func() { _ = pkgRoot.Close() }()
	files := make(map[string][]byte)
	_ = fs.WalkDir(pkgRoot.FS(), ".", func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".fish") {
			return nil //nolint:nilerr // continue searching package tree
		}
		if _, exists := files[d.Name()]; exists {
			return nil
		}
		if data, rerr := fsx.ReadRootFileBounded(pkgRoot, filepath.FromSlash(p), 4<<20); rerr == nil {
			files[d.Name()] = data
		}
		return nil
	})
	return files, "", nil
}

func generateCompletionBytes(ctx context.Context, r runner.Runner, yaziPkg *pkgFishLoader, spec completionSpec, home, bin, pathEnv string, timeout time.Duration) ([]byte, string, error) {
	if spec.pkg != "" {
		return yaziPkg.read(ctx, r, spec.pkg, spec.tool, home, pathEnv, timeout)
	}
	cmd := append([]string{bin}, spec.args...)
	res, err := r.Run(ctx, cmd, runner.RunOptions{
		Env:     map[string]string{"PATH": pathEnv},
		Timeout: timeout,
		Check:   false,
	})
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return nil, "", cerr
		}
		return nil, err.Error(), nil
	}
	if res.ReturnCode != 0 {
		return nil, completionDetail("generator", res), nil
	}
	return []byte(res.Stdout), "", nil
}

func stampManagedCompletion(data []byte) []byte {
	if bytes.HasPrefix(data, []byte(managedCompletionHeader)) {
		return data
	}
	out := make([]byte, 0, len(managedCompletionHeader)+len(data))
	out = append(out, managedCompletionHeader...)
	out = append(out, data...)
	return out
}

type completionOutcome struct {
	tool    string
	skipped bool
	failed  bool
	detail  string
	data    []byte
}

func runOneCompletion(ctx context.Context, r runner.Runner, yaziPkg *pkgFishLoader, spec completionSpec, home, pathEnv, miseBin, fishBin, tmpDir string, timeout time.Duration) (completionOutcome, error) {
	bin, ok := lookupCompletionTool(spec.tool, home, pathEnv, miseBin)
	if !ok {
		return completionOutcome{tool: spec.tool, skipped: true}, nil
	}
	data, genErr, err := generateCompletionBytes(ctx, r, yaziPkg, spec, home, bin, pathEnv, timeout)
	if err != nil {
		return completionOutcome{}, err
	}
	if genErr != "" {
		return completionOutcome{tool: spec.tool, failed: true, detail: genErr}, nil
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return completionOutcome{tool: spec.tool, failed: true, detail: "empty completion output"}, nil
	}
	stamped := stampManagedCompletion(data)
	stage := filepath.Join(tmpDir, spec.tool+".fish")
	if err := os.WriteFile(stage, stamped, 0o644); err != nil { //nolint:gosec // G306: public completion script
		return completionOutcome{}, err
	}
	chk, err := r.Run(ctx, []string{fishBin, "--no-config", "--no-execute", "--", stage}, runner.RunOptions{
		Timeout: timeout,
		Check:   false,
	})
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return completionOutcome{}, cerr
		}
		return completionOutcome{tool: spec.tool, failed: true, detail: err.Error()}, nil
	}
	if chk.ReturnCode != 0 {
		return completionOutcome{tool: spec.tool, failed: true, detail: completionDetail("fish syntax check", chk)}, nil
	}
	return completionOutcome{tool: spec.tool, data: stamped}, nil
}

func isManagedCompletionFile(root *os.Root, name string) bool {
	f, err := root.Open(name)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, len(managedCompletionHeader))
	n, _ := io.ReadFull(f, head)
	return string(head[:n]) == managedCompletionHeader
}

func pruneStaleCompletions(outDir string, keep map[string]struct{}) error {
	root, err := os.OpenRoot(outDir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	entries, err := dir.ReadDir(-1)
	_ = dir.Close()
	if err != nil {
		return err
	}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".fish") {
			continue
		}
		if _, ok := keep[name]; ok {
			continue
		}
		info, lerr := root.Lstat(name)
		if lerr != nil {
			if errors.Is(lerr, os.ErrNotExist) {
				continue
			}
			return lerr
		}
		if info.Mode().IsRegular() && isManagedCompletionFile(root, name) {
			if rerr := root.Remove(name); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
				return rerr
			}
		}
	}
	return nil
}

func writeCompletionsOutput(s *app.State, results []CompletionResult, opts CompletionsOptions, failed bool) error {
	if opts.AsJSON {
		shown := make([]CompletionResult, 0, len(results))
		for _, r := range results {
			if opts.Quiet && (r.Status == "skipped" || r.Status == "generated") {
				continue
			}
			shown = append(shown, r)
		}
		mode := "apply"
		if opts.Check {
			mode = "check"
		}
		return report.WriteJSON(s.Stdout, struct {
			Mode    string             `json:"mode"`
			Passed  bool               `json:"passed"`
			Results []CompletionResult `json:"results"`
		}{
			Mode:    mode,
			Passed:  !failed,
			Results: shown,
		})
	}
	color := s.UseColor(s.Stdout)
	for _, r := range results {
		if opts.Quiet && (r.Status == "skipped" || r.Status == "generated") {
			continue
		}
		var line string
		switch r.Status {
		case "skipped":
			line = fmt.Sprintf("  %s %s is not installed or active, skipping\n", report.Style("○", "dim", color), r.Tool)
		case "failed":
			if r.Detail != "" {
				line = fmt.Sprintf("  %s Failed: %s: %s\n", report.Style("✗", "fail", color), r.Tool, r.Detail)
			} else {
				line = fmt.Sprintf("  %s Failed: %s\n", report.Style("✗", "fail", color), r.Tool)
			}
		default:
			line = fmt.Sprintf("  %s Generated completions for %s\n", report.Style("✓", "pass", color), r.Tool)
		}
		if _, err := io.WriteString(s.Stdout, line); err != nil {
			return err
		}
	}
	return nil
}

func partitionCompletionOutcomes(outcomes []completionOutcome) (results []CompletionResult, pending []completionOutcome, keep map[string]struct{}, failed bool) {
	keep = make(map[string]struct{}, len(outcomes))
	results = make([]CompletionResult, 0, len(outcomes))
	for _, res := range outcomes {
		if res.skipped {
			results = append(results, CompletionResult{Tool: res.tool, Status: "skipped"})
			continue
		}
		keep[res.tool+".fish"] = struct{}{}
		if res.failed {
			results = append(results, CompletionResult{Tool: res.tool, Status: "failed", Detail: res.detail})
			failed = true
			continue
		}
		pending = append(pending, res)
		results = append(results, CompletionResult{Tool: res.tool, Status: "generated"})
	}
	return results, pending, keep, failed
}

func applyCompletionWrites(outDir, resolvedHome string, pending []completionOutcome, keep map[string]struct{}) error {
	if err := fsx.RejectSymlinkPath(outDir, resolvedHome, "fish completions directory"); err != nil {
		return err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil { //nolint:gosec // G301: user Fish completions dir
		return err
	}
	for _, res := range pending {
		dest := filepath.Join(outDir, res.tool+".fish")
		if err := fsx.WriteAtomicFile(dest, res.data, 0o644); err != nil {
			return err
		}
	}
	return pruneStaleCompletions(outDir, keep)
}

// RunCompletions generates and syntax-checks Fish completion files for installed CLI tools.
func RunCompletions(ctx context.Context, s *app.State, opts CompletionsOptions) error {
	resolvedHome, err := s.ResolveHome()
	if err != nil {
		return err
	}
	fishBin, ok := s.Runner.Which("fish")
	if !ok {
		return errors.New("required tools are missing: fish")
	}
	tmpDir, err := os.MkdirTemp("", "dot-completions-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	outDir := filepath.Join(resolvedHome, ".config", "fish", "completions")
	timeout := s.TimeoutOr(completionTimeout)
	pathEnv, miseBin, err := resolveCompletionPath(ctx, s, resolvedHome, timeout)
	if err != nil {
		return err
	}
	var yaziPkg pkgFishLoader
	outcomes, err := runner.RunParallel(ctx, completionConcurrency, completionSpecs, func(c context.Context, spec completionSpec) (completionOutcome, error) {
		return runOneCompletion(c, s.Runner, &yaziPkg, spec, resolvedHome, pathEnv, miseBin, fishBin, tmpDir, timeout)
	})
	if err != nil {
		return err
	}
	results, pending, keep, failed := partitionCompletionOutcomes(outcomes)
	if !opts.Check && !failed {
		if err := applyCompletionWrites(outDir, resolvedHome, pending, keep); err != nil {
			return err
		}
	}
	if err := writeCompletionsOutput(s, results, opts, failed); err != nil {
		return err
	}
	if failed {
		if opts.AsJSON {
			return &errs.SilentExitError{Code: 1}
		}
		return errors.New("one or more Fish completion generators failed")
	}
	return nil
}
