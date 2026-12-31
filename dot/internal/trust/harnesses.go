package trust

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/fmind/dot/dot/internal/fsx"
)

const maxTrustFileBytes = 4 << 20

// harnessStore describes one agent harness's folder trust file format and operations.
type harnessStore struct {
	name        string
	rel         string
	arrayKey    string // non-empty for JSON array harnesses; empty for Pi map[path]bool
	allowHeader bool
	mode        os.FileMode
}

var allHarnessStores = []harnessStore{
	{name: "agy", rel: agySettingsRel, arrayKey: "trustedWorkspaces"},
	{name: "copilot", rel: copilotConfigRel, arrayKey: "trustedFolders", allowHeader: true},
	{name: "pi", rel: piTrustRel, mode: 0o600},
}

func (h harnessStore) filePath(home string) string {
	return filepath.Join(home, h.rel)
}

// splitLeadingComments separates leading // header lines (such as Copilot CLI's
// ~/.copilot/config.json banner) from the JSON body so stdlib json/v2 can parse it.
func splitLeadingComments(text string) (header, body string) {
	rest := text
	hasComment := false
	for rest != "" {
		line, after, hasNL := strings.Cut(rest, "\n")
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "//") {
			hasComment = true
		} else if trimmed != "" {
			break
		}
		if !hasNL {
			rest = ""
			break
		}
		rest = after
	}
	if !hasComment {
		return "", text
	}
	header = text[:len(text)-len(rest)]
	if !strings.HasSuffix(header, "\n") {
		header += "\n"
	}
	return header, rest
}

func (h harnessStore) parseRaw(raw, label string) (string, map[string]jsontext.Value, error) {
	var header string
	if h.allowHeader {
		header, raw = splitLeadingComments(raw)
	}
	data, err := parseJSONObject(raw, label)
	return header, data, err
}

func parseJSONObject(text, label string) (map[string]jsontext.Value, error) {
	if strings.TrimSpace(text) == "" {
		return map[string]jsontext.Value{}, nil
	}
	val := jsontext.Value(text)
	if err := val.Compact(jsontext.ReorderRawObjects(true)); err != nil {
		return nil, fmt.Errorf("%s: invalid JSON: %w", label, err)
	}
	if val.Kind() != '{' {
		return nil, errors.New(label + ": existing configuration must be an object")
	}
	var obj map[string]jsontext.Value
	if err := json.Unmarshal(val, &obj); err != nil {
		return nil, fmt.Errorf("%s: invalid JSON: %w", label, err)
	}
	for k, v := range obj {
		obj[k] = slices.Clone(v)
	}
	return obj, nil
}

func formatJSONObject(obj map[string]jsontext.Value) (string, error) {
	raw, err := json.Marshal(obj, json.Deterministic(true), jsontext.ReorderRawObjects(true), jsontext.WithIndent("  "))
	if err != nil {
		return "", fmt.Errorf("format json object: %w", err)
	}
	return string(raw) + "\n", nil
}

func rejectSymlinkSegments(root *os.Root, rel, label string) error {
	var cur string
	for part := range strings.SplitSeq(filepath.ToSlash(rel), "/") {
		if part == "" || part == "." {
			continue
		}
		if cur == "" {
			cur = part
		} else {
			cur += "/" + part
		}
		info, err := root.Lstat(filepath.FromSlash(cur))
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing symlinked %s: %s (%w)", label, cur, fsx.ErrSymlink)
		}
	}
	return nil
}

