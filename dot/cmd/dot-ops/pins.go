package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/miseutil"
)

var (
	pinInstallMiseRe    = regexp.MustCompile(`(?m)^(MINIMUM_MISE_VERSION=")([0-9.]+)(")$`)
	pinInstallMiseSHARe = regexp.MustCompile(`(?m)^(MISE_INSTALLER_SHA256=")([0-9a-f]{64})(")$`)
	pinTomlGoLineRe     = regexp.MustCompile(`^(go\s*=\s*")([^"]+)(")(.*)$`)
	pinTomlPyLineRe     = regexp.MustCompile(`^(python\s*=\s*")([^"]+)(")(.*)$`)
	pinTomlPyPIPyRe     = regexp.MustCompile(`^("pypi:[^"]+"\s*=\s*\{[^}\n]*\bpython\s*=\s*")([^"]+)(".*)$`)
	pinGoModDirRe       = regexp.MustCompile(`(?m)^(go\s+)(\d+\.\d+)(?:\.\d+)?(\s*)$`)
	pinPyScriptReqRe    = regexp.MustCompile(`(?m)^(# requires-python = ">=\s*)(\d+\.\d+)(".*)$`)
	pinTomlPyVerLineRe  = regexp.MustCompile(`^(python-version\s*=\s*")([^"]+)(")(.*)$`)
	pinTomlSectionRe    = regexp.MustCompile(`^\s*\[([^\]]+)\]\s*$`)
	pinWfStepStartRe    = regexp.MustCompile(`^\s*-\s+`)
	pinWfMiseMinVerRe   = regexp.MustCompile(`^(\s+min_version:\s*")([^"]+)(")\s*$`)
)

func replaceTOMLSectionPin(text, section string, re *regexp.Regexp, want string) string {
	lines := strings.Split(text, "\n")
	curSection := ""
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if hdr := pinTomlSectionRe.FindStringSubmatch(trimmed); hdr != nil {
			curSection = strings.TrimSpace(hdr[1])
			continue
		}
		if curSection != section {
			continue
		}
		idx := re.FindStringSubmatchIndex(line)
		if len(idx) >= 6 && line[idx[4]:idx[5]] != want {
			lines[i] = line[:idx[4]] + want + line[idx[5]:]
		}
	}
	return strings.Join(lines, "\n")
}

func replaceSingleRegexPin(text string, re *regexp.Regexp, want string) string {
	matches := re.FindAllStringSubmatchIndex(text, -1)
	if len(matches) == 0 {
		return text
	}
	var b strings.Builder
	last := 0
	for _, m := range matches {
		b.WriteString(text[last:m[4]])
		b.WriteString(want)
		last = m[5]
	}
	b.WriteString(text[last:])
	return b.String()
}

func replaceWorkflowStepPin(text, actionPrefix string, lineRe *regexp.Regexp, want string) string {
	lines := strings.Split(text, "\n")
	inStep := false
	stepIndent := -1
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if pinWfStepStartRe.MatchString(line) && (!inStep || indent <= stepIndent) {
			inStep = false
			stepIndent = indent
		}
		if strings.Contains(line, actionPrefix) {
			inStep = true
			if pinWfStepStartRe.MatchString(line) || stepIndent < 0 {
				stepIndent = indent
			}
			continue
		}
		if !inStep {
			continue
		}
		if idx := lineRe.FindStringSubmatchIndex(line); len(idx) >= 6 {
			if line[idx[4]:idx[5]] != want {
				lines[i] = line[:idx[4]] + want + line[idx[5]:]
			}
			inStep = false
		}
	}
	return strings.Join(lines, "\n")
}

func writeRelIfChanged(root, rel, orig, updated string, changed *[]string) error {
	if updated == orig {
		return nil
	}
	abs := filepath.Join(root, filepath.FromSlash(rel))
	info, err := os.Stat(abs)
	if err != nil {
		return fmt.Errorf("stat %s: %w", rel, err)
	}
	if err := fsx.WriteAtomicFile(abs, []byte(updated), info.Mode().Perm()); err != nil {
		return fmt.Errorf("write %s: %w", rel, err)
	}
	*changed = append(*changed, rel)
	return nil
}

func miseInstallerURL(ver string) string {
	return "https://github.com/jdx/mise/releases/download/v" + ver + "/install.sh"
}

