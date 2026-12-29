package yamlx_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/yamlx"
)

func TestDecodeSingleDocumentValidAndEmpty(t *testing.T) {
	t.Parallel()

	node, ok, err := yamlx.DecodeSingleDocument([]byte("a: 1\nb:\n  - x\n"), "ok.yaml")
	if err != nil || !ok || node == nil {
		t.Fatalf("valid doc = (%v, %v, %v)", node, ok, err)
	}
	for _, tc := range []struct {
		name string
		data string
	}{
		{"empty", ""},
		{"whitespace", "   \n# comment\n"},
		{"null", "null\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			n, present, err := yamlx.DecodeSingleDocument([]byte(tc.data), tc.name+".yaml")
			if err != nil || present || n != nil {
				t.Fatalf("empty doc %s = (%v, %v, %v)", tc.name, n, present, err)
			}
		})
	}
}

func TestDecodeSingleDocumentRejectsHazards(t *testing.T) {
	t.Parallel()

	deep := strings.Repeat("[", yamlx.MaxDepth+2) + strings.Repeat("]", yamlx.MaxDepth+2)
	var many strings.Builder
	for range yamlx.MaxNodes + 1 {
		many.WriteString("- 1\n")
	}

	cases := []struct {
		name string
		data string
		want string
	}{
		{"multi_doc", "a: 1\n---\nb: 2\n", "must contain exactly one YAML document"},
		{"multi_doc_invalid_second", "a: 1\n---\n: [\n", "invalid YAML"},
		{"alias", "a: &x\n  k: 1\nb: *x\n", "YAML aliases are not supported"},
		{"depth", deep, "exceeds maximum YAML nesting depth"},
		{"nodes", many.String(), "exceeds maximum YAML node count"},
		{"dup_key", "a: 1\na: 2\n", "a: duplicate YAML key"},
		{"nested_dup_key", "p:\n  k: 1\n  k: 2\n", "p.k: duplicate YAML key"},
		{"non_string_key", "1: a\n", "keys must be strings"},
		{"syntax_error", "a: [unclosed\n", "invalid YAML at line"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, _, err := yamlx.DecodeSingleDocument([]byte(tc.data), "test.yaml")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want substring %q", err, tc.want)
			}
		})
	}

	_, _, dupErr := yamlx.DecodeSingleDocument([]byte("a: 1\na: 2\n"), "test.yaml")
	if te, ok := errors.AsType[*yamlx.TreeError](dupErr); !ok || te.Reason != "duplicate YAML key" {
		t.Fatalf("expected TreeError, got %T %v", dupErr, dupErr)
	}
}

func FuzzDecodeSingleDocument(f *testing.F) {
	f.Add([]byte("pull:\n  directories: [~/a]\n"))
	f.Add([]byte("a: &a\n  b: *a\n"))
	f.Add([]byte("a: &a [1, 2]\nb: [*a, *a]\n"))
	f.Fuzz(func(_ *testing.T, data []byte) {
		_, _, _ = yamlx.DecodeSingleDocument(data, "fuzz.yaml")
	})
}
