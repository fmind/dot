package jsonc_test

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/jsonc"
)

func TestJSONCPreserves64BitIntegersAndStripsComments(t *testing.T) {
	t.Parallel()

	raw := "// header comment\n{\n  /* block */\n  \"big\": 9007199254740993,\n  \"flag\": true,\n  \"url\": \"https://example.com//keep/*keep*/\",\n}\n"
	obj, err := jsonc.ParseObject(raw, "spec.jsonc", "jsonc")
	if err != nil {
		t.Fatal(err)
	}
	if obj["big"] != jsonc.Number("9007199254740993") {
		t.Fatalf("big = %#v, want exact Number", obj["big"])
	}
	if obj["url"] != "https://example.com//keep/*keep*/" {
		t.Fatalf("url corrupted: %q", obj["url"])
	}
	rendered, err := jsonc.FormatObject(obj)
	if err != nil {
		t.Fatalf("FormatObject failed: %v", err)
	}
	if !strings.Contains(rendered, "9007199254740993") {
		t.Fatalf("rendered lost precision:\n%s", rendered)
	}
	if _, err := jsonc.ParseObject(`{"bad": /* unclosed`, "bad.jsonc", "jsonc"); err == nil {
		t.Fatal("expected unterminated block comment error")
	}
	if _, err := jsonc.ParseObject(`{"a": 1, "a": 2}`, "dup.json", "json"); err == nil {
		t.Fatal("expected duplicate JSON key error")
	}
	if _, err := jsonc.ParseObject(`{"a": 1/*comment*/2}`, "paste.jsonc", "jsonc"); err == nil {
		t.Fatal("expected block-comment token pasting syntax error")
	}
	nested := "{\n  // outer\n  /* line1\n   * line2\n   */\n  \"items\": [\n    \"x\", // trailing item\n  ],\n  \"obj\": {\n    \"k\": \"v\", // trailing prop\n  },\n}\n"
	parsedNested, err := jsonc.ParseObject(nested, "nested.jsonc", "jsonc")
	if err != nil {
		t.Fatalf("nested JSONC failed: %v", err)
	}
	if _, ok := parsedNested["items"].([]any); !ok {
		t.Fatalf("nested items type = %T", parsedNested["items"])
	}
	emptyComments, err := jsonc.ParseObject("// just a comment\n/* block */\n", "empty.jsonc", "jsonc")
	if err != nil || len(emptyComments) != 0 {
		t.Fatalf("comments-only JSONC = (%v, %v), want empty map", emptyComments, err)
	}
}

func FuzzJSONC(f *testing.F) {
	f.Add(`{"a": 1, "b": "/*"}`)
	f.Add("// c\n{\"x\": [1, 2,],}")
	f.Fuzz(func(_ *testing.T, input string) {
		_, _ = jsonc.ParseObject(input, "fuzz.jsonc", "jsonc")
	})
}

func TestCloneValue(t *testing.T) {
	t.Parallel()

	var nilMap map[string]any
	if got := jsonc.CloneValue(nilMap); got != nil {
		t.Fatalf("CloneValue(nil map) = %#v, want nil", got)
	}

	orig := map[string]any{
		"nested": map[string]any{"k": "v"},
		"list":   []any{map[string]any{"n": jsonc.Number("1")}, "two"},
	}
	cloned, ok := jsonc.CloneValue(orig).(map[string]any)
	if !ok {
		t.Fatalf("CloneValue returned unexpected type %T", orig)
	}
	if diff := cmp.Diff(orig, cloned); diff != "" {
		t.Fatalf("CloneValue mismatch (-want +got):\n%s", diff)
	}

	// Mutating nested map and slice in clone must not affect orig.
	clonedNested, ok := cloned["nested"].(map[string]any)
	if !ok {
		t.Fatalf("cloned.nested type = %T", cloned["nested"])
	}
	clonedNested["k"] = "mutated"
	clonedList, ok := cloned["list"].([]any)
	if !ok {
		t.Fatalf("cloned.list type = %T", cloned["list"])
	}
	clonedItem, ok := clonedList[0].(map[string]any)
	if !ok {
		t.Fatalf("cloned.list[0] type = %T", clonedList[0])
	}
	clonedItem["n"] = jsonc.Number("2")
	origNested, ok := orig["nested"].(map[string]any)
	if !ok || origNested["k"] != "v" {
		t.Fatalf("CloneValue aliased nested map: %#v", orig)
	}
	origList, ok := orig["list"].([]any)
	if !ok {
		t.Fatalf("orig.list type = %T", orig["list"])
	}
	origItem, ok := origList[0].(map[string]any)
	if !ok || origItem["n"] != jsonc.Number("1") {
		t.Fatalf("CloneValue aliased nested slice item: %#v", orig)
	}
}

func TestDeepMerge(t *testing.T) {
	t.Parallel()

	base := map[string]any{
		"keep":   "base",
		"nested": map[string]any{"a": "1", "b": "2", "list": []any{"x"}},
		"scalar": map[string]any{"old": true},
	}
	override := map[string]any{
		"nested": map[string]any{"b": "override", "c": "3"},
		"scalar": "replaced",
		"added":  []any{"y"},
	}
	got := jsonc.DeepMerge(base, override)
	want := map[string]any{
		"keep":   "base",
		"nested": map[string]any{"a": "1", "b": "override", "c": "3", "list": []any{"x"}},
		"scalar": "replaced",
		"added":  []any{"y"},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("DeepMerge mismatch (-want +got):\n%s", diff)
	}

	// Mutating merged output must not mutate base or override.
	gotNested, ok := got["nested"].(map[string]any)
	if !ok {
		t.Fatalf("got.nested type = %T", got["nested"])
	}
	gotList, ok := gotNested["list"].([]any)
	if !ok {
		t.Fatalf("got.nested.list type = %T", gotNested["list"])
	}
	gotList[0] = "changed"
	gotAdded, ok := got["added"].([]any)
	if !ok {
		t.Fatalf("got.added type = %T", got["added"])
	}
	gotAdded[0] = "changed"
	baseNested, ok := base["nested"].(map[string]any)
	if !ok {
		t.Fatalf("base.nested type = %T", base["nested"])
	}
	baseList, ok := baseNested["list"].([]any)
	if !ok || baseList[0] != "x" {
		t.Fatalf("DeepMerge mutated base slice: %#v", base)
	}
	overrideAdded, ok := override["added"].([]any)
	if !ok || overrideAdded[0] != "y" {
		t.Fatalf("DeepMerge mutated override slice: %#v", override)
	}
}
