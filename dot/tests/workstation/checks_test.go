package workstation_test

import (
	"encoding/json/v2"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/fmind/dot/dot/internal/configsync"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/testkit"
)

func initTempChezmoi(tb testing.TB, root string) (dest, cfg, state string) {
	tb.Helper()
	chezmoiBin := testkit.RequireNativeBinary(tb, "chezmoi")
	tmp := tb.TempDir()
	dest = filepath.Join(tmp, "dest")
	if err := os.MkdirAll(dest, 0o700); err != nil {
		tb.Fatal(err)
	}
	cfg = filepath.Join(tmp, "chezmoi.toml")
	state = filepath.Join(tmp, "state.boltdb")
	res := testkit.Run(tb, testkit.RunOpts{Dir: root, Timeout: 60 * time.Second},
		chezmoiBin, "init", "--source", ".", "--config-path", cfg, "--persistent-state", state, "--promptDefaults")
	if res.ExitCode != 0 {
		tb.Fatalf("chezmoi init failed (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
	}
	return dest, cfg, state
}

func TestChezmoiRender(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	chezmoiBin := testkit.RequireNativeBinary(t, "chezmoi")
	dest, cfg, state := initTempChezmoi(t, root)
	res := testkit.Run(t, testkit.RunOpts{Dir: root, Timeout: 60 * time.Second},
		chezmoiBin, "apply", "--dry-run", "--force", "--source", ".", "--destination", dest, "--config", cfg, "--persistent-state", state)
	if res.ExitCode != 0 {
		t.Fatalf("chezmoi apply --dry-run failed (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
	}
}

func TestFishScriptsSyntax(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	fishBin := testkit.RequireNativeBinary(t, "fish")
	fishRoot := filepath.Join(root, "dot_config", "fish")
	var files []string
	err := filepath.WalkDir(fishRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), ".fish") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("expected at least one .fish script under dot_config/fish")
	}
	slices.Sort(files)
	sem := make(chan struct{}, max(1, runtime.NumCPU()))
	var wg sync.WaitGroup
	var mu sync.Mutex
	var failures []string
	for _, f := range files {
		wg.Add(1)
		sem <- struct{}{}
		go func(file string) {
			defer wg.Done()
			defer func() { <-sem }()
			res := testkit.Run(t, testkit.RunOpts{Timeout: 30 * time.Second}, fishBin, "--no-config", "--no-execute", "--", file)
			if res.ExitCode != 0 {
				rel, rerr := filepath.Rel(root, file)
				if rerr != nil {
					rel = file
				}
				mu.Lock()
				failures = append(failures, filepath.ToSlash(rel)+": "+strings.TrimSpace(res.Stderr+"\n"+res.Stdout))
				mu.Unlock()
			}
		}(f)
	}
	wg.Wait()
	slices.Sort(failures)
	if len(failures) > 0 {
		t.Fatalf("fish syntax failures:\n%s", strings.Join(failures, "\n"))
	}
}

