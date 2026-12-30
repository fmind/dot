// Package review runs structured headless reviews (agy, pi, copilot) with preflight checks and fail-closed validation.
package review

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
)

// ReviewFinding holds one structured finding emitted by a review agent.
type ReviewFinding struct {
	Severity string `json:"severity,omitempty"`
	ID       string `json:"id,omitempty"`
	Rule     string `json:"rule,omitempty"`
	Loc      string `json:"loc,omitempty"`
	Conf     string `json:"conf,omitempty"`
	Issue    string `json:"issue,omitempty"`
	Evidence string `json:"evidence,omitempty"`
	Fix      string `json:"fix,omitempty"`
}

// ReviewVerdict holds the standard structured output of a review agent.
type ReviewVerdict struct {
	Verdict    string          `json:"verdict"`
	Summary    string          `json:"summary"`
	Findings   []ReviewFinding `json:"findings,omitzero"`
	Deletions  []string        `json:"deletions,omitzero"`
	Unverified []string        `json:"unverified,omitzero"`
}

// AgentReview wraps a ReviewVerdict with its verified agent attribution and optional per-agent error.
type AgentReview struct {
	ReviewVerdict

	Agent string `json:"agent"`
	Error string `json:"error,omitempty"`
}

type validatedReview struct {
	verdict ReviewVerdict
	raw     jsontext.Value
}

type agyEnvelope struct {
	Status           string         `json:"status"`
	FinishedReason   jsontext.Value `json:"finished_reason"`
	DeniedActions    jsontext.Value `json:"denied_actions"`
	StructuredOutput jsontext.Value `json:"structured_output"`
}

var verdictRank = map[string]int{
	"PASS":   0,
	"REVISE": 1,
	"BLOCK":  2,
}

