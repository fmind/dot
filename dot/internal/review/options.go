package review

import (
	"slices"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
)

const (
	defaultCodeAgent      = "fmind-review-code"
	defaultFactcheckAgent = "fmind-review-factcheck"
)

var agentAliases = map[string]string{
	"code":      "fmind-review-code",
	"design":    "fmind-review-design",
	"factcheck": "fmind-review-factcheck",
	"human":     "fmind-review-human",
	"project":   "fmind-review-project",
	"security":  "fmind-review-security",
	"uiux":      "fmind-review-uiux",
	"visuals":   "fmind-review-visuals",
}

var builtinReviewerAgents = func() map[string]bool {
	m := make(map[string]bool, len(agentAliases))
	for _, full := range agentAliases {
		m[full] = true
	}
	return m
}()

// Options configures `dot review`.
type Options struct {
	Mode             string
	Agent            string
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
	return builtinReviewerAgents[name]
}

func resolveAgentList(opts Options) []string {
	var raw []string
	if len(opts.Agents) > 0 {
		raw = append(raw, opts.Agents...)
	}
	if a := strings.TrimSpace(opts.Agent); a != "" {
		raw = append(raw, a)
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
			if mapped, ok := agentAliases[strings.ToLower(name)]; ok {
				name = mapped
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
	if opts.Schema != "" || opts.Extract != "" || opts.Prompt != "" || strings.TrimSpace(opts.Base) != "" || len(opts.Agents) > 0 || strings.TrimSpace(opts.Agent) != "" || opts.DryRun || strings.TrimSpace(opts.FailOn) != "" {
		return errs.NewUsage("--print-schema cannot be combined with --schema, --extract, --prompt, --base, --agent, --dry-run, or --fail-on")
	}
	return nil
}

func validateModeFlags(mode, base, extract string, allowRepoMCP bool) error {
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

func validateCLIFlags(opts Options) error {
	if opts.PrintSchema {
		return validatePrintSchemaFlags(opts)
	}
	if _, err := validateFailOn(opts.FailOn); err != nil {
		return err
	}
	mode := opts.Mode
	if mode == "" {
		mode = "code"
	}
	if mode != "code" && mode != "factcheck" {
		return errs.NewUsage("invalid --mode: " + mode + " (expected code or factcheck)")
	}
	cliModel := strings.TrimSpace(opts.Model)
	cliEffort := strings.TrimSpace(opts.Effort)
	if cliModel != "" && !config.IsValidReviewModel(cliModel) {
		return errs.NewUsage("invalid --model value: must be non-empty without leading '-' or control characters")
	}
	if cliEffort != "" {
		if !config.IsValidReviewEffort(cliEffort) {
			return errs.NewUsage("invalid --effort: " + cliEffort + " (expected none, low, medium, high, xhigh, or max)")
		}
		if cliModel != "" && config.HasModelEffortSuffix(cliModel) {
			return errs.NewUsage("cannot combine --effort with effort-suffixed --model " + cliModel)
		}
	}
	if rawTimeout := strings.TrimSpace(opts.Timeout); rawTimeout != "" {
		if _, _, err := config.ParseReviewTimeout(rawTimeout); err != nil {
			return errs.NewUsage(err.Error())
		}
	}
	if err := validateModeFlags(mode, strings.TrimSpace(opts.Base), opts.Extract, opts.AllowRepoMCP); err != nil {
		return err
	}
	opts.Mode = mode
	opts.Agents = resolveAgentList(opts)
	if err := validateCodeModeAgents(opts); err != nil {
		return err
	}
	return validateRepoMCPAgents(opts)
}

func applyReviewConfig(opts Options, cfg config.ReviewConfig) Options {
	cliModel := strings.TrimSpace(opts.Model)
	cliEffort := strings.TrimSpace(opts.Effort)
	if strings.TrimSpace(opts.Timeout) == "" {
		opts.Timeout = cfg.Timeout
	}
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
	if opts.Mode == "" {
		opts.Mode = "code"
	}
	if opts.Mode != "code" && opts.Mode != "factcheck" {
		return opts, 0, errs.NewUsage("invalid --mode: " + opts.Mode + " (expected code or factcheck)")
	}
	opts.Model = strings.TrimSpace(opts.Model)
	if opts.Model == "" {
		opts.Model = config.DefaultReviewModel
	}
	opts.Effort = strings.TrimSpace(opts.Effort)
	if opts.Effort != "" {
		if !config.IsValidReviewEffort(opts.Effort) {
			return opts, 0, errs.NewUsage("invalid --effort: " + opts.Effort + " (expected none, low, medium, high, xhigh, or max)")
		}
		if config.HasModelEffortSuffix(opts.Model) {
			return opts, 0, errs.NewUsage("cannot combine --effort with effort-suffixed --model " + opts.Model)
		}
	} else if !config.HasModelEffortSuffix(opts.Model) {
		opts.Effort = config.DefaultReviewEffort
	}
	if strings.TrimSpace(opts.Timeout) == "" {
		opts.Timeout = config.DefaultReviewTimeout
	}
	canonicalTimeout, timeout, err := config.ParseReviewTimeout(opts.Timeout)
	if err != nil {
		return opts, 0, errs.NewUsage(err.Error())
	}
	opts.Timeout = canonicalTimeout
	opts.Base = strings.TrimSpace(opts.Base)
	if err := validateModeFlags(opts.Mode, opts.Base, opts.Extract, opts.AllowRepoMCP); err != nil {
		return opts, 0, err
	}
	opts.FailOn, err = validateFailOn(opts.FailOn)
	if err != nil {
		return opts, 0, err
	}
	opts.Agents = resolveAgentList(opts)
	opts.Agent = opts.Agents[0]
	if err := validateCodeModeAgents(opts); err != nil {
		return opts, 0, err
	}
	if err := validateRepoMCPAgents(opts); err != nil {
		return opts, 0, err
	}
	return opts, timeout, nil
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
