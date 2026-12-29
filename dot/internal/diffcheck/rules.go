package diffcheck

import (
	"path/filepath"
	"regexp"
	"strings"
)

var (
	hunkHeaderRe = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,\d+)? @@`)
	goTestBadRe  = regexp.MustCompile(`\bt\.Skip(?:f|Now)?\s*\(|//\s*(?:nolint|#nosec)\b`)
	goNolintRe   = regexp.MustCompile(`//\s*(?:nolint|#nosec)\b`)
	goAssertRe   = regexp.MustCompile(`\b(?:t\.(?:Error|Errorf|Fatal|Fatalf)|cmp\.Diff|assert\.|require\.)\s*\(?`)

	pyTestBadRe = regexp.MustCompile(`\bpytest\.(?:skip|mark\.skip(?:if)?|mark\.xfail)\b|#\s*(?:(?:ruff:\s*)?noqa|(?:type|ty):\s*ignore|pragma:\s*no\s*cover)\b`)
	pyProdBadRe = regexp.MustCompile(`#\s*(?:(?:ruff:\s*)?noqa|(?:type|ty):\s*ignore|pragma:\s*no\s*cover)\b`)
	pyAssertRe  = regexp.MustCompile(`^\s*assert\s+`)

	pyLintCfgBadRe  = regexp.MustCompile(`\b(?:ignore|per-file-ignores)\s*=`)
	secCfgBadRe     = regexp.MustCompile(`^\s*(?:-\s*(?:id|regex|path|cve|GHSA-)|allowlist\b|ignore\b|disable\b)`)
	betterleaksBadR = regexp.MustCompile(`\b(?:prefilter|filter|regexes|paths|stopwords|commits)\s*=|\buseDefault\s*=\s*false\b`)
	arbitreBadRe    = regexp.MustCompile(`:\s*off\b`)
	lefthookBadRe   = regexp.MustCompile(`\bskip:\s*true\b|--no-verify\b|\|\|\s*true\b`)
	miseBadRe       = regexp.MustCompile(`\blocked\s*=\s*false\b|\blocked_require_checksum\s*=\s*false\b|\bminimum_release_age\s*=\s*"0[a-z]*"|\b(?:minimum_release_age_excludes|trust_policy_excludes)\s*=`)
	miseLockTrueRe  = regexp.MustCompile(`^\s*locked\s*=\s*true(?:\s|$|#)`)
	miseSumTrueRe   = regexp.MustCompile(`^\s*locked_require_checksum\s*=\s*true(?:\s|$|#)`)
	miseAgeKeyRe    = regexp.MustCompile(`^\s*minimum_release_age\s*=\s*"`)
	blDefaultTrueRe = regexp.MustCompile(`^\s*useDefault\s*=\s*true(?:\s|$|#)`)
	tyBadRe         = regexp.MustCompile(`=\s*"ignore"(?:\s|$|#)`)
	shellcheckBadRe = regexp.MustCompile(`#\s*shellcheck\s+disable=`)
	trivyIgnoreRe   = regexp.MustCompile(`#\s*trivy:ignore\b`)
)

func isGoFile(p string) bool {
	return strings.HasSuffix(p, ".go")
}

func isGoTestFile(p string) bool {
	return strings.HasSuffix(p, "_test.go")
}

func isPyFile(p string) bool {
	return strings.HasSuffix(filepath.Base(p), ".py")
}

func isPyTestFile(p string) bool {
	base := filepath.Base(p)
	if !strings.HasSuffix(base, ".py") {
		return false
	}
	return strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.py") || strings.Contains("/"+filepath.ToSlash(p), "/tests/")
}

func isShellFile(p string) bool {
	base := filepath.Base(p)
	slash := filepath.ToSlash(p)
	for _, ext := range []string{".sh", ".bash", ".zsh", ".ksh"} {
		if strings.HasSuffix(base, ext) {
			return true
		}
	}
	if strings.HasPrefix(base, "run_") && strings.HasSuffix(base, ".sh.tmpl") {
		return true
	}
	return slash == "configs/shell.yaml" || strings.HasSuffix(slash, "/configs/shell.yaml")
}

func isTrivyScanFile(p string) bool {
	base := filepath.Base(p)
	if base == "Dockerfile" || strings.HasPrefix(base, "Dockerfile.") {
		return true
	}
	for _, ext := range []string{".tf", ".yml", ".yaml"} {
		if strings.HasSuffix(base, ext) {
			return true
		}
	}
	return false
}

