package trust

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/jsonc"
)

var copilotCommentRe = regexp.MustCompile(`^\s*//`)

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
	target  string
	text    string
	mode    os.FileMode
	hasMode bool
}

func (pw plannedTrustWrite) apply(home string) error {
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
