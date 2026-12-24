package tasks

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/fmind/dot/dot/internal/contextbudget"
)

const maxSupagentDescription = 200

var (
	inlineURLRe   = regexp.MustCompile(`(?i)https?://[^\s` + "`" + `"')>]+`)
	rawHTMLLinkRe = regexp.MustCompile(`(?i)<(?:img|a)\b`)
)

func supagentSourceFindings(root string, validSupagents map[string]struct{}) []string {
	dir := filepath.Join(root, "dot_agents", "supagents")
	info, err := os.Lstat(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return []string{fmt.Sprintf("dot_agents/supagents: cannot inspect directory: %v", err)}
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return []string{"dot_agents/supagents: must be a regular directory, not a symlink or file"}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []string{fmt.Sprintf("dot_agents/supagents: cannot read directory: %v", err)}
	}
	var findings []string
	for _, e := range entries {
		findings = append(findings, inspectSupagentFile(root, filepath.Join(dir, e.Name()), e.Name(), validSupagents)...)
	}
	return findings
}

func inspectSupagentFile(root, p, name string, validSupagents map[string]struct{}) []string {
	rel := relativePOSIX(root, p)
	info, err := os.Lstat(p)
	if err != nil {
		return []string{fmt.Sprintf("%s: cannot inspect supagent source: %v", rel, err)}
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return []string{rel + ": symbolic link is not allowed"}
	}
	if info.IsDir() {
		return []string{rel + ": subdirectory is not allowed under dot_agents/supagents"}
	}
	if !info.Mode().IsRegular() {
		return []string{rel + ": non-regular file is not allowed"}
	}
	text, ok, readErrs := readUTF8(p, rel, "cannot read")
	if !ok || len(readErrs) > 0 {
		return readErrs
	}
	meta, body, err := contextbudget.ParseFrontmatter(text, rel)
	if err != nil {
		return []string{err.Error()}
	}
	var findings []string
	if !strings.HasPrefix(name, "_") {
		stem := strings.TrimSuffix(name, filepath.Ext(name))
		if meta["name"] != stem {
			findings = append(findings, fmt.Sprintf("%s: frontmatter name %v must match file stem %q", rel, meta["name"], stem))
		}
		desc, descOK := meta["description"].(string)
		trimmed := strings.TrimSpace(desc)
		if !descOK || utf8.RuneCountInString(trimmed) < 1 || utf8.RuneCountInString(trimmed) > maxSupagentDescription {
			findings = append(findings, fmt.Sprintf("%s: description must contain 1-%d characters", rel, maxSupagentDescription))
		}
	}
	return append(findings, supagentBodyFindings(rel, name, body, validSupagents)...)
}

func supagentBodyFindings(rel, name, body string, validSupagents map[string]struct{}) []string {
	domain, _, _ := strings.Cut(body, "## Output Contract")
	var findings []string
	if inlineURLRe.MatchString(domain) {
		findings = append(findings, rel+": inline URL is forbidden")
	}
	for line := range strings.SplitSeq(domain, "\n") {
		if rawHTMLLinkRe.MatchString(stripInlineCode(line)) {
			findings = append(findings, rel+": raw HTML link or image is forbidden")
			break
		}
	}
	if strings.Contains(name, "fmind-review-") {
		findings = append(findings, supagentRefFindings(rel, domain, validSupagents)...)
	}
	return findings
}
