package sync

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/fmind/dot/dot/internal/errs"
)

// JSONNumber stores a raw JSON numeric token so 64-bit integers never lose float64 precision.
type JSONNumber string

// JSONObject preserves key order and exact numeric/boolean types across JSON merges.
type JSONObject struct {
	Keys   []string
	Values map[string]any
}

// NewJSONObject creates an empty JSONObject.
func NewJSONObject() *JSONObject {
	return &JSONObject{Values: make(map[string]any)}
}

// GetValue returns the value for key or nil if absent.
func (o *JSONObject) GetValue(key string) any {
	if o == nil {
		return nil
	}
	return o.Values[key]
}

// Get returns a value by key and whether it exists.
func (o *JSONObject) Get(key string) (any, bool) {
	if o == nil {
		return nil, false
	}
	v, ok := o.Values[key]
	return v, ok
}

// Set inserts or updates key while preserving existing position.
func (o *JSONObject) Set(key string, val any) {
	if o.Values == nil {
		o.Values = make(map[string]any)
	}
	if _, exists := o.Values[key]; !exists {
		o.Keys = append(o.Keys, key)
	}
	o.Values[key] = val
}

// Delete removes key if present.
func (o *JSONObject) Delete(key string) {
	if o == nil {
		return
	}
	if _, exists := o.Values[key]; !exists {
		return
	}
	delete(o.Values, key)
	o.Keys = slices.DeleteFunc(o.Keys, func(k string) bool { return k == key })
}

