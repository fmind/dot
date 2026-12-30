package review

import (
	"context"
	_ "embed"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/policy"
	"github.com/fmind/dot/dot/internal/runner"
)

//go:embed review.schema.json
var defaultSchema []byte

const (
	maxManifestLines     = 2000
	maxAgySettingsBytes  = 1024 * 1024
	maxLockfileDiffBytes = 256 * 1024
	largeDiffWarnBytes   = 512 * 1024
	gitTimeout           = 30 * time.Second
)

var (
	rootDocCandidates = []string{"AGENTS.md", "DESIGN.md", "SECURITY.md"}
	lockfileGlobs     = []string{
		"**/Cargo.lock",
		"**/aube-lock.yaml",
		"**/bun.lock",
		"**/flake.lock",
		"**/go.sum",
		"**/lazy-lock.json",
		"**/mise.lock",
		"**/package-lock.json",
		"**/pnpm-lock.yaml",
		"**/uv.lock",
		"**/yarn.lock",
	}
	// Exclude lockfiles from main working.diff while capturing them separately in lockfiles.diff.
	reviewDiffPathspecs = func() []string {
		out := make([]string, 0, 1+len(lockfileGlobs))
		out = append(out, ".")
		for _, g := range lockfileGlobs {
			out = append(out, ":(exclude,glob)"+g)
		}
		return out
	}()
	lockfileDiffPathspecs = func() []string {
		out := make([]string, 0, len(lockfileGlobs))
		for _, g := range lockfileGlobs {
			out = append(out, ":(glob)"+g)
		}
		return out
	}()
)

func runGit(ctx context.Context, r runner.Runner, cwd string, timeout time.Duration, args ...string) (runner.CommandResult, error) {
	return runner.RunGit(ctx, r, cwd, runner.RunOptions{
		Timeout: timeout,
		Check:   false,
	}, args...)
}

