package fsx_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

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
	if _, err := os.Stat(cache); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cache should be removed, err = %v", err)
	}
	if msg := fsx.RepairRegularFile(wo, 0o200, 0o600); msg != "" {
		t.Fatalf("repair writeonly failed: %s", msg)
	}
	if info, err := os.Stat(wo); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("wo mode = %v, err = %v", info.Mode().Perm(), err)
	}
}

func TestHelpersResolveEvalAndPathLookup(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)

	if got, err := fsx.ResolveHome("/custom"); err != nil || got != "/custom" {
		t.Fatalf("ResolveHome(/custom) = (%q, %v)", got, err)
	}
	if got, err := fsx.ResolveHome(""); err != nil || got != dir {
		t.Fatalf("ResolveHome('') = (%q, %v), want %q", got, err, dir)
	}
	t.Setenv("HOME", "")
	if _, err := fsx.ResolveHome(""); err == nil {
		t.Fatal("expected error when HOME is empty")
	}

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

	binDir := filepath.Join(dir, "bin")
	if err := os.Mkdir(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	execFile := filepath.Join(binDir, "tool-ok")
	nonExec := filepath.Join(binDir, "tool-noexec")
	if err := os.WriteFile(execFile, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nonExec, []byte("txt"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, ok := fsx.LookInPath("tool-ok", binDir); !ok || got != execFile {
		t.Fatalf("LookInPath(tool-ok) = (%q, %v)", got, ok)
	}
	if _, ok := fsx.LookInPath("tool-noexec", binDir); ok {
		t.Fatal("LookInPath should skip non-executable file")
	}
	if _, ok := fsx.LookInPath("tool-missing", binDir); ok {
		t.Fatal("LookInPath should return false for missing tool")
	}
	execInfo, err := os.Stat(execFile)
	if err != nil {
		t.Fatal(err)
	}
	if !fsx.IsOwnedByCurrentUser(execInfo) {
		t.Fatal("IsOwnedByCurrentUser should return true for owned temp file")
	}
}

func TestReadRootFileConfinement(t *testing.T) {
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
	if err := os.WriteFile(filepath.Join(sub, "ok.txt"), []byte("inside"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideFile, filepath.Join(base, "escape.txt")); err != nil {
		t.Fatal(err)
	}

	got, err := fsx.ReadRootFile(base, filepath.Join("sub", "ok.txt"))
	if err != nil || string(got) != "inside" {
		t.Fatalf("ReadRootFile(ok) = (%q, %v), want (inside, nil)", got, err)
	}
	if _, err := fsx.ReadRootFile(base, "../secret.txt"); err == nil {
		t.Fatal("ReadRootFile allowed parent traversal")
	}
	if _, err := fsx.ReadRootFile(base, "escape.txt"); err == nil {
		t.Fatal("ReadRootFile allowed symlink escape outside root")
	}
}

func TestLstatRegularAndTightenEdgeCases(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if info, exists, err := fsx.LstatRegular(filepath.Join(dir, "absent"), "cfg"); err != nil || exists || info != nil {
		t.Fatalf("LstatRegular(absent) = (%v, %v, %v), want nil/false/nil", info, exists, err)
	}
	sub := filepath.Join(dir, "subdir")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, _, err := fsx.LstatRegular(sub, "cfg"); err == nil || !strings.Contains(err.Error(), "non-regular") {
		t.Fatalf("LstatRegular(dir) = %v, want non-regular error", err)
	}
	if issues := fsx.TightenPrivateDir(filepath.Join(dir, "missing"), nil); len(issues) != 0 {
		t.Fatalf("TightenPrivateDir(missing) = %v, want nil", issues)
	}
	regFile := filepath.Join(dir, "notadir")
	if err := os.WriteFile(regFile, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if issues := fsx.TightenPrivateDir(regFile, nil); len(issues) == 0 || !strings.Contains(issues[0], "not a directory") {
		t.Fatalf("TightenPrivateDir(file) = %v, want not a directory", issues)
	}
	// Symlink entry inside tightened dir is reported and not unlinked when listed in unlinkNames.
	sym := filepath.Join(sub, "badlink")
	if err := os.Symlink(regFile, sym); err != nil {
		t.Fatal(err)
	}
	issues := fsx.TightenPrivateDir(sub, []string{"badlink"})
	if len(issues) == 0 || !strings.Contains(strings.Join(issues, ";"), "non-regular") {
		t.Fatalf("TightenPrivateDir(symlink entry) = %v, want non-regular warning", issues)
	}
	// RejectSymlinkPath outside home still rejects symlink leaf itself and accepts normal path.
	if err := fsx.RejectSymlinkPath(sym, filepath.Join(dir, "other-home"), "cfg"); err == nil {
		t.Fatal("RejectSymlinkPath should reject symlink outside home")
	}
	if err := fsx.RejectSymlinkPath(regFile, filepath.Join(dir, "other-home"), "cfg"); err != nil {
		t.Fatalf("RejectSymlinkPath(normal outside home) = %v", err)
	}
}

func TestRepairRegularModeLessAndErrorDetail(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	for _, tc := range []struct {
		name string
		mode os.FileMode
	}{
		{"world_readable_0044", 0o044},
		{"zero_mode_0000", 0o000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := filepath.Join(dir, tc.name)
			if err := os.WriteFile(p, []byte("secret"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(p, tc.mode); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(p, 0o600) })

			if msg := fsx.RepairRegularFile(p, tc.mode, 0o600); msg != "" {
				t.Fatalf("RepairRegularFile(%04o) failed: %s", tc.mode, msg)
			}
			info, err := os.Stat(p)
			if err != nil || info.Mode().Perm() != 0o600 {
				t.Fatalf("after repair mode = %v (err=%v), want 0600", info.Mode().Perm(), err)
			}
		})
	}

	// Missing file returns an error message preserving underlying OS error detail.
	msg := fsx.RepairRegularFile(filepath.Join(dir, "nonexistent"), 0o644, 0o600)
	if !strings.HasPrefix(msg, "repair failed: ") {
		t.Fatalf("expected detailed repair failure, got %q", msg)
	}
}

func TestRejectSymlinkChainAndOutputPath(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	realFile := filepath.Join(dir, "data.txt")
	if err := os.WriteFile(realFile, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	resolved, err := fsx.RejectSymlinkChain(realFile, "source file")
	if err != nil || resolved != fsx.EvalReal(realFile) {
		t.Fatalf("RejectSymlinkChain(realFile) = (%q, %v)", resolved, err)
	}
	symFile := filepath.Join(dir, "sym.txt")
	if err := os.Symlink(realFile, symFile); err != nil {
		t.Fatal(err)
	}
	if _, err := fsx.RejectSymlinkChain(symFile, "source file"); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("expected symlink file error, got %v", err)
	}
	symDir := filepath.Join(dir, "symdir")
	if err := os.Symlink(dir, symDir); err != nil {
		t.Fatal(err)
	}
	if _, err := fsx.RejectSymlinkChain(filepath.Join(symDir, "data.txt"), "source file"); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("expected symlink dir error, got %v", err)
	}

	outOK := filepath.Join(dir, "out.html")
	if got, err := fsx.RejectSymlinkOutputPath(outOK); err != nil || got != filepath.Join(fsx.EvalReal(dir), "out.html") {
		t.Fatalf("RejectSymlinkOutputPath(ok) = (%q, %v)", got, err)
	}
	if _, err := fsx.RejectSymlinkOutputPath(symFile); err == nil {
		t.Fatal("expected symlink output rejection")
	}
	if _, err := fsx.RejectSymlinkOutputPath(filepath.Join(symDir, "out.html")); err == nil {
		t.Fatal("expected symlink parent dir output rejection")
	}
	if _, err := fsx.RejectSymlinkOutputPath(dir); err == nil {
		t.Fatal("expected directory output rejection")
	}
}

func TestOpenRegularNoFollowAndReadRegularSafe(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	realFile := filepath.Join(dir, "sample.txt")
	if err := os.WriteFile(realFile, []byte("abcdef"), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := fsx.ReadRegularSafe(realFile, "input", 10)
	if err != nil || string(data) != "abcdef" {
		t.Fatalf("ReadRegularSafe(ok) = (%q, %v)", data, err)
	}
	bounded, err := fsx.ReadRegularSafe(realFile, "input", 4)
	if !errors.Is(err, fsx.ErrTooLarge) || bounded != nil {
		t.Fatalf("ReadRegularSafe(bounded) = (%q, %v), want ErrTooLarge", bounded, err)
	}

	symFile := filepath.Join(dir, "sym.txt")
	if err := os.Symlink(realFile, symFile); err != nil {
		t.Fatal(err)
	}
	if _, err := fsx.OpenRegularNoFollow(symFile, "input"); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("expected symlink error from OpenRegularNoFollow, got %v", err)
	}
	symDir := filepath.Join(dir, "symdir")
	if err := os.Symlink(dir, symDir); err != nil {
		t.Fatal(err)
	}
	if _, err := fsx.ReadRegularSafe(filepath.Join(symDir, "sample.txt"), "input", 10); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("expected ancestor symlink error from ReadRegularSafe, got %v", err)
	}
	if _, err := fsx.OpenRegularNoFollow(dir, "input"); err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("expected regular file error on directory, got %v", err)
	}
	fifo := filepath.Join(dir, "pipe")
	if err := unix.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := fsx.ReadRegularSafe(fifo, "input", 10); err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("expected non-blocking regular file error on FIFO, got %v", err)
	}
}

func TestExpandPathAndEnvPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("DOT_TEST_ENV_PATH", "~/custom/dir")
	if got := fsx.ExpandPath("~/a/b", home); got != filepath.Join(home, "a", "b") {
		t.Fatalf("ExpandPath = %q", got)
	}
	if got := fsx.ExpandPath("~", home); got != home {
		t.Fatalf("ExpandPath(~) = %q, want %q", got, home)
	}
	if got := fsx.ExpandPath("/abs/path", home); got != "/abs/path" {
		t.Fatalf("ExpandPath(/abs) = %q", got)
	}
	if got := fsx.EnvPath("DOT_TEST_ENV_PATH", "/fallback", home); got != filepath.Join(home, "custom", "dir") {
		t.Fatalf("EnvPath = %q", got)
	}
	if got := fsx.EnvPath("DOT_TEST_ENV_UNSET", "/fallback", home); got != "/fallback" {
		t.Fatalf("EnvPath unset = %q", got)
	}
}

func TestWriteAtomicFileExclusiveAndSymlinkParent(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	realDir := filepath.Join(dir, "real")
	linkDir := filepath.Join(dir, "linkdir")
	if err := os.Mkdir(realDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Fatal(err)
	}
	// WriteAtomicFile succeeds through a symlinked parent dir (e.g. macOS /tmp).
	target := filepath.Join(linkDir, "atomic.txt")
	if err := fsx.WriteAtomicFile(target, []byte("v1"), 0o600); err != nil {
		t.Fatalf("WriteAtomicFile via symlinked parent failed: %v", err)
	}
	if err := fsx.WriteAtomicFile(target, []byte("v2"), 0o600); err != nil {
		t.Fatalf("WriteAtomicFile replace failed: %v", err)
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != "v2" {
		t.Fatalf("got=(%q, %v), want v2", got, err)
	}
	// Leaf symlink is rejected with wrapped ErrSymlink.
	leafSym := filepath.Join(realDir, "leaf")
	if err := os.Symlink(target, leafSym); err != nil {
		t.Fatal(err)
	}
	if err := fsx.WriteAtomicFile(leafSym, []byte("bad"), 0o600); !errors.Is(err, fsx.ErrSymlink) {
		t.Fatalf("expected ErrSymlink, got %v", err)
	}

	// WriteAtomicFileExclusive creates once and fails with os.ErrExist on repeat.
	excl := filepath.Join(realDir, "once.txt")
	if err := fsx.WriteAtomicFileExclusive(excl, []byte("init"), 0o600); err != nil {
		t.Fatalf("WriteAtomicFileExclusive create failed: %v", err)
	}
	if info, err := os.Stat(excl); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("exclusive mode = %v (err=%v), want 0600", info.Mode().Perm(), err)
	}
	if err := fsx.WriteAtomicFileExclusive(excl, []byte("overwrite"), 0o600); !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected os.ErrExist, got %v", err)
	}
	if got, _ := os.ReadFile(excl); string(got) != "init" {
		t.Fatalf("exclusive file was overwritten: %q", got)
	}
	if err := fsx.WriteAtomicFileExclusive(leafSym, []byte("bad"), 0o600); !errors.Is(err, fsx.ErrSymlink) {
		t.Fatalf("expected ErrSymlink from exclusive, got %v", err)
	}

	// WriteRootAtomic creates nested parents, replaces atomically, and rejects leaf symlinks.
	root, err := os.OpenRoot(realDir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	nestedRel := filepath.Join("nested", "cfg.toml")
	if err := fsx.WriteRootAtomic(root, nestedRel, []byte("a=1\n"), 0o600); err != nil {
		t.Fatalf("WriteRootAtomic create failed: %v", err)
	}
	if err := fsx.WriteRootAtomic(root, nestedRel, []byte("a=2\n"), 0o600); err != nil {
		t.Fatalf("WriteRootAtomic replace failed: %v", err)
	}
	if got, err := root.ReadFile(nestedRel); err != nil || string(got) != "a=2\n" {
		t.Fatalf("WriteRootAtomic got=(%q, %v), want a=2", got, err)
	}
	if err := fsx.WriteRootAtomic(root, "leaf", []byte("bad"), 0o600); !errors.Is(err, fsx.ErrSymlink) {
		t.Fatalf("WriteRootAtomic expected ErrSymlink, got %v", err)
	}
}

