package jsonc_test

import (
	"encoding/json/jsontext"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/jsonc"
)

func TestJSONCPreserves64BitIntegersAndStripsComments(t *testing.T) {
	t.Parallel()

	raw := "// header comment\n{\n  /* block */\n  \"big\": 9007199254740993,\n  \"flag\": true,\n  \"url\": \"https://example.com//keep/*keep*/\",\n  \"z\": {\"b\": 2, \"a\": 1},\n}\n"
	obj, err := jsonc.ParseObject(raw, "spec.jsonc", jsonc.FormatJSONC)
	if err != nil {
		t.Fatal(err)
	}
	if string(obj["big"]) != "9007199254740993" {
		t.Fatalf("big = %s, want 9007199254740993", obj["big"])
	}
	if string(obj["url"]) != `"https://example.com//keep/*keep*/"` {
		t.Fatalf("url corrupted: %s", obj["url"])
	}
	rendered, err := jsonc.FormatObject(obj)
	if err != nil {
		t.Fatalf("FormatObject failed: %v", err)
	}
	wantRendered := "{\n  \"big\": 9007199254740993,\n  \"flag\": true,\n  \"url\": \"https://example.com//keep/*keep*/\",\n  \"z\": {\n    \"a\": 1,\n    \"b\": 2\n  }\n}\n"
	if diff := cmp.Diff(wantRendered, rendered); diff != "" {
		t.Fatalf("FormatObject mismatch (-want +got):\n%s", diff)
	}
	for _, tc := range []struct {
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
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := jsonc.ParseObject(tc.input, tc.name, tc.format); err == nil {
				t.Fatalf("expected error for %s (%q)", tc.name, tc.input)
			}
		})
	}

	nested := "{\n  // outer\n  /* line1\n   * line2\n   */\n  \"items\": [\n    \"x\", // trailing item\n  ],\n  \"obj\": {\n    \"k\": \"v\", // trailing prop\n  },\n}\n"
	parsedNested, err := jsonc.ParseObject(nested, "nested.jsonc", jsonc.FormatJSONC)
	if err != nil {
		t.Fatalf("nested JSONC failed: %v", err)
	}
	if parsedNested["items"].Kind() != '[' {
		t.Fatalf("nested items kind = %q, want '['", parsedNested["items"].Kind())
	}
	emptyComments, err := jsonc.ParseObject("// just a comment\n/* block */\n", "empty.jsonc", jsonc.FormatJSONC)
	if err != nil || len(emptyComments) != 0 {
		t.Fatalf("comments-only JSONC = (%v, %v), want empty object", emptyComments, err)
	}
	nilFmt, err := jsonc.FormatObject(nil)
	if err != nil || nilFmt != "{}\n" {
		t.Fatalf("FormatObject(nil) = (%q, %v), want ({}\\n, nil)", nilFmt, err)
	}
}

func FuzzJSONC(f *testing.F) {
	f.Add(`{"a": 1, "b": "/*"}`)
	f.Add("// c\n{\"x\": [1, 2,],}")
	f.Fuzz(func(t *testing.T, input string) {
		obj, err := jsonc.ParseObject(input, "fuzz.jsonc", jsonc.FormatJSONC)
		if err != nil {
			return
		}
		formatted, ferr := jsonc.FormatObject(obj)
		if ferr != nil {
			t.Fatalf("FormatObject failed on valid parsed input %q: %v", input, ferr)
		}
		reparsed, rerr := jsonc.ParseObject(formatted, "roundtrip.json", jsonc.FormatJSON)
		if rerr != nil {
			t.Fatalf("reparse failed on formatted output %q: %v", formatted, rerr)
		}
		if !jsonc.Equal(obj, reparsed) {
			t.Fatalf("round-trip mismatch:\norig=%v\nreparsed=%v", obj, reparsed)
		}
	})
}

