package review

import (
	"context"
	_ "embed"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/policy"
	"github.com/fmind/dot/dot/internal/runner"
)

//go:embed review.schema.json
var defaultSchema []byte

const (
	maxManifestLines    = 2000
	maxAgySettingsBytes = 1024 * 1024
	gitTimeout          = 30 * time.Second
)

var (
	rootDocCandidates = []string{"AGENTS.md", "DESIGN.md", "SECURITY.md"}
	// Exclude lockfiles from diff bodies while keeping files.txt unfiltered for awareness.
	reviewDiffPathspecs = []string{
		".",
		":(exclude,glob)**/Cargo.lock",
		":(exclude,glob)**/aube-lock.yaml",
		":(exclude,glob)**/bun.lock",
		":(exclude,glob)**/flake.lock",
		":(exclude,glob)**/go.sum",
		":(exclude,glob)**/lazy-lock.json",
		":(exclude,glob)**/mise.lock",
		":(exclude,glob)**/package-lock.json",
		":(exclude,glob)**/pnpm-lock.yaml",
		":(exclude,glob)**/uv.lock",
		":(exclude,glob)**/yarn.lock",
	}
	factcheckDenyRules = []string{
		"read_url(localhost)",
		"execute_url(localhost)",
		"read_url(127.0.0.1)",
		"execute_url(127.0.0.1)",
		"read_url([::1])",
		"execute_url([::1])",
		"read_url(0.0.0.0)",
		"execute_url(0.0.0.0)",
		"read_url(169.254.169.254)",
		"execute_url(169.254.169.254)",
		"read_url(metadata.google.internal)",
		"execute_url(metadata.google.internal)",
	}
)

func runGit(ctx context.Context, r runner.Runner, cwd string, args ...string) (runner.CommandResult, error) {
	cmd := make([]string, 0, len(args)+9)
	cmd = append(cmd, "git", "-c", "core.fsmonitor=false", "-c", "core.untrackedCache=false", "-c", "core.pager=cat", "-C", cwd)
	cmd = append(cmd, args...)
	return r.Run(ctx, cmd, runner.RunOptions{
		UnsetEnv: runner.LocalGitEnvVars(),
		Timeout:  gitTimeout,
		Check:    false,
	})
}

func gitErrorDetail(res runner.CommandResult) string {
	detail := runner.DiagnosticLine(res.Stderr, 160)
	if detail == "" {
		detail = runner.DiagnosticLine(res.Stdout, 160)
	}
	if detail == "" {
		return fmt.Sprintf("exit %d", res.ReturnCode)
	}
	return detail
}

func truncateManifest(raw string) string {
	trimmed := strings.TrimRight(raw, "\n")
	if trimmed == "" {
		return ""
	}
	lines := strings.Split(trimmed, "\n")
	if len(lines) <= maxManifestLines {
		return strings.Join(lines, "\n") + "\n"
	}
	return fmt.Sprintf("%s\n# ... truncated after %d tracked files\n", strings.Join(lines[:maxManifestLines], "\n"), maxManifestLines)
}

func presentRootDocs(repoRoot string) string {
	root, err := os.OpenRoot(repoRoot)
	if err != nil {
		return "none"
	}
	defer func() { _ = root.Close() }()
	var found []string
	for _, name := range rootDocCandidates {
		info, err := root.Stat(name)
		if err == nil && info.Mode().IsRegular() {
			found = append(found, name)
		}
	}
	if len(found) == 0 {
		return "none"
	}
	return strings.Join(found, ", ")
}

func resolveBaseDiffRef(ctx context.Context, r runner.Runner, repoRoot, base string) (string, error) {
	mb, err := runGit(ctx, r, repoRoot, "merge-base", base, "HEAD")
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return "", cerr
		}
		return base, nil
	}
	if mb.ReturnCode == 0 {
		if trimmed := strings.TrimSpace(mb.Stdout); trimmed != "" {
			return trimmed, nil
		}
	}
	return base, nil
}

