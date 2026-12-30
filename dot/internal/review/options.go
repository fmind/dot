package review

import (
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
)

const (
	defaultCodeAgent      = "fmind-review-code"
	defaultFactcheckAgent = "fmind-review-factcheck"
	builtinAgentPrefix    = "fmind-review-"
)

var shortAliasRe = regexp.MustCompile(`^[a-z0-9]+$`)

// Options configures `dot review`.
type Options struct {
	Harness          string
	Mode             string
	Agents           []string
	Base             string
	Model            string
	Effort           string
	Timeout          string
	Schema           string
	PrintSchema      bool
	Extract          string
	Prompt           string
	FailOn           string
	DryRun           bool
	AsJSON           bool
	Quiet            bool
	SkipContextCheck bool
	AllowRepoMCP     bool
	Cwd              string
}

func isBuiltinReviewerAgent(name string) bool {
	return strings.HasPrefix(name, builtinAgentPrefix) && len(name) > len(builtinAgentPrefix)
}

func resolveAgentList(opts Options) []string {
	var raw []string
	if len(opts.Agents) > 0 {
		raw = append(raw, opts.Agents...)
	}
	if len(raw) == 0 {
		if opts.Mode == "factcheck" {
			return []string{defaultFactcheckAgent}
		}
		return []string{defaultCodeAgent}
	}
	out := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, entry := range raw {
		for part := range strings.SplitSeq(entry, ",") {
			name := strings.TrimSpace(part)
			if name == "" {
				continue
			}
			low := strings.ToLower(name)
			if shortAliasRe.MatchString(low) {
				name = builtinAgentPrefix + low
			}
			if _, dup := seen[name]; !dup {
				seen[name] = struct{}{}
				out = append(out, name)
			}
		}
	}
	if len(out) == 0 {
		if opts.Mode == "factcheck" {
			return []string{defaultFactcheckAgent}
		}
		return []string{defaultCodeAgent}
	}
	return out
}

func validateFailOn(raw string) (string, error) {
	failOn := strings.ToLower(strings.TrimSpace(raw))
	switch failOn {
	case "", "block", "revise":
		return failOn, nil
	default:
		return "", errs.NewUsage("invalid --fail-on: " + raw + " (expected block or revise)")
	}
}

func validatePrintSchemaFlags(opts Options) error {
	if opts.Schema != "" || opts.Extract != "" || opts.Prompt != "" || strings.TrimSpace(opts.Base) != "" || len(opts.Agents) > 0 || opts.DryRun || strings.TrimSpace(opts.FailOn) != "" {
		return errs.NewUsage("--print-schema cannot be combined with --schema, --extract, --prompt, --base, --agent, --dry-run, or --fail-on")
	}
	return nil
}

func validateModeFlags(harness, mode, base, extract string, allowRepoMCP bool) error {
	if mode == "factcheck" && harness != "" && harness != "agy" {
		return errs.NewUsage("--mode factcheck is only supported with --harness agy (pi and copilot reviewers have no web search tool)")
	}
	if base != "" {
		if mode == "factcheck" {
			return errs.NewUsage("--base is only valid with --mode code")
		}
		if strings.HasPrefix(base, "-") {
			return errs.NewUsage("invalid --base ref: must not start with '-'")
		}
	}
	if mode == "code" && extract != "" {
		return errs.NewUsage("--extract is only valid with --mode factcheck")
	}
	if mode == "factcheck" && strings.TrimSpace(extract) == "" {
		return errs.NewUsage("--extract <sanitized-file> is required in factcheck mode")
	}
	if allowRepoMCP && mode == "factcheck" {
		return errs.NewUsage("--allow-repo-mcp is only valid with --mode code")
	}
	return nil
}

