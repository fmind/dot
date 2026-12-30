// Package buildinfo resolves version metadata for compiled dot binaries.
package buildinfo

import (
	"regexp"
	"runtime/debug"
	"strings"
)

const defaultVersion = "dev"

var versionRe = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z._+-]*$`)

// Version embeds the release or tag version via -ldflags -X.
var Version = ""

// ValidVersion reports whether v matches the allowed version syntax.
func ValidVersion(v string) bool {
	return versionRe.MatchString(v)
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
