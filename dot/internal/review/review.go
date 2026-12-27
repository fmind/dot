// Package review runs structured headless agy reviews with preflight checks and fail-closed validation.
package review

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"time"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
)

var (
	verdictRank = map[string]int{
		"PASS":   0,
		"REVISE": 1,
		"BLOCK":  2,
	}
	validVerdicts = map[string]bool{
		"PASS":   true,
		"REVISE": true,
		"BLOCK":  true,
	}
)

func validatePayload(raw string) (map[string]any, error) { //allow:dynamic-map validates reviewer output against caller-supplied JSON schema
	var parsed any
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return nil, fmt.Errorf("invalid JSON in agy output: %w", err)
	}
	payload, ok := parsed.(map[string]any) //allow:dynamic-map validates reviewer output against caller-supplied JSON schema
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
	structured, ok := payload["structured_output"].(map[string]any) //allow:dynamic-map validates reviewer output against caller-supplied JSON schema
	if !ok {
		return nil, errors.New("agy review missing valid structured_output.verdict")
	}
	verdict, _ := structured["verdict"].(string)
	if !validVerdicts[verdict] {
		return nil, errors.New("agy review missing valid structured_output.verdict")
	}
	return structured, nil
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

func prepareCodeRun(ctx context.Context, state *app.State, opts Options, cwd, workDir string) (settingsJSON, prompt, runCwd, resolvedBase string, err error) {
	repoRoot, err := findRepoRoot(ctx, state.Runner, cwd)
	if err != nil {
		return "", "", "", "", err
	}
	if err := preflightCheck(cwd, repoRoot, opts.AllowRepoMCP); err != nil {
		return "", "", "", "", err
	}
	if !opts.SkipContextCheck {
		home, err := state.ResolveHome()
		if err != nil {
			return "", "", "", "", err
		}
		if err := checkContextBudget(repoRoot, home); err != nil {
			return "", "", "", "", err
		}
	}
	resolvedBase, err = captureEvidence(ctx, state.Runner, repoRoot, workDir, opts.Base)
	if err != nil {
		return "", "", "", "", err
	}
	prompt = opts.Prompt
	if prompt == "" {
		scope := ""
		if resolvedBase != "" {
			scope = fmt.Sprintf(" (diff base: %s -> %s)", opts.Base, resolvedBase)
		}
		prompt = fmt.Sprintf(
			"Read %s (diff%s), %s (status), %s (tracked files), and referenced files under %s using absolute paths against your Audit Rubric. Root docs present: %s.",
			filepath.Join(workDir, "working.diff"),
			scope,
			filepath.Join(workDir, "files.txt"),
			filepath.Join(workDir, "manifest.txt"),
			repoRoot,
			presentRootDocs(repoRoot),
		)
	}
	home, err := state.ResolveHome()
	if err != nil {
		return "", "", "", "", err
	}
	settingsJSON, err = buildSettingsWithDeny(home, nil)
	if err != nil {
		return "", "", "", "", err
	}
	return settingsJSON, prompt, repoRoot, resolvedBase, nil
}

