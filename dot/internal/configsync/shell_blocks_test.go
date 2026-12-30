package configsync_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/configsync"
)

type shellTargetSpec struct {
	file       string
	osName     string
	marker     string
	activation string
}

var shellTargets = []shellTargetSpec{
	{".bashrc", "linux", "# chezmoi: mise-bash-path", "mise activate bash"},
	{".profile", "linux", "# chezmoi: mise-bash-integration", "HOME}/.local/share/mise/shims"},
	{".zprofile", "darwin", "# chezmoi: mise-zsh-integration", "HOME}/.local/bin"},
	{".zshrc", "darwin", "# chezmoi: mise-zsh-activation", "mise activate zsh"},
}

func renderShellTarget(t *testing.T, root, filename, content, osName string) string {
	t.Helper()
	repoRoot, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	shellYAML, err := os.ReadFile(filepath.Join(repoRoot, "configs", "shell.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(root, "source")
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(filepath.Join(source, "configs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "configs", "shell.yaml"), shellYAML, 0o644); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(home, filename)
	if content != "" {
		if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	} else {
		_ = os.Remove(target)
	}
	if _, err := configsync.SyncConfigs(t.Context(), configsync.ConfigsOptions{
		Source: source,
		Home:   home,
		OSName: osName,
		Write:  true,
	}); err != nil {
		t.Fatalf("SyncConfigs(%s, %s): %v", filename, osName, err)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestShellBlocksPreserveTargetAndAreRepeatable(t *testing.T) {
	t.Parallel()

	for _, spec := range shellTargets {
		for _, existing := range []struct {
			label string
			body  string
		}{
			{"empty", ""},
			{"existing", "export FOO=1\n"},
		} {
			t.Run(spec.file+"-"+existing.label, func(t *testing.T) {
				t.Parallel()
				root := t.TempDir()
				first := renderShellTarget(t, root, spec.file, existing.body, spec.osName)
				if !strings.Contains(first, strings.TrimSpace(existing.body)) {
					t.Fatalf("lost existing content: %q", first)
				}
				if strings.Count(first, spec.marker) != 1 || strings.Count(first, spec.activation) != 1 {
					t.Fatalf("unexpected marker/activation count:\n%s", first)
				}
				if strings.Contains(first, "Docs:") {
					t.Fatalf("unexpected Docs comment:\n%s", first)
				}
				if !strings.HasSuffix(first, "\n") {
					t.Fatalf("missing trailing newline:\n%q", first)
				}
				lines := strings.Split(strings.TrimSuffix(first, "\n"), "\n")
				if !strings.HasPrefix(lines[len(lines)-1], "# chezmoi: end mise-") {
					t.Fatalf("last line = %q, want end marker", lines[len(lines)-1])
				}
				if second := renderShellTarget(t, root, spec.file, first, spec.osName); second != first {
					t.Fatalf("not idempotent:\nfirst:\n%s\nsecond:\n%s", first, second)
				}
			})
		}
	}
}

func TestShellBlocksRewriteStaleBlockInPlace(t *testing.T) {
	t.Parallel()

	for _, spec := range shellTargets {
		t.Run(spec.file, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			end := strings.Replace(spec.marker, "chezmoi: ", "chezmoi: end ", 1)
			current := renderShellTarget(t, root, spec.file, "export BEFORE=1\n", spec.osName)
			stale := strings.Replace(current, spec.marker+"\n", spec.marker+"\n# stale line\n", 1) + "export AFTER=1\n"
			rewritten := renderShellTarget(t, root, spec.file, stale, spec.osName)
			if rewritten != current+"export AFTER=1\n" || strings.Count(rewritten, end) != 1 {
				t.Fatalf("unexpected rewrite:\n%s\nwant:\n%s", rewritten, current+"export AFTER=1\n")
			}
		})
	}
}

func TestShellBlocksPrefixOrphanAndUnclosedMarkers(t *testing.T) {
	t.Parallel()

	t.Run("prefix-preserved-and-orphan-fails-closed", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		prefix := "# chezmoi: mise-bash-integration-extra\nexport EXTRA=1\n# chezmoi: end mise-bash-integration-extra\n"
		rendered := renderShellTarget(t, root, ".profile", prefix, "linux")
		if !strings.Contains(rendered, prefix) || strings.Count(rendered, "# chezmoi: mise-bash-integration\n") != 1 {
			t.Fatalf("prefix marker damaged:\n%s", rendered)
		}
		orphanRoot := t.TempDir()
		repoRoot, err := filepath.Abs(filepath.Join("..", "..", ".."))
		if err != nil {
			t.Fatal(err)
		}
		shellYAML, err := os.ReadFile(filepath.Join(repoRoot, "configs", "shell.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		source := filepath.Join(orphanRoot, "source")
		home := filepath.Join(orphanRoot, "home")
		if err := os.MkdirAll(filepath.Join(source, "configs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(home, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(source, "configs", "shell.yaml"), shellYAML, 0o644); err != nil {
			t.Fatal(err)
		}
		orphanEnd := "export USER_VAR=1\n# chezmoi: end mise-bash-integration\n"
		if err := os.WriteFile(filepath.Join(home, ".profile"), []byte(orphanEnd), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := configsync.SyncConfigs(t.Context(), configsync.ConfigsOptions{
			Source: source,
			Home:   home,
			OSName: "linux",
			Write:  true,
		}); err == nil || !strings.Contains(err.Error(), "orphan end marker") {
			t.Fatalf("expected orphan end marker error, got %v", err)
		}
	})

	runUnclosed := func(t *testing.T, content string) {
		t.Helper()
		root := t.TempDir()
		repoRoot, err := filepath.Abs(filepath.Join("..", "..", ".."))
		if err != nil {
			t.Fatal(err)
		}
		shellYAML, err := os.ReadFile(filepath.Join(repoRoot, "configs", "shell.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		source := filepath.Join(root, "source")
		home := filepath.Join(root, "home")
		if err := os.MkdirAll(filepath.Join(source, "configs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(home, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(source, "configs", "shell.yaml"), shellYAML, 0o644); err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(home, ".profile")
		if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err = configsync.SyncConfigs(t.Context(), configsync.ConfigsOptions{
			Source: source,
			Home:   home,
			OSName: "linux",
			Write:  true,
		})
		if err == nil || !strings.Contains(err.Error(), "unclosed managed shell block") || !strings.Contains(err.Error(), "# chezmoi: end mise-bash-integration") {
			t.Fatalf("expected unclosed managed shell block error, got %v", err)
		}
		got, rerr := os.ReadFile(target)
		if rerr != nil {
			t.Fatal(rerr)
		}
		if string(got) != content {
			t.Fatalf("file mutated on error: got %q, want %q", string(got), content)
		}
	}

	t.Run("unclosed-begin-fails-closed", func(t *testing.T) {
		t.Parallel()
		runUnclosed(t, "# chezmoi: mise-bash-integration\nexport LEGACY=1\n")
	})

	t.Run("closed-plus-unclosed-begin-fails-closed", func(t *testing.T) {
		t.Parallel()
		runUnclosed(t, "# chezmoi: mise-bash-integration\nexport A=1\n# chezmoi: end mise-bash-integration\n# chezmoi: mise-bash-integration\nexport B=2\n")
	})
}

func TestProfileShimsAndBashrcPrecedence(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	profile := renderShellTarget(t, root, ".profile", "", "linux")
	if strings.Contains(profile, "mise activate") {
		t.Fatalf(".profile must not call mise activate:\n%s", profile)
	}
	shims := filepath.Join(root, ".local", "share", "mise", "shims")
	for _, shell := range []string{"sh", "bash"} {
		cmd := exec.CommandContext(t.Context(), shell, "-c", profile+"\nprintf \"%s\\n\" \"$PATH\"\n")
		cmd.Env = []string{"HOME=" + root, "PATH=/usr/bin:/bin"}
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s failed: %v", shell, err)
		}
		if !strings.HasPrefix(string(out), shims+":") {
			t.Fatalf("%s PATH = %q, want prefix %q", shell, out, shims+":")
		}
	}

	activated := filepath.Join(root, ".local", "bin") + ":" + filepath.Join(root, ".local", "share", "mise", "installs", "python", "bin") + ":/usr/bin:" + shims + ":/bin"
	cmd := exec.CommandContext(t.Context(), "sh", "-c", profile+"\nprintf \"%s\\n\" \"$PATH\"\n")
	cmd.Env = []string{"HOME=" + root, "PATH=" + activated}
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("sh precedence check failed: %v", err)
	}
	if strings.TrimSpace(string(out)) != activated {
		t.Fatalf("PATH reordered: %q, want %q", strings.TrimSpace(string(out)), activated)
	}

	localBin := filepath.Join(root, ".local", "bin")
	shimsOnly := filepath.Join(root, ".local", "share", "mise", "installs", "python", "bin") + ":/usr/bin:" + shims + ":/bin"
	cmd = exec.CommandContext(t.Context(), "sh", "-c", profile+"\nprintf \"%s\\n\" \"$PATH\"\n")
	cmd.Env = []string{"HOME=" + root, "PATH=" + shimsOnly}
	out, err = cmd.Output()
	if err != nil {
		t.Fatalf("sh local/bin check failed: %v", err)
	}
	if got := strings.TrimSpace(string(out)); got != localBin+":"+shimsOnly {
		t.Fatalf(".profile did not prepend .local/bin when shims present: %q, want %q", got, localBin+":"+shimsOnly)
	}

	bashrc := renderShellTarget(t, root, ".bashrc", "", "linux")
	fakeBin := filepath.Join(root, "fakebin")
	if err := os.MkdirAll(fakeBin, 0o755); err != nil {
		t.Fatal(err)
	}
	markerFile := filepath.Join(root, "mise-activated")
	fakeMise := filepath.Join(fakeBin, "mise")
	if err := os.WriteFile(fakeMise, []byte("#!/bin/sh\necho touched > "+markerFile+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd = exec.CommandContext(t.Context(), "bash", "-c", bashrc)
	cmd.Env = []string{"HOME=" + root, "PATH=" + fakeBin + ":/usr/bin:/bin"}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("non-interactive bashrc failed: %v\n%s", err, out)
	}
	if _, err := os.Stat(markerFile); err == nil {
		t.Fatalf("non-interactive bash -c ran mise activate bash")
	}

	// CRLF existing markers must update in place instead of appending duplicates.
	crlf := strings.ReplaceAll(renderShellTarget(t, root, ".profile", "", "linux"), "\n", "\r\n")
	updated := renderShellTarget(t, root, ".profile", crlf, "linux")
	if strings.Count(updated, "# chezmoi: mise-bash-integration") != 1 {
		t.Fatalf("CRLF marker duplicated block:\n%s", updated)
	}

	// macOS ~/.zprofile exposes rootless ~/homebrew/bin behind ~/.local/bin and mise shims.
	macRoot := t.TempDir()
	macHome := filepath.Join(macRoot, "home")
	userBrew := filepath.Join(macHome, "homebrew", "bin")
	if err := os.MkdirAll(userBrew, 0o755); err != nil {
		t.Fatal(err)
	}
	zprofile := renderShellTarget(t, macRoot, ".zprofile", "", "darwin")
	zcmd := exec.CommandContext(t.Context(), "sh", "-c", zprofile+"\nprintf \"%s\\n\" \"$PATH\"\n")
	zcmd.Env = []string{"HOME=" + macHome, "PATH=/usr/local/bin:/usr/bin:/bin"}
	zout, err := zcmd.Output()
	if err != nil {
		t.Fatalf("zprofile sh failed: %v", err)
	}
	zpaths := strings.Split(strings.TrimSpace(string(zout)), ":")
	zShims := filepath.Join(macHome, ".local", "share", "mise", "shims")
	zLocal := filepath.Join(macHome, ".local", "bin")
	si, li, bi, ui := slices.Index(zpaths, zShims), slices.Index(zpaths, zLocal), slices.Index(zpaths, userBrew), slices.Index(zpaths, "/usr/local/bin")
	if si < 0 || li < 0 || bi < 0 || ui < 0 || si >= li || li >= bi || bi >= ui {
		t.Fatalf("zprofile PATH order unexpected: %v", zpaths)
	}
}
