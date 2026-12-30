// Package miseutil provides shared mise path, env-isolation, and global tool catalog helpers.
package miseutil

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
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

// ParseBinPaths joins absolute directories from `mise bin-paths` using OS path list separator.
func ParseBinPaths(stdout string) string {
	var dirs []string
	for line := range strings.SplitSeq(stdout, "\n") {
		d := strings.TrimSpace(line)
		if d == "" {
			continue
		}
		if !filepath.IsAbs(d) {
			return ""
		}
		dirs = append(dirs, d)
	}
	return strings.Join(dirs, string(os.PathListSeparator))
}

var toolBinaryMap = map[string]string{
	"conda:eza":                    "eza",
	"github:fmind/brain-framework": "bf",
	"github:fmind/cli":             "fmind",
	"github:fmind/supagents":       "supagents",
	"github:googleworkspace/cli":   "gws",
	"github:resend/resend-cli":     "resend",
	"lima":                         "limactl",
	"neovim":                       "nvim",
	"ripgrep":                      "rg",
}

// nonProbeTools lists global mise entries that are plugins, libraries, or lack a standard `--version` CLI probe.
var nonProbeTools = map[string]bool{
	"conda:unzip":          true,
	"docker-cli":           true,
	"docker-compose":       true,
	"github:docker/buildx": true,
	"npm:mermaid":          true,
	"usage":                true,
}

func miseOSName(goos string) string {
	if goos == "darwin" {
		return "macos"
	}
	return goos
}

func toolMatchesOS(raw any, targetOS string) bool {
	if targetOS == "" {
		return true
	}
	tbl, ok := raw.(map[string]any)
	if !ok {
		return true
	}
	rawOS, exists := tbl["os"]
	if !exists {
		return true
	}
	items, ok := rawOS.([]any)
	if !ok || len(items) == 0 {
		return true
	}
	for _, item := range items {
		if s, ok := item.(string); ok && strings.EqualFold(strings.TrimSpace(s), targetOS) {
			return true
		}
	}
	return false
}

// GlobalToolBinaries parses dot_config/mise/config.toml `[tools]` for goos and returns sorted probeable binary names.
func GlobalToolBinaries(configTOML []byte, goos string) ([]string, error) {
	var doc struct {
		Tools map[string]any `toml:"tools"`
	}
	if err := toml.Unmarshal(configTOML, &doc); err != nil {
		return nil, err
	}
	targetOS := miseOSName(goos)
	seen := make(map[string]struct{}, len(doc.Tools))
	for name, val := range doc.Tools {
		if nonProbeTools[name] || !toolMatchesOS(val, targetOS) {
			continue
		}
		bin := name
		if mapped, ok := toolBinaryMap[name]; ok {
			bin = mapped
		} else if strings.Contains(name, ":") {
			continue
		}
		if bin != "" {
			seen[bin] = struct{}{}
		}
	}
	out := make([]string, 0, len(seen))
	for bin := range seen {
		out = append(out, bin)
	}
	slices.Sort(out)
	return out, nil
}