func TestRelWithinRejectSymlinkPathHomeAliasAndReadFollowing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	realHome := filepath.Join(dir, "real-home")
	aliasHome := filepath.Join(dir, "alias-home")
	sub := filepath.Join(realHome, "sym-ancestor")
	if err := os.MkdirAll(realHome, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "target"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realHome, aliasHome); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "target"), sub); err != nil {
		t.Fatal(err)
	}

	if rel, ok := fsx.RelWithin(realHome, filepath.Join(realHome, "a", "b")); !ok || rel != filepath.Join("a", "b") {
		t.Fatalf("RelWithin inside = (%q, %v)", rel, ok)
	}
	if fsx.IsWithin(realHome, filepath.Join(dir, "other")) {
		t.Fatal("IsWithin should be false for sibling dir")
	}
	if fsx.IsWithin("", realHome) {
		t.Fatal("IsWithin should be false for empty base")
	}
	// RejectSymlinkPath must still catch ancestor symlink when path uses realHome and home uses aliasHome.
	if err := fsx.RejectSymlinkPath(filepath.Join(sub, "cfg.yaml"), aliasHome, "config"); !errors.Is(err, fsx.ErrSymlink) {
		t.Fatalf("expected ErrSymlink across symlinked home alias, got %v", err)
	}
	// Simulate macOS /var -> /private/var outer symlink root combined with a symlinked home alias
	// and an inner symlink cycle pointing back to home.
	outer := t.TempDir()
	realVar := filepath.Join(outer, "private", "var")
	varLink := filepath.Join(outer, "var")
	outerRealHome := filepath.Join(realVar, "real-home")
	outerSub := filepath.Join(outerRealHome, "sub")
	outerTarget := filepath.Join(outer, "target")
	if err := os.MkdirAll(outerRealHome, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outerTarget, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realVar, varLink); err != nil {
		t.Fatal(err)
	}
	outerAliasHome := filepath.Join(varLink, "alias-home")
	if err := os.Symlink(outerRealHome, outerAliasHome); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outerTarget, outerSub); err != nil {
		t.Fatal(err)
	}
	outerLoop := filepath.Join(outerRealHome, "loop")
	if err := os.Symlink(outerRealHome, outerLoop); err != nil {
		t.Fatal(err)
	}
	if err := fsx.RejectSymlinkPath(filepath.Join(varLink, "real-home", "sub", "cfg.yaml"), outerAliasHome, "config"); !errors.Is(err, fsx.ErrSymlink) {
		t.Fatalf("expected ErrSymlink across outer symlinked root, got %v", err)
	}
	if err := fsx.RejectSymlinkPath(filepath.Join(outerLoop, "cfg.yaml"), outerRealHome, "config"); !errors.Is(err, fsx.ErrSymlink) {
		t.Fatalf("expected ErrSymlink across symlink cycle back to home, got %v", err)
	}
	if _, _, err := fsx.LstatRegular(sub, "config"); !errors.Is(err, fsx.ErrSymlink) {
		t.Fatalf("LstatRegular(symlink) expected ErrSymlink, got %v", err)
	}
	if _, _, err := fsx.LstatRegular(realHome, "config"); !errors.Is(err, fsx.ErrNotRegular) {
		t.Fatalf("LstatRegular(dir) expected ErrNotRegular, got %v", err)
	}

	// ReadRegularFollowingSafe follows symlinks, bounds bytes, and rejects FIFOs/dirs.
	realFile := filepath.Join(dir, "data.txt")
	symFile := filepath.Join(dir, "data.link")
	if err := os.WriteFile(realFile, []byte("0123456789"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realFile, symFile); err != nil {
		t.Fatal(err)
	}
	if got, err := fsx.ReadRegularFollowingSafe(symFile, "data", 5); !errors.Is(err, fsx.ErrTooLarge) || got != nil {
		t.Fatalf("ReadRegularFollowingSafe(sym, 5) = (%q, %v), want ErrTooLarge", got, err)
	}
	if _, err := fsx.ReadRegularFollowingSafe(realHome, "data", 5); !errors.Is(err, fsx.ErrNotRegular) {
		t.Fatalf("ReadRegularFollowingSafe(dir) expected ErrNotRegular, got %v", err)
	}
	fifo := filepath.Join(dir, "follow.fifo")
	if err := unix.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := fsx.ReadRegularFollowingSafe(fifo, "data", 5); !errors.Is(err, fsx.ErrNotRegular) {
		t.Fatalf("ReadRegularFollowingSafe(fifo) expected ErrNotRegular, got %v", err)
	}
	if got := fsx.EvalRealAncestor(filepath.Join(aliasHome, "missing", "leaf")); got != filepath.Join(fsx.EvalReal(realHome), "missing", "leaf") {
		t.Fatalf("EvalRealAncestor(alias) = %q", got)
	}
	// ReadDirNamesFD reads an open directory fd.
	dirFD, _, err := fsx.OpenOwnedDir(realHome)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = unix.Close(dirFD) })
	names, err := fsx.ReadDirNamesFD(dirFD, realHome)
	if err != nil || len(names) != 1 || names[0] != "sym-ancestor" {
		t.Fatalf("ReadDirNamesFD = (%v, %v)", names, err)
	}
	if err := fsx.RejectSymlinkPath(realHome, aliasHome, "home"); err != nil {
		t.Fatalf("RejectSymlinkPath(rel==.) unexpected err: %v", err)
	}
}

