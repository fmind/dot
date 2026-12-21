package trust

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/sync"
)

var (
	copilotCommentRe = regexp.MustCompile(`^\s*//`)
	slugSanitizeRe   = regexp.MustCompile(`[^a-z0-9-.:]+`)
)

func readTrustText(p string) (string, error) {
	if _, _, err := fsx.LstatRegular(p, "trust file"); err != nil {
		return "", err
	}
	// #nosec G304 -- validated regular trust file path.
	data, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", errs.New(errs.CodeRuntime, fmt.Sprintf("failed to read trust file %s: %v", p, err))
	}
	if !utf8.Valid(data) {
		return "", errs.New(errs.CodeRuntime, p+" is not valid UTF-8")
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
		return errs.New(errs.CodeRuntime, fmt.Sprintf("failed to write trust file %s: %v", p, err))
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

func updateTrustedList(p, key string, folders []string, home string, allowComments, write bool) ([]string, error) {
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
	data, err := sync.ParseJSONObject(raw, p, format)
	if err != nil {
		return nil, err
	}
	var trusted []any
	if cur, exists := data.Get(key); exists {
		var ok bool
		trusted, ok = cur.([]any)
		if !ok {
			return nil, errs.New(errs.CodeRuntime, p+": "+key+" must be a JSON array")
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
		data.Set(key, trusted)
		if err := writeTrustText(p, header+sync.FormatJSONObject(data), home, 0, false); err != nil {
			return nil, err
		}
	}
	return changed, nil
}

func updatePiTrust(p string, folders []string, home string, write bool) ([]string, error) {
	raw, err := readTrustText(p)
	if err != nil {
		return nil, err
	}
	data, err := sync.ParseJSONObject(raw, p, "json")
	if err != nil {
		return nil, err
	}
	for _, k := range data.Keys {
		if _, ok := data.Values[k].(bool); !ok {
			return nil, errs.New(errs.CodeRuntime, p+": trust entries must map paths to booleans")
		}
	}
	var changed []string
	for _, f := range folders {
		if b, ok := data.Values[f].(bool); !ok || !b {
			changed = append(changed, f)
		}
	}
	if len(changed) > 0 && write {
		for _, f := range changed {
			data.Set(f, true)
		}
		if err := writeTrustText(p, sync.FormatSortedJSONObject(data), home, 0o600, true); err != nil {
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
	data, err := sync.ParseJSONObject(text, p, "json")
	if err != nil {
		return nil, err
	}
	out := make(map[string]struct{})
	pr, exists := data.Get("projectResources")
	if !exists || pr == nil {
		return out, nil
	}
	prObj, ok := pr.(*sync.JSONObject)
	if !ok {
		return nil, errs.New(errs.CodeRuntime, p+": projectResources.resources must be a JSON array of objects")
	}
	resVal, hasRes := prObj.Get("resources")
	if !hasRes || resVal == nil {
		return out, nil
	}
	resources, ok := resVal.([]any)
	if !ok {
		return nil, errs.New(errs.CodeRuntime, p+": projectResources.resources must be a JSON array of objects")
	}
	for _, entry := range resources {
		obj, ok := entry.(*sync.JSONObject)
		if !ok {
			return nil, errs.New(errs.CodeRuntime, p+": projectResources.resources must be a JSON array of objects")
		}
		uri, _ := obj.Get("folderUri")
		uriStr, _ := uri.(string)
		if uriStr == "" {
			if gf, ok := obj.Get("gitFolder"); ok {
				if gfObj, ok := gf.(*sync.JSONObject); ok {
					u2, _ := gfObj.Get("folderUri")
					uriStr, _ = u2.(string)
				}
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

func loadAgyProjectFolders(registry, home string) (map[string]struct{}, error) {
	if err := fsx.RejectSymlinkPath(registry, home, "project registry"); err != nil {
		return nil, err
	}
	info, err := os.Stat(registry)
	if err != nil || !info.IsDir() {
		return nil, nil //nolint:nilerr // missing project registry means nothing to update
	}
	entries, err := os.ReadDir(registry)
	if err != nil {
		return nil, err
	}
	listed := make(map[string]struct{})
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		p := filepath.Join(registry, e.Name())
		text, err := readTrustText(p)
		if err != nil {
			return nil, err
		}
		set, err := agyProjectFolders(p, text)
		if err != nil {
			return nil, err
		}
		for k := range set {
			listed[k] = struct{}{}
		}
	}
	return listed, nil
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
	if rel, err := filepath.Rel(home, folder); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
		return rel
	}
	return folder
}

func registerAgyProjects(folders, include []string, home string, write bool) ([]string, error) {
	registry := filepath.Join(home, ".gemini", "config", "projects")
	listed, err := loadAgyProjectFolders(registry, home)
	if err != nil || listed == nil {
		return nil, err
	}
	patterns := make([]string, len(include))
	for i, pat := range include {
		patterns[i] = fsx.EvalRealAncestor(config.ExpandPath(pat, home))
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
			resObj := sync.NewJSONObject()
			resObj.Set("folderUri", u.String())
			pr := sync.NewJSONObject()
			pr.Set("resources", []any{resObj})
			payload := sync.NewJSONObject()
			payload.Set("id", projectID)
			payload.Set("name", name)
			payload.Set("projectResources", pr)
			if err := writeTrustText(target, sync.FormatJSONObject(payload), home, 0, false); err != nil {
				return nil, err
			}
		}
		listed[folder] = struct{}{}
		added = append(added, folder)
	}
	return added, nil
}

func checkTrustedList(p, key string, folders []string, allowComments bool) (map[string]struct{}, error) {
	raw, err := readTrustText(p)
	if err != nil {
		return nil, err
	}
	out := make(map[string]struct{})
	if strings.TrimSpace(raw) == "" {
		return out, nil
	}
	format := "json"
	if allowComments {
		format = "jsonc"
	}
	data, err := sync.ParseJSONObject(raw, p, format)
	if err != nil {
		return nil, err
	}
	val, exists := data.Get(key)
	if !exists || val == nil {
		return out, nil
	}
	items, ok := val.([]any)
	if !ok {
		return nil, errs.New(errs.CodeRuntime, p+": "+key+" must be a JSON array")
	}
	trusted := resolvedAbsSet(items)
	for _, f := range folders {
		if _, ok := trusted[f]; ok {
			out[f] = struct{}{}
		}
	}
	return out, nil
}

func checkPiTrust(p string, folders []string) (map[string]struct{}, error) {
	raw, err := readTrustText(p)
	if err != nil {
		return nil, err
	}
	out := make(map[string]struct{})
	if strings.TrimSpace(raw) == "" {
		return out, nil
	}
	data, err := sync.ParseJSONObject(raw, p, "json")
	if err != nil {
		return nil, err
	}
	trusted := make(map[string]struct{})
	for _, k := range data.Keys {
		b, ok := data.Values[k].(bool)
		if !ok {
			return nil, errs.New(errs.CodeRuntime, p+": trust entries must map paths to booleans")
		}
		if b && filepath.IsAbs(k) {
			trusted[fsx.EvalReal(k)] = struct{}{}
		}
	}
	for _, f := range folders {
		if _, ok := trusted[f]; ok {
			out[f] = struct{}{}
		}
	}
	return out, nil
}
