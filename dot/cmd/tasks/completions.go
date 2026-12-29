package main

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
	"time"

	"golang.org/x/sys/unix"

	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/runner"
)

const (
	completionTimeout     = 30 * time.Second
	completionConcurrency = 8
)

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

func miseShimsDir(home string) string {
	dataDir := strings.TrimSpace(os.Getenv("MISE_DATA_DIR"))
	if dataDir == "" {
		dataDir = filepath.Join(home, ".local", "share", "mise")
	}
	return filepath.Join(dataDir, "shims")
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

func resolveCompletionPath(ctx context.Context, r runner.Runner, home string) (pathEnv, miseBin string, err error) {
	cur := os.Getenv("PATH")
	miseBin, ok := r.Which("mise")
	if !ok {
		return cur, "", nil
	}
	res, err := r.Run(ctx, []string{miseBin, "bin-paths"}, runner.RunOptions{Timeout: completionTimeout, Check: false})
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return "", "", cerr
		}
		return cur, miseBin, nil
	}
	if res.ReturnCode != 0 {
		return cur, miseBin, nil
	}
	// Active mise tools come from `mise bin-paths`. Exclude shims so inactive or retired shims are skipped.
	base := stripDirFromPath(cur, miseShimsDir(home))
	misePath := fsx.ParseMiseBinPaths(res.Stdout)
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
		localDot := filepath.Join(home, ".local", "bin", "dot")
		if info, err := os.Stat(localDot); err == nil && info.Mode().IsRegular() && unix.Access(localDot, unix.X_OK) == nil {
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

func readPkgCompletion(ctx context.Context, r runner.Runner, spec completionSpec, pathEnv string) ([]byte, string, error) {
	miseBin, ok := r.Which("mise")
	if !ok {
		return nil, "mise not found on PATH", nil
	}
	res, err := r.Run(ctx, []string{miseBin, "where", spec.pkg}, runner.RunOptions{
		Env:     map[string]string{"PATH": pathEnv},
		Timeout: completionTimeout,
		Check:   false,
	})
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return nil, "", cerr
		}
		return nil, err.Error(), nil
	}
	if res.ReturnCode != 0 {
		return nil, completionDetail("mise where "+spec.pkg, res), nil
	}
	pkgDir := strings.TrimSpace(res.Stdout)
	if pkgDir == "" {
		return nil, "empty mise where output for " + spec.pkg, nil
	}
	pkgRoot, err := os.OpenRoot(pkgDir)
	if err != nil {
		return nil, err.Error(), nil
	}
	defer func() { _ = pkgRoot.Close() }()
	want := spec.tool + ".fish"
	var foundRel string
	_ = fs.WalkDir(pkgRoot.FS(), ".", func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || foundRel != "" || d.IsDir() {
			return nil //nolint:nilerr // continue searching package tree
		}
		if d.Name() == want {
			foundRel = p
			return fs.SkipAll
		}
		return nil
	})
	if foundRel == "" {
		return nil, "missing " + want + " in package " + spec.pkg, nil
	}
	data, err := pkgRoot.ReadFile(filepath.FromSlash(foundRel))
	if err != nil {
		return nil, err.Error(), nil
	}
	return data, "", nil
}

func completionDetail(label string, res runner.CommandResult) string {
	detail := runner.DiagnosticBlock(combineTaskOutput(res), 6, 400)
	if detail == "" {
		return fmt.Sprintf("%s exited %d", label, res.ReturnCode)
	}
	return fmt.Sprintf("%s exited %d: %s", label, res.ReturnCode, strings.ReplaceAll(detail, "\n", " | "))
}

