package fsx_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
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
	if err := fsx.WriteAtomicFile(link, []byte("overwrite"), 0o600); !errors.Is(err, fsx.ErrSymlink) {
		t.Fatalf("expected ErrSymlink, got %v", err)
	}

	realDir := filepath.Join(dir, "real")
	linkDir := filepath.Join(dir, "linkdir")
	if err := os.Mkdir(realDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Fatal(err)
	}
	viaLink := filepath.Join(linkDir, "atomic.txt")
	if err := fsx.WriteAtomicFile(viaLink, []byte("v1"), 0o600); err != nil {
		t.Fatalf("WriteAtomicFile via symlinked parent failed: %v", err)
	}
	if err := fsx.WriteAtomicFile(viaLink, []byte("v2"), 0o600); err != nil {
		t.Fatalf("WriteAtomicFile replace failed: %v", err)
	}
	if got, err := os.ReadFile(viaLink); err != nil || string(got) != "v2" {
		t.Fatalf("got=(%q, %v), want v2", got, err)
	}
}

func TestPathHelpers(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	realDir := filepath.Join(dir, "real")
	linkDir := filepath.Join(dir, "link")
	if err := os.Mkdir(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Fatal(err)
	}
	if got := fsx.EvalReal(linkDir); got != fsx.EvalReal(realDir) {
		t.Fatalf("EvalReal(%q) = %q, want %q", linkDir, got, fsx.EvalReal(realDir))
	}
	nested := filepath.Join(linkDir, "missing", "child")
	wantNested := filepath.Join(fsx.EvalReal(realDir), "missing", "child")
	if got := fsx.EvalRealAncestor(nested); got != wantNested {
		t.Fatalf("EvalRealAncestor(%q) = %q, want %q", nested, got, wantNested)
	}
	if got := fsx.ExpandPath("~/a/b", dir); got != filepath.Join(dir, "a", "b") {
		t.Fatalf("ExpandPath = %q", got)
	}
	if got := fsx.ExpandPath("~", dir); got != dir {
		t.Fatalf("ExpandPath(~) = %q, want %q", got, dir)
	}
	if got := fsx.ExpandPath("/abs/path", dir); got != "/abs/path" {
		t.Fatalf("ExpandPath(/abs) = %q", got)
	}
	if rel, ok := fsx.RelWithin(realDir, filepath.Join(realDir, "a", "b")); !ok || rel != filepath.Join("a", "b") {
		t.Fatalf("RelWithin inside = (%q, %v)", rel, ok)
	}
	if fsx.IsWithin(realDir, filepath.Join(dir, "other")) || fsx.IsWithin("", realDir) {
		t.Fatal("IsWithin returned unexpected true")
	}
}

func TestReadRootFileAndReadRegularFollowingSafe(t *testing.T) {
	t.Parallel()

	outside := t.TempDir()
	outsideFile := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}

	base := t.TempDir()
	sub := filepath.Join(base, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	okFile := filepath.Join(sub, "ok.txt")
	if err := os.WriteFile(okFile, []byte("0123456789"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideFile, filepath.Join(base, "escape.txt")); err != nil {
		t.Fatal(err)
	}
	symFile := filepath.Join(base, "ok.link")
	if err := os.Symlink(okFile, symFile); err != nil {
		t.Fatal(err)
	}

	got, err := fsx.ReadRootFile(base, filepath.Join("sub", "ok.txt"))
	if err != nil || string(got) != "0123456789" {
		t.Fatalf("ReadRootFile(ok) = (%q, %v)", got, err)
	}
	if _, err := fsx.ReadRootFile(base, "../secret.txt"); err == nil {
		t.Fatal("ReadRootFile allowed parent traversal")
	}
	if _, err := fsx.ReadRootFile(base, "escape.txt"); err == nil {
		t.Fatal("ReadRootFile allowed symlink escape outside root")
	}

	if got, err := fsx.ReadRegularFollowingSafe(symFile, "data", 16); err != nil || string(got) != "0123456789" {
		t.Fatalf("ReadRegularFollowingSafe(sym) = (%q, %v)", got, err)
	}
	if _, err := fsx.ReadRegularFollowingSafe(symFile, "data", 5); !errors.Is(err, fsx.ErrTooLarge) {
		t.Fatalf("ReadRegularFollowingSafe(too large) = %v, want ErrTooLarge", err)
	}
	if _, err := fsx.ReadRegularFollowingSafe(sub, "data", 5); !errors.Is(err, fsx.ErrNotRegular) {
		t.Fatalf("ReadRegularFollowingSafe(dir) = %v, want ErrNotRegular", err)
	}
	fifo := filepath.Join(base, "follow.fifo")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := fsx.ReadRegularFollowingSafe(fifo, "data", 5); !errors.Is(err, fsx.ErrNotRegular) {
		t.Fatalf("ReadRegularFollowingSafe(fifo) = %v, want ErrNotRegular", err)
	}
	if _, err := fsx.ReadRegularFollowingSafe(okFile, "data", -1); err == nil || !strings.Contains(err.Error(), "negative") {
		t.Fatalf("ReadRegularFollowingSafe(negative) = %v", err)
	}
}
