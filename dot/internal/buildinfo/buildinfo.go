package buildinfo

import (
	"bytes"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"
)

const maxBinaryBytes = 64 * 1024 * 1024

var (
	stampVerRe = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z._+-]*$`)
	stampDigRe = regexp.MustCompile(`^(?:[0-9a-f]{64})?$`)
)

const defaultVersion = "dev"

type pkgAnchor struct{}

var pkgPath = reflect.TypeFor[pkgAnchor]().PkgPath()

// VersionTarget is the linker variable path populated by release builds.
var VersionTarget = pkgPath + ".Version"

// StampTarget is the linker variable path populated by local builds.
var StampTarget = pkgPath + ".Stamp"

// Version embeds the release version via -ldflags -X for GoReleaser builds.
var Version = ""

// Stamp embeds dot-buildinfo/v1:<version>:<digest>; for -trimpath binary inspection.
var Stamp = ""

// ValidVersion reports whether v matches the allowed version syntax.
func ValidVersion(v string) bool {
	return stampVerRe.MatchString(v)
}

func stampPrefix() string {
	return strings.Join([]string{"dot-buildinfo", "v1"}, "/") + ":"
}

// FormatStamp validates version and sourceDigest and formats the embedded build stamp.
func FormatStamp(version, sourceDigest string) (string, error) {
	if !stampVerRe.MatchString(version) {
		return "", fmt.Errorf("invalid stamp version %q", version)
	}
	if !stampDigRe.MatchString(sourceDigest) {
		return "", fmt.Errorf("invalid stamp digest %q", sourceDigest)
	}
	return stampPrefix() + version + ":" + sourceDigest + ";", nil
}

// LDFlags returns the stripped Go linker flags embedding version and sourceDigest.
func LDFlags(version, sourceDigest string) (string, error) {
	stamp, err := FormatStamp(version, sourceDigest)
	if err != nil {
		return "", err
	}
	return "-s -w -X " + StampTarget + "=" + stamp, nil
}

// ParseStamp parses a dot-buildinfo/v1:<version>:<digest>; stamp string.
func ParseStamp(raw string) (version, sourceDigest string, ok bool) {
	return parseStamp(raw)
}

func parseStamp(raw string) (version, sourceDigest string, ok bool) {
	rest, found := strings.CutPrefix(raw, stampPrefix())
	if !found {
		return "", "", false
	}
	body, found := strings.CutSuffix(rest, ";")
	if !found {
		return "", "", false
	}
	ver, dig, found := strings.Cut(body, ":")
	if !found || !stampVerRe.MatchString(ver) || !stampDigRe.MatchString(dig) {
		return "", "", false
	}
	return ver, dig, true
}

// EffectiveVersion returns Version or Stamp when set, falling back to Go build
// info (for tagged `go install` builds), then defaultVersion.
func EffectiveVersion() string {
	if v := strings.TrimPrefix(strings.TrimSpace(Version), "v"); ValidVersion(v) {
		return v
	}
	if ver, _, ok := parseStamp(Stamp); ok {
		return ver
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return strings.TrimPrefix(info.Main.Version, "v")
	}
	return defaultVersion
}

func scanStampInReader(r io.Reader, binPath string) (version, sourceDigest string, err error) {
	data, err := io.ReadAll(io.LimitReader(r, maxBinaryBytes+1))
	if err != nil {
		return "", "", err
	}
	if len(data) > maxBinaryBytes {
		return "", "", fmt.Errorf("binary %s exceeds %d bytes", binPath, maxBinaryBytes)
	}
	marker := []byte(stampPrefix())
	offset := 0
	for offset < len(data) {
		idx := bytes.Index(data[offset:], marker)
		if idx < 0 {
			break
		}
		start := offset + idx
		endRel := bytes.IndexByte(data[start:], ';')
		if endRel > 0 && endRel <= len(marker)+192 {
			if ver, dig, ok := parseStamp(string(data[start : start+endRel+1])); ok {
				return ver, dig, nil
			}
		}
		offset = start + len(marker)
	}
	return "", "", nil
}

// ComputeSourceDigest hashes go.mod, go.sum, and non-test .go files under dotDir.
func ComputeSourceDigest(dotDir string) (string, error) {
	abs, err := filepath.Abs(dotDir)
	if err != nil {
		return "", fmt.Errorf("resolve dot dir: %w", err)
	}
	var rels []string
	err = filepath.WalkDir(abs, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "dist" {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 || !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(abs, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if isDigestSource(rel) {
			rels = append(rels, rel)
		}
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("walk dot dir: %w", err)
	}
	slices.Sort(rels)

	root, err := os.OpenRoot(abs)
	if err != nil {
		return "", fmt.Errorf("open dot root: %w", err)
	}
	defer func() { _ = root.Close() }()

	h := sha256.New()
	for _, rel := range rels {
		data, err := root.ReadFile(rel)
		if err != nil {
			return "", fmt.Errorf("read %s: %w", rel, err)
		}
		h.Write([]byte(rel))
		h.Write([]byte{0})
		h.Write(data)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func isDigestSource(rel string) bool {
	if rel == "go.mod" || rel == "go.sum" {
		return true
	}
	if strings.HasSuffix(rel, ".go") && !strings.HasSuffix(rel, "_test.go") {
		return true
	}
	return (strings.HasPrefix(rel, "cmd/") || strings.HasPrefix(rel, "internal/")) &&
		!strings.Contains("/"+rel, "/testdata/") &&
		strings.HasSuffix(rel, ".json")
}

// ReadBinaryMeta reads stamped Version and SourceDigest from a compiled Go binary via Stamp.
func ReadBinaryMeta(binPath string) (version, sourceDigest string, isGoBinary bool, err error) {
	f, err := os.Open(binPath) //nolint:gosec // G304: inspects caller-specified compiled Go binary path.
	if err != nil {
		return "", "", false, fmt.Errorf("read build info %s: %w", binPath, err)
	}
	defer func() { _ = f.Close() }()
	if _, err := buildinfo.Read(f); err != nil {
		if strings.Contains(err.Error(), "unrecognized file format") || strings.Contains(err.Error(), "not a Go executable") {
			return "", "", false, nil
		}
		return "", "", false, fmt.Errorf("read build info %s: %w", binPath, err)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", "", true, fmt.Errorf("rewind build info %s: %w", binPath, err)
	}
	isGoBinary = true
	v, d, scanErr := scanStampInReader(f, binPath)
	if scanErr != nil {
		return "", "", isGoBinary, fmt.Errorf("scan build stamp %s: %w", binPath, scanErr)
	}
	return v, d, isGoBinary, nil
}
