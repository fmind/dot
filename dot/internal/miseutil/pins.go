package miseutil

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
)

const maxPinFileBytes = 4 << 20

var workstationOnlyLockTools = map[string]bool{
	"chezmoi": true,
	"fish":    true,
	"neovim":  true,
	"stylua":  true,
	"zellij":  true,
}

// CanonicalPins holds canonical tool and baseline versions loaded from a dot source checkout.
type CanonicalPins struct {
	MinMiseVersion       string
	CanonicalGoMinor     string
	CanonicalPythonMinor string
	Tools                map[string]string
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

// LoadCanonicalPins reads min_version, Go audit tool pins, and canonical tool pins from a dot source checkout.
func LoadCanonicalPins(source string) (CanonicalPins, error) {
	if !isValidDotSource(source) {
		return CanonicalPins{}, errs.NewNotFound("dot source checkout not found at "+source, "Pass the fmind/dot repository root containing mise.toml and mise.lock.")
	}
	rootFS, err := os.OpenRoot(source)
	if err != nil {
		return CanonicalPins{}, err
	}
	defer func() { _ = rootFS.Close() }()

	miseRaw, err := fsx.ReadRootFileBounded(rootFS, "mise.toml", maxPinFileBytes)
	if err != nil {
		return CanonicalPins{}, fmt.Errorf("read %s/mise.toml: %w", source, err)
	}
	var miseDoc struct {
		MinVersion string `toml:"min_version"`
	}
	if err := toml.Unmarshal(miseRaw, &miseDoc); err != nil {
		return CanonicalPins{}, fmt.Errorf("parse %s/mise.toml: %w", source, err)
	}
	pins := CanonicalPins{
		MinMiseVersion: strings.TrimSpace(miseDoc.MinVersion),
		Tools:          make(map[string]string),
	}

	lockRaw, err := fsx.ReadRootFileBounded(rootFS, "mise.lock", maxPinFileBytes)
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
	pins.CanonicalPythonMinor = majorMinor(pins.Tools["python"])
	return pins, nil
}
