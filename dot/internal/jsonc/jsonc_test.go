package jsonc_test

import (
	"encoding/json/jsontext"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/jsonc"
)

func TestParseAndFormatJSONC(t *testing.T) {
	t.Parallel()
	raw := `// header comment
{
  /* block comment */
  "b": "http://example.com//keep",
  "a": [1, 2,],
}
`
	obj, err := jsonc.ParseObject(raw, "spec.jsonc", jsonc.FormatJSONC)
	if err != nil {
		t.Fatalf("ParseObject failed: %v", err)
	}
	if len(obj) != 2 {
		t.Fatalf("expected 2 keys, got %d", len(obj))
	}
	rendered, err := jsonc.FormatObject(obj)
	if err != nil {
		t.Fatalf("FormatObject failed: %v", err)
	}
	want := "{\n  \"a\": [\n    1,\n    2\n  ],\n  \"b\": \"http://example.com//keep\"\n}\n"
	if diff := cmp.Diff(want, rendered); diff != "" {
		t.Fatalf("FormatObject mismatch (-want +got):\n%s", diff)
	}
}

func TestParseObjectRejectsMalformedAndDuplicateKeys(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		input  string
		format jsonc.Format
	}{
		{"unclosed_comment", `{"bad": /* unclosed`, jsonc.FormatJSONC},
		{"dup_key", `{"a": 1, "a": 2}`, jsonc.FormatJSON},
		{"nested_dup_key", `{"outer": {"a": 1, "a": 2}}`, jsonc.FormatJSON},
		{"token_paste", `{"a": 1/*comment*/2}`, jsonc.FormatJSONC},
		{"non_object", `[1, 2]`, jsonc.FormatJSON},
		{"trailing", `{"a": 1} {"b": 2}`, jsonc.FormatJSON},
		{"bad_format", `{"a": 1}`, jsonc.Format("yaml")},
		{"empty_format", `{"a": 1}`, jsonc.Format("")},
		{"json_rejects_comments", `// comment\n{"a": 1}`, jsonc.FormatJSON},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := jsonc.ParseObject(tc.input, tc.name, tc.format); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func TestParseEmptyAndCommentsOnly(t *testing.T) {
	t.Parallel()
	for _, input := range []string{"", "   \n\t  ", "// just a comment\n/* block */\n"} {
		obj, err := jsonc.ParseObject(input, "empty.jsonc", jsonc.FormatJSONC)
		if err != nil {
			t.Fatalf("ParseObject(%q) failed: %v", input, err)
		}
		if len(obj) != 0 {
			t.Fatalf("expected empty object for %q, got %v", input, obj)
		}
	}
	if _, err := jsonc.FormatObject(jsonc.Object{"bad": jsontext.Value("{")}); err == nil {
		t.Fatal("expected FormatObject error on invalid raw value")
	}
	rendered, err := jsonc.FormatObject(nil)
	if err != nil || strings.TrimSpace(rendered) != "{}" {
		t.Fatalf("FormatObject(nil) = (%q, %v), want {}", rendered, err)
	}
}

func FuzzParseAndFormatRoundTrip(f *testing.F) {
	f.Add(`{"a": 1, "b": [true, null, "hi"]}`)
	f.Add("// comment\n{\"z\": {\"b\": 2, \"a\": 1,},}\n")
	f.Add("{}")
	f.Fuzz(func(t *testing.T, input string) {
		obj, err := jsonc.ParseObject(input, "fuzz.jsonc", jsonc.FormatJSONC)
		if err != nil {
			return
		}
		formatted, err := jsonc.FormatObject(obj)
		if err != nil {
			t.Fatalf("FormatObject failed: %v", err)
		}
		reparsed, err := jsonc.ParseObject(formatted, "roundtrip.json", jsonc.FormatJSON)
		if err != nil {
			t.Fatalf("reparsing formatted output failed: %v", err)
		}
		reformatted, err := jsonc.FormatObject(reparsed)
		if err != nil {
			t.Fatalf("reformatting failed: %v", err)
		}
		if diff := cmp.Diff(formatted, reformatted); diff != "" {
			t.Fatalf("round-trip mismatch (-want +got):\n%s", diff)
		}
	})
}
