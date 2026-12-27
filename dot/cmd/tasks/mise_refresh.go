package main

import (
	"context"
	"encoding/json/v2"
	"errors"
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

func scrubbedMiseEnv() map[string]string {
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
	return env
}

func miseEnv(cfg, ws string) map[string]string {
	env := scrubbedMiseEnv()
	env["MISE_CONFIG_DIR"] = cfg
	env["MISE_GLOBAL_CONFIG_FILE"] = filepath.Join(cfg, "config.toml")
	env["MISE_STATE_DIR"] = filepath.Join(ws, "state-mise")
	env["MISE_SYSTEM_CONFIG_DIR"] = filepath.Join(ws, "system-mise")
	env["MISE_SYSTEM_CONFIG_FILE"] = filepath.Join(ws, "system-mise", "config.toml")
	env["MISE_TRUSTED_CONFIG_PATHS"] = ws
	env["MISE_LOCKED"] = "0"
	return env
}

func copyRootFile(srcRoot *os.Root, rel, dst string) error {
	data, err := srcRoot.ReadFile(rel)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil { //nolint:gosec // G301: temp staging dir
		return err
	}
	return os.WriteFile(dst, data, 0o644) //nolint:gosec // G306, G703: non-secret temp staging copy
}

func stageMiseSource(source, cfg string) error {
	if err := os.MkdirAll(cfg, 0o755); err != nil { //nolint:gosec // G301: temp staging dir
		return err
	}
	srcRoot, err := os.OpenRoot(source)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	defer func() { _ = srcRoot.Close() }()
	for _, name := range []string{"config.toml", "mise.lock"} {
		if isFile(filepath.Join(source, name)) {
			if err := copyRootFile(srcRoot, name, filepath.Join(cfg, name)); err != nil {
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
				return os.MkdirAll(dst, 0o755) //nolint:gosec // G301: temp staging dir
			}
			return copyRootFile(srcRoot, filepath.Join(locksDirName, rel), dst)
		})
	}
	return nil
}

func resolveSidecarRel(cfgResolved, rawPath string) (string, error) {
	if rawPath == "" {
		return "", errors.New("sidecar entry missing path")
	}
	p := rawPath
	if !filepath.IsAbs(p) {
		p = filepath.Join(cfgResolved, p)
	}
	resolved, err := filepath.EvalSymlinks(p)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) || isSymlink(p) {
			return "", fmt.Errorf("cannot resolve sidecar path %s: %w", rawPath, err)
		}
		resolved = fsx.EvalRealAncestor(p)
	}
	rel, err := filepath.Rel(cfgResolved, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", errors.New("sidecar path escapes mise config directory: " + rawPath)
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) < 2 || parts[0] != "locks" {
		return "", errors.New("sidecar path must stay under locks/: " + rel)
	}
	return filepath.ToSlash(rel), nil
}