func prepareFactcheckRun(state *app.State, opts Options, workDir string) (settingsJSON, prompt, runCwd string, err error) {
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

func runSingleAgent(ctx context.Context, state *app.State, opts Options, agent, settingsJSON, schemaPath, prompt, workDir, runCwd string, timeout time.Duration) (map[string]any, error) { //allow:dynamic-map validates reviewer output against caller-supplied JSON schema
	agentOpts := opts
	agentOpts.Agent = agent
	args := buildAgyArgs(agentOpts, settingsJSON, schemaPath, prompt, workDir)
	res, err := state.Runner.Run(ctx, args, runner.RunOptions{
		Dir:     runCwd,
		Timeout: timeout + 60*time.Second,
		Check:   false,
	})
	if err != nil {
		return nil, err
	}
	if res.ReturnCode != 0 {
		return nil, formatAgyFailure(res.ReturnCode, res.Stdout, res.Stderr)
	}
	return validatePayload(res.Stdout)
}

func worstVerdict(results []map[string]any) string { //allow:dynamic-map validates reviewer output against caller-supplied JSON schema
	overall := "PASS"
	for _, r := range results {
		v, _ := r["verdict"].(string)
		if verdictRank[v] > verdictRank[overall] {
			overall = v
		}
	}
	return overall
}

func evidenceSizeBytes(mode, workDir string) int64 {
	name := "working.diff"
	if mode == "factcheck" {
		name = "extract.md"
	}
	if info, err := os.Stat(filepath.Join(workDir, name)); err == nil {
		return info.Size()
	}
	return 0
}

func runDryRun(state *app.State, opts Options, settingsJSON, schemaPath, prompt, workDir, runCwd, resolvedBase string) error {
	cmds := make([][]string, len(opts.Agents))
	for i, agent := range opts.Agents {
		agentOpts := opts
		agentOpts.Agent = agent
		cmds[i] = buildAgyArgs(agentOpts, settingsJSON, schemaPath, prompt, workDir)
	}
	return writeDryRunOutput(state, opts, dryRunReport{
		Mode:          "dry_run",
		ReviewMode:    opts.Mode,
		Cwd:           runCwd,
		Model:         opts.Model,
		Effort:        opts.Effort,
		Timeout:       opts.Timeout,
		Agents:        opts.Agents,
		Base:          opts.Base,
		ResolvedBase:  resolvedBase,
		EvidenceBytes: evidenceSizeBytes(opts.Mode, workDir),
		Commands:      cmds,
	})
}

func checkFailOn(failOn, overall string) error {
	threshold := 0
	switch failOn {
	case "revise":
		threshold = verdictRank["REVISE"]
	case "block":
		threshold = verdictRank["BLOCK"]
	}
	if threshold > 0 && verdictRank[overall] >= threshold {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}

func executeSingleAndRender(ctx context.Context, state *app.State, opts Options, settingsJSON, schemaPath, prompt, workDir, runCwd string, timeout time.Duration) error {
	verdict, err := runSingleAgent(ctx, state, opts, opts.Agents[0], settingsJSON, schemaPath, prompt, workDir, runCwd, timeout)
	if err != nil {
		return err
	}
	if opts.AsJSON {
		if err := report.WriteJSON(state.Stdout, verdict); err != nil {
			return err
		}
	} else if err := writeSingleReviewText(state, opts.Agents[0], verdict, opts.Quiet); err != nil {
		return err
	}
	overall, _ := verdict["verdict"].(string)
	return checkFailOn(opts.FailOn, overall)
}

func executeAndRender(ctx context.Context, state *app.State, opts Options, settingsJSON, schemaPath, prompt, workDir, runCwd string, timeout time.Duration) error {
	if len(opts.Agents) == 1 {
		return executeSingleAndRender(ctx, state, opts, settingsJSON, schemaPath, prompt, workDir, runCwd, timeout)
	}

	results, err := runner.RunParallel(ctx, len(opts.Agents), opts.Agents, func(c context.Context, agent string) (map[string]any, error) { //allow:dynamic-map validates reviewer output against caller-supplied JSON schema
		out, aerr := runSingleAgent(c, state, opts, agent, settingsJSON, schemaPath, prompt, workDir, runCwd, timeout)
		if aerr != nil {
			return nil, fmt.Errorf("%s: %w", agent, aerr)
		}
		return out, nil
	})
	if err != nil {
		return err
	}
	agentReports := make([]map[string]any, len(opts.Agents)) //allow:dynamic-map validates reviewer output against caller-supplied JSON schema
	for i, agent := range opts.Agents {
		entry := make(map[string]any, len(results[i])+1) //allow:dynamic-map validates reviewer output against caller-supplied JSON schema
		maps.Copy(entry, results[i])
		entry["agent"] = agent
		agentReports[i] = entry
	}
	overall := worstVerdict(results)
	if opts.AsJSON {
		if err := report.WriteJSON(state.Stdout, struct {
			Verdict string           `json:"verdict"`
			Agents  []map[string]any `json:"agents"` //allow:dynamic-map structured reviewer output obeys external JSON schema
		}{
			Verdict: overall,
			Agents:  agentReports,
		}); err != nil {
			return err
		}
	} else if err := writeMultiReviewText(state, overall, agentReports, opts.Quiet); err != nil {
		return err
	}
	return checkFailOn(opts.FailOn, overall)
}

// Run executes a structured headless agy review (single or parallel multi-agent) and writes a text summary or JSON verdict to stdout.
func Run(ctx context.Context, state *app.State, opts Options) error {
	if err := validateCLIFlags(opts); err != nil {
		return err
	}
	if opts.PrintSchema {
		_, err := state.Stdout.Write(defaultSchema)
		return err
	}
	cfg, err := state.Config()
	if err != nil {
		return err
	}
	opts = applyReviewConfig(opts, cfg.Review)
	opts, timeout, err := normalizeOptions(opts)
	if err != nil {
		return err
	}
	if _, ok := state.Runner.Which("agy"); !ok {
		return errs.NewNotFound("agy executable not found on PATH", "Install Antigravity CLI and verify with `dot doctor`.")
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

	var settingsJSON, prompt, runCwd, resolvedBase string
	if opts.Mode == "code" {
		settingsJSON, prompt, runCwd, resolvedBase, err = prepareCodeRun(ctx, state, opts, cwd, workDir)
	} else {
		settingsJSON, prompt, runCwd, err = prepareFactcheckRun(state, opts, workDir)
	}
	if err != nil {
		return err
	}
	if opts.DryRun {
		return runDryRun(state, opts, settingsJSON, schemaPath, prompt, workDir, runCwd, resolvedBase)
	}
	return executeAndRender(ctx, state, opts, settingsJSON, schemaPath, prompt, workDir, runCwd, timeout)
}