func captureBaseDiff(ctx context.Context, r runner.Runner, repoRoot, base string) (diff, status runner.CommandResult, resolvedBase string, err error) {
	resolvedBase, err = resolveBaseDiffRef(ctx, r, repoRoot, base)
	if err != nil {
		return diff, status, "", err
	}
	diffArgs := append([]string{"-c", "core.quotepath=false", "diff", "--no-ext-diff", "--no-textconv", resolvedBase, "--"}, reviewDiffPathspecs...)
	diff, err = runGit(ctx, r, repoRoot, diffArgs...)
	if err != nil {
		return diff, status, "", fmt.Errorf("git diff failed: %w", err)
	}
	if diff.ReturnCode != 0 {
		return diff, status, "", errors.New("git diff failed: " + gitErrorDetail(diff))
	}
	status, err = runGit(ctx, r, repoRoot, "-c", "core.quotepath=false", "diff", "--no-ext-diff", "--no-textconv", "--name-status", resolvedBase)
	if err != nil {
		return diff, status, "", fmt.Errorf("git diff --name-status failed: %w", err)
	}
	if status.ReturnCode != 0 {
		return diff, status, "", errors.New("git diff --name-status failed: " + gitErrorDetail(status))
	}
	return diff, status, resolvedBase, nil
}

func isUnbornHead(ctx context.Context, r runner.Runner, repoRoot string) (bool, error) {
	headCheck, cerr := runGit(ctx, r, repoRoot, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if cerr != nil {
		if cancelErr := runner.CanceledErr(ctx, cerr); cancelErr != nil {
			return false, cancelErr
		}
		return false, nil
	}
	return headCheck.ReturnCode == 1, nil
}

func captureHeadDiff(ctx context.Context, r runner.Runner, repoRoot string) (diff, status runner.CommandResult, err error) {
	headArgs := append([]string{"-c", "core.quotepath=false", "diff", "--no-ext-diff", "--no-textconv", "HEAD", "--"}, reviewDiffPathspecs...)
	diff, err = runGit(ctx, r, repoRoot, headArgs...)
	if err != nil {
		return diff, status, fmt.Errorf("git diff failed: %w", err)
	}
	if diff.ReturnCode != 0 {
		// Only fall back to --cached when HEAD is genuinely unborn (no commits yet).
		unborn, uerr := isUnbornHead(ctx, r, repoRoot)
		if uerr != nil {
			return diff, status, uerr
		}
		if !unborn {
			return diff, status, errors.New("git diff failed: " + gitErrorDetail(diff))
		}
		cachedArgs := append([]string{"-c", "core.quotepath=false", "diff", "--no-ext-diff", "--no-textconv", "--cached", "--"}, reviewDiffPathspecs...)
		diff, err = runGit(ctx, r, repoRoot, cachedArgs...)
		if err != nil {
			return diff, status, fmt.Errorf("git diff --cached failed: %w", err)
		}
	}
	if diff.ReturnCode != 0 {
		return diff, status, errors.New("git diff failed: " + gitErrorDetail(diff))
	}
	status, err = runGit(ctx, r, repoRoot, "-c", "core.quotepath=false", "status", "--short")
	if err != nil {
		return diff, status, fmt.Errorf("git status failed: %w", err)
	}
	if status.ReturnCode != 0 {
		return diff, status, errors.New("git status failed: " + gitErrorDetail(status))
	}
	return diff, status, nil
}

func captureEvidence(ctx context.Context, r runner.Runner, repoRoot, workDir, base string) (string, error) {
	var diff, status runner.CommandResult
	var resolvedBase string
	var err error
	if base != "" {
		diff, status, resolvedBase, err = captureBaseDiff(ctx, r, repoRoot, base)
	} else {
		diff, status, err = captureHeadDiff(ctx, r, repoRoot)
	}
	if err != nil {
		return "", err
	}
	manifest, err := runGit(ctx, r, repoRoot, "-c", "core.quotepath=false", "ls-files")
	if err != nil {
		return "", fmt.Errorf("git ls-files failed: %w", err)
	}
	if manifest.ReturnCode != 0 {
		return "", errors.New("git ls-files failed: " + gitErrorDetail(manifest))
	}
	if err := os.WriteFile(filepath.Join(workDir, "working.diff"), []byte(diff.Stdout), 0o600); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(workDir, "files.txt"), []byte(status.Stdout), 0o600); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(workDir, "manifest.txt"), []byte(truncateManifest(manifest.Stdout)), 0o600); err != nil {
		return "", err
	}
	return resolvedBase, nil
}

