package trust

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/jsonc"
	"github.com/fmind/dot/dot/internal/report"
)

var (
	copilotCommentRe = regexp.MustCompile(`^\s*//`)
	slugSanitizeRe   = regexp.MustCompile(`[^a-z0-9-.:]+`)
)

// harnessStore describes one agent harness's folder trust file format and operations.
type harnessStore struct {
	name          string
	rel           string
	arrayKey      string // non-empty for JSON/JSONC array harnesses; empty for Pi map[path]bool
	allowComments bool
	mode          os.FileMode
}

var allHarnessStores = []harnessStore{
	{name: "agy", rel: agySettingsRel, arrayKey: "trustedWorkspaces"},
	{name: "copilot", rel: copilotConfigRel, arrayKey: "trustedFolders", allowComments: true},
	{name: "pi", rel: piTrustRel, mode: 0o600},
}

func (h harnessStore) filePath(home string) string {
	return filepath.Join(home, h.rel)
}

func (h harnessStore) format() jsonc.Format {
	if h.allowComments {
		return jsonc.FormatJSONC
	}
	return jsonc.FormatJSON
}

func (h harnessStore) installed(home string) (bool, error) {
	dir := filepath.Dir(h.filePath(home))
	if err := fsx.RejectSymlinkPath(dir, home, "harness directory"); err != nil {
		return false, err
	}
	info, err := os.Stat(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return info.IsDir(), nil
}

func (h harnessStore) readEntries(home string) ([]string, error) {
	p := h.filePath(home)
	raw, err := readTrustText(p)
	if err != nil || strings.TrimSpace(raw) == "" {
		return nil, err
	}
	data, err := jsonc.ParseObject(raw, p, h.format())
	if err != nil {
		return nil, err
	}
	if h.arrayKey == "" {
		piMap, err := decodePiTrustMap(p, data)
		if err != nil {
			return nil, err
		}
		var out []string
		for k, b := range piMap {
			if b {
				out = append(out, k)
			}
		}
		slices.Sort(out)
		return out, nil
	}
	arr, err := decodeTrustedArray(p, h.arrayKey, data)
	if err != nil {
		return nil, err
	}
	var entries []string
	for _, item := range arr {
		if item.Kind() != '"' {
			continue
		}
		var s string
		if uerr := json.Unmarshal(item, &s); uerr == nil {
			entries = append(entries, s)
		}
	}
	return entries, nil
}

func (h harnessStore) planAdd(home string, folders []string) ([]string, *plannedTrustWrite, error) {
	p := h.filePath(home)
	raw, err := readTrustText(p)
	if err != nil {
		return nil, nil, err
	}
	header := ""
	if h.allowComments {
		header = splitCopilotHeader(raw)
	}
	data, err := jsonc.ParseObject(raw, p, h.format())
	if err != nil {
		return nil, nil, err
	}
	if h.arrayKey == "" {
		piMap, err := decodePiTrustMap(p, data)
		if err != nil {
			return nil, nil, err
		}
		trusted := make(map[string]struct{})
		for k, b := range piMap {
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
		if len(changed) == 0 {
			return nil, nil, nil
		}
		for _, f := range changed {
			data[f] = jsontext.Value("true")
		}
		rendered, err := jsonc.FormatObject(data)
		if err != nil {
			return nil, nil, err
		}
		return changed, &plannedTrustWrite{target: p, text: rendered, mode: h.mode, hasMode: h.mode != 0}, nil
	}
	trusted, err := decodeTrustedArray(p, h.arrayKey, data)
	if err != nil {
		return nil, nil, err
	}
	existing := resolvedAbsSet(trusted)
	var changed []string
	for _, f := range folders {
		if _, ok := existing[fsx.EvalReal(f)]; !ok {
			changed = append(changed, f)
		}
	}
	if len(changed) == 0 {
		return nil, nil, nil
	}
	for _, f := range changed {
		enc, merr := json.Marshal(f)
		if merr != nil {
			return nil, nil, merr
		}
		trusted = append(trusted, jsontext.Value(enc))
	}
	arrRaw, merr := json.Marshal(trusted)
	if merr != nil {
		return nil, nil, merr
	}
	data[h.arrayKey] = jsontext.Value(arrRaw)
	rendered, err := jsonc.FormatObject(data)
	if err != nil {
		return nil, nil, err
	}
	return changed, &plannedTrustWrite{target: p, text: header + rendered, mode: h.mode, hasMode: h.mode != 0}, nil
}

func (h harnessStore) planPrune(home string, shouldPrune func(string) bool) (plannedTrustWrite, bool, error) {
	p := h.filePath(home)
	raw, err := readTrustText(p)
	if err != nil || strings.TrimSpace(raw) == "" {
		return plannedTrustWrite{}, false, err
	}
	header := ""
	if h.allowComments {
		header = splitCopilotHeader(raw)
	}
	data, err := jsonc.ParseObject(raw, p, h.format())
	if err != nil {
		return plannedTrustWrite{}, false, err
	}
	if h.arrayKey == "" {
		piMap, err := decodePiTrustMap(p, data)
		if err != nil {
			return plannedTrustWrite{}, false, err
		}
		changed := false
		for k, b := range piMap {
			if b && shouldPrune(k) {
				delete(data, k)
				changed = true
			}
		}
		if !changed {
			return plannedTrustWrite{}, false, nil
		}
		rendered, err := jsonc.FormatObject(data)
		if err != nil {
			return plannedTrustWrite{}, false, err
		}
		return plannedTrustWrite{target: p, text: rendered, mode: h.mode, hasMode: h.mode != 0}, true, nil
	}
	arr, err := decodeTrustedArray(p, h.arrayKey, data)
	if err != nil {
		return plannedTrustWrite{}, false, err
	}
	if len(arr) == 0 {
		return plannedTrustWrite{}, false, nil
	}
	kept := make([]jsontext.Value, 0, len(arr))
	changed := false
	for _, item := range arr {
		if item.Kind() == '"' {
			var s string
			if uerr := json.Unmarshal(item, &s); uerr == nil && shouldPrune(s) {
				changed = true
				continue
			}
		}
		kept = append(kept, item)
	}
	if !changed {
		return plannedTrustWrite{}, false, nil
	}
	arrRaw, merr := json.Marshal(kept)
	if merr != nil {
		return plannedTrustWrite{}, false, merr
	}
	data[h.arrayKey] = jsontext.Value(arrRaw)
	rendered, err := jsonc.FormatObject(data)
	if err != nil {
		return plannedTrustWrite{}, false, err
	}
	return plannedTrustWrite{target: p, text: header + rendered, mode: h.mode, hasMode: h.mode != 0}, true, nil
}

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
	data, err := fsx.ReadRootUTF8Bounded(root, filepath.Base(p), maxTrustFileBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		if errors.Is(err, fsx.ErrInvalidUTF8) {
			return "", errors.New(p + " is not valid UTF-8")
		}
		if errors.Is(err, fsx.ErrSymlink) {
			return "", fmt.Errorf("refusing symlinked trust file: %s (%w)", p, fsx.ErrSymlink)
		}
		if errors.Is(err, fsx.ErrNotRegular) {
			return "", fmt.Errorf("refusing non-regular trust file: %s (%w)", p, fsx.ErrNotRegular)
		}
		return "", fmt.Errorf("failed to read trust file %s: %w", p, err)
	}
	return string(data), nil
}

type plannedTrustWrite struct {
	target    string
	text      string
	mode      os.FileMode
	hasMode   bool
	exclusive bool
}

func (pw plannedTrustWrite) apply(home string) error {
	if pw.exclusive {
		if err := fsx.RejectSymlinkPath(filepath.Dir(pw.target), home, "trust directory"); err != nil {
			return err
		}
		if err := fsx.WriteAtomicFileExclusive(pw.target, []byte(pw.text), 0o600); err != nil {
			return fmt.Errorf("failed to write trust file %s: %w", pw.target, err)
		}
		return nil
	}
	return writeTrustText(pw.target, pw.text, home, pw.mode, pw.hasMode)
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

func resolvedAbsSet(items []jsontext.Value) map[string]struct{} {
	out := make(map[string]struct{})
	for _, item := range items {
		if item.Kind() != '"' {
			continue
		}
		var s string
		if err := json.Unmarshal(item, &s); err != nil || !filepath.IsAbs(s) {
			continue
		}
		out[fsx.EvalReal(s)] = struct{}{}
	}
	return out
}

func decodeTrustedArray(p, key string, data jsonc.Object) ([]jsontext.Value, error) {
	cur, exists := data[key]
	if !exists || len(cur) == 0 || cur.Kind() == 'n' {
		return nil, nil
	}
	if cur.Kind() != '[' {
		return nil, errors.New(p + ": " + key + " must be a JSON array")
	}
	var items []jsontext.Value
	if err := json.Unmarshal(cur, &items); err != nil {
		return nil, errors.New(p + ": " + key + " must be a JSON array")
	}
	return items, nil
}

func decodePiTrustMap(p string, data jsonc.Object) (map[string]bool, error) {
	out := make(map[string]bool, len(data))
	for k, v := range data {
		if v.Kind() != 't' && v.Kind() != 'f' {
			return nil, errors.New(p + ": trust entries must map paths to booleans")
		}
		var b bool
		if err := json.Unmarshal(v, &b); err != nil {
			return nil, errors.New(p + ": trust entries must map paths to booleans")
		}
		out[k] = b
	}
	return out, nil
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

type agyGitFolder struct {
	FolderURI string `json:"folderUri,omitempty"`
}

type agyProjectResource struct {
	FolderURI string        `json:"folderUri,omitempty"`
	GitFolder *agyGitFolder `json:"gitFolder,omitempty"`
}

type agyProjectResources struct {
	Resources []agyProjectResource `json:"resources"`
}

type agyProjectDoc struct {
	ID               string               `json:"id,omitempty"`
	Name             string               `json:"name,omitempty"`
	ProjectResources *agyProjectResources `json:"projectResources,omitempty"`
}

func parseAgyProjectDoc(p, text string) (agyProjectDoc, error) {
	if strings.TrimSpace(text) == "" {
		return agyProjectDoc{}, nil
	}
	var doc agyProjectDoc
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		return agyProjectDoc{}, fmt.Errorf("%s: projectResources.resources must be a JSON array of objects: %w", p, err)
	}
	return doc, nil
}

func addFileURI(out map[string]struct{}, uriStr string) {
	if !strings.HasPrefix(uriStr, "file://") {
		return
	}
	u, err := url.Parse(uriStr)
	if err != nil || u.Path == "" {
		return
	}
	if u.Host != "" && u.Host != "localhost" {
		return
	}
	out[fsx.EvalReal(u.Path)] = struct{}{}
}

func extractAgyProjectFolders(doc agyProjectDoc) map[string]struct{} {
	out := make(map[string]struct{})
	if doc.ProjectResources == nil {
		return out
	}
	for _, entry := range doc.ProjectResources.Resources {
		addFileURI(out, entry.FolderURI)
		if entry.GitFolder != nil {
			addFileURI(out, entry.GitFolder.FolderURI)
		}
	}
	return out
}

func agyProjectFolders(p, text string) (map[string]struct{}, error) {
	doc, err := parseAgyProjectDoc(p, text)
	if err != nil {
		return nil, err
	}
	return extractAgyProjectFolders(doc), nil
}

func loadAgyProjectFolders(registry, home string) (map[string]struct{}, bool, error) {
	if err := fsx.RejectSymlinkPath(registry, home, "project registry"); err != nil {
		return nil, false, err
	}
	info, err := os.Stat(registry)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if !info.IsDir() {
		return nil, false, nil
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
	if slug == "" {
		return "", "", false, nil
	}
	projectID = "local-" + slug + "-" + digest[:8]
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

func agyProjectName(folder, home string) string {
	if rel, ok := strings.CutPrefix(report.DisplayPathInHome(folder, home), "~"+string(filepath.Separator)); ok {
		if strings.HasPrefix(rel, ".") {
			return filepath.Base(folder)
		}
		return rel
	}
	return folder
}

func planAgyProjects(folders, include []string, home string) ([]string, []plannedTrustWrite, error) {
	registry := filepath.Join(home, ".gemini", "config", "projects")
	listed, ok, err := loadAgyProjectFolders(registry, home)
	if err != nil || !ok {
		return nil, nil, err
	}
	patterns := make([]string, len(include))
	for i, pat := range include {
		patterns[i] = fsx.EvalRealAncestor(fsx.ExpandPath(pat, home))
	}
	var added []string
	var writes []plannedTrustWrite
	for _, folder := range folders {
		if _, err := os.Stat(filepath.Join(folder, ".git")); err != nil {
			continue
		}
		if _, ok := listed[folder]; ok || !matchesAnyPattern(folder, patterns) {
			continue
		}
		name := agyProjectName(folder, home)
		projectID, target, ok, err := resolveAgyProjectSlot(registry, folder, name)
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			continue
		}
		u := url.URL{Scheme: "file", Path: folder}
		payload := agyProjectDoc{
			ID:   projectID,
			Name: name,
			ProjectResources: &agyProjectResources{
				Resources: []agyProjectResource{{FolderURI: u.String()}},
			},
		}
		encoded, err := json.Marshal(payload, jsontext.WithIndent("  "), json.Deterministic(true))
		if err != nil {
			return nil, nil, err
		}
		writes = append(writes, plannedTrustWrite{
			target:    target,
			text:      string(encoded) + "\n",
			mode:      0o600,
			hasMode:   true,
			exclusive: true,
		})
		listed[folder] = struct{}{}
		added = append(added, folder)
	}
	return added, writes, nil
}
