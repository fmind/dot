package workstation_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/repoops"
	"github.com/fmind/dot/dot/internal/testkit"
)

func stageGlobalMise(tb testing.TB, root string) (ws, cfg string) {
	tb.Helper()
	ws = testkit.RealTempDir(tb)
	var err error
	cfg, err = repoops.StageGlobalMise(root, ws)
	if err != nil {
		tb.Fatal(err)
	}
	return ws, cfg
}

func initTempChezmoi(tb testing.TB, root string) (dest, cfg, state string, env []string) {
	tb.Helper()
	chezmoiBin := testkit.RequireNativeBinary(tb, "chezmoi")
	tmp := testkit.RealTempDir(tb)
	dest = filepath.Join(tmp, "dest")
	cache := filepath.Join(tmp, "cache")
	for _, dir := range []string{dest, cache} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			tb.Fatal(err)
		}
	}
	cfg = filepath.Join(tmp, "chezmoi.toml")
	state = filepath.Join(tmp, "state.boltdb")
	env = testkit.BaseEnv(tb, dest, "XDG_CACHE_HOME="+cache)
	res := testkit.Run(tb, testkit.RunOpts{Dir: root, Env: env, Timeout: 60 * time.Second},
		chezmoiBin, "init", "--source", ".", "--config-path", cfg, "--persistent-state", state, "--promptDefaults")
	if res.ExitCode != 0 {
		tb.Fatalf("chezmoi init failed (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
	}
	return dest, cfg, state, env
}

func TestChezmoiRender(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	chezmoiBin := testkit.RequireNativeBinary(t, "chezmoi")
	dest, cfg, state, env := initTempChezmoi(t, root)
	res := testkit.Run(t, testkit.RunOpts{Dir: root, Env: env, Timeout: 60 * time.Second},
		chezmoiBin, "apply", "--dry-run", "--force", "--exclude=externals", "--source", ".", "--destination", dest, "--config", cfg, "--persistent-state", state)
	if res.ExitCode != 0 {
		t.Fatalf("chezmoi apply --dry-run failed (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
	}
	extRendered := testkit.RunChezmoi(t, root, cfg, "", env, "execute-template", "--file", filepath.Join(root, ".chezmoiexternal.toml.tmpl"))
	var extDoc map[string]any
	if err := toml.Unmarshal([]byte(extRendered), &extDoc); err != nil || len(extDoc) == 0 {
		t.Fatalf(".chezmoiexternal.toml.tmpl rendered invalid TOML: %v\n%s", err, extRendered)
	}
}

func TestGlobalMiseLockOffline(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	miseBin := testkit.RequireNativeBinary(t, "mise")
	source := filepath.Join(root, "dot_config", "mise")

	cfgMap := testkit.ReadTOMLMap(t, filepath.Join(source, "config.toml"))
	declared, _ := cfgMap["tools"].(map[string]any)

	lockBytes, err := fsx.ReadRootFile(source, "mise.lock")
	if err != nil {
		t.Fatal(err)
	}
	var lockDoc struct {
		Tools map[string][]struct {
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

	var findings []string
	for name := range lockDoc.Tools {
		if _, ok := declared[name]; !ok {
			findings = append(findings, name+": orphan tool in dot_config/mise/mise.lock")
		}
	}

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

	ws, cfg := stageGlobalMise(t, root)
	envMap := repoops.IsolatedGlobalMiseEnv(ws, cfg, "", "0")
	envMap["HOME"] = ws
	envMap["PATH"] = os.Getenv("PATH")
	res := testkit.Run(t, testkit.RunOpts{Dir: cfg, Env: testkit.MapToEnv(envMap), Timeout: 120 * time.Second}, miseBin, "lock", "--global", "--check")
	if res.ExitCode != 0 {
		t.Fatalf("mise lock --global --check failed (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
	}
}