func validatePayload(raw string, customSchema bool) (validatedReview, error) {
	dec := jsontext.NewDecoder(strings.NewReader(raw))
	if dec.PeekKind() != '{' {
		if _, err := dec.ReadValue(); err != nil {
			return validatedReview{}, fmt.Errorf("invalid JSON in agy output: %w", err)
		}
		return validatedReview{}, errors.New("agy output is not a JSON object")
	}
	var env agyEnvelope
	if err := json.UnmarshalDecode(dec, &env); err != nil {
		return validatedReview{}, fmt.Errorf("invalid JSON in agy output: %w", err)
	}
	if _, err := dec.ReadToken(); !errors.Is(err, io.EOF) {
		return validatedReview{}, errors.New("invalid JSON in agy output: trailing tokens")
	}
	if env.Status != "SUCCESS" {
		return validatedReview{}, fmt.Errorf("agy review status is %q, expected %q", env.Status, "SUCCESS")
	}
	if len(env.FinishedReason) > 0 && env.FinishedReason.Kind() != 'n' {
		return validatedReview{}, fmt.Errorf("agy review finished abnormally: %s", strings.TrimSpace(string(env.FinishedReason)))
	}
	if len(env.DeniedActions) > 0 && env.DeniedActions.Kind() != 'n' {
		if env.DeniedActions.Kind() != '[' {
			return validatedReview{}, fmt.Errorf("agy review had invalid denied_actions: %s", strings.TrimSpace(string(env.DeniedActions)))
		}
		var denied []jsontext.Value
		if err := json.Unmarshal(env.DeniedActions, &denied); err != nil {
			return validatedReview{}, fmt.Errorf("agy review had invalid denied_actions: %w", err)
		}
		if len(denied) > 0 {
			return validatedReview{}, fmt.Errorf("agy review had %d denied_actions", len(denied))
		}
	}
	return validateStructuredVerdict("agy", env.StructuredOutput, customSchema)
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

func prepareCodeRun(ctx context.Context, state *app.State, opts Options, home, cwd, workDir string) (settingsJSON, prompt, runCwd, resolvedBase string, err error) {
	repoRoot, err := findRepoRoot(ctx, state, cwd)
	if err != nil {
		return "", "", "", "", err
	}
	if err := preflightCheck(cwd, repoRoot, opts.AllowRepoMCP); err != nil {
		return "", "", "", "", err
	}
	if !opts.SkipContextCheck {
		if err := checkContextBudget(ctx, repoRoot, home); err != nil {
			return "", "", "", "", err
		}
	}
	resolvedBase, hasLockfiles, err := captureEvidence(ctx, state.Runner, repoRoot, workDir, opts.Base, state.TimeoutOr(gitTimeout))
	if err != nil {
		return "", "", "", "", err
	}
	prompt = opts.Prompt
	if prompt == "" {
		scope := ""
		if resolvedBase != "" {
			scope = fmt.Sprintf(" (diff base: %s -> %s)", opts.Base, resolvedBase)
		}
		lockNote := ""
		if hasLockfiles {
			lockNote = fmt.Sprintf(", %s (lockfile changes)", filepath.Join(workDir, "lockfiles.diff"))
		}
		prompt = fmt.Sprintf(
			"Read %s (diff%s)%s, %s (status), %s (tracked files), and referenced files under %s using absolute paths against your Audit Rubric. Root docs present: %s.",
			filepath.Join(workDir, "working.diff"),
			scope,
			lockNote,
			filepath.Join(workDir, "files.txt"),
			filepath.Join(workDir, "manifest.txt"),
			repoRoot,
			presentRootDocs(repoRoot),
		)
	}
	if opts.Harness == "agy" {
		settingsJSON, err = buildSettingsWithDeny(home, nil, state.Getenv)
		if err != nil {
			return "", "", "", "", err
		}
	}
	return settingsJSON, prompt, repoRoot, resolvedBase, nil
}

func prepareFactcheckRun(state *app.State, opts Options, home, workDir string) (settingsJSON, prompt, runCwd string, err error) {
	extractBytes, err := readSafeExtract(opts.Extract)
	if err != nil {
		return "", "", "", err
	}
	target := filepath.Join(workDir, "extract.md")
	if err := os.WriteFile(target, extractBytes, 0o600); err != nil {
		return "", "", "", err
	}
	settingsJSON, err = buildSettingsWithDeny(home, nil, state.Getenv)
	if err != nil {
		return "", "", "", err
	}
	prompt = opts.Prompt
	if prompt == "" {
		prompt = fmt.Sprintf("Fact-check %s strictly against your Audit Rubric.", target)
	}
	return settingsJSON, prompt, workDir, nil
}

func formatHarnessFailure(harness string, returnCode int, stdout, stderr string) error {
	res := runner.CommandResult{Stdout: stdout, Stderr: stderr, ReturnCode: returnCode}
	return fmt.Errorf("%s exited with status %d: %s", harness, returnCode, res.Diagnostic(400))
}

func runSingleAgent(ctx context.Context, state *app.State, opts Options, home, agent, settingsJSON, schemaPath, prompt, workDir, runCwd string, timeout time.Duration) (validatedReview, error) {
	args, err := buildHarnessArgs(opts, home, agent, settingsJSON, schemaPath, prompt, workDir, state.Getenv)
	if err != nil {
		return validatedReview{}, err
	}
	res, err := state.Runner.Run(ctx, args, runner.RunOptions{
		Dir:     runCwd,
		Timeout: timeout + 60*time.Second,
		Check:   false,
	})
	if err != nil {
		return validatedReview{}, err
	}
	if res.ReturnCode != 0 {
		return validatedReview{}, formatHarnessFailure(opts.Harness, res.ReturnCode, res.Stdout, res.Stderr)
	}
	return validateHarnessOutput(opts.Harness, res.Stdout, opts.Schema != "")
}

func worstVerdict(results []validatedReview) string {
	overall := "PASS"
	for _, r := range results {
		if verdictRank[r.verdict.Verdict] > verdictRank[overall] {
			overall = r.verdict.Verdict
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

func normalizeVerdictSlices(v ReviewVerdict) ReviewVerdict {
	if v.Findings == nil {
		v.Findings = []ReviewFinding{}
	}
	if v.Deletions == nil {
		v.Deletions = []string{}
	}
	if v.Unverified == nil {
		v.Unverified = []string{}
	}
	return v
}

func injectAgentField(raw jsontext.Value, agent string) (jsontext.Value, error) {
	dec := jsontext.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.ReadToken()
	if err != nil || tok.Kind() != '{' {
		return nil, errors.New("structured_output is not a JSON object")
	}
	var buf bytes.Buffer
	enc := jsontext.NewEncoder(&buf)
	if err := enc.WriteToken(jsontext.BeginObject); err != nil {
		return nil, err
	}
	for dec.PeekKind() != '}' {
		keyTok, err := dec.ReadToken()
		if err != nil {
			return nil, err
		}
		key := keyTok.String()
		val, err := dec.ReadValue()
		if err != nil {
			return nil, err
		}
		if key == "agent" {
			continue
		}
		if err := enc.WriteToken(jsontext.String(key)); err != nil {
			return nil, err
		}
		if err := enc.WriteValue(val); err != nil {
			return nil, err
		}
	}
	if _, err := dec.ReadToken(); err != nil {
		return nil, err
	}
	if err := enc.WriteToken(jsontext.String("agent")); err != nil {
		return nil, err
	}
	if err := enc.WriteToken(jsontext.String(agent)); err != nil {
		return nil, err
	}
	if err := enc.WriteToken(jsontext.EndObject); err != nil {
		return nil, err
	}
	return bytes.TrimSpace(buf.Bytes()), nil
}

func trimVerdictQuiet(v ReviewVerdict) ReviewVerdict {
	v.Deletions = nil
	v.Unverified = nil
	if len(v.Findings) > 0 {
		trimmed := make([]ReviewFinding, len(v.Findings))
		for i, f := range v.Findings {
			f.Evidence = ""
			trimmed[i] = f
		}
		v.Findings = trimmed
	}
	return v
}

func evidenceWarning(mode string, size int64) string {
	if mode == "code" && size > largeDiffWarnBytes {
		return fmt.Sprintf("working.diff is %d KiB (> 512 KiB); review may be slow or truncated, consider splitting or narrowing --base", size/1024)
	}
	return ""
}

func sanitizeDryRunCmd(args []string, workDir string) []string {
	if workDir == "" {
		return args
	}
	out := make([]string, len(args))
	for i, arg := range args {
		out[i] = strings.ReplaceAll(arg, workDir, "<workDir>")
	}
	return out
}

func runDryRun(state *app.State, opts Options, home, settingsJSON, schemaPath, prompt, workDir, runCwd, resolvedBase string) error {
	size := evidenceSizeBytes(opts.Mode, workDir)
	warn := evidenceWarning(opts.Mode, size)
	var cmds [][]string
	if !opts.AsJSON || !opts.Quiet {
		cmds = make([][]string, len(opts.Agents))
		for i, agent := range opts.Agents {
			args, err := buildHarnessArgs(opts, home, agent, settingsJSON, schemaPath, prompt, workDir, state.Getenv)
			if err != nil {
				return err
			}
			cmds[i] = sanitizeDryRunCmd(args, workDir)
		}
	}
	displayCwd := runCwd
	if runCwd == workDir {
		displayCwd = "<workDir>"
	}
	return writeDryRunOutput(state, opts, dryRunReport{
		Mode:            "dry_run",
		Harness:         opts.Harness,
		ReviewMode:      opts.Mode,
		Cwd:             displayCwd,
		Model:           opts.Model,
		Effort:          opts.Effort,
		Timeout:         opts.Timeout,
		Agents:          opts.Agents,
		Base:            opts.Base,
		ResolvedBase:    resolvedBase,
		EvidenceBytes:   size,
		EvidenceWarning: warn,
		Commands:        cmds,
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

func executeSingleAndRender(ctx context.Context, state *app.State, opts Options, home, settingsJSON, schemaPath, prompt, workDir, runCwd string, timeout time.Duration) error {
	res, err := runSingleAgent(ctx, state, opts, home, opts.Agents[0], settingsJSON, schemaPath, prompt, workDir, runCwd, timeout)
	if err != nil {
		return err
	}
	if opts.AsJSON {
		var payload any
		switch {
		case opts.Schema != "":
			payload = res.raw
		case opts.Quiet:
			payload = trimVerdictQuiet(res.verdict)
		default:
			payload = normalizeVerdictSlices(res.verdict)
		}
		if err := report.WriteJSON(state.Stdout, payload); err != nil {
			return err
		}
	} else if err := writeSingleReviewText(state, opts.Agents[0], res.verdict, opts.Quiet); err != nil {
		return err
	}
	return checkFailOn(opts.FailOn, res.verdict.Verdict)
}

type agentOutcome struct {
	res validatedReview
	err error
}

func runMultiAgents(ctx context.Context, state *app.State, opts Options, home, settingsJSON, schemaPath, prompt, workDir, runCwd string, timeout time.Duration) ([]agentOutcome, error) {
	outcomes := make([]agentOutcome, len(opts.Agents))
	var wg sync.WaitGroup
	for i, agent := range opts.Agents {
		wg.Go(func() {
			res, err := runSingleAgent(ctx, state, opts, home, agent, settingsJSON, schemaPath, prompt, workDir, runCwd, timeout)
			outcomes[i] = agentOutcome{res: res, err: err}
		})
	}
	wg.Wait()
	if cerr := ctx.Err(); cerr != nil {
		return nil, cerr
	}
	return outcomes, nil
}

func executeAndRender(ctx context.Context, state *app.State, opts Options, home, settingsJSON, schemaPath, prompt, workDir, runCwd string, timeout time.Duration) error {
	if len(opts.Agents) == 1 {
		return executeSingleAndRender(ctx, state, opts, home, settingsJSON, schemaPath, prompt, workDir, runCwd, timeout)
	}

	outcomes, err := runMultiAgents(ctx, state, opts, home, settingsJSON, schemaPath, prompt, workDir, runCwd, timeout)
	if err != nil {
		return err
	}
	var succeeded []validatedReview
	anyFailed := false
	for _, o := range outcomes {
		if o.err != nil {
			anyFailed = true
		} else {
			succeeded = append(succeeded, o.res)
		}
	}
	overall := "ERROR"
	if len(succeeded) > 0 {
		overall = worstVerdict(succeeded)
	}
	if opts.AsJSON && opts.Schema != "" {
		rawAgents := make([]jsontext.Value, len(opts.Agents))
		for i, agent := range opts.Agents {
			if outcomes[i].err != nil {
				enc, merr := json.Marshal(struct {
					Agent   string `json:"agent"`
					Verdict string `json:"verdict"`
					Error   string `json:"error"`
				}{Agent: agent, Verdict: "ERROR", Error: outcomes[i].err.Error()})
				if merr != nil {
					return merr
				}
				rawAgents[i] = jsontext.Value(enc)
				continue
			}
			entry, ierr := injectAgentField(outcomes[i].res.raw, agent)
			if ierr != nil {
				return ierr
			}
			rawAgents[i] = entry
		}
		if err := report.WriteJSON(state.Stdout, struct {
			Verdict string           `json:"verdict"`
			Agents  []jsontext.Value `json:"agents"`
		}{
			Verdict: overall,
			Agents:  rawAgents,
		}); err != nil {
			return err
		}
		if anyFailed {
			return &errs.SilentExitError{Code: 1}
		}
		return checkFailOn(opts.FailOn, overall)
	}
	agentReports := make([]AgentReview, len(opts.Agents))
	for i, agent := range opts.Agents {
		if outcomes[i].err != nil {
			agentReports[i] = AgentReview{
				Agent:   agent,
				Verdict: "ERROR",
				Error:   outcomes[i].err.Error(),
			}
			continue
		}
		v := outcomes[i].res.verdict
		if opts.AsJSON {
			if opts.Quiet {
				v = trimVerdictQuiet(v)
			} else {
				v = normalizeVerdictSlices(v)
			}
		}
		agentReports[i] = AgentReview{
			Agent:         agent,
			ReviewVerdict: v,
		}
	}
	if opts.AsJSON {
		if err := report.WriteJSON(state.Stdout, struct {
			Verdict string        `json:"verdict"`
			Agents  []AgentReview `json:"agents"`
		}{
			Verdict: overall,
			Agents:  agentReports,
		}); err != nil {
			return err
		}
	} else if err := writeMultiReviewText(state, overall, agentReports, opts.Quiet); err != nil {
		return err
	}
	if anyFailed {
		return &errs.SilentExitError{Code: 1}
	}
	return checkFailOn(opts.FailOn, overall)
}

func missingHarnessHint(harness string) string {
	switch harness {
	case "pi":
		return "Install Pi CLI via mise and verify with `dot doctor`."
	case "copilot":
		return "Install Copilot CLI via mise and verify with `dot doctor`."
	default:
		return "Install Antigravity CLI and verify with `dot doctor`."
	}
}

// Run executes a structured headless review (single or parallel multi-agent) and writes a text summary or JSON verdict to stdout.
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
	if _, ok := state.Runner.Which(opts.Harness); !ok {
		return errs.NewNotFound(opts.Harness+" executable not found on PATH", missingHarnessHint(opts.Harness))
	}
	home, err := state.ResolveHome()
	if err != nil {
		return err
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
		settingsJSON, prompt, runCwd, resolvedBase, err = prepareCodeRun(ctx, state, opts, home, cwd, workDir)
	} else {
		settingsJSON, prompt, runCwd, err = prepareFactcheckRun(state, opts, home, workDir)
	}
	if err != nil {
		return err
	}
	if opts.DryRun {
		return runDryRun(state, opts, home, settingsJSON, schemaPath, prompt, workDir, runCwd, resolvedBase)
	}
	if !opts.Quiet {
		if warn := evidenceWarning(opts.Mode, evidenceSizeBytes(opts.Mode, workDir)); warn != "" {
			_, _ = fmt.Fprintf(state.Stderr, "warn: %s\n", warn)
		}
	}
	return executeAndRender(ctx, state, opts, home, settingsJSON, schemaPath, prompt, workDir, runCwd, timeout)
}
