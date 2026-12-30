package testkit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v4"
)

// ReadTOMLMap reads and unmarshals a TOML file into a map, failing the test on error.
func ReadTOMLMap(tb testing.TB, path string) map[string]any {
	tb.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		tb.Fatalf("read %s: %v", path, err)
	}
	var out map[string]any
	if err := toml.Unmarshal(data, &out); err != nil {
		tb.Fatalf("parse TOML %s: %v", path, err)
	}
	return out
}

// ReadYAMLMap reads and unmarshals a YAML file into a map, failing the test on error.
func ReadYAMLMap(tb testing.TB, path string) map[string]any {
	tb.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		tb.Fatalf("read %s: %v", path, err)
	}
	var out map[string]any
	if err := yaml.Unmarshal(data, &out); err != nil {
		tb.Fatalf("parse YAML %s: %v", path, err)
	}
	return out
}

// CopyFile copies src to dst with mode 0600, creating parent directories as needed.
func CopyFile(tb testing.TB, src, dst string) {
	tb.Helper()
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		tb.Fatalf("mkdir %s: %v", filepath.Dir(dst), err)
	}
	data, err := os.ReadFile(src)
	if err != nil {
		tb.Fatalf("read %s: %v", src, err)
	}
	if err := os.WriteFile(dst, data, 0o600); err != nil {
		tb.Fatalf("write %s: %v", dst, err)
	}
}

// ShellSingleQuote wraps s in POSIX single quotes, escaping embedded single quotes.
func ShellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// TaskRunCommands extracts all string commands from a mise task's `run` field (string, array, or parallel group).
func TaskRunCommands(entry map[string]any) []string {
	switch v := entry["run"].(type) {
	case string:
		return []string{v}
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			switch elem := item.(type) {
			case string:
				out = append(out, elem)
			case map[string]any:
				if par, ok := elem["parallel"].([]any); ok {
					for _, p := range par {
						if s, ok := p.(string); ok {
							out = append(out, s)
						}
					}
				}
			}
		}
		return out
	default:
		return nil
	}
}

// SplitLines splits s on LF (normalizing CRLF) without emitting a trailing empty element after a final newline.
func SplitLines(s string) []string {
	if s == "" {
		return nil
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	var out []string
	start := 0
	for i := range len(s) {
		if s[i] == '\n' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}