func extractSettingsDeny(data []byte, settingsPath string) ([]string, error) {
	var parsed map[string]any //allow:dynamic-map merges arbitrary host settings.json objects
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, fmt.Errorf("invalid JSON in %s: %w", settingsPath, err)
	}
	perms, ok := parsed["permissions"].(map[string]any) //allow:dynamic-map merges arbitrary host settings.json objects
	if !ok {
		return nil, nil
	}
	rawDeny, ok := perms["deny"].([]any)
	if !ok {
		return nil, nil
	}
	deny := make([]string, 0, len(rawDeny))
	for _, item := range rawDeny {
		if s, ok := item.(string); ok {
			deny = append(deny, s)
		}
	}
	return deny, nil
}

func readAgySettingsDeny(home string) ([]string, error) {
	settingsPath := filepath.Join(home, ".gemini", "antigravity-cli", "settings.json")
	if err := fsx.RejectSymlinkPath(settingsPath, home, "antigravity settings"); err != nil {
		return nil, err
	}
	f, err := fsx.OpenRegularNoFollow(settingsPath, "antigravity settings")
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("cannot read %s: %w", settingsPath, err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxAgySettingsBytes+1))
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", settingsPath, err)
	}
	if len(data) > maxAgySettingsBytes {
		return nil, fmt.Errorf("cannot read %s: exceeds 1 MiB limit", settingsPath)
	}
	return extractSettingsDeny(data, settingsPath)
}

func buildSettingsWithDeny(home string, extraDeny []string) (string, error) {
	baseDeny, err := readAgySettingsDeny(home)
	if err != nil {
		return "", err
	}
	floor := policy.ExpandAntigravityDenyRules(home)
	merged := make([]string, 0, len(floor)+len(baseDeny)+len(extraDeny))
	merged = append(merged, floor...)
	merged = append(merged, baseDeny...)
	merged = append(merged, extraDeny...)
	slices.Sort(merged)
	merged = slices.Compact(merged)
	type denyPermissions struct {
		Deny []string `json:"deny"`
	}
	outMap := struct {
		AllowNonWorkspaceAccess bool            `json:"allowNonWorkspaceAccess"`
		Permissions             denyPermissions `json:"permissions"`
	}{
		AllowNonWorkspaceAccess: false,
		Permissions:             denyPermissions{Deny: merged},
	}
	out, err := json.Marshal(outMap)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func buildFactcheckSettings(home string) (string, error) {
	return buildSettingsWithDeny(home, factcheckDenyRules)
}

func resolveSchemaPath(customSchema, workDir string) (string, error) {
	if strings.TrimSpace(customSchema) == "" {
		path := filepath.Join(workDir, "review.schema.json")
		if err := os.WriteFile(path, defaultSchema, 0o600); err != nil {
			return "", err
		}
		return path, nil
	}
	data, err := fsx.ReadRegularSafe(customSchema, "schema file", maxAgySettingsBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", errors.New("schema file not found: " + customSchema)
		}
		return "", fmt.Errorf("invalid schema file %s: %w", customSchema, err)
	}
	if len(data) > maxAgySettingsBytes {
		return "", fmt.Errorf("schema file exceeds 1 MiB limit: %s", customSchema)
	}
	var obj map[string]any //allow:dynamic-map merges arbitrary host settings.json objects
	if err := json.Unmarshal(data, &obj); err != nil || obj == nil {
		return "", fmt.Errorf("schema file must be a valid JSON object: %s", customSchema)
	}
	abs, err := fsx.RejectSymlinkChain(customSchema, "schema file")
	if err != nil {
		return "", err
	}
	return abs, nil
}

func makeWorkDir(mode string) (string, error) {
	base := ""
	if mode == "factcheck" {
		if info, err := os.Stat("/var/tmp"); err == nil && info.IsDir() {
			base = "/var/tmp"
		}
	}
	raw, err := os.MkdirTemp(base, "agy-"+mode+"-*")
	if err != nil {
		return "", err
	}
	if err := os.Chmod(raw, 0o700); err != nil { //nolint:gosec // G302: directory requires owner execute bit for traversal
		_ = os.RemoveAll(raw)
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(raw)
	if err != nil {
		return raw, nil //nolint:nilerr // keep created temp dir when EvalSymlinks fails
	}
	return resolved, nil
}
