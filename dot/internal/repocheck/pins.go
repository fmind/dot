// Package repocheck audits Git repositories for drift against canonical dot pins, hygiene files, and context budgets.
package repocheck

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/fmind/dot/dot/internal/errs"
)

var canonicalTools = []string{
	"arbitre",
	"betterleaks",
	"dprint",
	"github:fmind/supagents",
	"go",
	"golangci-lint",
	"goreleaser",
	"gotestsum",
	"lefthook",
	"lychee",
	"opentofu",
	"python",
	"ruff",
	"shellcheck",
	"trivy",
	"ty",
	"typos",
	"uv",
	"vale",
}

// CanonicalPins holds canonical tool and baseline versions loaded from a dot source checkout.
type CanonicalPins struct {
	MinMiseVersion       string
	GovulncheckVersion   string
	CanonicalGoMinor     string
	CanonicalPythonMinor string
	Tools                map[string]string
}

func majorMinor(ver string) string {
	parts := strings.Split(strings.TrimSpace(ver), ".")
	if len(parts) < 2 {
		return ""
	}
	return parts[0] + "." + parts[1]
}

func isValidDotSource(dir string) bool {
	for _, rel := range []string{"mise.toml", "mise.lock"} {
		info, err := os.Stat(filepath.Join(dir, rel))
		if err != nil || !info.Mode().IsRegular() {
			return false
		}
	}
	return true
}

// ReadSingleLockedVersion returns the locked version string when lock contains exactly one entry for name.
func ReadSingleLockedVersion(lock map[string]any, name string) string {
	tools, _ := lock["tools"].(map[string]any)
	entries, ok := tools[name].([]any)
	if !ok || len(entries) != 1 {
		return ""
	}
	entry, ok := entries[0].(map[string]any)
	if !ok {
		return ""
	}
	ver, _ := entry["version"].(string)
	return strings.TrimSpace(ver)
}

// LoadCanonicalPins reads min_version, vars.govulncheck_version, and canonical tool pins from a dot source directory.
func LoadCanonicalPins(source string) (CanonicalPins, error) {
	if !isValidDotSource(source) {
		hint := "Pass --source <dir> or set CHEZMOI_SOURCE_DIR to your fmind/dot checkout."
		if filepath.Base(source) == "dot" && isValidDotSource(filepath.Dir(source)) {
			hint = "Pass --source .. when running with go -C dot."
		}
		return CanonicalPins{}, errs.NewNotFound(
			"dot source checkout not found at "+source,
			hint,
		)
	}
	rootFS, err := os.OpenRoot(source)
	if err != nil {
		return CanonicalPins{}, err
	}
	defer func() { _ = rootFS.Close() }()

	miseRaw, err := rootFS.ReadFile("mise.toml")
	if err != nil {
		return CanonicalPins{}, fmt.Errorf("read %s/mise.toml: %w", source, err)
	}
	var miseDoc map[string]any
	if err := toml.Unmarshal(miseRaw, &miseDoc); err != nil {
		return CanonicalPins{}, fmt.Errorf("parse %s/mise.toml: %w", source, err)
	}
	pins := CanonicalPins{Tools: make(map[string]string, len(canonicalTools))}
	if mv, ok := miseDoc["min_version"].(string); ok {
		pins.MinMiseVersion = strings.TrimSpace(mv)
	}
	if vars, ok := miseDoc["vars"].(map[string]any); ok {
		if gv, ok := vars["govulncheck_version"].(string); ok {
			pins.GovulncheckVersion = strings.TrimSpace(gv)
		}
	}

	lockRaw, err := rootFS.ReadFile("mise.lock")
	if err != nil {
		return CanonicalPins{}, fmt.Errorf("read %s/mise.lock: %w", source, err)
	}
	var lockDoc map[string]any
	if err := toml.Unmarshal(lockRaw, &lockDoc); err != nil {
		return CanonicalPins{}, fmt.Errorf("parse %s/mise.lock: %w", source, err)
	}
	for _, tool := range canonicalTools {
		if ver := ReadSingleLockedVersion(lockDoc, tool); ver != "" {
			pins.Tools[tool] = ver
		}
	}
	pins.CanonicalGoMinor = majorMinor(pins.Tools["go"])
	pins.CanonicalPythonMinor = majorMinor(pins.Tools["python"])
	return pins, nil
}