func updateInstallMisePin(ctx context.Context, orig, wantMise string, fetchDigest func(context.Context, string) (string, error)) (string, error) {
	m := pinInstallMiseRe.FindStringSubmatch(orig)
	if len(m) < 3 {
		return "", errors.New("install.sh: missing MINIMUM_MISE_VERSION")
	}
	if m[2] == wantMise {
		return orig, nil
	}
	if !pinInstallMiseSHARe.MatchString(orig) {
		return "", errors.New("install.sh: missing MISE_INSTALLER_SHA256")
	}
	digest, err := fetchDigest(ctx, miseInstallerURL(wantMise))
	if err != nil {
		return "", fmt.Errorf("fetch mise v%s installer SHA-256: %w", wantMise, err)
	}
	updated := replaceSingleRegexPin(orig, pinInstallMiseRe, wantMise)
	return replaceSingleRegexPin(updated, pinInstallMiseSHARe, digest), nil
}

func syncPins(ctx context.Context, root string, out io.Writer) error {
	return syncPinsWithFetcher(ctx, root, out, fetchSHA256)
}

func syncPinsWithFetcher(ctx context.Context, root string, out io.Writer, fetchDigest func(context.Context, string) (string, error)) error {
	pins, err := miseutil.LoadCanonicalPins(root)
	if err != nil {
		return err
	}
	wantMise := pins.MinMiseVersion
	wantGoMinor := pins.CanonicalGoMinor
	wantPyMinor := pins.CanonicalPythonMinor
	if wantMise == "" || wantGoMinor == "" || wantPyMinor == "" {
		return fmt.Errorf("incomplete canonical pins: %+v", pins)
	}

	readRel := func(rel string) (string, error) {
		b, rerr := fsx.ReadRootFile(root, rel)
		if rerr != nil {
			return "", fmt.Errorf("read %s: %w", rel, rerr)
		}
		return string(b), nil
	}

	var changed []string
	installOrig, err := readRel("install.sh")
	if err != nil {
		return err
	}
	installUpdated, err := updateInstallMisePin(ctx, installOrig, wantMise, fetchDigest)
	if err != nil {
		return err
	}
	if err := writeRelIfChanged(root, "install.sh", installOrig, installUpdated, &changed); err != nil {
		return err
	}

	wfDir := filepath.Join(root, ".github", "workflows")
	wfEntries, err := os.ReadDir(wfDir)
	if err != nil {
		return fmt.Errorf("read .github/workflows: %w", err)
	}
	var wfFiles []string
	for _, e := range wfEntries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasSuffix(name, ".yml") || strings.HasSuffix(name, ".yaml") {
			wfFiles = append(wfFiles, ".github/workflows/"+name)
		}
	}
	slices.Sort(wfFiles)
	for _, rel := range wfFiles {
		orig, rerr := readRel(rel)
		if rerr != nil {
			return rerr
		}
		updated := replaceWorkflowStepPin(orig, "jdx/mise-action@", pinWfMiseMinVerRe, wantMise)
		if werr := writeRelIfChanged(root, rel, orig, updated, &changed); werr != nil {
			return werr
		}
	}

	for _, edit := range []struct {
		rel string
		fn  func(string) string
	}{
		{"ty.toml", func(s string) string { return replaceTOMLSectionPin(s, "environment", pinTomlPyVerLineRe, wantPyMinor) }},
		{"mise.toml", func(s string) string { return replaceTOMLSectionPin(s, "tools", pinTomlPyPIPyRe, wantPyMinor) }},
		{"dot_config/mise/config.toml", func(s string) string {
			s = replaceTOMLSectionPin(s, "tools", pinTomlGoLineRe, wantGoMinor)
			s = replaceTOMLSectionPin(s, "tools", pinTomlPyLineRe, wantPyMinor)
			return replaceTOMLSectionPin(s, "tools", pinTomlPyPIPyRe, wantPyMinor)
		}},
		{"dot/go.mod", func(s string) string { return replaceSingleRegexPin(s, pinGoModDirRe, wantGoMinor) }},
		{"skills/gws/scripts/docs_text.py", func(s string) string { return replaceSingleRegexPin(s, pinPyScriptReqRe, wantPyMinor) }},
		{"skills/gws/scripts/drive_upload.py", func(s string) string { return replaceSingleRegexPin(s, pinPyScriptReqRe, wantPyMinor) }},
	} {
		orig, rerr := readRel(edit.rel)
		if rerr != nil {
			return rerr
		}
		if werr := writeRelIfChanged(root, edit.rel, orig, edit.fn(orig), &changed); werr != nil {
			return werr
		}
	}

	if len(changed) > 0 {
		_, _ = fmt.Fprintf(out, "synced %d pin file(s): %s\n", len(changed), strings.Join(changed, ", "))
	}
	return nil
}
