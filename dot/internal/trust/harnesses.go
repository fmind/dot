package trust

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/jsonc"
	"github.com/fmind/dot/dot/internal/report"
)

var (
	copilotCommentRe = regexp.MustCompile(`^\s*//`)
	slugSanitizeRe   = regexp.MustCompile(`[^a-z0-9-.:]+`)
)

func readTrustText(p string) (string, error) {
	const maxTrustFileBytes = 4 << 20
	root, err := os.OpenRoot(filepath.Dir(p))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", fmt.Errorf("failed to read trust file %s: %w", p, err)
	}
	defer func() { _ = root.Close() }()
	data, err := fsx.ReadRootFileBounded(root, filepath.Base(p), maxTrustFileBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		if errors.Is(err, fsx.ErrSymlink) {
			return "", fmt.Errorf("refusing symlinked trust file: %s (%w)", p, fsx.ErrSymlink)
		}
		if errors.Is(err, fsx.ErrNotRegular) {
			return "", fmt.Errorf("refusing non-regular trust file: %s (%w)", p, fsx.ErrNotRegular)
		}
		return "", fmt.Errorf("failed to read trust file %s: %w", p, err)
	}
	if !utf8.Valid(data) {
		return "", errors.New(p + " is not valid UTF-8")
	}
	return string(data), nil
}

func writeTrustText(p, text, home string, mode os.FileMode, hasMode bool) error {
	if err := fsx.RejectSymlinkPath(filepath.Dir(p), home, "trust directory"); err != nil {
		return err
	}
	info, exists, err := fsx.LstatRegular(p, "trust file")
	if err != nil {
		return err
	}
	fileMode := os.FileMode(0o600)
	if hasMode {
		fileMode = mode
	} else if exists {
		fileMode = info.Mode().Perm()
	}
	if err := fsx.WriteAtomicFile(p, []byte(text), fileMode); err != nil {
		return fmt.Errorf("failed to write trust file %s: %w", p, err)
	}
	return nil
}

func resolvedAbsSet(items []any) map[string]struct{} {
	out := make(map[string]struct{})
	for _, item := range items {
		s, ok := item.(string)
		if !ok || !filepath.IsAbs(s) {
			continue
		}
		out[fsx.EvalReal(s)] = struct{}{}
	}
	return out
}

// splitCopilotHeader preserves only leading `//` header comments when rewriting JSONC.
func splitCopilotHeader(raw string) string {
	var header strings.Builder
	for line := range strings.SplitAfterSeq(raw, "\n") {
		if copilotCommentRe.MatchString(line) {
			header.WriteString(line)
			if !strings.HasSuffix(line, "\n") {
				header.WriteByte('\n')
			}
			continue
		}
		if strings.TrimSpace(line) != "" {
			break
		}
	}
	return header.String()
}

func syncTrustedList(p, key string, folders []string, home string, allowComments, write bool) ([]string, error) {
	raw, err := readTrustText(p)
	if err != nil {
		return nil, err
	}
	header := ""
	format := "json"
	if allowComments {
		header = splitCopilotHeader(raw)
		format = "jsonc"
	}
	data, err := jsonc.ParseObject(raw, p, format)
	if err != nil {
		return nil, err
	}
	var trusted []any
	if cur, exists := data[key]; exists && cur != nil {
		var ok bool
		trusted, ok = cur.([]any)
		if !ok {
			return nil, errors.New(p + ": " + key + " must be a JSON array")
		}
	}
	existing := resolvedAbsSet(trusted)
	var changed []string
	for _, f := range folders {
		if _, ok := existing[fsx.EvalReal(f)]; !ok {
			changed = append(changed, f)
		}
	}
	if len(changed) > 0 && write {
		for _, f := range changed {
			trusted = append(trusted, f)
		}
		data[key] = trusted
		rendered, err := jsonc.FormatObject(data)
		if err != nil {
			return nil, err
		}
		if err := writeTrustText(p, header+rendered, home, 0, false); err != nil {
			return nil, err
		}
	}
	return changed, nil
}

func syncPiTrust(p string, folders []string, home string, write bool) ([]string, error) {
	raw, err := readTrustText(p)
	if err != nil {
		return nil, err
	}
	data, err := jsonc.ParseObject(raw, p, "json")
	if err != nil {
		return nil, err
	}
	trusted := make(map[string]struct{})
	for k, v := range data {
		b, ok := v.(bool)
		if !ok {
			return nil, errors.New(p + ": trust entries must map paths to booleans")
		}
		if b && filepath.IsAbs(k) {
			trusted[fsx.EvalReal(k)] = struct{}{}
		}
	}
	var changed []string
	for _, f := range folders {
		if _, ok := trusted[fsx.EvalReal(f)]; !ok {
			changed = append(changed, f)
		}
	}
	if len(changed) > 0 && write {
		for _, f := range changed {
			data[f] = true
		}
		rendered, err := jsonc.FormatObject(data)
		if err != nil {
			return nil, err
		}
		if err := writeTrustText(p, rendered, home, 0o600, true); err != nil {
			return nil, err
		}
	}
	return changed, nil
}

func harnessInstalled(rel, home string) (bool, error) {
	dir := filepath.Dir(filepath.Join(home, rel))
	if err := fsx.RejectSymlinkPath(dir, home, "harness directory"); err != nil {
		return false, err
	}
	info, err := os.Stat(dir)
	return err == nil && info.IsDir(), nil
}

