// Package miseutil provides shared mise path, env-isolation, and canonical pin helpers.
package miseutil

import (
	"os"
	"path/filepath"
	"strings"
)

// ConfigUnsetEnv lists mise configuration override variables cleared before invoking global `mise -C ~`.
var ConfigUnsetEnv = []string{
	"MISE_IGNORED_CONFIG_PATHS",
	"MISE_GLOBAL_CONFIG_FILE",
	"MISE_SYSTEM_CONFIG_FILE",
	"MISE_CONFIG_FILE",
	"MISE_OVERRIDE_CONFIG_FILENAMES",
	"MISE_CEILING_PATHS",
}

func trimDirSlash(p string) string {
	trimmed := strings.TrimSpace(p)
	if trimmed == "/" {
		return "/"
	}
	return strings.TrimRight(trimmed, "/")
}

// DataDir returns the effective mise data directory, honoring MISE_DATA_DIR and XDG_DATA_HOME.
func DataDir(home string, envLookup func(string) string) string {
	if envLookup == nil {
		envLookup = os.Getenv
	}
	if dataDir := trimDirSlash(envLookup("MISE_DATA_DIR")); dataDir != "" {
		return dataDir
	}
	xdgData := trimDirSlash(envLookup("XDG_DATA_HOME"))
	if xdgData == "" {
		xdgData = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(xdgData, "mise")
}

// ShimsDir returns the effective mise shims directory, honoring MISE_DATA_DIR and XDG_DATA_HOME.
func ShimsDir(home string, envLookup func(string) string) string {
	return filepath.Join(DataDir(home, envLookup), "shims")
}
