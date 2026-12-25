// Package repocheck audits Git repositories for drift against canonical dot pins, hygiene files, and context budgets.
package repocheck

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/fmind/dot/dot/internal/errs"
)

var (
	envMiseVerRe = regexp.MustCompile(`MISE_VERSION=v(\d+\.\d+\.\d+)`)
	envSHA256Re  = regexp.MustCompile(`\b([0-9a-f]{64})\b`)
)

var canonicalTools = []string{
	"arbitre",
	"betterleaks",
	"dprint",
	"go",
	"golangci-lint",
	"gotestsum",
	"lefthook",
	"lychee",
	"python",
	"ruff",
	"shellcheck",
	"trivy",
	"ty",
	"uv",
	"vale",
}

// CanonicalPins holds canonical tool and baseline versions loaded from a dot source checkout.
type CanonicalPins struct {
	MinMiseVersion         string
	GovulncheckVersion     string
	EnvironmentMiseVersion string
	EnvironmentMiseSHA256  string
	CanonicalGoMinor       string
	CanonicalPythonMinor   string
	Tools                  map[string]string
}

func majorMinor(ver string) string {
	parts := strings.Split(strings.TrimSpace(ver), ".")
	if len(parts) < 2 {
		return ""
	}
	return parts[0] + "." + parts[1]
}

func parseEnvironmentJSON(data []byte) (miseVer, sha256 string, ok bool) {
	var doc struct {
		Install string `json:"install"`
	}
	if err := json.Unmarshal(data, &doc); err != nil || strings.TrimSpace(doc.Install) == "" {
		return "", "", false
	}
	if m := envMiseVerRe.FindStringSubmatch(doc.Install); m != nil {
		miseVer = m[1]
	}
	if m := envSHA256Re.FindStringSubmatch(doc.Install); m != nil {
		sha256 = m[1]
	}
	if miseVer == "" {
		return "", "", false
	}
	return miseVer, sha256, true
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
		return CanonicalPins{}, errs.NewNotFound(
			"dot source checkout not found at "+source,
			"Pass --source <dir> or set CHEZMOI_SOURCE_DIR to your fmind/dot checkout.",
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
	if envRaw, err := rootFS.ReadFile(".agents/environment.json"); err == nil {
		if ver, sha, ok := parseEnvironmentJSON(envRaw); ok {
			pins.EnvironmentMiseVersion = ver
			pins.EnvironmentMiseSHA256 = sha
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return CanonicalPins{}, fmt.Errorf("read %s/.agents/environment.json: %w", source, err)
	}
	return pins, nil
}
