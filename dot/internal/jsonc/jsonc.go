// Package jsonc parses and deterministically formats JSON and JSONC objects.
package jsonc

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/tailscale/hujson"
)

// Format identifies the accepted input syntax for ParseObject.
type Format string

// Supported JSON input formats.
const (
	FormatJSON  Format = "json"
	FormatJSONC Format = "jsonc"
)

// Object maps top-level JSON object keys to raw, cloned JSON value bytes.
type Object map[string]jsontext.Value

func strip(text, label string) (string, error) {
	if strings.TrimSpace(text) == "" {
		return "", nil
	}
	out, err := hujson.Standardize([]byte(text))
	if err != nil {
		// hujson rejects documents containing only whitespace and valid comments.
		// Preserve empty-object compatibility when appending a synthetic value parses cleanly.
		if patched, pErr := hujson.Standardize([]byte(text + "\n{}")); pErr == nil && strings.TrimSpace(string(patched)) == "{}" {
			return "", nil
		}
		return "", fmt.Errorf("%s: invalid JSONC: %w", label, err)
	}
	return string(out), nil
}

// ParseObject parses a JSON or JSONC document into an Object, rejecting duplicate keys at any depth.
func ParseObject(text, label string, format Format) (Object, error) {
	var payload string
	switch format {
	case FormatJSON:
		payload = text
	case FormatJSONC:
		var err error
		payload, err = strip(text, label)
		if err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("%s: unsupported JSON format %q", label, format)
	}
	if strings.TrimSpace(payload) == "" {
		return Object{}, nil
	}
	val := jsontext.Value(payload)
	if err := val.Compact(jsontext.ReorderRawObjects(true)); err != nil {
		return nil, fmt.Errorf("%s: invalid %s: %w", label, strings.ToUpper(string(format)), err)
	}
	if val.Kind() != '{' {
		return nil, errors.New(label + ": existing configuration must be an object")
	}
	var obj Object
	if err := json.Unmarshal(val, &obj); err != nil {
		return nil, fmt.Errorf("%s: invalid %s: %w", label, strings.ToUpper(string(format)), err)
	}
	for k, v := range obj {
		obj[k] = slices.Clone(v)
	}
	return obj, nil
}

// FormatObject renders obj deterministically with sorted keys at every depth and 2-space indentation, ending in newline.
func FormatObject(obj Object) (string, error) {
	raw, err := json.Marshal(obj, json.Deterministic(true), jsontext.ReorderRawObjects(true), jsontext.WithIndent("  "))
	if err != nil {
		return "", fmt.Errorf("format json object: %w", err)
	}
	return string(raw) + "\n", nil
}
