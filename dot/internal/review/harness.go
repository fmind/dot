package review

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/policy"
)

func buildAgyArgs(opts Options, agent, settingsJSON, schemaPath, prompt, workDir string) []string {
	args := []string{
		"agy",
		"--no-server",
		"--agent", agent,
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

func stripMarkdownFrontmatter(text string) string {
	clean := strings.ReplaceAll(strings.TrimPrefix(text, "\ufeff"), "\r\n", "\n")
	if !strings.HasPrefix(clean, "---\n") {
		return clean
	}
	rest := clean[len("---\n"):]
	for i := 0; i < len(rest); {
		nl := strings.IndexByte(rest[i:], '\n')
		var line string
		var next int
		if nl < 0 {
			line = rest[i:]
			next = len(rest)
		} else {
			line = rest[i : i+nl]
			next = i + nl + 1
		}
		if strings.TrimSpace(line) == "---" {
			return strings.TrimLeft(rest[next:], "\n")
		}
		i = next
	}
	return clean
}

func stagePiSystemPrompt(home, agent, schemaPath, workDir string) (string, error) {
	agentPath := filepath.Join(home, ".pi", "agent", "agents", agent+".md")
	data, err := fsx.ReadRegularFollowingSafe(agentPath, "pi agent prompt", maxAgySettingsBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("pi reviewer agent not found at %s; run chezmoi apply --force to compile agents", agentPath)
		}
		return "", fmt.Errorf("cannot read pi agent prompt %s: %w", agentPath, err)
	}
	body := strings.TrimSpace(stripMarkdownFrontmatter(string(data)))
	contract := fmt.Sprintf(
		"\n\n## Structured JSON Output Contract\nRead %s and output ONLY one valid JSON object matching that schema (required keys: verdict in PASS|REVISE|BLOCK, summary, findings). Do not emit prose before or after the JSON object.\n",
		schemaPath,
	)
	staged := filepath.Join(workDir, "pi-prompt-"+agent+".md")
	if err := os.WriteFile(staged, []byte(body+contract), 0o600); err != nil {
		return "", err
	}
	return staged, nil
}

func mapPiThinking(effort string) string {
	if effort == "none" {
		return "off"
	}
	return effort
}

func buildPiArgs(opts Options, home, agent, schemaPath, prompt, workDir string) ([]string, error) {
	stagedPrompt, err := stagePiSystemPrompt(home, agent, schemaPath, workDir)
	if err != nil {
		return nil, err
	}
	args := []string{
		"pi",
		"--mode", "text",
		"-p",
		"--no-session",
		"--no-approve",
		"--no-extensions",
		"--no-mcp",
		"--no-skills",
		"--no-prompt-templates",
		"--no-themes",
		"--no-context-files",
		"--tools", "read,grep,find,ls",
	}
	if opts.Model != "" {
		args = append(args, "--model", opts.Model)
	}
	if opts.Effort != "" {
		args = append(args, "--thinking", mapPiThinking(opts.Effort))
	}
	args = append(args, "--append-system-prompt", stagedPrompt, "--", prompt)
	return args, nil
}

func copilotDenyReadRules(home string, getenv func(string) string) []string {
	var args []string
	for _, rule := range policy.ExpandAntigravityDenyRules(home, getenv) {
		if inner, ok := strings.CutPrefix(rule, "read_file("); ok && strings.HasSuffix(inner, ")") {
			args = append(args, "--deny-tool", "read("+inner[:len(inner)-1]+")")
		}
	}
	return args
}

func buildCopilotArgs(opts Options, home, agent, schemaPath, prompt, workDir string, getenv func(string) string) []string {
	fullPrompt := prompt + fmt.Sprintf(
		" Read %s and output ONLY one valid JSON object matching that schema (required keys: verdict in PASS|REVISE|BLOCK, summary, findings) with no surrounding prose.",
		schemaPath,
	)
	args := []string{
		"copilot",
		"--agent", agent,
		"-p", fullPrompt,
		"--silent",
		"--stream", "off",
		"--no-ask-user",
		"--no-auto-update",
		"--no-custom-instructions",
		"--disable-builtin-mcps",
		"--allow-tool", "read",
		"--deny-tool", "write",
		"--deny-tool", "shell",
		"--deny-tool", "memory",
		"--deny-tool", "url",
		"--add-dir", workDir,
	}
	args = append(args, copilotDenyReadRules(home, getenv)...)
	if opts.Model != "" {
		args = append(args, "--model", opts.Model)
	}
	if opts.Effort != "" {
		args = append(args, "--reasoning-effort", opts.Effort)
	}
	return args
}

func buildHarnessArgs(opts Options, home, agent, settingsJSON, schemaPath, prompt, workDir string, getenv func(string) string) ([]string, error) {
	switch opts.Harness {
	case "", "agy":
		return buildAgyArgs(opts, agent, settingsJSON, schemaPath, prompt, workDir), nil
	case "pi":
		return buildPiArgs(opts, home, agent, schemaPath, prompt, workDir)
	case "copilot":
		return buildCopilotArgs(opts, home, agent, schemaPath, prompt, workDir, getenv), nil
	default:
		return nil, fmt.Errorf("unsupported review harness: %s", opts.Harness)
	}
}

func unwrapSingleJSONFence(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(trimmed, "```") {
		return trimmed
	}
	_, rest, ok := strings.Cut(trimmed, "\n")
	if !ok {
		return trimmed
	}
	if !strings.HasSuffix(rest, "```") {
		return trimmed
	}
	inner := strings.TrimSuffix(rest, "```")
	return strings.TrimSpace(inner)
}

func validateStructuredVerdict(label string, payload jsontext.Value, customSchema bool) (validatedReview, error) {
	if len(payload) == 0 || payload.Kind() != '{' {
		return validatedReview{}, errors.New(label + " review missing valid structured_output.verdict")
	}
	var hdr struct {
		Verdict string `json:"verdict"`
	}
	if err := json.Unmarshal(payload, &hdr); err != nil {
		return validatedReview{}, errors.New(label + " review missing valid structured_output.verdict")
	}
	if _, ok := verdictRank[hdr.Verdict]; !ok {
		return validatedReview{}, errors.New(label + " review missing valid structured_output.verdict")
	}
	var verdict ReviewVerdict
	if err := json.Unmarshal(payload, &verdict); err != nil {
		if !customSchema {
			return validatedReview{}, fmt.Errorf("invalid structured_output: %w", err)
		}
		verdict.Verdict = hdr.Verdict
	}
	return validatedReview{verdict: verdict, raw: payload}, nil
}

func validateDirectJSONPayload(harness, raw string, customSchema bool) (validatedReview, error) {
	cleaned := unwrapSingleJSONFence(raw)
	dec := jsontext.NewDecoder(strings.NewReader(cleaned))
	if dec.PeekKind() != '{' {
		if _, err := dec.ReadValue(); err != nil {
			return validatedReview{}, fmt.Errorf("invalid JSON in %s output: %w", harness, err)
		}
		return validatedReview{}, errors.New(harness + " output is not a JSON object")
	}
	val, err := dec.ReadValue()
	if err != nil {
		return validatedReview{}, fmt.Errorf("invalid JSON in %s output: %w", harness, err)
	}
	val = slices.Clone(val)
	if _, err := dec.ReadToken(); !errors.Is(err, io.EOF) {
		return validatedReview{}, fmt.Errorf("invalid JSON in %s output: trailing tokens", harness)
	}
	return validateStructuredVerdict(harness, val, customSchema)
}

func validateHarnessOutput(harness, raw string, customSchema bool) (validatedReview, error) {
	if harness == "" || harness == "agy" {
		return validatePayload(raw, customSchema)
	}
	return validateDirectJSONPayload(harness, raw, customSchema)
}
