package main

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

const (
	maxSupagentDescription       = 200
	maxCompiledSupagentBodyChars = 7000
	maxSupagentExtendsDepth      = 5
)

var (
	inlineURLRe    = regexp.MustCompile(`(?i)https?://[^\s` + "`" + `"')>]+`)
	rawHTMLLinkRe  = regexp.MustCompile(`(?i)<(?:img|a)\b`)
	hostToolLeakRe = regexp.MustCompile("(?i)\\b(?:send_input|view_file|search_web|read_file|run_command|manage_task|write_file|edit_file|invoke_subagent|send_message|ask_question)\\b|`kill`")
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
	bodies := make(map[string]string, len(entries))
	extends := make(map[string]string, len(entries))
	var findings []string
	for _, e := range entries {
		f, stem, ext, body := inspectSupagentFile(root, filepath.Join(dir, e.Name()), e.Name(), validSupagents)
		findings = append(findings, f...)
		if stem != "" {
			bodies[stem] = body
			extends[stem] = ext
		}
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, "_") || filepath.Ext(name) != ".md" {
			continue
		}
		stem := strings.TrimSuffix(name, ".md")
		if _, ok := bodies[stem]; !ok {
			continue
		}
		compiled, err := expandSupagentBody(stem, bodies, extends)
		if err != nil {
			findings = append(findings, fmt.Sprintf("dot_agents/supagents/%s: %v", name, err))
			continue
		}
		if n := utf8.RuneCountInString(strings.TrimSpace(compiled)); n >= maxCompiledSupagentBodyChars {
			findings = append(findings, fmt.Sprintf("dot_agents/supagents/%s: compiled body is %d chars; must be below %d", name, n, maxCompiledSupagentBodyChars))
		}
	}
	return findings
}

func expandSupagentBody(stem string, bodies, extends map[string]string) (string, error) {
	cur := stem
	body, ok := bodies[cur]
	if !ok {
		return "", errors.New("missing supagent body")
	}
	for range maxSupagentExtendsDepth {
		parent := extends[cur]
		if parent == "" {
			return body, nil
		}
		parentBody, exists := bodies[parent]
		if !exists {
			return "", fmt.Errorf("unknown extends target %q", parent)
		}
		if !strings.Contains(parentBody, "{{BODY}}") {
			return "", fmt.Errorf("extends target %q is missing {{BODY}} placeholder", parent)
		}
		body = strings.ReplaceAll(parentBody, "{{BODY}}", strings.TrimSpace(body))
		cur = parent
	}
	return "", errors.New("extends chain exceeds max depth")
}

func inspectSupagentFile(root, p, name string, validSupagents map[string]struct{}) (findings []string, stem, ext, body string) {
	rel := relativePOSIX(root, p)
	info, err := os.Lstat(p)
	if err != nil {
		return []string{fmt.Sprintf("%s: cannot inspect supagent source: %v", rel, err)}, "", "", ""
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return []string{rel + ": symbolic link is not allowed"}, "", "", ""
	}
	if info.IsDir() {
		return []string{rel + ": subdirectory is not allowed under dot_agents/supagents"}, "", "", ""
	}
	if !info.Mode().IsRegular() {
		return []string{rel + ": non-regular file is not allowed"}, "", "", ""
	}
	text, ok, readErrs := readUTF8(p, rel, "cannot read")
	if !ok || len(readErrs) > 0 {
		return readErrs, "", "", ""
	}
	meta, parsedBody, err := contextbudget.ParseFrontmatterMeta(text, rel)
	if err != nil {
		return []string{err.Error()}, "", "", ""
	}
	stem = strings.TrimSuffix(name, filepath.Ext(name))
	ext = meta.Extends
	if !strings.HasPrefix(name, "_") {
		if meta.Name != stem {
			findings = append(findings, fmt.Sprintf("%s: frontmatter name %q must match file stem %q", rel, meta.Name, stem))
		}
		trimmed := strings.TrimSpace(meta.Description)
		if utf8.RuneCountInString(trimmed) < 1 || utf8.RuneCountInString(trimmed) > maxSupagentDescription {
			findings = append(findings, fmt.Sprintf("%s: description must contain 1-%d characters", rel, maxSupagentDescription))
		}
	}
	return append(findings, supagentBodyFindings(rel, name, parsedBody, validSupagents)...), stem, strings.TrimSpace(ext), parsedBody
}

func supagentBodyFindings(rel, name, body string, validSupagents map[string]struct{}) []string {
	var findings []string
	var fences fenceTracker
	var cleanedLines []string
	for line := range strings.SplitSeq(body, "\n") {
		if fences.consume(line) {
			continue
		}
		cleanedLines = append(cleanedLines, stripInlineCode(line))
	}
	cleaned := strings.Join(cleanedLines, "\n")
	if inlineURLRe.MatchString(cleaned) {
		findings = append(findings, rel+": inline URL is forbidden")
	}
	if rawHTMLLinkRe.MatchString(cleaned) {
		findings = append(findings, rel+": raw HTML link or image is forbidden")
	}
	if match := hostToolLeakRe.FindString(body); match != "" {
		findings = append(findings, fmt.Sprintf("%s: host-specific tool name %q is forbidden in shared supagent source", rel, match))
	}
	if strings.Contains(name, "fmind-review-") || strings.HasPrefix(name, "_reviewer") {
		findings = append(findings, supagentRefFindings(rel, cleaned, validSupagents)...)
	}
	return findings
}
