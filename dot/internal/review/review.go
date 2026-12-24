// Package review runs structured headless agy reviews with preflight checks and fail-closed validation.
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
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	dotcli "github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/contextbudget"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
)

//go:embed review.schema.json
var defaultSchema []byte

const (
	defaultCodeAgent      = "fmind-review-code"
	defaultFactcheckAgent = "fmind-review-factcheck"
	defaultTimeout        = "20m"
	maxTimeoutSeconds     = 24 * 60 * 60
	maxExtractBytes       = 20 * 1024 * 1024
	maxManifestLines      = 2000
	gitTimeout            = 30 * time.Second
)

var rootDocCandidates = []string{"AGENTS.md", "DESIGN.md", "SECURITY.md"}

var (
	timeoutSpecRE = regexp.MustCompile(`^\s*(\d+)\s*([smh]?)\s*$`)
	validEfforts  = map[string]bool{
		"none":   true,
		"low":    true,
		"medium": true,
		"high":   true,
		"xhigh":  true,
		"max":    true,
	}
	effortSuffixes = []string{"-none", "-low", "-medium", "-high", "-xhigh", "-max"}
	validVerdicts  = map[string]bool{
		"PASS":   true,
		"REVISE": true,
		"BLOCK":  true,
	}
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

// Options configures `dot review`.
type Options struct {
	Mode             string
	Agent            string
	Model            string
	Effort           string
	Timeout          string
	Schema           string
	Extract          string
	Prompt           string
	SkipContextCheck bool
	Cwd              string
}

func normalizeOptions(opts Options) (Options, time.Duration, error) {
	if opts.Mode == "" {
		opts.Mode = "code"
	}
	if opts.Mode != "code" && opts.Mode != "factcheck" {
		return opts, 0, errs.NewUsage("invalid --mode: " + opts.Mode + " (expected code or factcheck)")
	}
	opts.Model = strings.TrimSpace(opts.Model)
	if opts.Model == "" {
		return opts, 0, errs.NewUsage("missing required --model flag")
	}
	opts.Effort = strings.TrimSpace(opts.Effort)
	if opts.Effort != "" {
		if !validEfforts[opts.Effort] {
			return opts, 0, errs.NewUsage("invalid --effort: " + opts.Effort + " (expected none, low, medium, high, xhigh, or max)")
		}
		if hasEffortSuffix(opts.Model) {
			return opts, 0, errs.NewUsage("cannot combine --effort with effort-suffixed --model " + opts.Model)
		}
	}
	if opts.Timeout == "" {
		opts.Timeout = defaultTimeout
	}
	canonicalTimeout, timeout, err := parseTimeout(opts.Timeout)
	if err != nil {
		return opts, 0, errs.NewUsage(err.Error())
	}
	opts.Timeout = canonicalTimeout
	if opts.Mode == "code" && opts.Extract != "" {
		return opts, 0, errs.NewUsage("--extract is only valid with --mode factcheck")
	}
	if opts.Mode == "factcheck" && strings.TrimSpace(opts.Extract) == "" {
		return opts, 0, errs.NewUsage("--extract <sanitized-file> is required in factcheck mode")
	}
	if strings.TrimSpace(opts.Agent) == "" {
		if opts.Mode == "factcheck" {
			opts.Agent = defaultFactcheckAgent
		} else {
			opts.Agent = defaultCodeAgent
		}
	}
	return opts, timeout, nil
}

func hasEffortSuffix(model string) bool {
	lower := strings.ToLower(model)
	for _, s := range effortSuffixes {
		if strings.HasSuffix(lower, s) {
			return true
		}
	}
	return false
}

func parseTimeout(spec string) (string, time.Duration, error) {
	m := timeoutSpecRE.FindStringSubmatch(strings.ToLower(spec))
	if m == nil {
		return "", 0, fmt.Errorf("invalid --timeout value: %q", spec)
	}
	n, err := strconv.Atoi(m[1])
	if err != nil || n < 1 {
		return "", 0, fmt.Errorf("--timeout must be >= 1s, got: %q", spec)
	}
	unit := m[2]
	if unit == "" {
		unit = "s"
	}
	var mult int
	switch unit {
	case "s":
		mult = 1
	case "m":
		mult = 60
	case "h":
		mult = 3600
	default:
		return "", 0, fmt.Errorf("invalid --timeout unit: %q", spec)
	}
	if n > maxTimeoutSeconds/mult {
		return "", 0, fmt.Errorf("--timeout must be <= 24h, got: %q", spec)
	}
	return fmt.Sprintf("%d%s", n, unit), time.Duration(n*mult) * time.Second, nil
}

func runGit(ctx context.Context, r runner.Runner, cwd string, args ...string) (runner.CommandResult, error) {
	cmd := make([]string, 0, len(args)+3)
	cmd = append(cmd, "git", "-C", cwd)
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

func findRepoRoot(ctx context.Context, r runner.Runner, start string) (string, error) {
	res, err := runGit(ctx, r, start, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", fmt.Errorf("git rev-parse --show-toplevel failed: %w", err)
	}
	top := strings.TrimRight(res.Stdout, "\r\n")
	if res.ReturnCode != 0 || strings.TrimSpace(top) == "" {
		return "", errors.New("git rev-parse --show-toplevel failed: " + gitErrorDetail(res))
	}
	resolved, err := filepath.EvalSymlinks(top)
	if err != nil {
		return filepath.Clean(top), nil //nolint:nilerr // fall back to reported git root when symlink resolution fails
	}
	return resolved, nil
}

func checkSuspectDir(dir string) error {
	for _, rel := range otherSuspectRelativePaths {
		suspect := filepath.Join(dir, filepath.FromSlash(rel))
		if _, err := os.Lstat(suspect); err == nil {
			return errors.New("refusing untrusted repo agent path: " + suspect)
		}
	}
	for _, root := range customizationRoots {
		rootDir := filepath.Join(dir, root)
		for _, entry := range customizationEntries {
			suspect := filepath.Join(rootDir, entry)
			if _, err := os.Lstat(suspect); err == nil {
				return errors.New("refusing untrusted repo agent path: " + suspect)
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

func preflightCheck(start, repoRoot string) error {
	walk, err := filepath.EvalSymlinks(start)
	if err != nil {
		walk = filepath.Clean(start)
	}
	root, err := filepath.EvalSymlinks(repoRoot)
	if err != nil {
		root = filepath.Clean(repoRoot)
	}
	if err := checkSuspectDir(root); err != nil {
		return err
	}
	if !isWithin(walk, root) {
		return nil
	}
	for {
		if err := checkSuspectDir(walk); err != nil {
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
	var found []string
	for _, name := range rootDocCandidates {
		info, err := os.Stat(filepath.Join(repoRoot, name))
		if err == nil && info.Mode().IsRegular() {
			found = append(found, name)
		}
	}
	if len(found) == 0 {
		return "none"
	}
	return strings.Join(found, ", ")
}

func captureEvidence(ctx context.Context, r runner.Runner, repoRoot, workDir string) error {
	diff, err := runGit(ctx, r, repoRoot, "-c", "core.quotepath=false", "diff", "--no-ext-diff", "--no-textconv", "HEAD")
	if err != nil {
		return fmt.Errorf("git diff failed: %w", err)
	}
	if diff.ReturnCode != 0 {
		diff, err = runGit(ctx, r, repoRoot, "-c", "core.quotepath=false", "diff", "--no-ext-diff", "--no-textconv", "--cached")
		if err != nil {
			return fmt.Errorf("git diff --cached failed: %w", err)
		}
	}
	if diff.ReturnCode != 0 {
		return errors.New("git diff failed: " + gitErrorDetail(diff))
	}
	status, err := runGit(ctx, r, repoRoot, "-c", "core.quotepath=false", "status", "--short")
	if err != nil {
		return fmt.Errorf("git status failed: %w", err)
	}
	if status.ReturnCode != 0 {
		return errors.New("git status failed: " + gitErrorDetail(status))
	}
	manifest, err := runGit(ctx, r, repoRoot, "-c", "core.quotepath=false", "ls-files")
	if err != nil {
		return fmt.Errorf("git ls-files failed: %w", err)
	}
	if manifest.ReturnCode != 0 {
		return errors.New("git ls-files failed: " + gitErrorDetail(manifest))
	}
	if err := os.WriteFile(filepath.Join(workDir, "working.diff"), []byte(diff.Stdout), 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(workDir, "files.txt"), []byte(status.Stdout), 0o600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(workDir, "manifest.txt"), []byte(truncateManifest(manifest.Stdout)), 0o600)
}

func isMacSystemSymlink(p string) bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	resolved, err := filepath.EvalSymlinks(p)
	return err == nil && resolved == "/private"+p
}

func readSafeExtract(rawPath string) ([]byte, error) {
	abs, err := filepath.Abs(rawPath)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return nil, fmt.Errorf("cannot inspect --extract %s: %w", rawPath, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("refusing symlinked --extract file: " + rawPath)
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("--extract must be a regular file: " + rawPath)
	}
	for dir := filepath.Dir(abs); ; dir = filepath.Dir(dir) {
		di, derr := os.Lstat(dir)
		if derr != nil {
			return nil, fmt.Errorf("cannot inspect --extract ancestor %s: %w", dir, derr)
		}
		if di.Mode()&os.ModeSymlink != 0 && !isMacSystemSymlink(dir) {
			return nil, errors.New("refusing --extract under symlinked directory: " + rawPath)
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	f, err := os.OpenFile(abs, os.O_RDONLY|syscall.O_NOFOLLOW, 0) //nolint:gosec // G304: user-supplied --extract path validated against symlinks above
	if err != nil {
		return nil, fmt.Errorf("cannot open --extract %s: %w", rawPath, err)
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		return nil, errors.New("--extract must be a regular file: " + rawPath)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxExtractBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxExtractBytes {
		return nil, fmt.Errorf("--extract exceeds %d bytes limit", maxExtractBytes)
	}
	return data, nil
}

func extractSettingsDeny(data []byte, settingsPath string) ([]string, error) {
	var parsed map[string]any
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, fmt.Errorf("invalid JSON in %s: %w", settingsPath, err)
	}
	perms, ok := parsed["permissions"].(map[string]any)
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

func buildFactcheckSettings(home string) (string, error) {
	settingsPath := filepath.Join(home, ".gemini", "antigravity-cli", "settings.json")
	var baseDeny []string
	data, err := os.ReadFile(settingsPath) //nolint:gosec // G304: fixed path under effective home dir
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("cannot read %s: %w", settingsPath, err)
	}
	if err == nil {
		baseDeny, err = extractSettingsDeny(data, settingsPath)
		if err != nil {
			return "", err
		}
	}
	merged := make([]string, 0, len(baseDeny)+len(factcheckDenyRules))
	merged = append(merged, baseDeny...)
	merged = append(merged, factcheckDenyRules...)
	slices.Sort(merged)
	merged = slices.Compact(merged)
	out, err := json.Marshal(map[string]any{
		"allowNonWorkspaceAccess": false,
		"permissions":             map[string]any{"deny": merged},
	})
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
	abs, err := filepath.Abs(customSchema)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(abs)
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("schema file not found: " + customSchema)
	}
	return abs, nil
}

func validatePayload(raw string) (map[string]any, error) {
	var parsed any
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return nil, fmt.Errorf("invalid JSON in agy output: %w", err)
	}
	payload, ok := parsed.(map[string]any)
	if !ok {
		return nil, errors.New("agy output is not a JSON object")
	}
	status, _ := payload["status"].(string)
	if status != "SUCCESS" {
		return nil, fmt.Errorf("agy review status is %q, expected %q", status, "SUCCESS")
	}
	if payload["finished_reason"] != nil {
		return nil, fmt.Errorf("agy review finished abnormally: %v", payload["finished_reason"])
	}
	if rawDenied, exists := payload["denied_actions"]; exists && rawDenied != nil {
		if denied, ok := rawDenied.([]any); !ok {
			return nil, fmt.Errorf("agy review had invalid denied_actions: %T", rawDenied)
		} else if len(denied) > 0 {
			return nil, fmt.Errorf("agy review had %d denied_actions", len(denied))
		}
	}
	structured, ok := payload["structured_output"].(map[string]any)
	if !ok {
		return nil, errors.New("agy review missing valid structured_output.verdict")
	}
	verdict, _ := structured["verdict"].(string)
	if !validVerdicts[verdict] {
		return nil, errors.New("agy review missing valid structured_output.verdict")
	}
	return structured, nil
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

func buildAgyArgs(opts Options, settingsJSON, schemaPath, prompt, workDir string) []string {
	args := []string{
		"agy",
		"--no-server",
		"--agent", opts.Agent,
		"--model", opts.Model,
	}
	if opts.Effort != "" {
		args = append(args, "--effort", opts.Effort)
	}
	args = append(args,
		"--print-timeout", opts.Timeout,
		"--output-format", "json",
		"--sandbox",
		"--disable-slash-commands",
		"--settings", settingsJSON,
	)
	if opts.Mode == "code" {
		args = append(args, "--add-dir", workDir)
	}
	args = append(args, "--json-schema", schemaPath, "-p", prompt)
	return args
}

func resolveCwd(raw string) (string, error) {
	cwd := raw
	if cwd == "" {
		var err error
		cwd, err = os.Getwd()
		if err != nil {
			return "", err
		}
	}
	if abs, err := filepath.Abs(cwd); err == nil {
		return abs, nil
	}
	return cwd, nil
}

func prepareCodeRun(ctx context.Context, state *dotcli.State, opts Options, cwd, workDir string) (settingsJSON, prompt, runCwd string, err error) {
	repoRoot, err := findRepoRoot(ctx, state.Runner, cwd)
	if err != nil {
		return "", "", "", err
	}
	if err := preflightCheck(cwd, repoRoot); err != nil {
		return "", "", "", err
	}
	if !opts.SkipContextCheck {
		home, err := state.ResolveHome()
		if err != nil {
			return "", "", "", err
		}
		if err := checkContextBudget(repoRoot, home); err != nil {
			return "", "", "", err
		}
	}
	if err := captureEvidence(ctx, state.Runner, repoRoot, workDir); err != nil {
		return "", "", "", err
	}
	prompt = opts.Prompt
	if prompt == "" {
		prompt = fmt.Sprintf(
			"Read %s (diff), %s (status), %s (tracked files), and referenced files under %s using absolute paths against your Audit Rubric. Root docs present: %s.",
			filepath.Join(workDir, "working.diff"),
			filepath.Join(workDir, "files.txt"),
			filepath.Join(workDir, "manifest.txt"),
			repoRoot,
			presentRootDocs(repoRoot),
		)
	}
	return `{"allowNonWorkspaceAccess":false}`, prompt, repoRoot, nil
}

func prepareFactcheckRun(state *dotcli.State, opts Options, workDir string) (settingsJSON, prompt, runCwd string, err error) {
	extractBytes, err := readSafeExtract(opts.Extract)
	if err != nil {
		return "", "", "", err
	}
	target := filepath.Join(workDir, "extract.md")
	if err := os.WriteFile(target, extractBytes, 0o600); err != nil {
		return "", "", "", err
	}
	home, err := state.ResolveHome()
	if err != nil {
		return "", "", "", err
	}
	settingsJSON, err = buildFactcheckSettings(home)
	if err != nil {
		return "", "", "", err
	}
	prompt = opts.Prompt
	if prompt == "" {
		prompt = fmt.Sprintf("Fact-check %s strictly against your Audit Rubric.", target)
	}
	return settingsJSON, prompt, workDir, nil
}

func formatAgyFailure(returnCode int, stdout, stderr string) error {
	detail := runner.DiagnosticLine(stderr, 400)
	if detail == "" {
		detail = runner.DiagnosticLine(stdout, 400)
	}
	return fmt.Errorf("agy exited with status %d: %s", returnCode, detail)
}

// Run executes a structured headless agy review and writes the validated verdict JSON to stdout.
func Run(ctx context.Context, state *dotcli.State, opts Options) error {
	opts, timeout, err := normalizeOptions(opts)
	if err != nil {
		return err
	}
	if _, ok := state.Runner.Which("agy"); !ok {
		return errors.New("agy executable not found on PATH")
	}
	cwd, err := resolveCwd(opts.Cwd)
	if err != nil {
		return err
	}
	workDir, err := makeWorkDir(opts.Mode)
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(workDir) }()

	schemaPath, err := resolveSchemaPath(opts.Schema, workDir)
	if err != nil {
		return err
	}

	var settingsJSON, prompt, runCwd string
	if opts.Mode == "code" {
		settingsJSON, prompt, runCwd, err = prepareCodeRun(ctx, state, opts, cwd, workDir)
	} else {
		settingsJSON, prompt, runCwd, err = prepareFactcheckRun(state, opts, workDir)
	}
	if err != nil {
		return err
	}

	args := buildAgyArgs(opts, settingsJSON, schemaPath, prompt, workDir)
	res, err := state.Runner.Run(ctx, args, runner.RunOptions{
		Dir:     runCwd,
		Timeout: timeout + 60*time.Second,
		Check:   false,
	})
	if err != nil {
		return err
	}
	if res.ReturnCode != 0 {
		return formatAgyFailure(res.ReturnCode, res.Stdout, res.Stderr)
	}
	verdict, err := validatePayload(res.Stdout)
	if err != nil {
		return err
	}
	return report.WriteJSON(state.Stdout, verdict)
}