func TestDeepMergeAndEqual(t *testing.T) {
	t.Parallel()

	base, err := jsonc.ParseObject(`{"keep":"base","nested":{"b":"2","a":"1","list":["x"]},"scalar":{"old":true}}`, "base", jsonc.FormatJSON)
	if err != nil {
		t.Fatal(err)
	}
	override, err := jsonc.ParseObject(`{"nested":{"c":"3","b":"override"},"scalar":"replaced","added":["y"]}`, "override", jsonc.FormatJSON)
	if err != nil {
		t.Fatal(err)
	}
	got, err := jsonc.DeepMerge(base, override)
	if err != nil {
		t.Fatal(err)
	}
	want, err := jsonc.ParseObject(`{"added":["y"],"keep":"base","nested":{"a":"1","b":"override","c":"3","list":["x"]},"scalar":"replaced"}`, "want", jsonc.FormatJSON)
	if err != nil {
		t.Fatal(err)
	}
	if !jsonc.Equal(want, got) {
		wantStr, _ := jsonc.FormatObject(want)
		gotStr, _ := jsonc.FormatObject(got)
		t.Fatalf("DeepMerge mismatch (-want +got):\n%s", cmp.Diff(wantStr, gotStr))
	}

	// Mutating merged output must not mutate base or override.
	got["added"] = jsontext.Value(`["changed"]`)
	if !strings.Contains(string(override["added"]), `"y"`) {
		t.Fatalf("DeepMerge mutated override: %s", override["added"])
	}
	got["nested"] = jsontext.Value(`{}`)
	if !strings.Contains(string(base["nested"]), `"x"`) {
		t.Fatalf("DeepMerge mutated base: %s", base["nested"])
	}
}

func TestJSONCEdgeCasesAndErrorPaths(t *testing.T) {
	t.Parallel()

	wsObj, err := jsonc.ParseObject("   \n\t  ", "ws.jsonc", jsonc.FormatJSONC)
	if err != nil || len(wsObj) != 0 {
		t.Fatalf("whitespace-only JSONC = (%v, %v), want empty object", wsObj, err)
	}

	for _, tc := range []struct {
		name  string
		input string
	}{
		{"invalid_open", "not-json"},
		{"bad_member_key", "{123: 1}"},
		{"truncated_value", `{"a": }`},
		{"truncated_brace", `{"a": 1`},
		{"nested_array_dup_key", `{"arr": [{"a": 1, "a": 2}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := jsonc.ParseObject(tc.input, tc.name, jsonc.FormatJSON); err == nil {
				t.Fatalf("ParseObject(%q) expected error", tc.input)
			}
		})
	}

	for _, tc := range []struct {
		name     string
		base     jsonc.Object
		override jsonc.Object
	}{
		{"invalid_scalar", jsonc.Object{}, jsonc.Object{"a": jsontext.Value("not-json")}},
		{"trailing_tokens", jsonc.Object{}, jsonc.Object{"a": jsontext.Value("1 2")}},
		{"invalid_base_obj", jsonc.Object{"a": jsontext.Value("{bad")}, jsonc.Object{"a": jsontext.Value("{}")}},
		{"invalid_override_obj", jsonc.Object{"a": jsontext.Value("{}")}, jsonc.Object{"a": jsontext.Value("{bad")}},
		{"nested_dup_key", jsonc.Object{"x": jsontext.Value(`{"a":1}`)}, jsonc.Object{"x": jsontext.Value(`{"a":1,"a":2}`)}},
	} {
		t.Run("merge_"+tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := jsonc.DeepMerge(tc.base, tc.override); err == nil {
				t.Fatalf("DeepMerge(%s) expected error", tc.name)
			}
		})
	}

	if _, err := jsonc.FormatObject(jsonc.Object{"bad": jsontext.Value("{")}); err == nil {
		t.Fatal("FormatObject expected error on malformed value")
	}

	if jsonc.Equal(jsonc.Object{"a": jsontext.Value("1")}, jsonc.Object{}) {
		t.Fatal("Equal expected false for mismatched lengths")
	}
	if jsonc.Equal(jsonc.Object{"a": jsontext.Value("1")}, jsonc.Object{"a": jsontext.Value("2")}) {
		t.Fatal("Equal expected false for mismatched values")
	}
	if jsonc.Equal(jsonc.Object{"a": jsontext.Value("{")}, jsonc.Object{"a": jsontext.Value("{")}) {
		t.Fatal("Equal expected false for malformed values")
	}
}