func isGateConfig(p string) string {
	base := filepath.Base(p)
	slash := filepath.ToSlash(p)
	switch {
	case base == ".golangci.yml" || base == ".golangci.yaml":
		return "golangci"
	case base == "ruff.toml" || base == "pyproject.toml":
		return "ruff"
	case base == ".betterleaks.toml":
		return "betterleaks"
	case slash == ".github/arbitre.yaml" || strings.HasSuffix(slash, "/.github/arbitre.yaml"):
		return "arbitre"
	case base == "lefthook.yml" || base == "lefthook.yaml" || base == ".lefthook.yml" || base == ".lefthook.yaml":
		return "lefthook"
	case base == "mise.toml" || base == ".mise.toml":
		return "mise"
	case base == "ty.toml":
		return "ty"
	case base == ".trivyignore":
		return "trivyignore"
	case base == ".trivyignore.yaml":
		return "security"
	default:
		return ""
	}
}

func hardeningKey(cfgKind, body string) string {
	trimmed := strings.TrimSpace(body)
	if strings.HasPrefix(trimmed, "#") {
		return ""
	}
	switch cfgKind {
	case "mise":
		switch {
		case miseLockTrueRe.MatchString(body):
			return "locked"
		case miseSumTrueRe.MatchString(body):
			return "locked_require_checksum"
		case miseAgeKeyRe.MatchString(body) && !miseBadRe.MatchString(body):
			return "minimum_release_age"
		}
	case "betterleaks":
		if blDefaultTrueRe.MatchString(body) {
			return "useDefault"
		}
	}
	return ""
}

func skipQuoted(s string, start int, quote byte, allowEscape bool) int {
	for i := start + 1; i < len(s); i++ {
		if allowEscape && s[i] == '\\' && i+1 < len(s) {
			i++
			continue
		}
		if s[i] == quote {
			return i + 1
		}
	}
	return len(s)
}

func stripGoLineMode(line string, keepComment bool) string {
	var b strings.Builder
	b.Grow(len(line))
	for i := 0; i < len(line); {
		if strings.HasPrefix(line[i:], "//") {
			if keepComment {
				b.WriteString(line[i:])
			}
			return b.String()
		}
		if q := line[i]; q == '"' || q == '\'' || q == '`' {
			b.WriteByte(q)
			b.WriteByte(q)
			i = skipQuoted(line, i, q, q != '`')
			continue
		}
		b.WriteByte(line[i])
		i++
	}
	return b.String()
}

func stripGoLine(line string) string {
	return stripGoLineMode(line, true)
}

func stripGoCodeOnly(line string) string {
	return stripGoLineMode(line, false)
}

func findTripleQuoteEnd(s string, start int, delim string) int {
	for i := start; i <= len(s)-len(delim); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			continue
		}
		if s[i:i+len(delim)] == delim {
			return i
		}
	}
	return -1
}

func stripPyLineStatefulMode(line, openDelim string, keepComment bool) (stripped, nextDelim string) {
	var b strings.Builder
	b.Grow(len(line))
	i := 0
	if openDelim != "" {
		idx := findTripleQuoteEnd(line, 0, openDelim)
		if idx < 0 {
			return "", openDelim
		}
		i = idx + len(openDelim)
	}
	for i < len(line) {
		if line[i] == '#' {
			if keepComment {
				b.WriteString(line[i:])
			}
			return b.String(), ""
		}
		if strings.HasPrefix(line[i:], `"""`) || strings.HasPrefix(line[i:], "'''") {
			delim := line[i : i+3]
			end := findTripleQuoteEnd(line, i+3, delim)
			if end < 0 {
				return b.String(), delim
			}
			i = end + 3
			continue
		}
		if q := line[i]; q == '"' || q == '\'' {
			b.WriteByte(q)
			b.WriteByte(q)
			i = skipQuoted(line, i, q, true)
			continue
		}
		b.WriteByte(line[i])
		i++
	}
	return b.String(), ""
}

func stripPyLineStateful(line, openDelim string) (stripped, nextDelim string) {
	return stripPyLineStatefulMode(line, openDelim, true)
}

func stripPyCodeOnly(line string) string {
	stripped, _ := stripPyLineStatefulMode(line, "", false)
	return stripped
}

func stripShellLine(line string) string {
	var b strings.Builder
	b.Grow(len(line))
	for i := 0; i < len(line); {
		if line[i] == '#' {
			b.WriteString(line[i:])
			return b.String()
		}
		if q := line[i]; q == '"' || q == '\'' {
			b.WriteByte(q)
			b.WriteByte(q)
			i = skipQuoted(line, i, q, q == '"')
			continue
		}
		b.WriteByte(line[i])
		i++
	}
	return b.String()
}