func isValidAgentName(name string) bool {
	if name == "" || len(name) > 128 || strings.HasPrefix(name, "-") || strings.ContainsAny(name, `/\`) {
		return false
	}
	for _, r := range name {
		if r <= 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func validateAgentNames(agents []string) error {
	for _, name := range agents {
		if !isValidAgentName(name) {
			return errs.NewUsage("invalid --agent name: must be 1-128 chars without leading '-', slashes, whitespace, or control characters")
		}
	}
	return nil
}

func validateOptionsShared(opts Options, requireDefaults bool) (Options, time.Duration, error) {
	opts.Harness = strings.ToLower(strings.TrimSpace(opts.Harness))
	if requireDefaults && opts.Harness == "" {
		opts.Harness = config.DefaultReviewHarness
	}
	if opts.Harness != "" && !config.IsValidReviewHarness(opts.Harness) {
		return opts, 0, errs.NewUsage("invalid --harness: " + opts.Harness + " (expected agy, pi, or copilot)")
	}
	if opts.Mode == "" {
		opts.Mode = "code"
	}
	if opts.Mode != "code" && opts.Mode != "factcheck" {
		return opts, 0, errs.NewUsage("invalid --mode: " + opts.Mode + " (expected code or factcheck)")
	}
	isAgy := opts.Harness == "" || opts.Harness == "agy"
	opts.Model = strings.TrimSpace(opts.Model)
	if requireDefaults && isAgy && opts.Model == "" {
		opts.Model = config.DefaultReviewModel
	}
	if opts.Model != "" && !config.IsValidReviewModel(opts.Model) {
		return opts, 0, errs.NewUsage("invalid --model value: must be non-empty without leading '-' or control characters")
	}
	opts.Effort = strings.TrimSpace(opts.Effort)
	if opts.Effort != "" {
		if !config.IsValidReviewEffort(opts.Effort) {
			return opts, 0, errs.NewUsage("invalid --effort: " + opts.Effort + " (expected none, low, medium, high, xhigh, or max)")
		}
		if opts.Model != "" && config.HasModelEffortSuffix(opts.Model) {
			return opts, 0, errs.NewUsage("cannot combine --effort with effort-suffixed --model " + opts.Model)
		}
		if opts.Harness == "copilot" && (opts.Effort == "none" || opts.Effort == "max") {
			return opts, 0, errs.NewUsage("copilot --effort must be low, medium, high, or xhigh")
		}
	} else if requireDefaults && isAgy && !config.HasModelEffortSuffix(opts.Model) {
		opts.Effort = config.DefaultReviewEffort
	}
	var timeout time.Duration
	rawTimeout := strings.TrimSpace(opts.Timeout)
	if requireDefaults && rawTimeout == "" {
		rawTimeout = config.DefaultReviewTimeout
	}
	if rawTimeout != "" {
		canonicalTimeout, d, err := config.ParseReviewTimeout(rawTimeout)
		if err != nil {
			return opts, 0, errs.NewUsage(err.Error())
		}
		opts.Timeout = canonicalTimeout
		timeout = d
	}
	opts.Base = strings.TrimSpace(opts.Base)
	if err := validateModeFlags(opts.Harness, opts.Mode, opts.Base, opts.Extract, opts.AllowRepoMCP); err != nil {
		return opts, 0, err
	}
	var err error
	opts.FailOn, err = validateFailOn(opts.FailOn)
	if err != nil {
		return opts, 0, err
	}
	opts.Agents = resolveAgentList(opts)
	if err := validateAgentNames(opts.Agents); err != nil {
		return opts, 0, err
	}
	if err := validateCodeModeAgents(opts); err != nil {
		return opts, 0, err
	}
	if err := validateRepoMCPAgents(opts); err != nil {
		return opts, 0, err
	}
	return opts, timeout, nil
}

func validateCLIFlags(opts Options) error {
	if opts.PrintSchema {
		return validatePrintSchemaFlags(opts)
	}
	_, _, err := validateOptionsShared(opts, false)
	return err
}

func applyReviewConfig(opts Options, cfg config.ReviewConfig) Options {
	if strings.TrimSpace(opts.Harness) == "" {
		opts.Harness = cfg.Harness
	}
	if strings.TrimSpace(opts.Harness) == "" {
		opts.Harness = config.DefaultReviewHarness
	}
	if strings.TrimSpace(opts.Timeout) == "" {
		opts.Timeout = cfg.Timeout
	}
	if !strings.EqualFold(strings.TrimSpace(opts.Harness), "agy") {
		return opts
	}
	cliModel := strings.TrimSpace(opts.Model)
	cliEffort := strings.TrimSpace(opts.Effort)
	if cliModel == "" {
		opts.Model = cfg.Model
		if cliEffort == "" {
			opts.Effort = cfg.Effort
		}
		return opts
	}
	opts.Model = cliModel
	if cliEffort != "" {
		return opts
	}
	if config.HasModelEffortSuffix(opts.Model) {
		opts.Effort = ""
		return opts
	}
	if cfg.Effort != "" {
		opts.Effort = cfg.Effort
		return opts
	}
	opts.Effort = config.DefaultReviewEffort
	return opts
}

func normalizeOptions(opts Options) (Options, time.Duration, error) {
	return validateOptionsShared(opts, true)
}

func validateCodeModeAgents(opts Options) error {
	if opts.Mode == "factcheck" {
		return nil
	}
	if slices.ContainsFunc(opts.Agents, func(a string) bool { return strings.EqualFold(a, defaultFactcheckAgent) }) {
		return errs.NewUsage(defaultFactcheckAgent + " requires --mode factcheck")
	}
	return nil
}

func validateRepoMCPAgents(opts Options) error {
	if !opts.AllowRepoMCP {
		return nil
	}
	for _, name := range opts.Agents {
		if !isBuiltinReviewerAgent(name) || strings.EqualFold(name, defaultFactcheckAgent) {
			return errs.NewUsage("--allow-repo-mcp requires built-in non-factcheck fmind-review-* agents (which disable MCP inheritance)")
		}
	}
	return nil
}
