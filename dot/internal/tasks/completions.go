package tasks

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/runner"
)

const (
	completionTimeout     = 30 * time.Second
	completionConcurrency = 8
)

type completionSpec struct {
	tool   string
	args   []string
	envKey string
	envVal string
	pkg    string
}

var completionSpecs = []completionSpec{
	{tool: "colima", args: []string{"completion", "fish"}},
	{tool: "copilot", args: []string{"completion", "fish"}},
	{tool: "databricks", args: []string{"completion", "fish"}},
	{tool: "dot", args: []string{"completion", "fish"}},
	{tool: "genie", args: []string{"completion", "fish"}},
	{tool: "golangci-lint", args: []string{"completion", "fish"}},
	{tool: "limactl", args: []string{"completion", "fish"}},
	{tool: "trivy", args: []string{"completion", "fish"}},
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
	{tool: "hf", envKey: "_HF_COMPLETE", envVal: "fish_source"},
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
		if errors.Is(err, context.Canceled) || ctx.Err() != nil {
			if ctx.Err() != nil {
				return "", "", ctx.Err()
			}
			return "", "", err
		}
		return cur, miseBin, nil
	}
	if res.ReturnCode != 0 {
		return cur, miseBin, nil
	}
	// Active mise tools come from `mise bin-paths`; exclude shims so inactive or retired shims are skipped.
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
		if info, err := os.Stat(localDot); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			return localDot, true
		}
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

func readPkgCompletion(ctx context.Context, r runner.Runner, spec completionSpec, pathEnv string) ([]byte, bool, error) {
	miseBin, ok := r.Which("mise")
	if !ok {
		return nil, false, nil
	}
	res, err := r.Run(ctx, []string{miseBin, "where", spec.pkg}, runner.RunOptions{
		Env:     map[string]string{"PATH": pathEnv},
		Timeout: completionTimeout,
		Check:   false,
	})
	if err != nil {
		if errors.Is(err, context.Canceled) || ctx.Err() != nil {
			if ctx.Err() != nil {
				return nil, false, ctx.Err()
			}
			return nil, false, err
		}
		return nil, false, nil
	}
	if res.ReturnCode != 0 {
		return nil, false, nil
	}
	pkgDir := strings.TrimSpace(res.Stdout)
	if pkgDir == "" {
		return nil, false, nil
	}
	want := spec.tool + ".fish"
	var found string
	_ = filepath.WalkDir(pkgDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || found != "" || d.IsDir() {
			return nil //nolint:nilerr // continue searching package tree
		}
		if d.Name() == want {
			found = p
			return filepath.SkipAll
		}
		return nil
	})
	if found == "" {
		return nil, false, nil
	}
	data, err := os.ReadFile(found) //nolint:gosec // G304: reads completion script discovered inside mise package dir.
	if err != nil {
		return nil, false, nil //nolint:nilerr // unreadable completion file is reported as generator failure
	}
	return data, true, nil
}

func generateCompletionBytes(ctx context.Context, r runner.Runner, spec completionSpec, bin, pathEnv string) ([]byte, bool, error) {
	if spec.pkg != "" {
		return readPkgCompletion(ctx, r, spec, pathEnv)
	}
	cmd := append([]string{bin}, spec.args...)
	env := map[string]string{"PATH": pathEnv}
	if spec.envKey != "" {
		env[spec.envKey] = spec.envVal
	}
	res, err := r.Run(ctx, cmd, runner.RunOptions{
		Env:     env,
		Timeout: completionTimeout,
		Check:   false,
	})
	if err != nil {
		if errors.Is(err, context.Canceled) || ctx.Err() != nil {
			if ctx.Err() != nil {
				return nil, false, ctx.Err()
			}
			return nil, false, err
		}
		return nil, false, nil
	}
	if res.ReturnCode != 0 {
		return nil, false, nil
	}
	return []byte(res.Stdout), true, nil
}

type completionOutcome struct {
	tool    string
	skipped bool
	failed  bool
	data    []byte
}

func runOneCompletion(ctx context.Context, r runner.Runner, spec completionSpec, home, pathEnv, miseBin, fishBin, tmpDir string) (completionOutcome, error) {
	bin, ok := lookupCompletionTool(spec.tool, home, pathEnv, miseBin)
	if !ok {
		return completionOutcome{tool: spec.tool, skipped: true}, nil
	}
	data, genOK, err := generateCompletionBytes(ctx, r, spec, bin, pathEnv)
	if err != nil {
		return completionOutcome{}, err
	}
	if !genOK || len(data) == 0 {
		return completionOutcome{tool: spec.tool, failed: true}, nil
	}
	stage := filepath.Join(tmpDir, spec.tool+".fish")
	if err := os.WriteFile(stage, data, 0o644); err != nil { //nolint:gosec // G306: public completion script
		return completionOutcome{}, err
	}
	chk, err := r.Run(ctx, []string{fishBin, "--no-config", "--no-execute", stage}, runner.RunOptions{
		Timeout: completionTimeout,
		Check:   false,
	})
	if err != nil {
		if errors.Is(err, context.Canceled) || ctx.Err() != nil {
			if ctx.Err() != nil {
				return completionOutcome{}, ctx.Err()
			}
			return completionOutcome{}, err
		}
		return completionOutcome{tool: spec.tool, failed: true}, nil
	}
	if chk.ReturnCode != 0 {
		return completionOutcome{tool: spec.tool, failed: true}, nil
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

// RunCompletions generates and syntax-checks Fish completion files for installed CLI tools.
func RunCompletions(ctx context.Context, r runner.Runner, home string, checkOnly bool, stdout io.Writer) error {
	resolvedHome, err := fsx.ResolveHome(home)
	if err != nil {
		return err
	}
	fishBin, ok := r.Which("fish")
	if !ok {
		return errs.New(errs.CodeMissingTool, "required tools are missing: fish")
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
		keep[res.tool+".fish"] = struct{}{}
		if res.skipped {
			_, _ = fmt.Fprintf(stdout, "  ○ %s is not installed or active, skipping\n", res.tool)
			continue
		}
		if res.failed {
			_, _ = fmt.Fprintf(stdout, "  ✗ Failed: %s\n", res.tool)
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
		return errs.New(errs.CodeRuntime, "one or more Fish completion generators failed")
	}
	return nil
}
