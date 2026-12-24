package testkit

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// realEnv snapshots HOME, XDG_*, and MISE_* once before any test builds synthetic environments.
var realEnv = snapshotRealEnv()

func snapshotRealEnv() map[string]string {
	snap := make(map[string]string)
	for _, entry := range os.Environ() {
		k, v, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if k == "HOME" || strings.HasPrefix(k, "XDG_") || strings.HasPrefix(k, "MISE_") {
			snap[k] = v
		}
	}
	return snap
}

// IsolatedEnvVars lists desktop, cloud, identity, multiplexer, and XDG variables dropped in isolated tests.
var IsolatedEnvVars = []string{
	"ANTIGRAVITY_CLOUD_PROJECT",
	"CHEZMOI_SOURCE_DIR",
	"CLICOLOR_FORCE",
	"CLOUDSDK_AUTH_ACCESS_TOKEN",
	"CLOUDSDK_AUTH_CREDENTIAL_FILE_OVERRIDE",
	"CLOUDSDK_BILLING_QUOTA_PROJECT",
	"CLOUDSDK_CONFIG",
	"CLOUDSDK_CORE_PROJECT",
	"DATABRICKS_HOST",
	"DBUS_SESSION_BUS_ADDRESS",
	"DOT_CONFIG_PATH",
	"EMAIL",
	"FORCE_COLOR",
	"GH_TOKEN",
	"GITHUB_TOKEN",
	"GOCOVERDIR",
	"GOOGLE_APPLICATION_CREDENTIALS",
	"GOOGLE_CLOUD_PROJECT",
	"GOOGLE_CLOUD_QUOTA_PROJECT",
	"GOOGLE_WORKSPACE_CLI_CONFIG_DIR",
	"GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE",
	"GOOGLE_WORKSPACE_CLI_TOKEN",
	"GWS_PROJECT",
	"HF_HOME",
	"HF_HUB_CACHE",
	"HUGGINGFACE_HUB_CACHE",
	"MISE_STATE_DIR",
	"PYTHON_COLORS",
	"SONARQUBE_CLI_KEYCHAIN_FILE",
	"SSH_CONNECTION",
	"SSH_TTY",
	"XDG_CACHE_HOME",
	"XDG_CONFIG_HOME",
	"XDG_DATA_HOME",
	"XDG_RUNTIME_DIR",
	"XDG_STATE_HOME",
	"ZELLIJ",
	"ZELLIJ_PANE_ID",
	"ZELLIJ_SESSION_NAME",
}

var isolatedEnvSet = func() map[string]struct{} {
	m := make(map[string]struct{}, len(IsolatedEnvVars))
	for _, k := range IsolatedEnvVars {
		m[k] = struct{}{}
	}
	return m
}()

// RealTempDir returns tb.TempDir() with symlinks resolved (matching macOS /private/var paths).
func RealTempDir(tb testing.TB) string {
	tb.Helper()
	dir := tb.TempDir()
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		return resolved
	}
	return dir
}

// EnvMap converts a slice of KEY=VALUE strings to a map.
func EnvMap(env []string) map[string]string {
	m := make(map[string]string, len(env))
	for _, entry := range env {
		k, v, ok := strings.Cut(entry, "=")
		if ok {
			m[k] = v
		}
	}
	return m
}

// MapToEnv converts a map to a sorted slice of KEY=VALUE strings.
func MapToEnv(m map[string]string) []string {
	keys := slices.Sorted(maps.Keys(m))
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, k+"="+m[k])
	}
	return out
}

// EnvWith returns a copy of env with extra KEY=VALUE pairs overriding existing keys.
func EnvWith(env []string, extra ...string) []string {
	m := EnvMap(env)
	for _, entry := range extra {
		k, v, ok := strings.Cut(entry, "=")
		if ok {
			m[k] = v
		}
	}
	return MapToEnv(m)
}

// EnvWithout returns a copy of env with the named keys removed.
func EnvWithout(env []string, keys ...string) []string {
	drop := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		drop[k] = struct{}{}
	}
	m := EnvMap(env)
	for k := range drop {
		delete(m, k)
	}
	return MapToEnv(m)
}

// PrependPath returns a copy of env with dir prepended to PATH.
func PrependPath(env []string, dir string) []string {
	m := EnvMap(env)
	cur := m["PATH"]
	if cur == "" {
		m["PATH"] = dir
	} else {
		m["PATH"] = dir + string(os.PathListSeparator) + cur
	}
	return MapToEnv(m)
}

// BaseEnv builds an isolated environment for synthetic HOME tests with native chezmoi prepended to PATH.
func BaseEnv(tb testing.TB, home string, extra ...string) []string {
	tb.Helper()
	m := make(map[string]string)
	for _, entry := range os.Environ() {
		k, v, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if strings.HasPrefix(k, "GIT_") {
			continue
		}
		if _, blocked := isolatedEnvSet[k]; blocked {
			continue
		}
		m[k] = v
	}
	m["HOME"] = home
	m["NO_COLOR"] = "1"
	m["TZ"] = "UTC"
	m["PYTHONDONTWRITEBYTECODE"] = "1"
	if chezmoiPath, ok := NativeBinary("chezmoi"); ok {
		dir := filepath.Dir(chezmoiPath)
		if cur := m["PATH"]; cur == "" {
			m["PATH"] = dir
		} else {
			m["PATH"] = dir + string(os.PathListSeparator) + cur
		}
	}
	for _, entry := range extra {
		k, v, ok := strings.Cut(entry, "=")
		if ok {
			m[k] = v
		}
	}
	return MapToEnv(m)
}

// RealHomeEnv preserves real HOME, XDG_*, and MISE_* variables while dropping GIT_* vars.
func RealHomeEnv(tb testing.TB, extra ...string) []string {
	tb.Helper()
	m := make(map[string]string)
	for _, entry := range os.Environ() {
		k, v, ok := strings.Cut(entry, "=")
		if !ok || strings.HasPrefix(k, "GIT_") {
			continue
		}
		m[k] = v
	}
	maps.Copy(m, realEnv)
	m["NO_COLOR"] = "1"
	m["TZ"] = "UTC"
	m["PYTHONDONTWRITEBYTECODE"] = "1"
	for _, entry := range extra {
		k, v, ok := strings.Cut(entry, "=")
		if ok {
			m[k] = v
		}
	}
	return MapToEnv(m)
}

// CleanGitEnv builds an isolated Git environment that ignores user and system configs.
func CleanGitEnv(home, path string) []string {
	if path == "" {
		path = os.Getenv("PATH")
		if path == "" {
			path = "/usr/bin:/bin"
		}
	}
	return []string{
		"PATH=" + path,
		"HOME=" + home,
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
		"GIT_CONFIG_GLOBAL=" + os.DevNull,
		"GIT_CONFIG_NOSYSTEM=1",
	}
}
