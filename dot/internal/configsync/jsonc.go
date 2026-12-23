package configsync

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
)

// JSONNumber stores a raw JSON numeric token so 64-bit integers never lose float64 precision.
type JSONNumber string

// MarshalJSONTo emits the raw JSON numeric token verbatim.
func (n JSONNumber) MarshalJSONTo(enc *jsontext.Encoder) error {
	return enc.WriteValue(jsontext.Value(n))
}

func decodeAny(dec *jsontext.Decoder) (any, error) {
	tok, err := dec.ReadToken()
	if err != nil {
		return nil, err
	}
	switch tok.Kind() {
	case '{':
		obj := make(map[string]any)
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
		return JSONNumber(tok.Clone().String()), nil
	default:
		return nil, fmt.Errorf("unexpected JSON token %q", tok.Kind())
	}
}

// CloneValue deep-copies a JSON value.
func CloneValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		if x == nil {
			return nil
		}
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = CloneValue(val)
		}
		return out
	case []any:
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
func DeepMerge(base, override map[string]any) map[string]any {
	merged := make(map[string]any, len(base)+len(override))
	for k, v := range base {
		merged[k] = CloneValue(v)
	}
	for k, ov := range override {
		if ovObj, ok := ov.(map[string]any); ok {
			if baseObj, ok := merged[k].(map[string]any); ok {
				merged[k] = DeepMerge(baseObj, ovObj)
				continue
			}
		}
		merged[k] = CloneValue(ov)
	}
	return merged
}

// StripJSONC strips // and /* */ comments and trailing commas while failing closed on unclosed block comments.
func StripJSONC(text, label string) (string, error) {
	noComments, err := stripJSONCComments(text, label)
	if err != nil {
		return "", err
	}
	return stripJSONCTrailingCommas(noComments), nil
}

func copyJSONString(b *strings.Builder, s string, start int) int {
	b.WriteByte(s[start])
	i := start + 1
	for i < len(s) {
		ch := s[i]
		b.WriteByte(ch)
		i++
		if ch == '\\' && i < len(s) {
			b.WriteByte(s[i])
			i++
			continue
		}
		if ch == '"' {
			break
		}
	}
	return i
}

func stripJSONCComments(text, label string) (string, error) {
	var out strings.Builder
	out.Grow(len(text))
	i := 0
	for i < len(text) {
		c := text[i]
		if c == '"' {
			i = copyJSONString(&out, text, i)
			continue
		}
		if c == '/' && i+1 < len(text) && text[i+1] == '/' {
			i += 2
			for i < len(text) && text[i] != '\n' && text[i] != '\r' {
				i++
			}
			continue
		}
		if c == '/' && i+1 < len(text) && text[i+1] == '*' {
			end := strings.Index(text[i+2:], "*/")
			if end < 0 {
				return "", errors.New(label + ": unterminated block comment in JSONC")
			}
			out.WriteByte(' ')
			i += 2 + end + 2
			continue
		}
		out.WriteByte(c)
		i++
	}
	return out.String(), nil
}

func stripJSONCTrailingCommas(s string) string {
	var out strings.Builder
	out.Grow(len(s))
	i := 0
	for i < len(s) {
		c := s[i]
		if c == '"' {
			i = copyJSONString(&out, s, i)
			continue
		}
		if c == ',' && isTrailingComma(s, i+1) {
			i++
			continue
		}
		out.WriteByte(c)
		i++
	}
	return out.String()
}

func isTrailingComma(s string, j int) bool {
	for j < len(s) && (s[j] == ' ' || s[j] == '\t' || s[j] == '\n' || s[j] == '\r') {
		j++
	}
	return j < len(s) && (s[j] == '}' || s[j] == ']')
}

// ParseJSONObject parses a JSON or JSONC document and requires a top-level object.
func ParseJSONObject(text, label, format string) (map[string]any, error) {
	payload := text
	if format == "jsonc" {
		var err error
		payload, err = StripJSONC(text, label)
		if err != nil {
			return nil, err
		}
	}
	if strings.TrimSpace(payload) == "" {
		return map[string]any{}, nil
	}
	dec := jsontext.NewDecoder(strings.NewReader(payload))
	val, err := decodeAny(dec)
	if err != nil {
		return nil, fmt.Errorf("%s: invalid %s: %w", label, strings.ToUpper(format), err)
	}
	if _, err := dec.ReadToken(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: invalid %s: unexpected trailing content", label, strings.ToUpper(format))
	}
	obj, ok := val.(map[string]any)
	if !ok {
		return nil, errors.New(label + ": existing configuration must be an object")
	}
	return obj, nil
}

// FormatJSONObject renders obj deterministically with sorted keys and 2-space indentation, ending in newline.
func FormatJSONObject(obj map[string]any) string {
	if obj == nil {
		obj = map[string]any{}
	}
	data, err := json.Marshal(obj, jsontext.WithIndent("  "), jsontext.EscapeForHTML(false), json.Deterministic(true))
	if err != nil {
		// Parsed JSON values contain only JSON-serializable primitives, slices, maps, and JSONNumber.
		keys := slices.Sorted(maps.Keys(obj))
		panic(fmt.Sprintf("format json object (%v): %v", keys, err))
	}
	return string(data) + "\n"
}
