package trust

import (
	"path"
	"path/filepath"
	"strings"
)

// fullMatch mirrors Python's Path.full_match semantics, supporting ** across path segments.
func fullMatch(target, pattern string) bool {
	tParts := splitClean(filepath.ToSlash(target))
	pParts := splitClean(filepath.ToSlash(pattern))
	return matchSegments(tParts, pParts)
}

func splitClean(p string) []string {
	cleaned := path.Clean(p)
	trimmed := strings.Trim(cleaned, "/")
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "/")
}

func matchSegments(tParts, pParts []string) bool {
	if len(pParts) == 0 {
		return len(tParts) == 0
	}
	if pParts[0] == "**" {
		for i := 0; i <= len(tParts); i++ {
			if matchSegments(tParts[i:], pParts[1:]) {
				return true
			}
		}
		return false
	}
	if len(tParts) == 0 {
		return false
	}
	ok, err := path.Match(pParts[0], tParts[0])
	if err != nil || !ok {
		return false
	}
	return matchSegments(tParts[1:], pParts[1:])
}
