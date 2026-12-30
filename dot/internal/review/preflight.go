package review

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/contextbudget"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/repo"
)

const (
	maxExtractBytes   = 20 * 1024 * 1024
	maxMCPConfigBytes = 1024 * 1024
)

var (
	customizationRoots = []string{
		".agents",
		".agent",
		"_agents",
		"_agent",
		".gemini",
	}
	customizationEntries = []string{
		"agents",
		"agents.json",
		"config.json",
		"hooks.json",
		"mcp_config.json",
		"rules",
		"rules.json",
		"settings.json",
		"skills.json",
		"workflows",
		"workflows.json",
	}
	otherSuspectRelativePaths = []string{
		".github/agents",
		".pi/agents",
	}
)

func findRepoRoot(ctx context.Context, state *app.State, start string) (string, error) {
	top, err := repo.GitRoot(ctx, state, start)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(top)
	if err != nil {
		return filepath.Clean(top), nil //nolint:nilerr // fall back to reported git root when symlink resolution fails
	}
	return resolved, nil
}

func validateRepoMCPConfig(agentsDir, mcpPath string) error {
	dirInfo, err := os.Lstat(agentsDir)
	if err != nil {
		return fmt.Errorf("refusing unreadable repo agent path %s: %w", agentsDir, err)
	}
	if dirInfo.Mode()&os.ModeSymlink != 0 || !dirInfo.IsDir() {
		return errors.New("refusing untrusted repo agent path: " + agentsDir)
	}
	info, err := os.Lstat(mcpPath)
	if err != nil {
		return fmt.Errorf("refusing unreadable repo agent path %s: %w", mcpPath, err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return errors.New("refusing untrusted repo agent path: " + mcpPath)
	}
	f, err := fsx.OpenRegularNoFollow(mcpPath, "repo agent path")
	if err != nil {
		return fmt.Errorf("refusing unreadable repo agent path %s: %w", mcpPath, err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxMCPConfigBytes+1))
	if err != nil {
		return fmt.Errorf("refusing unreadable repo agent path %s: %w", mcpPath, err)
	}
	if len(data) > maxMCPConfigBytes {
		return fmt.Errorf("refusing oversized repo agent path: %s", mcpPath)
	}
	var parsed jsontext.Value
	if err := json.Unmarshal(data, &parsed); err != nil || parsed.Kind() != '{' {
		return errors.New("refusing invalid JSON in repo agent path: " + mcpPath)
	}
	return nil
}

func checkCustomizationEntry(root, rootDir, entry string, allowRootMCP bool) error {
	suspect := filepath.Join(rootDir, entry)
	if _, err := os.Lstat(suspect); err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			return nil
		}
		return fmt.Errorf("refusing unreadable repo agent path %s: %w", suspect, err)
	}
	if root == ".agents" && entry == "mcp_config.json" {
		if allowRootMCP {
			return validateRepoMCPConfig(rootDir, suspect)
		}
		return errs.NewConflict("refusing untrusted repo agent path: "+suspect, "Re-run with --allow-repo-mcp only if you trust .agents/mcp_config.json.")
	}
	return errors.New("refusing untrusted repo agent path: " + suspect)
}

func checkCustomizationRoot(dir, root string, allowRootMCP bool) error {
	rootDir := filepath.Join(dir, root)
	rootInfo, err := os.Lstat(rootDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			return nil
		}
		return fmt.Errorf("refusing unreadable repo agent path %s: %w", rootDir, err)
	}
	if rootInfo.Mode()&os.ModeSymlink != 0 {
		return errors.New("refusing untrusted repo agent path: " + rootDir)
	}
	for _, entry := range customizationEntries {
		if err := checkCustomizationEntry(root, rootDir, entry, allowRootMCP); err != nil {
			return err
		}
	}
	entries, err := os.ReadDir(rootDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			return nil
		}
		return fmt.Errorf("refusing unreadable repo agent path %s: %w", rootDir, err)
	}
	for _, e := range entries {
		if strings.HasPrefix(strings.ToLower(e.Name()), "plugins") {
			return errors.New("refusing untrusted repo agent path: " + filepath.Join(rootDir, e.Name()))
		}
	}
	return nil
}

func checkSuspectDir(dir string, allowRootMCP bool) error {
	for _, rel := range otherSuspectRelativePaths {
		suspect := filepath.Join(dir, filepath.FromSlash(rel))
		if _, err := os.Lstat(suspect); err == nil {
			return errors.New("refusing untrusted repo agent path: " + suspect)
		} else if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR) {
			return fmt.Errorf("refusing unreadable repo agent path %s: %w", suspect, err)
		}
	}
	for _, root := range customizationRoots {
		if err := checkCustomizationRoot(dir, root, allowRootMCP); err != nil {
			return err
		}
	}
	return nil
}

func preflightCheck(start, repoRoot string, allowRepoMCP bool) error {
	walk, err := filepath.EvalSymlinks(start)
	if err != nil {
		walk = filepath.Clean(start)
	}
	root, err := filepath.EvalSymlinks(repoRoot)
	if err != nil {
		root = filepath.Clean(repoRoot)
	}
	if !fsx.IsWithin(root, walk) {
		return checkSuspectDir(root, allowRepoMCP)
	}
	for {
		if err := checkSuspectDir(walk, allowRepoMCP && walk == root); err != nil {
			return err
		}
		parent := filepath.Dir(walk)
		if walk == root || parent == walk {
			break
		}
		walk = parent
	}
	return nil
}

func checkContextBudget(ctx context.Context, repoRoot, home string) error {
	rep, err := contextbudget.BuildReport(ctx, repoRoot, "", "", home)
	if err != nil {
		return errors.New("dot context --check failed: " + err.Error())
	}
	if rep.Passed {
		return nil
	}
	return errors.New("dot context --check failed: " + strings.Join(rep.FailureReasons("global", "local"), ", "))
}

func readSafeExtract(rawPath string) ([]byte, error) {
	data, err := fsx.ReadRegularSafe(rawPath, "--extract", maxExtractBytes)
	if err != nil {
		if errors.Is(err, fsx.ErrTooLarge) {
			return nil, fmt.Errorf("--extract exceeds %d bytes limit", maxExtractBytes)
		}
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("cannot inspect --extract %s: %w", rawPath, err)
		}
		return nil, err
	}
	return data, nil
}
