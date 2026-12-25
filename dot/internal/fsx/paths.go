package fsx

import (
	"os"
	"path/filepath"
	"strings"
)

// ExpandPath expands a leading ~ against home (or the current user's home directory).
func ExpandPath(value, home string) string {
	if value != "~" && !strings.HasPrefix(value, "~/") {
		return value
	}
	if home == "" {
		h, err := os.UserHomeDir()
		if err != nil || h == "" {
			return value
		}
		home = h
	}
	if value == "~" {
		return home
	}
	return filepath.Join(home, strings.TrimLeft(value[2:], "/"))
}

// EnvPath resolves an environment path override, expanding ~ against home.
func EnvPath(name, fallback, home string) string {
	if raw := os.Getenv(name); raw != "" {
		return ExpandPath(raw, home)
	}
	return fallback
}
