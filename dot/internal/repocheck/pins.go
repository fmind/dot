// Package repocheck audits Git repositories for drift against canonical dot pins, hygiene files, and context budgets.
package repocheck

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/fsx"
)

var goToolReqGovulnRe = regexp.MustCompile(`(?m)\bgolang\.org/x/vuln\s+(v\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?)\b`)

// workstationOnlyLockTools excludes workstation-specific tools in fmind/dot's root mise.lock
// when deriving canonical repo pins dynamically from mise.lock.
var workstationOnlyLockTools = map[string]bool{
	"chezmoi": true,
	"fish":    true,
	"neovim":  true,
	"stylua":  true,
	"zellij":  true,
}

// CanonicalPins holds canonical tool and baseline versions loaded from a dot source checkout.
type CanonicalPins struct {
	MinMiseVersion         string
	GovulncheckVersion     string
	CanonicalGoMinor       string
	CanonicalPythonMinor   string
	CanonicalPythonVersion string
	Tools                  map[string]string
}

func majorMinor(ver string) string {
	major, rest, ok := strings.Cut(strings.TrimSpace(ver), ".")
	if !ok {
		return ""
	}
	minor, _, _ := strings.Cut(rest, ".")
	return major + "." + minor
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
		return CanonicalPins{}, app.SourceNotFoundError("dot source checkout not found at "+source, source, isValidDotSource)
	}
	rootFS, err := os.OpenRoot(source)
	if err != nil {
		return CanonicalPins{}, err
	}
	defer func() { _ = rootFS.Close() }()

	miseRaw, err := fsx.ReadRootFileBounded(rootFS, "mise.toml", maxRepoCheckFileBytes)
	if err != nil {
		return CanonicalPins{}, fmt.Errorf("read %s/mise.toml: %w", source, err)
	}
	var miseDoc struct {
		MinVersion string `toml:"min_version"`
	}
	if err := toml.Unmarshal(miseRaw, &miseDoc); err != nil {
		return CanonicalPins{}, fmt.Errorf("parse %s/mise.toml: %w", source, err)
	}
	pins := CanonicalPins{Tools: make(map[string]string)}
	pins.MinMiseVersion = strings.TrimSpace(miseDoc.MinVersion)
	if raw, err := fsx.ReadRootFileBounded(rootFS, filepath.FromSlash("dot/tools/govulncheck.mod"), maxRepoCheckFileBytes); err == nil {
		if m := goToolReqGovulnRe.FindSubmatch(raw); m != nil {
			pins.GovulncheckVersion = string(m[1])
		}
	}

	lockRaw, err := fsx.ReadRootFileBounded(rootFS, "mise.lock", maxRepoCheckFileBytes)
	if err != nil {
		return CanonicalPins{}, fmt.Errorf("read %s/mise.lock: %w", source, err)
	}
	lockDoc, err := ParseMiseLock(lockRaw)
	if err != nil {
		return CanonicalPins{}, fmt.Errorf("parse %s/mise.lock: %w", source, err)
	}
	for tool := range lockDoc.Tools {
		if workstationOnlyLockTools[tool] {
			continue
		}
		if ver := ReadSingleLockedVersion(lockDoc, tool); ver != "" {
			pins.Tools[tool] = ver
		}
	}
	pins.CanonicalGoMinor = majorMinor(pins.Tools["go"])
	pins.CanonicalPythonVersion = strings.TrimSpace(pins.Tools["python"])
	pins.CanonicalPythonMinor = majorMinor(pins.CanonicalPythonVersion)
	return pins, nil
}
