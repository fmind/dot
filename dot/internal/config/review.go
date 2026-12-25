package config

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Default `dot review` configuration values.
const (
	DefaultReviewModel      = "gemini-helium"
	DefaultReviewEffort     = "medium"
	DefaultReviewTimeout    = "20m"
	MaxReviewTimeoutSeconds = 24 * 60 * 60
)

var (
	workspacePathRe = regexp.MustCompile(`^(?:~|(?:~/|/)\S[^\r\n]*)$`)
	gitHubOwnerRe   = regexp.MustCompile(`^[A-Za-z0-9](?:-?[A-Za-z0-9])*$`)
	pathPatternRe   = regexp.MustCompile(`^(?:~/|/)\S[^\r\n]*$`)
	timeoutSpecRE   = regexp.MustCompile(`^\s*(\d+)\s*([smh]?)\s*$`)
	validEfforts    = map[string]bool{
		"none":   true,
		"low":    true,
		"medium": true,
		"high":   true,
		"xhigh":  true,
		"max":    true,
	}
	effortSuffixes = []string{"-none", "-low", "-medium", "-high", "-xhigh", "-max"}
)

// HasModelEffortSuffix reports whether model ends with an explicit reasoning-effort suffix.
func HasModelEffortSuffix(model string) bool {
	lower := strings.ToLower(model)
	for _, s := range effortSuffixes {
		if strings.HasSuffix(lower, s) {
			return true
		}
	}
	return false
}

// IsValidReviewEffort reports whether effort is a supported agy reasoning-effort level.
func IsValidReviewEffort(effort string) bool {
	return validEfforts[effort]
}

// IsValidReviewModel reports whether model is a safe non-empty agy model name or alias.
func IsValidReviewModel(model string) bool {
	trimmed := strings.TrimSpace(model)
	if trimmed == "" || strings.HasPrefix(trimmed, "-") {
		return false
	}
	for _, r := range trimmed {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// ParseReviewTimeout parses a review timeout specification (e.g. 15m, 20m, 120s) between 1s and 24h.
func ParseReviewTimeout(spec string) (string, time.Duration, error) {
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
	if n > MaxReviewTimeoutSeconds/mult {
		return "", 0, fmt.Errorf("--timeout must be <= 24h, got: %q", spec)
	}
	return fmt.Sprintf("%d%s", n, unit), time.Duration(n*mult) * time.Second, nil
}