func TestReadRootFileBoundedAndMiseDataDirAndTraversal(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	okFile := filepath.Join(sub, "ok.txt")
	if err := os.WriteFile(okFile, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	badUTF8 := filepath.Join(sub, "bad.bin")
	if err := os.WriteFile(badUTF8, []byte{0xff, 0xfe}, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(okFile, filepath.Join(dir, "leaf.link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(sub, filepath.Join(dir, "dir.link")); err != nil {
		t.Fatal(err)
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()

	if got, err := fsx.ReadRootFileBounded(root, "sub/ok.txt", 10); err != nil || string(got) != "hello" {
		t.Fatalf("ReadRootFileBounded(ok) = (%q, %v)", got, err)
	}
	if _, err := fsx.ReadRootFileBounded(root, "sub/ok.txt", 3); !errors.Is(err, fsx.ErrTooLarge) {
		t.Fatalf("ReadRootFileBounded(too large) = %v, want ErrTooLarge", err)
	}
	if _, err := fsx.ReadRootFileBounded(root, "sub/ok.txt", -1); err == nil {
		t.Fatal("ReadRootFileBounded(negative maxBytes) must fail")
	}
	if _, err := fsx.ReadRootFileBounded(root, "leaf.link", 10); !errors.Is(err, fsx.ErrSymlink) {
		t.Fatalf("ReadRootFileBounded(leaf symlink) = %v, want ErrSymlink", err)
	}
	if _, err := fsx.ReadRootFileBounded(root, "dir.link/ok.txt", 10); !errors.Is(err, fsx.ErrSymlink) {
		t.Fatalf("ReadRootFileBounded(intermediate symlink dir) = %v, want ErrSymlink", err)
	}
	if _, err := fsx.ReadRootUTF8Bounded(root, "sub/ok.txt", 10); err != nil {
		t.Fatalf("ReadRootUTF8Bounded(valid) = %v", err)
	}
	if _, err := fsx.ReadRootUTF8Bounded(root, "sub/bad.bin", 10); !errors.Is(err, fsx.ErrInvalidUTF8) {
		t.Fatalf("ReadRootUTF8Bounded(invalid) = %v, want ErrInvalidUTF8", err)
	}
	if err := fsx.RejectSymlinkPath(filepath.Join(dir, "dir.link")+"/../sub/ok.txt", dir, "cfg"); !errors.Is(err, fsx.ErrSymlink) {
		t.Fatalf("RejectSymlinkPath(symdir/..) = %v, want ErrSymlink", err)
	}
	if _, err := fsx.RejectSymlinkChain(filepath.Join(dir, "dir.link")+"/../sub/ok.txt", "cfg"); !errors.Is(err, fsx.ErrSymlink) {
		t.Fatalf("RejectSymlinkChain(symdir/..) = %v, want ErrSymlink", err)
	}
	envMap := map[string]string{"HOME": dir, "OVERRIDE": "~/sub"}
	lookup := func(k string) string { return envMap[k] }
	if got := fsx.EnvPathWith("OVERRIDE", "/fallback", dir, lookup); got != filepath.Join(dir, "sub") {
		t.Fatalf("EnvPathWith = %q, want %q", got, filepath.Join(dir, "sub"))
	}
	if got := fsx.EnvPathWith("MISSING", "/fallback", dir, lookup); got != "/fallback" {
		t.Fatalf("EnvPathWith(missing) = %q, want /fallback", got)
	}
	if !fsx.IsRealHomeWith(dir, lookup) {
		t.Fatalf("IsRealHomeWith(HOME) = false, want true")
	}
	if fsx.IsRealHomeWith(filepath.Join(dir, "other"), lookup) {
		t.Fatalf("IsRealHomeWith(other) = true, want false")
	}
	if fsx.IsRealHomeWith(dir, func(string) string { return "" }) {
		t.Fatalf("IsRealHomeWith(empty HOME) = true, want false")
	}
}

func TestRelativeSymlinkTraversalAndDotDotFilename(t *testing.T) {
	dir := t.TempDir()
	realSub := filepath.Join(dir, "sub")
	if err := os.MkdirAll(realSub, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realSub, "ok.txt"), []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	dotDotFile := filepath.Join(dir, "foo..bar")
	if err := os.WriteFile(dotDotFile, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realSub, filepath.Join(dir, "symdir")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)

	if err := fsx.RejectSymlinkPath("symdir/../sub/ok.txt", dir, "cfg"); !errors.Is(err, fsx.ErrSymlink) {
		t.Fatalf("relative RejectSymlinkPath(symdir/../sub/ok.txt) = %v, want ErrSymlink", err)
	}
	if _, err := fsx.RejectSymlinkChain("symdir/../sub/ok.txt", "cfg"); !errors.Is(err, fsx.ErrSymlink) {
		t.Fatalf("relative RejectSymlinkChain(symdir/../sub/ok.txt) = %v, want ErrSymlink", err)
	}
	if err := fsx.RejectSymlinkPath(dotDotFile, dir, "cfg"); err != nil {
		t.Fatalf("benign foo..bar rejected: %v", err)
	}
}
