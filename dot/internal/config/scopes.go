package config

import (
	"net/url"
	"path"
	"regexp"
	"strings"
)

// WorkspaceScopeLimit matches Google's consent-screen ceiling (>50 hangs after Allow).
const WorkspaceScopeLimit = 50

var (
	// ScopeRe validates OAuth scope identifiers.
	ScopeRe         = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_:/.-]*$`)
	workspacePathRe = regexp.MustCompile(`^(?:~|~/.+|/.*)$`)
	gitHubOwnerRe   = regexp.MustCompile(`^[A-Za-z0-9](?:-?[A-Za-z0-9])*$`)
	pathPatternRe   = regexp.MustCompile(`^(?:~/|/)\S[^\r\n]*$`)
	multiSlashRe    = regexp.MustCompile(`/+`)
)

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