// parseMiseSidecars extracts relative sidecar directories under locks/ from `mise lock --sidecars --json`.
func parseMiseSidecars(rawJSON, cfg string) ([]string, error) {
	var payload []struct {
		Sidecars []struct {
			Path string `json:"path"`
		} `json:"sidecars"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &payload); err != nil {
		return nil, fmt.Errorf("unexpected `mise lock --sidecars --json` output: %w", err)
	}
	cfgResolved, err := filepath.EvalSymlinks(cfg)
	if err != nil {
		cfgResolved, _ = filepath.Abs(cfg)
	}
	seen := make(map[string]struct{})
	var out []string
	for _, item := range payload {
		for _, entry := range item.Sidecars {
			slashed, rerr := resolveSidecarRel(cfgResolved, entry.Path)
			if rerr != nil {
				return nil, rerr
			}
			if _, ok := seen[slashed]; !ok {
				seen[slashed] = struct{}{}
				out = append(out, slashed)
			}
		}
	}
	slices.Sort(out)
	return out, nil
}

func readIncomingSidecars(cfgRoot *os.Root, sidecars []string) (map[string][]byte, []string, error) {
	incoming := make(map[string][]byte)
	var keys []string
	for _, rel := range sidecars {
		info, err := cfgRoot.Lstat(filepath.FromSlash(rel))
		if err != nil || info.Mode()&fs.ModeSymlink != 0 || !info.IsDir() {
			return nil, nil, errors.New("missing sidecar directory: " + rel)
		}
		subRel, _ := strings.CutPrefix(rel, "locks/")
		err = fs.WalkDir(cfgRoot.FS(), rel, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.Type()&fs.ModeSymlink != 0 || d.IsDir() {
				return nil
			}
			data, rerr := cfgRoot.ReadFile(filepath.FromSlash(p))
			if rerr != nil {
				return rerr
			}
			inner, _ := strings.CutPrefix(p, rel)
			inner = strings.TrimPrefix(inner, "/")
			k := subRel + "/" + inner
			incoming[k] = data
			keys = append(keys, k)
			return nil
		})
		if err != nil {
			return nil, nil, err
		}
	}
	slices.Sort(keys)
	return incoming, keys, nil
}

func pruneOneLockPath(destLocks, p string, incoming map[string][]byte) error {
	rel, _ := filepath.Rel(destLocks, p)
	rel = filepath.ToSlash(rel)
	if isSymlink(p) || isFile(p) {
		if _, keep := incoming[rel]; keep {
			return nil
		}
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if !isDir(p) {
		return nil
	}
	entries, err := os.ReadDir(p)
	if err == nil && len(entries) == 0 {
		if rmErr := os.Remove(p); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
			return rmErr
		}
	}
	return nil
}

func pruneSidecarLocks(destLocks string, incoming map[string][]byte) error {
	if !isDir(destLocks) || isSymlink(destLocks) {
		return nil
	}
	var paths []string
	_ = filepath.WalkDir(destLocks, func(p string, _ fs.DirEntry, err error) error {
		if err == nil && p != destLocks {
			paths = append(paths, p)
		}
		return nil
	})
	slices.SortFunc(paths, func(a, b string) int { return strings.Compare(b, a) })
	var rmErrs []error
	for _, p := range paths {
		if err := pruneOneLockPath(destLocks, p, incoming); err != nil {
			rmErrs = append(rmErrs, err)
		}
	}
	return errors.Join(rmErrs...)
}

func syncBundleBack(cfg, source string, sidecars []string) error {
	cfgRoot, err := os.OpenRoot(cfg)
	if err != nil {
		return err
	}
	defer func() { _ = cfgRoot.Close() }()
	srcRoot, err := os.OpenRoot(source)
	if err != nil {
		return err
	}
	defer func() { _ = srcRoot.Close() }()
	incoming, keys, err := readIncomingSidecars(cfgRoot, sidecars)
	if err != nil {
		return err
	}
	for _, k := range keys {
		rel := filepath.Join(locksDirName, filepath.FromSlash(k))
		if dir := filepath.Dir(rel); dir != "." {
			if err := srcRoot.MkdirAll(dir, 0o755); err != nil {
				return err
			}
		}
		if err := fsx.WriteAtomicFile(filepath.Join(source, rel), incoming[k], 0o644); err != nil {
			return err
		}
	}
	lockData, err := cfgRoot.ReadFile("mise.lock")
	if err != nil {
		return err
	}
	if err := fsx.WriteAtomicFile(filepath.Join(source, "mise.lock"), lockData, 0o644); err != nil {
		return err
	}
	return pruneSidecarLocks(filepath.Join(source, locksDirName), incoming)
}

func readTOMLMap(dir, name string) (map[string]any, error) { //allow:dynamic-map decodes arbitrary mise.toml and mise.lock TOML tables
	data, err := fsx.ReadRootFile(dir, name)
	if err != nil {
		return nil, err
	}
	var out map[string]any //allow:dynamic-map decodes arbitrary mise.toml and mise.lock TOML tables
	if err := toml.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// validateMiseLock enforces pypi python pins, zero orphan tools, and zero orphan sidecar directories.
func validateMiseLock(configuration, configName string, checkOrphanGraphs bool) error {
	cfgMap, err := readTOMLMap(configuration, configName)
	if err != nil {
		return err
	}
	lockMap, err := readTOMLMap(configuration, "mise.lock")
	if err != nil {
		return err
	}
	declared, _ := cfgMap["tools"].(map[string]any) //allow:dynamic-map decodes arbitrary mise.toml and mise.lock TOML tables
	locked, _ := lockMap["tools"].(map[string]any)  //allow:dynamic-map decodes arbitrary mise.toml and mise.lock TOML tables
	var findings []string
	findings = append(findings, checkPyPIPythonPins(declared, locked)...)
	findings = append(findings, findOrphanTools(declared, locked, configName)...)
	if checkOrphanGraphs {
		findings = append(findings, findOrphanLockGraphs(configuration, locked)...)
	}
	if len(findings) > 0 {
		return errors.New("Incomplete mise lock: " + strings.Join(findings, "; "))
	}
	return nil
}

func checkPyPIPythonPins(declared, locked map[string]any) []string { //allow:dynamic-map decodes arbitrary mise.toml and mise.lock TOML tables
	py, ok := declared["python"].(string)
	if !ok {
		return nil
	}
	var findings []string
	for name, settings := range declared {
		if !strings.HasPrefix(name, "pypi:") {
			continue
		}
		sm, ok := settings.(map[string]any) //allow:dynamic-map decodes arbitrary mise.toml and mise.lock TOML tables
		if !ok || sm["python"] != py {
			findings = append(findings, fmt.Sprintf("%s: missing python = %q", name, py))
			continue
		}
		if f := checkLockedPyPIPython(name, py, locked[name]); f != "" {
			findings = append(findings, f)
		}
	}
	return findings
}

func checkLockedPyPIPython(name, py string, raw any) string {
	entries, ok := raw.([]any)
	if !ok {
		return ""
	}
	for _, entry := range entries {
		em, ok := entry.(map[string]any) //allow:dynamic-map decodes arbitrary mise.toml and mise.lock TOML tables
		if !ok {
			continue
		}
		opts, ok := em["options"].(map[string]any) //allow:dynamic-map decodes arbitrary mise.toml and mise.lock TOML tables
		if !ok || opts["python"] != py {
			return fmt.Sprintf("%s: lock options missing python = %q", name, py)
		}
	}
	return ""
}

func findOrphanTools(declared, locked map[string]any, configName string) []string { //allow:dynamic-map decodes arbitrary mise.toml and mise.lock TOML tables
	var orphans []string
	for name := range locked {
		if _, ok := declared[name]; !ok {
			orphans = append(orphans, name)
		}
	}
	slices.Sort(orphans)
	findings := make([]string, 0, len(orphans))
	for _, name := range orphans {
		findings = append(findings, name+": orphan tool in mise.lock (not declared in "+configName+")")
	}
	return findings
}

func collectReferencedLocks(locked map[string]any) map[string]struct{} { //allow:dynamic-map decodes arbitrary mise.toml and mise.lock TOML tables
	referenced := make(map[string]struct{})
	for _, entries := range locked {
		arr, ok := entries.([]any)
		if !ok {
			continue
		}
		for _, entry := range arr {
			em, ok := entry.(map[string]any) //allow:dynamic-map decodes arbitrary mise.toml and mise.lock TOML tables
			if !ok {
				continue
			}
			for _, key := range []string{"uv", "aube"} {
				ref, ok := em[key].(map[string]any) //allow:dynamic-map decodes arbitrary mise.toml and mise.lock TOML tables
				if !ok {
					continue
				}
				p, ok := ref["path"].(string)
				if !ok {
					continue
				}
				parts := strings.Split(filepath.ToSlash(p), "/")
				if len(parts) > 1 && parts[0] == "locks" {
					referenced[strings.Join(parts[1:], "/")] = struct{}{}
				}
			}
		}
	}
	return referenced
}

func dirHasFile(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() {
			return true
		}
	}
	return false
}

func findOrphanLockGraphs(configuration string, locked map[string]any) []string { //allow:dynamic-map decodes arbitrary mise.toml and mise.lock TOML tables
	locksDir := filepath.Join(configuration, locksDirName)
	if !isDir(locksDir) {
		return nil
	}
	referenced := collectReferencedLocks(locked)
	var dirOrphans []string
	_ = filepath.WalkDir(locksDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() || p == locksDir || d.Type()&os.ModeSymlink != 0 {
			return nil //nolint:nilerr // skip unreadable orphan sidecar entries
		}
		if !dirHasFile(p) {
			return nil
		}
		rel, _ := filepath.Rel(locksDir, p)
		slashed := filepath.ToSlash(rel)
		if _, keep := referenced[slashed]; !keep {
			dirOrphans = append(dirOrphans, locksDirName+"/"+slashed)
		}
		return nil
	})
	slices.Sort(dirOrphans)
	if len(dirOrphans) == 0 {
		return nil
	}
	return []string{"Orphan mise lock graph directories: " + strings.Join(dirOrphans, ", ")}
}

// undeclaredMiseTools describes requested tools missing from dot_config/mise/config.toml.
func undeclaredMiseTools(root string, tools []string) (string, error) {
	if len(tools) == 0 {
		return "", nil
	}
	cfgMap, err := readTOMLMap(filepath.Join(root, "dot_config", "mise"), "config.toml")
	if err != nil {
		return "", err
	}
	declared, _ := cfgMap["tools"].(map[string]any) //allow:dynamic-map decodes arbitrary mise.toml and mise.lock TOML tables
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

// checkMiseGlobal stages dot_config/mise with exact_locks/ mapped to locks/ and runs `mise lock --global --check`.
func checkMiseGlobal(ctx context.Context, root string, r runner.Runner) error {
	source := filepath.Join(root, "dot_config", "mise")
	if err := validateMiseLock(source, "config.toml", true); err != nil {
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
	_, err = runCheckedTask(ctx, r, []string{"mise", "lock", "--global", "--check"}, runner.RunOptions{
		Dir:      cfg,
		Env:      miseEnv(cfg, ws),
		ExactEnv: true,
		Timeout:  120 * time.Second,
	}, "mise lock --global --check")
	return err
}

// refreshMiseLock resolves dot_config/mise in isolation and publishes its bundle atomically.
func refreshMiseLock(ctx context.Context, root string, r runner.Runner, bump bool, tools []string) error {
	if bump && len(tools) > 0 {
		return errs.NewUsage("Choose either bump (every tool) or tools (only the named ones)")
	}
	if problem, err := undeclaredMiseTools(root, tools); err != nil {
		return err
	} else if problem != "" {
		return errs.NewUsage(problem)
	}
	source := filepath.Join(root, "dot_config", "mise")
	tmpBase := ""
	if info, err := os.Stat("/var/tmp"); err == nil && info.IsDir() {
		tmpBase = "/var/tmp"
	}
	tmp, err := os.MkdirTemp(tmpBase, "dot-mise-refresh-*")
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
	if _, err := runCheckedTask(ctx, r, cmd, runner.RunOptions{Dir: cfg, Env: env, ExactEnv: true, Timeout: 1800 * time.Second}, "mise lock --global"); err != nil {
		return err
	}
	if _, err := runCheckedTask(ctx, r, []string{"mise", "lock", "--global", "--check"}, runner.RunOptions{Dir: cfg, Env: env, ExactEnv: true, Timeout: 120 * time.Second}, "mise lock --global --check"); err != nil {
		return err
	}
	sideRes, err := runCheckedTask(ctx, r, []string{"mise", "lock", "--global", "--sidecars", "--json"}, runner.RunOptions{Dir: cfg, Env: env, ExactEnv: true, Timeout: 120 * time.Second}, "mise lock --global --sidecars")
	if err != nil {
		return err
	}
	sidecars, err := parseMiseSidecars(sideRes.Stdout, cfg)
	if err != nil {
		return err
	}
	if err := validateMiseLock(cfg, "config.toml", false); err != nil {
		return err
	}
	return syncBundleBack(cfg, source, sidecars)
}
