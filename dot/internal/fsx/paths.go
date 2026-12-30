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
	return EnvPathWith(name, fallback, home, nil)
}

// EnvPathWith resolves an environment path override using getenv (or os.Getenv if nil), expanding ~ against home.
func EnvPathWith(name, fallback, home string, getenv func(string) string) string {
	if getenv == nil {
		getenv = os.Getenv
	}
	if raw := getenv(name); raw != "" {
		return ExpandPath(raw, home)
	}
	return fallback
}

// IsRealHome reports whether home matches the current user's resolved home directory.
func IsRealHome(home string) bool {
	return IsRealHomeWith(home, nil)
}

// IsRealHomeWith reports whether home matches the real home directory resolved via getenv("HOME")
// (or os.UserHomeDir when getenv is nil).
func IsRealHomeWith(home string, getenv func(string) string) bool {
	if home == "" {
		return false
	}
	var realHome string
	if getenv != nil {
		realHome = getenv("HOME")
	} else {
		var err error
		realHome, err = os.UserHomeDir()
		if err != nil {
			return false
		}
	}
	if realHome == "" {
		return false
	}
	return EvalReal(home) == EvalReal(realHome)
}