// CloneValue deep-copies a JSON value.
func CloneValue(v any) any {
	switch x := v.(type) {
	case *JSONObject:
		if x == nil {
			return nil
		}
		out := &JSONObject{
			Keys:   slices.Clone(x.Keys),
			Values: make(map[string]any, len(x.Values)),
		}
		for _, k := range x.Keys {
			out.Values[k] = CloneValue(x.Values[k])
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

// Equal reports deep JSON equality, distinguishing bool from number and preserving exact number text.
func Equal(a, b any) bool {
	switch x := a.(type) {
	case nil:
		return b == nil
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case string:
		y, ok := b.(string)
		return ok && x == y
	case JSONNumber:
		y, ok := b.(JSONNumber)
		return ok && x == y
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !Equal(x[i], y[i]) {
				return false
			}
		}
		return true
	case *JSONObject:
		y, ok := b.(*JSONObject)
		if !ok || x == nil || y == nil || len(x.Values) != len(y.Values) {
			return false
		}
		for k, xv := range x.Values {
			yv, exists := y.Values[k]
			if !exists || !Equal(xv, yv) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

// DeepMerge recursively merges override over base without mutating either.
func DeepMerge(base, override *JSONObject) *JSONObject {
	merged := NewJSONObject()
	if base != nil {
		for _, k := range base.Keys {
			merged.Set(k, CloneValue(base.Values[k]))
		}
	}
	if override != nil {
		for _, k := range override.Keys {
			ov := override.Values[k]
			if ovObj, ok := ov.(*JSONObject); ok {
				if baseObj, ok := merged.Values[k].(*JSONObject); ok {
					merged.Set(k, DeepMerge(baseObj, ovObj))
					continue
				}
			}
			merged.Set(k, CloneValue(ov))
		}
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
				return "", errs.New(errs.CodeRuntime, label+": unterminated block comment in JSONC")
			}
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
func ParseJSONObject(text, label, format string) (*JSONObject, error) {
	payload := text
	if format == "jsonc" {
		var err error
		payload, err = StripJSONC(text, label)
		if err != nil {
			return nil, err
		}
	}
	if strings.TrimSpace(payload) == "" {
		return NewJSONObject(), nil
	}
	dec := jsontext.NewDecoder(strings.NewReader(payload))
	val, err := decodeValue(dec)
	if err != nil {
		return nil, errs.New(errs.CodeRuntime, fmt.Sprintf("%s: invalid %s: %v", label, strings.ToUpper(format), err))
	}
	if _, err := dec.ReadToken(); !errors.Is(err, io.EOF) {
		return nil, errs.New(errs.CodeRuntime, fmt.Sprintf("%s: invalid %s: unexpected trailing content", label, strings.ToUpper(format)))
	}
	obj, ok := val.(*JSONObject)
	if !ok {
		return nil, errs.New(errs.CodeRuntime, label+": existing configuration must be an object")
	}
	return obj, nil
}

func decodeValue(dec *jsontext.Decoder) (any, error) {
	tok, err := dec.ReadToken()
	if err != nil {
		return nil, err
	}
	switch tok.Kind() {
	case '{':
		obj := NewJSONObject()
		for dec.PeekKind() != '}' {
			if dec.PeekKind() == 0 {
				return nil, errors.New("unexpected end of JSON object")
			}
			ktok, err := dec.ReadToken()
			if err != nil {
				return nil, err
			}
			if ktok.Kind() != '"' {
				return nil, errors.New("expected object key string")
			}
			key := ktok.String()
			v, err := decodeValue(dec)
			if err != nil {
				return nil, err
			}
			obj.Set(key, v)
		}
		if _, err := dec.ReadToken(); err != nil {
			return nil, err
		}
		return obj, nil
	case '[':
		items := make([]any, 0)
		for dec.PeekKind() != ']' {
			if dec.PeekKind() == 0 {
				return nil, errors.New("unexpected end of JSON array")
			}
			v, err := decodeValue(dec)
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
		return nil, nil
	case '0':
		return JSONNumber(tok.Clone().String()), nil
	default:
		return nil, fmt.Errorf("unexpected JSON token %q", tok.Kind())
	}
}

// FormatJSONObject renders obj with 2-space indentation, preserving exact numbers and key order, ending in newline.
func FormatJSONObject(obj *JSONObject) string {
	var buf bytes.Buffer
	writeJSONValue(&buf, obj, 0)
	buf.WriteByte('\n')
	return buf.String()
}

// FormatSortedJSONObject renders obj with sorted keys and 2-space indentation (used by Pi trust.json).
func FormatSortedJSONObject(obj *JSONObject) string {
	sorted := NewJSONObject()
	keys := slices.Clone(obj.Keys)
	slices.Sort(keys)
	for _, k := range keys {
		sorted.Set(k, obj.Values[k])
	}
	return FormatJSONObject(sorted)
}

func writeJSONString(buf *bytes.Buffer, s string) {
	enc := jsontext.NewEncoder(buf, jsontext.EscapeForHTML(false))
	_ = enc.WriteToken(jsontext.String(s))
	// jsontext.Encoder appends a trailing newline at top level; trim it.
	if buf.Len() > 0 && buf.Bytes()[buf.Len()-1] == '\n' {
		buf.Truncate(buf.Len() - 1)
	}
}

func writeJSONValue(buf *bytes.Buffer, v any, depth int) {
	switch x := v.(type) {
	case nil:
		buf.WriteString("null")
	case bool:
		buf.WriteString(strconv.FormatBool(x))
	case string:
		writeJSONString(buf, x)
	case JSONNumber:
		buf.WriteString(string(x))
	case []any:
		if len(x) == 0 {
			buf.WriteString("[]")
			return
		}
		buf.WriteString("[\n")
		pad := strings.Repeat("  ", depth+1)
		for i, item := range x {
			buf.WriteString(pad)
			writeJSONValue(buf, item, depth+1)
			if i+1 < len(x) {
				buf.WriteByte(',')
			}
			buf.WriteByte('\n')
		}
		buf.WriteString(strings.Repeat("  ", depth))
		buf.WriteByte(']')
	case *JSONObject:
		if x == nil || len(x.Keys) == 0 {
			buf.WriteString("{}")
			return
		}
		buf.WriteString("{\n")
		pad := strings.Repeat("  ", depth+1)
		for i, k := range x.Keys {
			buf.WriteString(pad)
			writeJSONString(buf, k)
			buf.WriteString(": ")
			writeJSONValue(buf, x.Values[k], depth+1)
			if i+1 < len(x.Keys) {
				buf.WriteByte(',')
			}
			buf.WriteByte('\n')
		}
		buf.WriteString(strings.Repeat("  ", depth))
		buf.WriteByte('}')
	default:
		buf.WriteString("null")
	}
}
