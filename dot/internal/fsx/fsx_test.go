package fsx_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/fsx"
)

func TestWriteAtomicFileAndSymlinkRejection(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	target := filepath.Join(dir, "secret.txt")
	if err := fsx.WriteAtomicFile(target, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o, want 600", info.Mode().Perm())
	}

	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := fsx.WriteAtomicFile(link, []byte("overwrite"), 0o600); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("expected symlink error, got %v", err)
	}
	if err := fsx.RejectSymlinkPath(filepath.Join(link, "child"), dir, "config"); err == nil {
		t.Fatal("expected symlink ancestor rejection")
	}
	if _, _, err := fsx.LstatRegular(link, "secret"); err == nil {
		t.Fatal("expected LstatRegular to reject symlink")
	}
}

func TestTightenPrivateDirAndRepairWriteOnly(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "secrets")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	tok := filepath.Join(dir, "token.json")
	cache := filepath.Join(dir, "token_cache.json")
	wo := filepath.Join(dir, "writeonly")
	for _, p := range []string{tok, cache, wo} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(wo, 0o200); err != nil {
		t.Fatal(err)
	}
	if issues := fsx.TightenPrivateDir(dir, []string{"token_cache.json"}); len(issues) != 0 {
		t.Fatalf("unexpected issues: %v", issues)
	}
	if info, err := os.Stat(dir); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode = %v, err = %v", info.Mode().Perm(), err)
	}
	if info, err := os.Stat(tok); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("tok mode = %v, err = %v", info.Mode().Perm(), err)
	}
	if _, err := os.Stat(cache); !os.IsNotExist(err) {
		t.Fatalf("cache should be removed, err = %v", err)
	}
	if msg := fsx.RepairRegularFile(wo, 0o200, 0o600); msg != "" {
		t.Fatalf("repair writeonly failed: %s", msg)
	}
	if info, err := os.Stat(wo); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("wo mode = %v, err = %v", info.Mode().Perm(), err)
	}
}
