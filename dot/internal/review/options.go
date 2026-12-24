package review

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/errs"
)

const (
	defaultCodeAgent      = "fmind-review-code"
	defaultFactcheckAgent = "fmind-review-factcheck"
	defaultModel          = "gemini-helium"
	defaultEffort         = "medium"
	defaultTimeout        = "20m"
	maxTimeoutSeconds     = 24 * 60 * 60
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
)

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
	Extract          string
	Prompt           string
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

func normalizeOptions(opts Options) (Options, time.Duration, error) {
	if opts.Mode == "" {
		opts.Mode = "code"
	}
	if opts.Mode != "code" && opts.Mode != "factcheck" {
		return opts, 0, errs.NewUsage("invalid --mode: " + opts.Mode + " (expected code or factcheck)")
	}
	opts.Model = strings.TrimSpace(opts.Model)
	if opts.Model == "" {
		opts.Model = defaultModel
	}
	opts.Effort = strings.TrimSpace(opts.Effort)
	if opts.Effort != "" {
		if !validEfforts[opts.Effort] {
			return opts, 0, errs.NewUsage("invalid --effort: " + opts.Effort + " (expected none, low, medium, high, xhigh, or max)")
		}
		if hasEffortSuffix(opts.Model) {
			return opts, 0, errs.NewUsage("cannot combine --effort with effort-suffixed --model " + opts.Model)
		}
	} else if !hasEffortSuffix(opts.Model) {
		opts.Effort = defaultEffort
	}
	if opts.Timeout == "" {
		opts.Timeout = defaultTimeout
	}
	canonicalTimeout, timeout, err := parseTimeout(opts.Timeout)
	if err != nil {
		return opts, 0, errs.NewUsage(err.Error())
	}
	opts.Timeout = canonicalTimeout
	opts.Base = strings.TrimSpace(opts.Base)
	if opts.Base != "" {
		if opts.Mode == "factcheck" {
			return opts, 0, errs.NewUsage("--base is only valid with --mode code")
		}
		if strings.HasPrefix(opts.Base, "-") {
			return opts, 0, errs.NewUsage("invalid --base ref: must not start with '-'")
		}
	}
	if opts.Mode == "code" && opts.Extract != "" {
		return opts, 0, errs.NewUsage("--extract is only valid with --mode factcheck")
	}
	if opts.Mode == "factcheck" && strings.TrimSpace(opts.Extract) == "" {
		return opts, 0, errs.NewUsage("--extract <sanitized-file> is required in factcheck mode")
	}
	if opts.AllowRepoMCP && opts.Mode == "factcheck" {
		return opts, 0, errs.NewUsage("--allow-repo-mcp is only valid with --mode code")
	}
	opts.Agents = resolveAgentList(opts)
	opts.Agent = opts.Agents[0]
	if err := validateRepoMCPAgents(opts); err != nil {
		return opts, 0, err
	}
	return opts, timeout, nil
}

func validateRepoMCPAgents(opts Options) error {
	if !opts.AllowRepoMCP {
		return nil
	}
	for _, name := range opts.Agents {
		if !isBuiltinReviewerAgent(name) {
			return errs.NewUsage("--allow-repo-mcp requires built-in fmind-review-* agents (which disable MCP inheritance)")
		}
	}
	return nil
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
