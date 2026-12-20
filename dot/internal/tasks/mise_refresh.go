package tasks

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/runner"
)

const locksDirName = "exact_locks"

var allowedAmbientMiseVars = map[string]struct{}{
	"MISE_CACHE_DIR": {}, "MISE_DATA_DIR": {}, "MISE_DEBUG": {}, "MISE_GITHUB_TOKEN": {},
	"MISE_JOBS": {}, "MISE_LOG_LEVEL": {}, "MISE_VERBOSE": {},
}

func miseEnv(cfg, ws string) map[string]string {
	env := make(map[string]string)
	for _, kv := range os.Environ() {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if strings.HasPrefix(k, "MISE_") {
			if _, keep := allowedAmbientMiseVars[k]; !keep {
				continue
			}
		}
		env[k] = v
	}
	env["MISE_CONFIG_DIR"] = cfg
	env["MISE_GLOBAL_CONFIG_FILE"] = filepath.Join(cfg, "config.toml")
	env["MISE_STATE_DIR"] = filepath.Join(ws, "state-mise")
	env["MISE_SYSTEM_CONFIG_DIR"] = filepath.Join(ws, "system-mise")
	env["MISE_SYSTEM_CONFIG_FILE"] = filepath.Join(ws, "system-mise", "config.toml")
	env["MISE_TRUSTED_CONFIG_PATHS"] = ws
	env["MISE_LOCKED"] = "0"
	return env
}

func copyFile(src, dst string) error {
	// #nosec G304 -- copying staged mise config and lock files.
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil { // #nosec G301 -- temp staging dir
		return err
	}
	return os.WriteFile(dst, data, 0o644) // #nosec G306,G703 -- non-secret temp staging copy
}

func stageMiseSource(source, cfg string) error {
	if err := os.MkdirAll(cfg, 0o755); err != nil { // #nosec G301 -- temp staging dir
		return err
	}
	for _, name := range []string{"config.toml", "mise.lock"} {
		src := filepath.Join(source, name)
		if isFile(src) {
			if err := copyFile(src, filepath.Join(cfg, name)); err != nil {
				return err
			}
		}
	}
	locksSrc := filepath.Join(source, locksDirName)
	if isDir(locksSrc) && !isSymlink(locksSrc) {
		return filepath.WalkDir(locksSrc, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.Type()&os.ModeSymlink != 0 {
				return err
			}
			rel, rerr := filepath.Rel(locksSrc, p)
			if rerr != nil {
				return rerr
			}
			dst := filepath.Join(cfg, "locks", rel)
			if d.IsDir() {
				return os.MkdirAll(dst, 0o755) // #nosec G301 -- temp staging dir
			}
			return copyFile(p, dst)
		})
	}
	return nil
}