func agyProjectFolders(p, text string) (map[string]struct{}, error) {
	data, err := jsonc.ParseObject(text, p, "json")
	if err != nil {
		return nil, err
	}
	out := make(map[string]struct{})
	pr, exists := data["projectResources"]
	if !exists || pr == nil {
		return out, nil
	}
	prObj, ok := pr.(map[string]any) //allow:dynamic-map edits arbitrary harness project JSONC objects via jsonc.FormatObject
	if !ok {
		return nil, errors.New(p + ": projectResources.resources must be a JSON array of objects")
	}
	resVal, hasRes := prObj["resources"]
	if !hasRes || resVal == nil {
		return out, nil
	}
	resources, ok := resVal.([]any)
	if !ok {
		return nil, errors.New(p + ": projectResources.resources must be a JSON array of objects")
	}
	for _, entry := range resources {
		obj, ok := entry.(map[string]any) //allow:dynamic-map edits arbitrary harness project JSONC objects via jsonc.FormatObject
		if !ok {
			return nil, errors.New(p + ": projectResources.resources must be a JSON array of objects")
		}
		uriStr, _ := obj["folderUri"].(string)
		if uriStr == "" {
			if gfObj, ok := obj["gitFolder"].(map[string]any); ok { //allow:dynamic-map edits arbitrary harness project JSONC objects via jsonc.FormatObject
				uriStr, _ = gfObj["folderUri"].(string)
			}
		}
		if strings.HasPrefix(uriStr, "file://") {
			if u, err := url.Parse(uriStr); err == nil && u.Path != "" {
				out[fsx.EvalReal(u.Path)] = struct{}{}
			}
		}
	}
	return out, nil
}

func loadAgyProjectFolders(registry, home string) (map[string]struct{}, bool, error) {
	if err := fsx.RejectSymlinkPath(registry, home, "project registry"); err != nil {
		return nil, false, err
	}
	info, err := os.Stat(registry)
	if err != nil || !info.IsDir() {
		return nil, false, nil //nolint:nilerr // missing project registry means nothing to update
	}
	entries, err := os.ReadDir(registry)
	if err != nil {
		return nil, false, err
	}
	listed := make(map[string]struct{})
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		p := filepath.Join(registry, e.Name())
		text, err := readTrustText(p)
		if err != nil {
			return nil, false, err
		}
		set, err := agyProjectFolders(p, text)
		if err != nil {
			return nil, false, err
		}
		maps.Copy(listed, set)
	}
	return listed, true, nil
}

func resolveAgyProjectSlot(registry, folder, name string) (projectID, target string, ok bool, err error) {
	slug := strings.Trim(slugSanitizeRe.ReplaceAllString(strings.ToLower(name), "-"), "-.:")
	sum := sha256.Sum256([]byte(folder))
	digest := hex.EncodeToString(sum[:])
	projectID = "local-" + slug
	if slug == "" {
		projectID = "local-" + digest[:24]
	}
	target = filepath.Join(registry, projectID+".json")
	_, exists, err := fsx.LstatRegular(target, "trust file")
	if err != nil {
		return "", "", false, err
	}
	if !exists {
		return projectID, target, true, nil
	}
	if slug != "" {
		projectID = "local-" + slug + "-" + digest[:8]
	} else {
		projectID = "local-" + digest[:24]
	}
	target = filepath.Join(registry, projectID+".json")
	_, exists2, err := fsx.LstatRegular(target, "trust file")
	if err != nil {
		return "", "", false, err
	}
	if exists2 {
		return "", "", false, nil
	}
	return projectID, target, true, nil
}

func matchesAnyPattern(folder string, patterns []string) bool {
	for _, pat := range patterns {
		if fullMatch(folder, pat) {
			return true
		}
	}
	return false
}

func agyProjectName(folder, home, chezmoi string) string {
	if folder == chezmoi {
		return "fmind/dot"
	}
	if rel, ok := strings.CutPrefix(report.DisplayPathInHome(folder, home), "~"+string(filepath.Separator)); ok {
		return rel
	}
	return folder
}

func registerAgyProjects(folders, include []string, home string, write bool) ([]string, error) {
	registry := filepath.Join(home, ".gemini", "config", "projects")
	listed, ok, err := loadAgyProjectFolders(registry, home)
	if err != nil || !ok {
		return nil, err
	}
	patterns := make([]string, len(include))
	for i, pat := range include {
		patterns[i] = fsx.EvalRealAncestor(fsx.ExpandPath(pat, home))
	}
	chezmoi := fsx.EvalReal(filepath.Join(home, ".local", "share", "chezmoi"))
	var added []string
	for _, folder := range folders {
		if _, err := os.Stat(filepath.Join(folder, ".git")); err != nil {
			continue
		}
		if _, ok := listed[folder]; ok || !matchesAnyPattern(folder, patterns) {
			continue
		}
		name := agyProjectName(folder, home, chezmoi)
		projectID, target, ok, err := resolveAgyProjectSlot(registry, folder, name)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		if write {
			u := url.URL{Scheme: "file", Path: folder}
			payload := map[string]any{ //allow:dynamic-map edits arbitrary harness project JSONC objects via jsonc.FormatObject
				"id":   projectID,
				"name": name,
				"projectResources": map[string]any{ //allow:dynamic-map edits arbitrary harness project JSONC objects via jsonc.FormatObject
					"resources": []any{map[string]any{"folderUri": u.String()}}, //allow:dynamic-map edits arbitrary harness project JSONC objects via jsonc.FormatObject
				},
			}
			rendered, err := jsonc.FormatObject(payload)
			if err != nil {
				return nil, err
			}
			if err := writeTrustText(target, rendered, home, 0, false); err != nil {
				return nil, err
			}
		}
		listed[folder] = struct{}{}
		added = append(added, folder)
	}
	return added, nil
}