func gitErrorDetail(res runner.CommandResult) string {
	if detail := res.Diagnostic(160); detail != "" {
		return detail
	}
	return fmt.Sprintf("exit %d", res.ReturnCode)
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

func truncateLockfileDiff(raw string) string {
	if len(raw) <= maxLockfileDiffBytes {
		return raw
	}
	cut := raw[:maxLockfileDiffBytes]
	if nl := strings.LastIndexByte(cut, '\n'); nl > 0 {
		cut = cut[:nl+1]
	}
	return cut + fmt.Sprintf("\n# ... truncated lockfile diff after %d KiB\n", maxLockfileDiffBytes/1024)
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

func resolveBaseDiffRef(ctx context.Context, r runner.Runner, repoRoot, base string, timeout time.Duration) (string, error) {
	mb, err := runGit(ctx, r, repoRoot, timeout, "merge-base", base, "HEAD")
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

func captureBaseDiff(ctx context.Context, r runner.Runner, repoRoot, base string, timeout time.Duration) (diff, lockDiff, status runner.CommandResult, resolvedBase string, err error) {
	resolvedBase, err = resolveBaseDiffRef(ctx, r, repoRoot, base, timeout)
	if err != nil {
		return diff, lockDiff, status, "", err
	}
	var untracked runner.CommandResult
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		diffArgs := append([]string{"-c", "core.quotepath=false", "diff", "--no-ext-diff", "--no-textconv", resolvedBase, "--"}, reviewDiffPathspecs...)
		var derr error
		diff, derr = runGit(gctx, r, repoRoot, timeout, diffArgs...)
		if derr != nil {
			return fmt.Errorf("git diff failed: %w", derr)
		}
		if diff.ReturnCode != 0 {
			return errors.New("git diff failed: " + gitErrorDetail(diff))
		}
		return nil
	})
	g.Go(func() error {
		lockArgs := append([]string{"-c", "core.quotepath=false", "diff", "--no-ext-diff", "--no-textconv", resolvedBase, "--"}, lockfileDiffPathspecs...)
		var lerr error
		lockDiff, lerr = runGit(gctx, r, repoRoot, timeout, lockArgs...)
		if lerr != nil {
			return runner.CanceledErr(gctx, lerr)
		}
		return nil
	})
	g.Go(func() error {
		var serr error
		status, serr = runGit(gctx, r, repoRoot, timeout, "-c", "core.quotepath=false", "diff", "--no-ext-diff", "--no-textconv", "--name-status", resolvedBase)
		if serr != nil {
			return fmt.Errorf("git diff --name-status failed: %w", serr)
		}
		if status.ReturnCode != 0 {
			return errors.New("git diff --name-status failed: " + gitErrorDetail(status))
		}
		return nil
	})
	g.Go(func() error {
		var uerr error
		untracked, uerr = runGit(gctx, r, repoRoot, timeout, "-c", "core.quotepath=false", "ls-files", "--others", "--exclude-standard")
		if uerr != nil {
			return runner.CanceledErr(gctx, uerr)
		}
		return nil
	})
	if err := g.Wait(); err != nil {
		return diff, lockDiff, status, "", err
	}
	if untracked.ReturnCode == 0 && strings.TrimSpace(untracked.Stdout) != "" {
		var b strings.Builder
		b.WriteString(status.Stdout)
		if status.Stdout != "" && !strings.HasSuffix(status.Stdout, "\n") {
			b.WriteByte('\n')
		}
		for line := range strings.SplitSeq(strings.TrimRight(untracked.Stdout, "\n"), "\n") {
			if line != "" {
				b.WriteString("??\t" + line + "\n")
			}
		}
		status.Stdout = b.String()
	}
	return diff, lockDiff, status, resolvedBase, nil
}

func isUnbornHead(ctx context.Context, r runner.Runner, repoRoot string, timeout time.Duration) (bool, error) {
	headCheck, cerr := runGit(ctx, r, repoRoot, timeout, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if cerr != nil {
		if cancelErr := runner.CanceledErr(ctx, cerr); cancelErr != nil {
			return false, cancelErr
		}
		return false, nil
	}
	return headCheck.ReturnCode == 1, nil
}

func captureHeadDiff(ctx context.Context, r runner.Runner, repoRoot string, timeout time.Duration) (diff, lockDiff, status runner.CommandResult, err error) {
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		headArgs := append([]string{"-c", "core.quotepath=false", "diff", "--no-ext-diff", "--no-textconv", "HEAD", "--"}, reviewDiffPathspecs...)
		var derr error
		diff, derr = runGit(gctx, r, repoRoot, timeout, headArgs...)
		if derr != nil {
			return fmt.Errorf("git diff failed: %w", derr)
		}
		lockRef := "HEAD"
		if diff.ReturnCode != 0 {
			// Only fall back to --cached when HEAD is genuinely unborn (no commits yet).
			unborn, uerr := isUnbornHead(gctx, r, repoRoot, timeout)
			if uerr != nil {
				return uerr
			}
			if !unborn {
				return errors.New("git diff failed: " + gitErrorDetail(diff))
			}
			lockRef = "--cached"
			cachedArgs := append([]string{"-c", "core.quotepath=false", "diff", "--no-ext-diff", "--no-textconv", "--cached", "--"}, reviewDiffPathspecs...)
			diff, derr = runGit(gctx, r, repoRoot, timeout, cachedArgs...)
			if derr != nil {
				return fmt.Errorf("git diff --cached failed: %w", derr)
			}
		}
		if diff.ReturnCode != 0 {
			return errors.New("git diff failed: " + gitErrorDetail(diff))
		}
		lockArgs := append([]string{"-c", "core.quotepath=false", "diff", "--no-ext-diff", "--no-textconv", lockRef, "--"}, lockfileDiffPathspecs...)
		if ld, lerr := runGit(gctx, r, repoRoot, timeout, lockArgs...); lerr != nil {
			if cerr := runner.CanceledErr(gctx, lerr); cerr != nil {
				return cerr
			}
		} else if ld.ReturnCode == 0 {
			lockDiff = ld
		}
		return nil
	})
	g.Go(func() error {
		var serr error
		status, serr = runGit(gctx, r, repoRoot, timeout, "-c", "core.quotepath=false", "status", "--short")
		if serr != nil {
			return fmt.Errorf("git status failed: %w", serr)
		}
		if status.ReturnCode != 0 {
			return errors.New("git status failed: " + gitErrorDetail(status))
		}
		return nil
	})
	if err := g.Wait(); err != nil {
		return diff, lockDiff, status, err
	}
	return diff, lockDiff, status, nil
}

