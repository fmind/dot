package configcmd_test

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/configcmd"
	"github.com/fmind/dot/dot/internal/state"
)

func TestRunDefaultsAndFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	var out bytes.Buffer
	s := state.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	if err := configcmd.Run(s, configcmd.Options{AsJSON: true}); err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out.String())
	}
	if doc["schema"] != "dot.config/v1" || doc["source"] != "defaults" {
		t.Fatalf("unexpected doc header: %+v", doc)
	}

	cfgPath := filepath.Join(home, "custom.yaml")
	if err := os.WriteFile(cfgPath, []byte("schema_version: 3\npull:\n  directories: [~/code]\nprivacy:\n  allowed_tokens: [publicname]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	s2 := state.New(cfgPath, true, strings.NewReader(""), &out, &bytes.Buffer{})
	if err := configcmd.Run(s2, configcmd.Options{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "~/code") || !strings.Contains(out.String(), "publicname") {
		t.Fatalf("unexpected text output:\n%s", out.String())
	}
}
