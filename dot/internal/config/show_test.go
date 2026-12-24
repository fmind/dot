package config_test

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/config"
)

func TestWriteReportDefaultsAndFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	res, err := config.LoadInHome("", home)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := config.WriteReport(res, &out, home, true, true); err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out.String())
	}
	if doc["source"] != "defaults" || doc["path"] == "" {
		t.Fatalf("unexpected doc header: %+v", doc)
	}

	cfgPath := filepath.Join(home, "custom.yaml")
	if err := os.WriteFile(cfgPath, []byte("schema_version: 3\npull:\n  directories: [~/code]\nprivacy:\n  allowed_tokens: [publicname]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	res2, err := config.LoadInHome(cfgPath, home)
	if err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := config.WriteReport(res2, &out, home, true, false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "~/code") || !strings.Contains(out.String(), "publicname") {
		t.Fatalf("unexpected text output:\n%s", out.String())
	}
}