func (h harnessStore) installed(home string) (bool, error) {
	root, err := os.OpenRoot(home)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	defer func() { _ = root.Close() }()
	dirRel := filepath.Dir(h.rel)
	if err := rejectSymlinkSegments(root, dirRel, "harness directory"); err != nil {
		return false, err
	}
	info, err := root.Stat(dirRel)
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
	raw, err := readTrustText(home, h.rel)
	if err != nil || strings.TrimSpace(raw) == "" {
		return nil, err
	}
	_, data, err := h.parseRaw(raw, p)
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
	raw, err := readTrustText(home, h.rel)
	if err != nil {
		return nil, nil, err
	}
	header, data, err := h.parseRaw(raw, p)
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
			realF := fsx.EvalReal(f)
			if _, ok := trusted[realF]; !ok {
				trusted[realF] = struct{}{}
				changed = append(changed, f)
			}
		}
		if len(changed) == 0 {
			return nil, nil, nil
		}
		for _, f := range changed {
			data[f] = jsontext.Value("true")
		}
		rendered, err := formatJSONObject(data)
		if err != nil {
			return nil, nil, err
		}
		return changed, &plannedTrustWrite{rel: h.rel, text: header + rendered, mode: h.mode, hasMode: h.mode != 0}, nil
	}
	trusted, err := decodeTrustedArray(p, h.arrayKey, data)
	if err != nil {
		return nil, nil, err
	}
	existing := resolvedAbsSet(trusted)
	var changed []string
	for _, f := range folders {
		realF := fsx.EvalReal(f)
		if _, ok := existing[realF]; !ok {
			existing[realF] = struct{}{}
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
	rendered, err := formatJSONObject(data)
	if err != nil {
		return nil, nil, err
	}
	return changed, &plannedTrustWrite{rel: h.rel, text: header + rendered, mode: h.mode, hasMode: h.mode != 0}, nil
}

func (h harnessStore) planPrune(home string, shouldPrune func(string) bool) (plannedTrustWrite, bool, error) {
	p := h.filePath(home)
	raw, err := readTrustText(home, h.rel)
	if err != nil || strings.TrimSpace(raw) == "" {
		return plannedTrustWrite{}, false, err
	}
	header, data, err := h.parseRaw(raw, p)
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
		rendered, err := formatJSONObject(data)
		if err != nil {
			return plannedTrustWrite{}, false, err
		}
		return plannedTrustWrite{rel: h.rel, text: header + rendered, mode: h.mode, hasMode: h.mode != 0}, true, nil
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
	rendered, err := formatJSONObject(data)
	if err != nil {
		return plannedTrustWrite{}, false, err
	}
	return plannedTrustWrite{rel: h.rel, text: header + rendered, mode: h.mode, hasMode: h.mode != 0}, true, nil
}

func readTrustText(home, rel string) (string, error) {
	p := filepath.Join(home, rel)
	root, err := os.OpenRoot(home)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", fmt.Errorf("failed to read trust file %s: %w", p, err)
	}
	defer func() { _ = root.Close() }()
	if err := rejectSymlinkSegments(root, rel, "trust file"); err != nil {
		return "", err
	}
	leafInfo, err := root.Lstat(rel)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", fmt.Errorf("failed to read trust file %s: %w", p, err)
	}
	if !leafInfo.Mode().IsRegular() {
		return "", fmt.Errorf("refusing non-regular trust file: %s (%w)", p, fsx.ErrNotRegular)
	}
	f, err := root.OpenFile(rel, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", fmt.Errorf("failed to read trust file %s: %w", p, err)
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil {
		return "", fmt.Errorf("failed to read trust file %s: %w", p, err)
	}
	if !os.SameFile(leafInfo, fi) || !fi.Mode().IsRegular() {
		return "", fmt.Errorf("refusing non-regular trust file: %s (%w)", p, fsx.ErrNotRegular)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxTrustFileBytes+1))
	if err != nil {
		return "", fmt.Errorf("failed to read trust file %s: %w", p, err)
	}
	if int64(len(data)) > maxTrustFileBytes {
		return "", fmt.Errorf("failed to read trust file %s: %w", p, fsx.ErrTooLarge)
	}
	if !utf8.Valid(data) {
		return "", errors.New(p + " is not valid UTF-8")
	}
	return string(data), nil
}

type plannedTrustWrite struct {
	rel     string
	text    string
	mode    os.FileMode
	hasMode bool
}

func (pw plannedTrustWrite) apply(home string) error {
	return writeTrustText(home, pw.rel, pw.text, pw.mode, pw.hasMode)
}

func writeTrustText(home, rel, text string, mode os.FileMode, hasMode bool) error {
	p := filepath.Join(home, rel)
	root, err := os.OpenRoot(home)
	if err != nil {
		return fmt.Errorf("failed to write trust file %s: %w", p, err)
	}
	defer func() { _ = root.Close() }()
	if err := rejectSymlinkSegments(root, rel, "trust file"); err != nil {
		return err
	}
	fileMode := os.FileMode(0o600)
	if hasMode {
		fileMode = mode
	} else if info, lerr := root.Lstat(rel); lerr == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("refusing non-regular trust file: %s (%w)", p, fsx.ErrNotRegular)
		}
		fileMode = info.Mode().Perm()
	} else if !errors.Is(lerr, os.ErrNotExist) {
		return fmt.Errorf("failed to write trust file %s: %w", p, lerr)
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

func decodeTrustedArray(p, key string, data map[string]jsontext.Value) ([]jsontext.Value, error) {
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

func decodePiTrustMap(p string, data map[string]jsontext.Value) (map[string]bool, error) {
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
