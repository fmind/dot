package miseutil_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/fmind/dot/dot/internal/miseutil"
)

func TestDataDirAndParseBinPaths(t *testing.T) {
	t.Parallel()

	if got := miseutil.ParseBinPaths("/a/bin\n\n/b/bin\n"); got != "/a/bin:/b/bin" {
		t.Fatalf("ParseBinPaths = %q, want /a/bin:/b/bin", got)
	}
	if got := miseutil.ParseBinPaths("relative/bin\n"); got != "" {
		t.Fatalf("ParseBinPaths(relative) = %q, want empty", got)
	}
	if got := miseutil.DataDir("/h", func(k string) string {
		if k == "MISE_DATA_DIR" {
			return "/"
		}
		return ""
	}); got != "/" {
		t.Fatalf("DataDir('/') = %q, want /", got)
	}
	if got := miseutil.ShimsDir("/h", func(string) string { return "" }); got != "/h/.local/share/mise/shims" {
		t.Fatalf("ShimsDir = %q", got)
	}
}

func TestGlobalToolBinariesFromRepoConfig(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "dot_config", "mise", "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	linuxBins, err := miseutil.GlobalToolBinaries(raw, "linux")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.IsSorted(linuxBins) {
		t.Fatalf("linuxBins not sorted: %v", linuxBins)
	}
	for _, want := range []string{"bf", "fmind", "go", "golangci-lint", "gws", "nvim", "rg", "supagents", "witr"} {
		if !slices.Contains(linuxBins, want) {
			t.Fatalf("linuxBins missing %q: %v", want, linuxBins)
		}
	}
	if slices.Contains(linuxBins, "colima") || slices.Contains(linuxBins, "limactl") {
		t.Fatalf("linuxBins must exclude macOS-only tools: %v", linuxBins)
	}
	darwinBins, err := miseutil.GlobalToolBinaries(raw, "darwin")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"colima", "eza", "limactl"} {
		if !slices.Contains(darwinBins, want) {
			t.Fatalf("darwinBins missing %q: %v", want, darwinBins)
		}
	}
}
