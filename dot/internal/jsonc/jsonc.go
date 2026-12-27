// Package jsonc parses JSON and JSONC objects with deterministic deep merging and formatting.
package jsonc

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/tailscale/hujson"
)

// Number stores a raw JSON numeric token so 64-bit integers never lose float64 precision.
type Number string

// MarshalJSONTo emits the raw JSON numeric token verbatim.
func (n Number) MarshalJSONTo(enc *jsontext.Encoder) error {
	return enc.WriteValue(jsontext.Value(n))
}

func decodeAny(dec *jsontext.Decoder) (any, error) {
	tok, err := dec.ReadToken()
	if err != nil {
		return nil, err
	}
	switch tok.Kind() {
	case '{':
		obj := make(map[string]any) //allow:dynamic-map generic JSONC/JSON deep-merge and format utility
		for dec.PeekKind() != '}' {
			ktok, err := dec.ReadToken()
			if err != nil {
				return nil, err
			}
			key := ktok.String()
			if _, dup := obj[key]; dup {
				return nil, fmt.Errorf("duplicate JSON key %q", key)
			}
			v, err := decodeAny(dec)
			if err != nil {
				return nil, err
			}
			obj[key] = v
		}
		if _, err := dec.ReadToken(); err != nil {
			return nil, err
		}
		return obj, nil
	case '[':
		items := make([]any, 0)
		for dec.PeekKind() != ']' {
			v, err := decodeAny(dec)
			if err != nil {
				return nil, err
			}
			items = append(items, v)
		}
		if _, err := dec.ReadToken(); err != nil {
			return nil, err
		}
		return items, nil
	case '"':
		return tok.String(), nil
	case 't':
		return true, nil
	case 'f':
		return false, nil
	case 'n':
		return nil, nil //nolint:nilnil // JSON null decodes to nil value.
	case '0':
		return Number(tok.Clone().String()), nil
	default:
		return nil, fmt.Errorf("unexpected JSON token %q", tok.Kind())
	}
}

// CloneValue deep-copies a JSON value.
func CloneValue(v any) any {
	switch x := v.(type) {
	case map[string]any: //allow:dynamic-map generic JSONC/JSON deep-merge and format utility
		if x == nil {
			return nil
		}
		out := make(map[string]any, len(x)) //allow:dynamic-map generic JSONC/JSON deep-merge and format utility
		for k, val := range x {
			out[k] = CloneValue(val)
		}
		return out
	case []any:
		if x == nil {
			return nil
		}
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = CloneValue(item)
		}
		return out
	default:
		return v
	}
}

// DeepMerge recursively merges override over base without mutating either.
func DeepMerge(base, override map[string]any) map[string]any { //allow:dynamic-map generic JSONC/JSON deep-merge and format utility
	merged := make(map[string]any, len(base)+len(override)) //allow:dynamic-map generic JSONC/JSON deep-merge and format utility
	for k, v := range base {
		merged[k] = CloneValue(v)
	}
	for k, ov := range override {
		if ovObj, ok := ov.(map[string]any); ok { //allow:dynamic-map generic JSONC/JSON deep-merge and format utility
			if baseObj, ok := merged[k].(map[string]any); ok { //allow:dynamic-map generic JSONC/JSON deep-merge and format utility
				merged[k] = DeepMerge(baseObj, ovObj)
				continue
			}
		}
		merged[k] = CloneValue(ov)
	}
	return merged
}

// Strip removes // and /* */ comments and trailing commas while failing closed on malformed JSONC.
func Strip(text, label string) (string, error) {
	if strings.TrimSpace(text) == "" {
		return "", nil
	}
	out, err := hujson.Standardize([]byte(text))
	if err != nil {
		// hujson rejects documents containing only whitespace and valid comments;
		// preserve empty-object compatibility when appending a synthetic value parses cleanly.
		if patched, pErr := hujson.Standardize([]byte(text + "\n{}")); pErr == nil && strings.TrimSpace(string(patched)) == "{}" {
			return "", nil
		}
		return "", fmt.Errorf("%s: invalid JSONC: %w", label, err)
	}
	return string(out), nil
}

// ParseObject parses a JSON or JSONC document and requires a top-level object.
func ParseObject(text, label, format string) (map[string]any, error) { //allow:dynamic-map generic JSONC/JSON deep-merge and format utility
	payload := text
	if format == "jsonc" {
		var err error
		payload, err = Strip(text, label)
		if err != nil {
			return nil, err
		}
	}
	if strings.TrimSpace(payload) == "" {
		return map[string]any{}, nil //allow:dynamic-map generic JSONC/JSON deep-merge and format utility
	}
	dec := jsontext.NewDecoder(strings.NewReader(payload))
	val, err := decodeAny(dec)
	if err != nil {
		return nil, fmt.Errorf("%s: invalid %s: %w", label, strings.ToUpper(format), err)
	}
	if _, err := dec.ReadToken(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: invalid %s: unexpected trailing content", label, strings.ToUpper(format))
	}
	obj, ok := val.(map[string]any) //allow:dynamic-map generic JSONC/JSON deep-merge and format utility
	if !ok {
		return nil, errors.New(label + ": existing configuration must be an object")
	}
	return obj, nil
}

// FormatObject renders obj deterministically with sorted keys and 2-space indentation, ending in newline.
func FormatObject(obj map[string]any) string { //allow:dynamic-map generic JSONC/JSON deep-merge and format utility
	if obj == nil {
		obj = map[string]any{} //allow:dynamic-map generic JSONC/JSON deep-merge and format utility
	}
	var buf bytes.Buffer
	if err := json.MarshalWrite(&buf, obj, jsontext.WithIndent("  "), jsontext.EscapeForHTML(false), json.Deterministic(true)); err != nil {
		// Parsed JSON values contain only JSON-serializable primitives, slices, maps, and Number.
		keys := slices.Sorted(maps.Keys(obj))
		panic(fmt.Sprintf("format json object (%v): %v", keys, err))
	}
	buf.WriteByte('\n')
	return buf.String()
}
