package review

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/fmind/dot/dot/internal/contextbudget"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/runner"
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
	}
	customizationEntries = []string{
		"agents",
		"agents.json",
		"hooks.json",
		"mcp_config.json",
	}
	otherSuspectRelativePaths = []string{
		".gemini/config.json",
		".github/agents",
		".pi/agents",
	}
)

func findRepoRoot(ctx context.Context, r runner.Runner, start string) (string, error) {
	res, err := runGit(ctx, r, start, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", fmt.Errorf("git rev-parse --show-toplevel failed: %w", err)
	}
	top := strings.TrimRight(res.Stdout, "\r\n")
	if res.ReturnCode != 0 || strings.TrimSpace(top) == "" {
		detail := gitErrorDetail(res)
		if strings.Contains(strings.ToLower(detail), "not a git repository") {
			return "", &errs.NotGitWorkTreeError{Path: start}
		}
		return "", errors.New("git rev-parse --show-toplevel failed: " + detail)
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
	var parsed map[string]any //allow:dynamic-map decodes external CLI JSON preflight payload
	if err := json.Unmarshal(data, &parsed); err != nil || parsed == nil {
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
		rootDir := filepath.Join(dir, root)
		for _, entry := range customizationEntries {
			if err := checkCustomizationEntry(root, rootDir, entry, allowRootMCP); err != nil {
				return err
			}
		}
		entries, err := os.ReadDir(rootDir)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
				continue
			}
			return fmt.Errorf("refusing unreadable repo agent path %s: %w", rootDir, err)
		}
		for _, e := range entries {
			if strings.HasPrefix(strings.ToLower(e.Name()), "plugins") {
				return errors.New("refusing untrusted repo agent path: " + filepath.Join(rootDir, e.Name()))
			}
		}
	}
	return nil
}

func isWithin(path, root string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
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
	if !isWithin(walk, root) {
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

func checkContextBudget(repoRoot, home string) error {
	rep, err := contextbudget.BuildReport(repoRoot, "", "", home)
	if err != nil {
		return errors.New("dot context --check failed: " + err.Error())
	}
	if rep.Passed {
		return nil
	}
	var reasons []string
	for _, sc := range []string{"global", "local"} {
		if b := rep.Budgets[sc]; !b.Passed {
			reasons = append(reasons, fmt.Sprintf("%s context %d >= %d", sc, b.EstimatedTokens, b.LimitExclusive))
		}
		if b := rep.SubagentBudgets[sc]; !b.Passed {
			reasons = append(reasons, fmt.Sprintf("%s subagents %d >= %d", sc, b.EstimatedTokens, b.LimitExclusive))
		}
	}
	if len(rep.Duplicates) > 0 {
		reasons = append(reasons, fmt.Sprintf("%d duplicate skill(s)", len(rep.Duplicates)))
	}
	if len(rep.DuplicateSubagents) > 0 {
		reasons = append(reasons, fmt.Sprintf("%d duplicate subagent(s)", len(rep.DuplicateSubagents)))
	}
	return errors.New("dot context --check failed: " + strings.Join(reasons, ", "))
}

func readSafeExtract(rawPath string) ([]byte, error) {
	data, err := fsx.ReadRegularSafe(rawPath, "--extract", maxExtractBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("cannot inspect --extract %s: %w", rawPath, err)
		}
		return nil, err
	}
	if len(data) > maxExtractBytes {
		return nil, fmt.Errorf("--extract exceeds %d bytes limit", maxExtractBytes)
	}
	return data, nil
}