func TestShellScriptsAndTemplates(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	shfmtBin := testkit.RequireNativeBinary(t, "shfmt")
	scBin := testkit.RequireNativeBinary(t, "shellcheck")
	chezmoiBin := testkit.RequireNativeBinary(t, "chezmoi")
	rcfile := filepath.Join(root, "dot_config", "shellcheckrc")

	listRes := testkit.Run(t, testkit.RunOpts{Dir: root, Timeout: 30 * time.Second}, shfmtBin, "-f", ".")
	if listRes.ExitCode != 0 {
		t.Fatalf("shfmt -f failed (%d):\n%s\n%s", listRes.ExitCode, listRes.Stdout, listRes.Stderr)
	}
	var scripts []string
	for line := range strings.SplitSeq(listRes.Stdout, "\n") {
		if p := strings.TrimSpace(line); p != "" {
			scripts = append(scripts, p)
		}
	}
	slices.Sort(scripts)
	if len(scripts) > 0 {
		scArgs := append([]string{"--format=gcc", "--rcfile", rcfile, "--"}, scripts...)
		if res := testkit.Run(t, testkit.RunOpts{Dir: root, Timeout: 60 * time.Second}, scBin, scArgs...); res.ExitCode != 0 {
			t.Fatalf("shellcheck failed (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
		}
		fmtArgs := append([]string{"-d", "-i", "2", "-s", "--"}, scripts...)
		if res := testkit.Run(t, testkit.RunOpts{Dir: root, Timeout: 30 * time.Second}, shfmtBin, fmtArgs...); res.ExitCode != 0 {
			t.Fatalf("shfmt -d failed (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
		}
	}

	tmpls, err := filepath.Glob(filepath.Join(root, "run_*.sh.tmpl"))
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(tmpls)
	if len(tmpls) == 0 {
		return
	}
	_, cfg, state := initTempChezmoi(t, root)
	for _, tmpl := range tmpls {
		rel, err := filepath.Rel(root, tmpl)
		if err != nil {
			t.Fatal(err)
		}
		data, err := fsx.ReadRootFile(root, rel)
		if err != nil {
			t.Fatal(err)
		}
		rendered := testkit.Run(t, testkit.RunOpts{Dir: root, Stdin: string(data), Timeout: 30 * time.Second},
			chezmoiBin, "--source", ".", "--config", cfg, "--persistent-state", state, "execute-template")
		if rendered.ExitCode != 0 {
			t.Fatalf("chezmoi execute-template %s failed (%d):\n%s\n%s", rel, rendered.ExitCode, rendered.Stdout, rendered.Stderr)
		}
		if strings.TrimSpace(rendered.Stdout) == "" {
			continue
		}
		scRes := testkit.Run(t, testkit.RunOpts{Dir: root, Stdin: rendered.Stdout, Timeout: 30 * time.Second},
			scBin, "--format=gcc", "--rcfile", rcfile, "--shell=sh", "-")
		if scRes.ExitCode != 0 {
			t.Fatalf("shellcheck %s failed (%d):\n%s\n%s", rel, scRes.ExitCode, scRes.Stdout, scRes.Stderr)
		}
	}
}

func TestShellYAMLBlocks(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	scBin := testkit.RequireNativeBinary(t, "shellcheck")
	shellPath := filepath.Join(root, "configs", "shell.yaml")
	entries, err := configsync.LoadShellSpecs(shellPath)
	if err != nil {
		t.Fatal(err)
	}
	rcfile := filepath.Join(root, "dot_config", "shellcheckrc")
	tmp := t.TempDir()
	labels := make(map[string]string, len(entries))
	remap := func(s string) string {
		for p, lbl := range labels {
			s = strings.ReplaceAll(s, p, lbl)
		}
		return s
	}
	var bashFiles []string
	for idx, entry := range entries {
		isSH := entry.Target != "~/.bashrc"
		stem := strings.ReplaceAll(strings.TrimLeft(strings.TrimPrefix(entry.Target, "~/"), "."), "/", "_")
		ext := ".bash"
		if isSH {
			ext = ".sh"
		}
		out := filepath.Join(tmp, fmt.Sprintf("%02d_%s%s", idx, stem, ext))
		labels[out] = "configs/shell.yaml (" + entry.Target + ")"
		var buf strings.Builder
		for i, b := range entry.Blocks {
			if i > 0 {
				buf.WriteByte('\n')
			}
			buf.WriteString(b.Body)
		}
		if err := os.WriteFile(out, []byte(buf.String()), 0o600); err != nil {
			t.Fatal(err)
		}
		if isSH {
			res := testkit.Run(t, testkit.RunOpts{Timeout: 30 * time.Second}, scBin, "--format=gcc", "--rcfile", rcfile, "--shell=sh", out)
			if res.ExitCode != 0 {
				t.Fatalf("shellcheck %s failed (%d):\n%s\n%s", labels[out], res.ExitCode, remap(res.Stdout), remap(res.Stderr))
			}
		} else {
			bashFiles = append(bashFiles, out)
		}
	}
	if len(bashFiles) > 0 {
		args := append([]string{"--format=gcc", "--rcfile", rcfile}, bashFiles...)
		res := testkit.Run(t, testkit.RunOpts{Timeout: 30 * time.Second}, scBin, args...)
		if res.ExitCode != 0 {
			t.Fatalf("shellcheck configs/shell.yaml failed (%d):\n%s\n%s", res.ExitCode, remap(res.Stdout), remap(res.Stderr))
		}
	}
}

func isLowerHexSHA40(s string) bool {
	if len(s) != 40 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func TestLazyLockPins(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	const rel = "dot_config/nvim/lazy-lock.json"
	data, err := fsx.ReadRootFile(root, rel)
	if err != nil {
		t.Fatal(err)
	}
	var lock map[string]struct {
		Branch string `json:"branch"`
		Commit string `json:"commit"`
	}
	if err := json.Unmarshal(data, &lock); err != nil {
		t.Fatalf("%s: %v", rel, err)
	}
	if _, ok := lock["lazy.nvim"]; !ok {
		t.Fatalf("%s: missing lazy.nvim entry", rel)
	}
	var bad []string
	for name, entry := range lock {
		if !isLowerHexSHA40(entry.Commit) {
			bad = append(bad, name+" ("+entry.Commit+")")
		}
	}
	slices.Sort(bad)
	if len(bad) > 0 {
		t.Fatalf("%s: invalid commit pin(s): %s", rel, strings.Join(bad, ", "))
	}
}

func TestGlobalMiseLockOffline(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	miseBin := testkit.RequireNativeBinary(t, "mise")
	source := filepath.Join(root, "dot_config", "mise")

	cfgMap := readTOMLMap(t, filepath.Join(source, "config.toml"))
	declared, _ := cfgMap["tools"].(map[string]any)

	lockBytes, err := fsx.ReadRootFile(source, "mise.lock")
	if err != nil {
		t.Fatal(err)
	}
	var lockDoc struct {
		Tools map[string][]struct {
			Options struct {
				Python string `toml:"python"`
			} `toml:"options"`
			UV struct {
				Path string `toml:"path"`
			} `toml:"uv"`
			Aube struct {
				Path string `toml:"path"`
			} `toml:"aube"`
		} `toml:"tools"`
	}
	if err := toml.Unmarshal(lockBytes, &lockDoc); err != nil {
		t.Fatalf("parse dot_config/mise/mise.lock: %v", err)
	}

	// Verify no orphan tools in mise.lock and pypi tools pin python.
	pyVer, _ := declared["python"].(string)
	var findings []string
	for name := range lockDoc.Tools {
		if _, ok := declared[name]; !ok {
			findings = append(findings, name+": orphan tool in dot_config/mise/mise.lock")
		}
	}
	if pyVer != "" {
		for name, raw := range declared {
			if !strings.HasPrefix(name, "pypi:") {
				continue
			}
			tbl, ok := raw.(map[string]any)
			if !ok || tbl["python"] != pyVer {
				findings = append(findings, name+": missing python = "+pyVer)
				continue
			}
			entries := lockDoc.Tools[name]
			if len(entries) == 0 {
				findings = append(findings, name+": missing from dot_config/mise/mise.lock")
			}
			for _, e := range entries {
				if e.Options.Python != pyVer {
					findings = append(findings, name+": lock options missing python = "+pyVer)
				}
			}
		}
	}

	// Verify no orphan sidecar directories under dot_config/mise/exact_locks/.
	referenced := make(map[string]bool)
	for _, entries := range lockDoc.Tools {
		for _, e := range entries {
			for _, p := range []string{e.UV.Path, e.Aube.Path} {
				if rest, ok := strings.CutPrefix(filepath.ToSlash(p), "locks/"); ok && rest != "" {
					referenced[rest] = true
				}
			}
		}
	}
	locksDir := filepath.Join(source, "exact_locks")
	if info, statErr := os.Stat(locksDir); statErr == nil && info.IsDir() {
		err := filepath.WalkDir(locksDir, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil || !d.IsDir() || p == locksDir {
				return walkErr
			}
			entries, rerr := os.ReadDir(p)
			if rerr != nil {
				return rerr
			}
			hasFile := slices.ContainsFunc(entries, func(e os.DirEntry) bool { return !e.IsDir() })
			if !hasFile {
				return nil
			}
			rel, rerr := filepath.Rel(locksDir, p)
			if rerr != nil {
				return rerr
			}
			if !referenced[filepath.ToSlash(rel)] {
				findings = append(findings, "orphan sidecar dir: exact_locks/"+filepath.ToSlash(rel))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	slices.Sort(findings)
	if len(findings) > 0 {
		t.Fatalf("dot_config/mise lock validation failed:\n%s", strings.Join(findings, "\n"))
	}

	// Stage dot_config/mise with exact_locks -> locks and verify offline via `mise lock --global --check`.
	ws := testkit.RealTempDir(t)
	cfg := filepath.Join(ws, ".config", "mise")
	copyFile(t, filepath.Join(source, "config.toml"), filepath.Join(cfg, "config.toml"))
	copyFile(t, filepath.Join(source, "mise.lock"), filepath.Join(cfg, "mise.lock"))
	if info, statErr := os.Stat(locksDir); statErr == nil && info.IsDir() {
		err := filepath.WalkDir(locksDir, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil || d.IsDir() {
				return walkErr
			}
			rel, rerr := filepath.Rel(locksDir, p)
			if rerr != nil {
				return rerr
			}
			copyFile(t, p, filepath.Join(cfg, "locks", rel))
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	env := []string{
		"HOME=" + ws,
		"PATH=" + os.Getenv("PATH"),
		"MISE_CONFIG_DIR=" + cfg,
		"MISE_GLOBAL_CONFIG_FILE=" + filepath.Join(cfg, "config.toml"),
		"MISE_STATE_DIR=" + filepath.Join(ws, "state-mise"),
		"MISE_SYSTEM_CONFIG_DIR=" + filepath.Join(ws, "system-mise"),
		"MISE_SYSTEM_CONFIG_FILE=" + filepath.Join(ws, "system-mise", "config.toml"),
		"MISE_TRUSTED_CONFIG_PATHS=" + ws,
		"MISE_LOCKED=0",
	}
	res := testkit.Run(t, testkit.RunOpts{Dir: cfg, Env: env, Timeout: 120 * time.Second}, miseBin, "lock", "--global", "--check")
	if res.ExitCode != 0 {
		t.Fatalf("mise lock --global --check failed (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
	}
}