func generateCompletionBytes(ctx context.Context, r runner.Runner, spec completionSpec, bin, pathEnv string) ([]byte, string, error) {
	if spec.pkg != "" {
		return readPkgCompletion(ctx, r, spec, pathEnv)
	}
	cmd := append([]string{bin}, spec.args...)
	env := map[string]string{"PATH": pathEnv}
	res, err := r.Run(ctx, cmd, runner.RunOptions{
		Env:     env,
		Timeout: completionTimeout,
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

type completionOutcome struct {
	tool    string
	skipped bool
	failed  bool
	detail  string
	data    []byte
}

func runOneCompletion(ctx context.Context, r runner.Runner, spec completionSpec, home, pathEnv, miseBin, fishBin, tmpDir string) (completionOutcome, error) {
	bin, ok := lookupCompletionTool(spec.tool, home, pathEnv, miseBin)
	if !ok {
		return completionOutcome{tool: spec.tool, skipped: true}, nil
	}
	data, genErr, err := generateCompletionBytes(ctx, r, spec, bin, pathEnv)
	if err != nil {
		return completionOutcome{}, err
	}
	if genErr != "" {
		return completionOutcome{tool: spec.tool, failed: true, detail: genErr}, nil
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return completionOutcome{tool: spec.tool, failed: true, detail: "empty completion output"}, nil
	}
	stage := filepath.Join(tmpDir, spec.tool+".fish")
	if err := os.WriteFile(stage, data, 0o644); err != nil { //nolint:gosec // G306: public completion script
		return completionOutcome{}, err
	}
	chk, err := r.Run(ctx, []string{fishBin, "--no-config", "--no-execute", "--", stage}, runner.RunOptions{
		Timeout: completionTimeout,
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
	return completionOutcome{tool: spec.tool, data: data}, nil
}

func pruneStaleCompletions(outDir string, keep map[string]struct{}) {
	entries, err := os.ReadDir(outDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".fish") {
			continue
		}
		if _, ok := keep[name]; ok {
			continue
		}
		full := filepath.Join(outDir, name)
		info, err := os.Lstat(full)
		if err == nil && info.Mode().IsRegular() {
			_ = os.Remove(full)
		}
	}
}

// runCompletions generates and syntax-checks Fish completion files for installed CLI tools.
func runCompletions(ctx context.Context, r runner.Runner, home string, checkOnly bool, stdout io.Writer) error {
	resolvedHome, err := fsx.ResolveHome(home)
	if err != nil {
		return err
	}
	fishBin, ok := r.Which("fish")
	if !ok {
		return errors.New("required tools are missing: fish")
	}
	tmpDir, err := os.MkdirTemp("", "dot-completions-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	outDir := filepath.Join(resolvedHome, ".config", "fish", "completions")
	if checkOnly {
		outDir = filepath.Join(tmpDir, "completions")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil { //nolint:gosec // G301: user Fish completions dir
		return err
	}

	pathEnv, miseBin, err := resolveCompletionPath(ctx, r, resolvedHome)
	if err != nil {
		return err
	}
	outcomes, err := runner.RunParallel(ctx, completionConcurrency, completionSpecs, func(c context.Context, spec completionSpec) (completionOutcome, error) {
		return runOneCompletion(c, r, spec, resolvedHome, pathEnv, miseBin, fishBin, tmpDir)
	})
	if err != nil {
		return err
	}
	keep := make(map[string]struct{}, len(completionSpecs))
	failed := false
	for _, res := range outcomes {
		if res.skipped {
			_, _ = fmt.Fprintf(stdout, "  ○ %s is not installed or active, skipping\n", res.tool)
			continue
		}
		keep[res.tool+".fish"] = struct{}{}
		if res.failed {
			if res.detail != "" {
				_, _ = fmt.Fprintf(stdout, "  ✗ Failed: %s: %s\n", res.tool, res.detail)
			} else {
				_, _ = fmt.Fprintf(stdout, "  ✗ Failed: %s\n", res.tool)
			}
			failed = true
			continue
		}
		dest := filepath.Join(outDir, res.tool+".fish")
		if err := fsx.WriteAtomicFile(dest, res.data, 0o644); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(stdout, "  ✓ Generated completions for %s\n", res.tool)
	}
	pruneStaleCompletions(outDir, keep)
	if failed {
		return errors.New("one or more Fish completion generators failed")
	}
	return nil
}
