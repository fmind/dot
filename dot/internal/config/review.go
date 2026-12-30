package config

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/report"
)

// Default `dot review` configuration values.
const (
	DefaultReviewHarness    = "agy"
	DefaultReviewModel      = "gemini-helium"
	DefaultReviewEffort     = "medium"
	DefaultReviewTimeout    = "20m"
	MaxReviewTimeoutSeconds = 24 * 60 * 60
)

// IsValidReviewHarness reports whether harness is supported by `dot review`.
func IsValidReviewHarness(harness string) bool {
	switch strings.ToLower(strings.TrimSpace(harness)) {
	case "agy", "pi", "copilot":
		return true
	default:
		return false
	}
}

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

// IsValidReviewEffort reports whether effort is a supported reasoning-effort level.
func IsValidReviewEffort(effort string) bool {
	return validEfforts[effort]
}

// IsValidReviewModel reports whether model is a safe non-empty model name or alias.
func IsValidReviewModel(model string) bool {
	trimmed := strings.TrimSpace(model)
	if trimmed == "" || strings.HasPrefix(trimmed, "-") {
		return false
	}
	return !report.HasASCIIControl(trimmed)
}

// ParseReviewTimeout parses a review timeout specification (e.g. 15m, 1m30s, 120s, 120) between 1s and 24h.
func ParseReviewTimeout(spec string) (string, time.Duration, error) {
	trimmed := strings.ToLower(strings.TrimSpace(spec))
	if m := timeoutSpecRE.FindStringSubmatch(trimmed); m != nil {
		n, err := strconv.Atoi(m[1])
		if err != nil {
			if errors.Is(err, strconv.ErrRange) {
				return "", 0, fmt.Errorf("--timeout must be <= 24h, got: %q", spec)
			}
			return "", 0, fmt.Errorf("invalid --timeout value: %q", spec)
		}
		if n < 1 {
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
	d, err := time.ParseDuration(trimmed)
	if err != nil || d%time.Second != 0 {
		return "", 0, fmt.Errorf("invalid --timeout value: %q", spec)
	}
	secs := int64(d / time.Second)
	if secs < 1 {
		return "", 0, fmt.Errorf("--timeout must be >= 1s, got: %q", spec)
	}
	if secs > MaxReviewTimeoutSeconds {
		return "", 0, fmt.Errorf("--timeout must be <= 24h, got: %q", spec)
	}
	return fmt.Sprintf("%ds", secs), d, nil
}
