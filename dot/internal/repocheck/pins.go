// Package repocheck audits Git repositories for drift against canonical dot pins, hygiene files, and context budgets.
package repocheck

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/fmind/dot/dot/internal/errs"
)

var (
	goToolReqCapslockRe = regexp.MustCompile(`(?m)\bgithub\.com/google/capslock\s+(v\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?)\b`)
	goToolReqGovulnRe   = regexp.MustCompile(`(?m)\bgolang\.org/x/vuln\s+(v\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?)\b`)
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
	CapslockVersion      string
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

// MiseLockEntry holds the version field from a `[[tools.<name>]]` entry in mise.lock.
type MiseLockEntry struct {
	Version string `toml:"version"`
}

// MiseLockDoc represents the subset of mise.lock needed for canonical version checks.
type MiseLockDoc struct {
	Tools map[string][]MiseLockEntry `toml:"tools"`
}

// ParseMiseLock decodes raw mise.lock TOML bytes into a typed MiseLockDoc.
func ParseMiseLock(raw []byte) (MiseLockDoc, error) {
	var doc MiseLockDoc
	if err := toml.Unmarshal(raw, &doc); err != nil {
		return MiseLockDoc{}, err
	}
	return doc, nil
}

// ReadSingleLockedVersion returns the locked version string when lock contains exactly one entry for name.
func ReadSingleLockedVersion(lock MiseLockDoc, name string) string {
	entries := lock.Tools[name]
	if len(entries) != 1 {
		return ""
	}
	return strings.TrimSpace(entries[0].Version)
}

// LoadCanonicalPins reads min_version, Go audit tool pins from dot/tools/*.mod, and canonical tool pins from a dot source checkout.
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
	var miseDoc struct {
		MinVersion string `toml:"min_version"`
	}
	if err := toml.Unmarshal(miseRaw, &miseDoc); err != nil {
		return CanonicalPins{}, fmt.Errorf("parse %s/mise.toml: %w", source, err)
	}
	pins := CanonicalPins{Tools: make(map[string]string, len(canonicalTools))}
	pins.MinMiseVersion = strings.TrimSpace(miseDoc.MinVersion)
	if raw, err := rootFS.ReadFile(filepath.FromSlash("dot/tools/govulncheck.mod")); err == nil {
		if m := goToolReqGovulnRe.FindSubmatch(raw); m != nil {
			pins.GovulncheckVersion = string(m[1])
		}
	}
	if raw, err := rootFS.ReadFile(filepath.FromSlash("dot/tools/capslock.mod")); err == nil {
		if m := goToolReqCapslockRe.FindSubmatch(raw); m != nil {
			pins.CapslockVersion = string(m[1])
		}
	}

	lockRaw, err := rootFS.ReadFile("mise.lock")
	if err != nil {
		return CanonicalPins{}, fmt.Errorf("read %s/mise.lock: %w", source, err)
	}
	lockDoc, err := ParseMiseLock(lockRaw)
	if err != nil {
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