// ParseMiseSidecars extracts relative sidecar directories under locks/ from `mise lock --sidecars --json`.
func ParseMiseSidecars(rawJSON, cfg string) ([]string, error) {
	var payload []struct {
		Sidecars []struct {
			Path string `json:"path"`
		} `json:"sidecars"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &payload); err != nil {
		return nil, errs.Wrap(errs.CodeRuntime, fmt.Sprintf("unexpected `mise lock --sidecars --json` output: %v", err), err)
	}
	cfgResolved, err := filepath.EvalSymlinks(cfg)
	if err != nil {
		cfgResolved, _ = filepath.Abs(cfg)
	}
	seen := make(map[string]struct{})
	var out []string
	for _, item := range payload {
		for _, entry := range item.Sidecars {
			if entry.Path == "" {
				return nil, errs.New(errs.CodeRuntime, "sidecar entry missing path")
			}
			p := entry.Path
			if !filepath.IsAbs(p) {
				p = filepath.Join(cfgResolved, p)
			}
			resolved, err := filepath.EvalSymlinks(p)
			if err != nil {
				resolved = filepath.Clean(p)
			}
			rel, err := filepath.Rel(cfgResolved, resolved)
			if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
				return nil, errs.New(errs.CodeRuntime, "sidecar path escapes mise config directory: "+entry.Path)
			}
			parts := strings.Split(filepath.ToSlash(rel), "/")
			if len(parts) < 2 || parts[0] != "locks" {
				return nil, errs.New(errs.CodeRuntime, "sidecar path must stay under locks/: "+rel)
			}
			slashed := filepath.ToSlash(rel)
			if _, ok := seen[slashed]; !ok {
				seen[slashed] = struct{}{}
				out = append(out, slashed)
			}
		}
	}
	slices.Sort(out)
	return out, nil
}

func syncBundleBack(cfg, source string, sidecars []string) error {
	destLocks := filepath.Join(source, locksDirName)
	incoming := make(map[string][]byte)
	var keys []string
	for _, rel := range sidecars {
		srcDir := filepath.Join(cfg, filepath.FromSlash(rel))
		if !isDir(srcDir) || isSymlink(srcDir) {
			return errs.New(errs.CodeRuntime, "missing sidecar directory: "+rel)
		}
		parts := strings.Split(rel, "/")
		subRel := strings.Join(parts[1:], "/")
		entries, err := os.ReadDir(srcDir)
		if err != nil {
			return err
		}
		for _, e := range entries {
			full := filepath.Join(srcDir, e.Name())
			if isSymlink(full) || !isFile(full) {
				continue
			}
			// #nosec G304 -- copying verified sidecar lock files.
			data, err := os.ReadFile(full)
			if err != nil {
				return err
			}
			k := subRel + "/" + e.Name()
			incoming[k] = data
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	for _, k := range keys {
		target := filepath.Join(destLocks, filepath.FromSlash(k))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil { // #nosec G301 -- repo lock dir
			return err
		}
		if err := fsx.WriteAtomicFile(target, incoming[k], 0o644); err != nil {
			return err
		}
	}
	// #nosec G304 -- staged mise.lock file.
	lockData, err := os.ReadFile(filepath.Join(cfg, "mise.lock"))
	if err != nil {
		return err
	}
	if err := fsx.WriteAtomicFile(filepath.Join(source, "mise.lock"), lockData, 0o644); err != nil {
		return err
	}
	if isDir(destLocks) && !isSymlink(destLocks) {
		var paths []string
		_ = filepath.WalkDir(destLocks, func(p string, _ fs.DirEntry, err error) error {
			if err == nil && p != destLocks {
				paths = append(paths, p)
			}
			return nil
		})
		slices.SortFunc(paths, func(a, b string) int { return strings.Compare(b, a) })
		for _, p := range paths {
			rel, _ := filepath.Rel(destLocks, p)
			rel = filepath.ToSlash(rel)
			if isSymlink(p) || isFile(p) {
				if _, keep := incoming[rel]; !keep {
					_ = os.Remove(p)
				}
			} else if isDir(p) {
				if entries, err := os.ReadDir(p); err == nil && len(entries) == 0 {
					_ = os.Remove(p)
				}
			}
		}
	}
	return nil
}

func readTOMLMap(p string) (map[string]any, error) {
	// #nosec G304 -- reading repository mise config/lock TOML files.
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := toml.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ValidateMiseLock enforces pypi python pins, zero orphan tools, and zero orphan sidecar directories.
func ValidateMiseLock(configuration, configName string, checkOrphanGraphs bool) error {
	cfgMap, err := readTOMLMap(filepath.Join(configuration, configName))
	if err != nil {
		return err
	}
	lockMap, err := readTOMLMap(filepath.Join(configuration, "mise.lock"))
	if err != nil {
		return err
	}
	declared, _ := cfgMap["tools"].(map[string]any)
	locked, _ := lockMap["tools"].(map[string]any)
	var findings []string
	if py, ok := declared["python"].(string); ok {
		for name, settings := range declared {
			if !strings.HasPrefix(name, "pypi:") {
				continue
			}
			sm, ok := settings.(map[string]any)
			if !ok || sm["python"] != py {
				findings = append(findings, fmt.Sprintf("%s: missing python = %q", name, py))
				continue
			}
			if entries, ok := locked[name].([]any); ok {
				for _, entry := range entries {
					em, ok := entry.(map[string]any)
					if !ok {
						continue
					}
					opts, ok := em["options"].(map[string]any)
					if !ok || opts["python"] != py {
						findings = append(findings, fmt.Sprintf("%s: lock options missing python = %q", name, py))
						break
					}
				}
			}
		}
	}
	var orphans []string
	for name := range locked {
		if _, ok := declared[name]; !ok {
			orphans = append(orphans, name)
		}
	}
	slices.Sort(orphans)
	for _, name := range orphans {
		findings = append(findings, name+": orphan tool in mise.lock (not declared in "+configName+")")
	}
	if checkOrphanGraphs {
		locksDir := filepath.Join(configuration, locksDirName)
		if isDir(locksDir) {
			referenced := make(map[string]struct{})
			for _, entries := range locked {
				arr, ok := entries.([]any)
				if !ok {
					continue
				}
				for _, entry := range arr {
					em, ok := entry.(map[string]any)
					if !ok {
						continue
					}
					for _, key := range []string{"uv", "aube"} {
						if ref, ok := em[key].(map[string]any); ok {
							if p, ok := ref["path"].(string); ok {
								parts := strings.Split(filepath.ToSlash(p), "/")
								if len(parts) > 1 && parts[0] == "locks" {
									referenced[strings.Join(parts[1:], "/")] = struct{}{}
								}
							}
						}
					}
				}
			}
			var dirOrphans []string
			_ = filepath.WalkDir(locksDir, func(p string, d fs.DirEntry, err error) error {
				if err != nil || !d.IsDir() || p == locksDir || d.Type()&os.ModeSymlink != 0 {
					return nil //nolint:nilerr // skip unreadable orphan sidecar entries
				}
				entries, rerr := os.ReadDir(p)
				if rerr != nil {
					return nil //nolint:nilerr // skip unreadable sidecar directory
				}
				hasFile := false
				for _, e := range entries {
					if !e.IsDir() {
						hasFile = true
						break
					}
				}
				if hasFile {
					rel, _ := filepath.Rel(locksDir, p)
					slashed := filepath.ToSlash(rel)
					if _, keep := referenced[slashed]; !keep {
						dirOrphans = append(dirOrphans, locksDirName+"/"+slashed)
					}
				}
				return nil
			})
			slices.Sort(dirOrphans)
			if len(dirOrphans) > 0 {
				findings = append(findings, "Orphan mise lock graph directories: "+strings.Join(dirOrphans, ", "))
			}
		}
	}
	if len(findings) > 0 {
		return errs.New(errs.CodeRuntime, "Incomplete mise lock: "+strings.Join(findings, "; "))
	}
	return nil
}

// UndeclaredMiseTools describes requested tools missing from dot_config/mise/config.toml.
func UndeclaredMiseTools(root string, tools []string) (string, error) {
	if len(tools) == 0 {
		return "", nil
	}
	cfgMap, err := readTOMLMap(filepath.Join(root, "dot_config", "mise", "config.toml"))
	if err != nil {
		return "", err
	}
	declared, _ := cfgMap["tools"].(map[string]any)
	var unknown []string
	for _, t := range tools {
		if _, ok := declared[t]; !ok {
			unknown = append(unknown, t)
		}
	}
	if len(unknown) == 0 {
		return "", nil
	}
	return "undeclared tools " + strings.Join(unknown, ", ") + ": pass [tools] keys from dot_config/mise/config.toml without @VERSION", nil
}

// CheckMiseGlobal stages dot_config/mise with exact_locks/ mapped to locks/ and runs `mise lock --global --check`.
func CheckMiseGlobal(ctx context.Context, root string, r runner.Runner) error {
	source := filepath.Join(root, "dot_config", "mise")
	if err := ValidateMiseLock(source, "config.toml", true); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "dot-mise-check-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	ws, _ := filepath.EvalSymlinks(tmp)
	if ws == "" {
		ws = tmp
	}
	cfg := filepath.Join(ws, ".config", "mise")
	if err := stageMiseSource(source, cfg); err != nil {
		return err
	}
	_, err = r.Run(ctx, []string{"mise", "lock", "--global", "--check"}, runner.RunOptions{
		Dir:      cfg,
		Env:      miseEnv(cfg, ws),
		ExactEnv: true,
		Timeout:  120 * time.Second,
		Check:    true,
	})
	return err
}

// RefreshMiseLock resolves dot_config/mise in isolation and publishes its bundle atomically.
func RefreshMiseLock(ctx context.Context, root string, r runner.Runner, bump bool, tools []string) error {
	if bump && len(tools) > 0 {
		return errs.NewUsage("Choose either bump (every tool) or tools (only the named ones)")
	}
	if problem, err := UndeclaredMiseTools(root, tools); err != nil {
		return err
	} else if problem != "" {
		return errs.NewUsage(problem)
	}
	source := filepath.Join(root, "dot_config", "mise")
	tmp, err := os.MkdirTemp("/var/tmp", "dot-mise-refresh-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	ws, _ := filepath.EvalSymlinks(tmp)
	if ws == "" {
		ws = tmp
	}
	cfg := filepath.Join(ws, ".config", "mise")
	if err := stageMiseSource(source, cfg); err != nil {
		return err
	}
	env := miseEnv(cfg, ws)
	cmd := []string{"mise", "lock", "--global", "--yes"}
	if bump || len(tools) > 0 {
		cmd = append(cmd, "--bump")
	}
	cmd = append(cmd, tools...)
	if _, err := r.Run(ctx, cmd, runner.RunOptions{Dir: cfg, Env: env, ExactEnv: true, Timeout: 1800 * time.Second, Check: true}); err != nil {
		return err
	}
	if _, err := r.Run(ctx, []string{"mise", "lock", "--global", "--check"}, runner.RunOptions{Dir: cfg, Env: env, ExactEnv: true, Timeout: 120 * time.Second, Check: true}); err != nil {
		return err
	}
	sideRes, err := r.Run(ctx, []string{"mise", "lock", "--global", "--sidecars", "--json"}, runner.RunOptions{Dir: cfg, Env: env, ExactEnv: true, Timeout: 120 * time.Second, Check: true})
	if err != nil {
		return err
	}
	sidecars, err := ParseMiseSidecars(sideRes.Stdout, cfg)
	if err != nil {
		return err
	}
	if err := ValidateMiseLock(cfg, "config.toml", false); err != nil {
		return err
	}
	return syncBundleBack(cfg, source, sidecars)
}
