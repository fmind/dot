package github

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

const maxWorkflowBytes = 1 << 20

var (
	exprRE      = regexp.MustCompile(`(?s)\$\{\{(.*?)\}\}`)
	secretRefRE = regexp.MustCompile(`\bsecrets(?:\.([A-Z_][A-Z0-9_]*)|\[['"]([A-Z_][A-Z0-9_]*)['"]\])`)
)

func compareSecretTargets(a, b secretTarget) int {
	if c := strings.Compare(a.Env, b.Env); c != 0 {
		return c
	}
	return strings.Compare(a.Name, b.Name)
}

func sortUniqueTargets(targets []secretTarget) []secretTarget {
	if len(targets) == 0 {
		return nil
	}
	slices.SortFunc(targets, compareSecretTargets)
	return slices.Compact(targets)
}

func sortUniqueStrings(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	slices.Sort(items)
	return slices.Compact(items)
}

func yamlMapGet(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Kind == yaml.ScalarNode && m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

func extractJobEnv(jobNode *yaml.Node) string {
	envNode := yamlMapGet(jobNode, "environment")
	if envNode == nil {
		return ""
	}
	if envNode.Kind == yaml.ScalarNode {
		return strings.TrimSpace(envNode.Value)
	}
	if envNode.Kind == yaml.MappingNode {
		if nameNode := yamlMapGet(envNode, "name"); nameNode != nil && nameNode.Kind == yaml.ScalarNode {
			return strings.TrimSpace(nameNode.Value)
		}
	}
	return ""
}

func collectJobSecretRefs(node *yaml.Node, wanted, found map[string]bool) {
	if node == nil {
		return
	}
	if node.Kind == yaml.ScalarNode {
		for _, exprMatch := range exprRE.FindAllStringSubmatch(node.Value, -1) {
			for _, refMatch := range secretRefRE.FindAllStringSubmatch(exprMatch[1], -1) {
				name := refMatch[1]
				if name == "" {
					name = refMatch[2]
				}
				if wanted[name] {
					found[name] = true
				}
			}
		}
		return
	}
	for _, child := range node.Content {
		collectJobSecretRefs(child, wanted, found)
	}
}

func parseWorkflowSecretTargets(filename string, raw []byte, wanted map[string]bool) ([]secretTarget, []string, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, nil, fmt.Errorf("workflow %s: parse YAML: %w", filename, err)
	}
	if len(doc.Content) == 0 {
		return nil, nil, nil
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, nil, nil
	}
	jobs := yamlMapGet(root, "jobs")
	if jobs == nil || jobs.Kind != yaml.MappingNode {
		return nil, nil, nil
	}
	var (
		targets  []secretTarget
		problems []string
	)
	for i := 0; i+1 < len(jobs.Content); i += 2 {
		jobName := jobs.Content[i].Value
		jobNode := jobs.Content[i+1]
		if jobNode.Kind != yaml.MappingNode {
			continue
		}
		found := make(map[string]bool)
		collectJobSecretRefs(jobNode, wanted, found)
		if len(found) == 0 {
			continue
		}
		names := make([]string, 0, len(found))
		for name := range found {
			names = append(names, name)
		}
		slices.Sort(names)

		envVal := extractJobEnv(jobNode)
		lowerEnv := strings.ToLower(envVal)
		if envVal == "" || strings.Contains(envVal, "${{") || (lowerEnv != releaseEnvName && lowerEnv != productionEnvName) {
			for _, name := range names {
				problems = append(problems, fmt.Sprintf("workflow %s job %q references secrets.%s without a supported static environment (release or production)", filename, jobName, name))
			}
			continue
		}
		for _, name := range names {
			targets = append(targets, secretTarget{Env: lowerEnv, Name: name})
		}
	}
	return sortUniqueTargets(targets), sortUniqueStrings(problems), nil
}

func escapeRepoPath(path string) string {
	parts := strings.Split(path, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

func (c *client) discoverWorkflowSecrets(ctx context.Context, base string, wantedNames []string) ([]secretTarget, []string, error) {
	dirPath := base + "/contents/.github/workflows"
	entries, err := apiGetTyped[[]ghContentEntry](ctx, c, dirPath, false, "", dirPath)
	if err != nil {
		if errors.Is(err, errNotFound) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	wanted := make(map[string]bool, len(wantedNames))
	for _, name := range wantedNames {
		wanted[name] = true
	}
	var (
		allTargets  []secretTarget
		allProblems []string
	)
	for _, entry := range entries {
		lowerName := strings.ToLower(entry.Name)
		if entry.Type != "file" || (!strings.HasSuffix(lowerName, ".yml") && !strings.HasSuffix(lowerName, ".yaml")) {
			continue
		}
		filePath := base + "/contents/" + escapeRepoPath(entry.Path)
		file, ferr := apiGetTyped[ghContentFile](ctx, c, filePath, false, "", filePath)
		if ferr != nil {
			return nil, nil, ferr
		}
		if file.Encoding != "base64" {
			return nil, nil, fmt.Errorf("workflow %s: unexpected content encoding %q", entry.Name, file.Encoding)
		}
		cleaned := strings.NewReplacer("\n", "", "\r", "").Replace(file.Content)
		if len(cleaned) > ((maxWorkflowBytes+2)/3)*4+4 {
			return nil, nil, fmt.Errorf("workflow %s: file exceeds %d bytes", entry.Name, maxWorkflowBytes)
		}
		decoded, derr := base64.StdEncoding.DecodeString(cleaned)
		if derr != nil {
			return nil, nil, fmt.Errorf("workflow %s: decode base64 content: %w", entry.Name, derr)
		}
		if len(decoded) > maxWorkflowBytes {
			return nil, nil, fmt.Errorf("workflow %s: file exceeds %d bytes", entry.Name, maxWorkflowBytes)
		}
		targets, problems, perr := parseWorkflowSecretTargets(entry.Name, decoded, wanted)
		if perr != nil {
			return nil, nil, perr
		}
		allTargets = append(allTargets, targets...)
		allProblems = append(allProblems, problems...)
	}
	return sortUniqueTargets(allTargets), sortUniqueStrings(allProblems), nil
}
