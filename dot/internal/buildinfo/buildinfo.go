// Package buildinfo reads version and VCS build metadata for compiled dot binaries.
package buildinfo

import (
	"debug/buildinfo"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"runtime/debug"
	"strings"
)

const defaultVersion = "dev"

var versionRe = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z._+-]*$`)

type pkgAnchor struct{}

var pkgPath = reflect.TypeFor[pkgAnchor]().PkgPath()

// VersionTarget is the linker variable path populated by release and local builds.
var VersionTarget = pkgPath + ".Version"

// Version embeds the release or tag version via -ldflags -X.
var Version = ""

// BinaryMeta summarizes stdlib build metadata extracted from a compiled Go binary.
type BinaryMeta struct {
	IsGoBinary    bool
	ModuleVersion string
	VCSRevision   string
	VCSModified   bool
}

// ValidVersion reports whether v matches the allowed version syntax.
func ValidVersion(v string) bool {
	return versionRe.MatchString(v)
}

// LDFlags returns stripped Go linker flags embedding version via VersionTarget.
func LDFlags(version string) (string, error) {
	if !ValidVersion(version) {
		return "", fmt.Errorf("invalid build version %q", version)
	}
	return "-s -w -X " + VersionTarget + "=" + version, nil
}

// EffectiveVersion returns Version when set, falling back to Go build info
// (for tagged `go install` builds), then defaultVersion.
func EffectiveVersion() string {
	if v := strings.TrimPrefix(strings.TrimSpace(Version), "v"); ValidVersion(v) {
		return v
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return strings.TrimPrefix(info.Main.Version, "v")
	}
	return defaultVersion
}

// CurrentVCS returns the vcs.revision and vcs.modified settings embedded in the running binary.
func CurrentVCS() (revision string, modified bool) {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "", false
	}
	return vcsFromSettings(info.Settings)
}

func vcsFromSettings(settings []debug.BuildSetting) (revision string, modified bool) {
	for _, s := range settings {
		switch s.Key {
		case "vcs.revision":
			revision = s.Value
		case "vcs.modified":
			modified = s.Value == "true"
		}
	}
	return revision, modified
}

// ReadBinaryMeta reads Go module version and embedded VCS settings from binPath via stdlib debug/buildinfo.
func ReadBinaryMeta(binPath string) (BinaryMeta, error) {
	f, err := os.Open(binPath) //nolint:gosec // G304: inspects caller-specified compiled Go binary path.
	if err != nil {
		return BinaryMeta{}, fmt.Errorf("read build info %s: %w", binPath, err)
	}
	defer func() { _ = f.Close() }()
	info, err := buildinfo.Read(f)
	if err != nil {
		if strings.Contains(err.Error(), "unrecognized file format") || strings.Contains(err.Error(), "not a Go executable") {
			return BinaryMeta{IsGoBinary: false}, nil
		}
		return BinaryMeta{}, fmt.Errorf("read build info %s: %w", binPath, err)
	}
	meta := BinaryMeta{IsGoBinary: true}
	if info.Main.Version != "" && info.Main.Version != "(devel)" {
		meta.ModuleVersion = strings.TrimPrefix(info.Main.Version, "v")
	}
	meta.VCSRevision, meta.VCSModified = vcsFromSettings(info.Settings)
	return meta, nil
}
