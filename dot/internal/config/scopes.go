package config

import (
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// WorkspaceScopeLimit matches Google's consent-screen ceiling (>50 hangs after Allow).
const WorkspaceScopeLimit = 50

// Default `dot review` configuration values.
const (
	DefaultReviewModel      = "gemini-helium"
	DefaultReviewEffort     = "medium"
	DefaultReviewTimeout    = "20m"
	MaxReviewTimeoutSeconds = 24 * 60 * 60
)

var (
	// ScopeRe validates OAuth scope identifiers.
	ScopeRe         = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_:/.-]*$`)
	workspacePathRe = regexp.MustCompile(`^(?:~|(?:~/|/)\S[^\r\n]*)$`)
	gitHubOwnerRe   = regexp.MustCompile(`^[A-Za-z0-9](?:-?[A-Za-z0-9])*$`)
	pathPatternRe   = regexp.MustCompile(`^(?:~/|/)\S[^\r\n]*$`)
	multiSlashRe    = regexp.MustCompile(`/+`)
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

var googleAliases = map[string]string{
	"email":   gwsAuth + "userinfo.email",
	"profile": gwsAuth + "userinfo.profile",
}

func normalizeScopeURL(scope string) string {
	u, err := url.Parse(scope)
	if err != nil {
		return strings.ToLower(scope)
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return strings.ToLower(scope)
	}
	isGoogleHost := host == "mail.google.com" || host == "www.googleapis.com"
	if isGoogleHost && (scheme == "http" || scheme == "https") {
		scheme = "https"
	}
	netloc := strings.ToLower(u.Host)
	if isGoogleHost {
		netloc = host
	}
	normPath := ""
	if u.Path != "" {
		normPath = path.Clean(multiSlashRe.ReplaceAllString(u.Path, "/"))
		if normPath == "." || normPath == "/" {
			normPath = ""
		} else if host == "www.googleapis.com" && strings.HasPrefix(strings.ToLower(normPath), "/auth/") {
			normPath = "/auth/" + normPath[len("/auth/"):]
		}
	}
	if scheme == "https" && host == "mail.google.com" && normPath == "" {
		return "https://mail.google.com/"
	}
	out := url.URL{
		Scheme:   scheme,
		Host:     netloc,
		Path:     strings.TrimRight(normPath, "/"),
		RawQuery: u.RawQuery,
		Fragment: u.Fragment,
	}
	return out.String()
}

// ExpandGoogleScope expands a bare Google OAuth scope suffix or alias to its canonical identifier.
func ExpandGoogleScope(scope string) string {
	if scope == "openid" {
		return scope
	}
	if strings.Contains(scope, "://") {
		return normalizeScopeURL(scope)
	}
	suffix := strings.TrimRight(scope, "/")
	if suffix == "" {
		return ""
	}
	if alias, ok := googleAliases[strings.ToLower(suffix)]; ok {
		return alias
	}
	return normalizeScopeURL(gwsAuth + suffix)
}

// IsValidGoogleScope reports whether an expanded Google OAuth scope is well-formed.
func IsValidGoogleScope(scope string) bool {
	if !ScopeRe.MatchString(scope) || strings.ToLower(strings.TrimRight(scope, "/")) == "https://www.googleapis.com/auth" {
		return false
	}
	if !strings.Contains(scope, "://") {
		return true
	}
	u, err := url.Parse(scope)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	if (scheme != "http" && scheme != "https") || host == "" {
		return false
	}
	if host != "www.googleapis.com" {
		return true
	}
	rest, ok := strings.CutPrefix(strings.ToLower(u.Path), "/auth/")
	return ok && strings.Trim(rest, "/") != ""
}