func captureEvidence(ctx context.Context, r runner.Runner, repoRoot, workDir, base string, timeout time.Duration) (resolvedBase string, hasLockfiles bool, err error) {
	var diff, lockDiff, status, manifest runner.CommandResult
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		var err error
		if base != "" {
			diff, lockDiff, status, resolvedBase, err = captureBaseDiff(gctx, r, repoRoot, base, timeout)
		} else {
			diff, lockDiff, status, err = captureHeadDiff(gctx, r, repoRoot, timeout)
		}
		return err
	})
	g.Go(func() error {
		var err error
		manifest, err = runGit(gctx, r, repoRoot, timeout, "-c", "core.quotepath=false", "ls-files")
		if err != nil {
			return fmt.Errorf("git ls-files failed: %w", err)
		}
		if manifest.ReturnCode != 0 {
			return errors.New("git ls-files failed: " + gitErrorDetail(manifest))
		}
		return nil
	})
	if err := g.Wait(); err != nil {
		return "", false, err
	}
	if err := os.WriteFile(filepath.Join(workDir, "working.diff"), []byte(diff.Stdout), 0o600); err != nil {
		return "", false, err
	}
	if lockDiff.ReturnCode == 0 && strings.TrimSpace(lockDiff.Stdout) != "" {
		hasLockfiles = true
		if err := os.WriteFile(filepath.Join(workDir, "lockfiles.diff"), []byte(truncateLockfileDiff(lockDiff.Stdout)), 0o600); err != nil {
			return "", false, err
		}
	}
	if err := os.WriteFile(filepath.Join(workDir, "files.txt"), []byte(status.Stdout), 0o600); err != nil {
		return "", false, err
	}
	if err := os.WriteFile(filepath.Join(workDir, "manifest.txt"), []byte(truncateManifest(manifest.Stdout)), 0o600); err != nil {
		return "", false, err
	}
	return resolvedBase, hasLockfiles, nil
}

func extractSettingsDeny(data []byte, settingsPath string) ([]string, error) {
	var parsed struct {
		Permissions struct {
			Deny []jsontext.Value `json:"deny"`
		} `json:"permissions"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, fmt.Errorf("invalid JSON in %s: %w", settingsPath, err)
	}
	if len(parsed.Permissions.Deny) == 0 {
		return nil, nil
	}
	deny := make([]string, 0, len(parsed.Permissions.Deny))
	for _, item := range parsed.Permissions.Deny {
		if item.Kind() != '"' {
			continue
		}
		var s string
		if err := json.Unmarshal(item, &s); err != nil {
			return nil, fmt.Errorf("invalid JSON in %s: %w", settingsPath, err)
		}
		deny = append(deny, s)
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

func buildSettingsWithDeny(home string, extraDeny []string, getenv func(string) string) (string, error) {
	baseDeny, err := readAgySettingsDeny(home)
	if err != nil {
		return "", err
	}
	floor := policy.ExpandAntigravityDenyRules(home, getenv)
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
		if errors.Is(err, fsx.ErrTooLarge) {
			return "", fmt.Errorf("schema file exceeds 1 MiB limit: %s", customSchema)
		}
		if errors.Is(err, os.ErrNotExist) {
			return "", errors.New("schema file not found: " + customSchema)
		}
		return "", fmt.Errorf("invalid schema file %s: %w", customSchema, err)
	}
	var obj jsontext.Value
	if err := json.Unmarshal(data, &obj); err != nil || obj.Kind() != '{' {
		return "", fmt.Errorf("schema file must be a valid JSON object: %s", customSchema)
	}
	staged := filepath.Join(workDir, "review.schema.json")
	if err := os.WriteFile(staged, data, 0o600); err != nil {
		return "", err
	}
	return staged, nil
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
	resolved, err := filepath.EvalSymlinks(raw)
	if err != nil {
		return raw, nil //nolint:nilerr // keep created temp dir when EvalSymlinks fails
	}
	return resolved, nil
}
