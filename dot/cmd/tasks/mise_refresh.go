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

type miseToolSpec struct {
	Version string
	Python  string
	IsTable bool
}

type miseConfigDoc struct {
	Tools map[string]miseToolSpec
}

type miseLockRef struct {
	Path string `toml:"path"`
}

type miseLockToolEntry struct {
	Options struct {
		Python string `toml:"python"`
	} `toml:"options"`
	UV   miseLockRef `toml:"uv"`
	Aube miseLockRef `toml:"aube"`
}

type miseLockDoc struct {
	Tools map[string][]miseLockToolEntry `toml:"tools"`
}

func toMiseToolSpecs(raw map[string]any) map[string]miseToolSpec { //allow:dynamic-map go-toml/v2 lacks RawMessage for polymorphic string-or-table [tools]
	out := make(map[string]miseToolSpec, len(raw))
	for name, val := range raw {
		switch v := val.(type) {
		case string:
			out[name] = miseToolSpec{Version: strings.TrimSpace(v)}
		case map[string]any: //allow:dynamic-map go-toml/v2 lacks RawMessage for polymorphic string-or-table [tools]
			spec := miseToolSpec{IsTable: true}
			if s, ok := v["version"].(string); ok {
				spec.Version = strings.TrimSpace(s)
			}
			if s, ok := v["python"].(string); ok {
				spec.Python = strings.TrimSpace(s)
			}
			out[name] = spec
		}
	}
	return out
}

func readMiseConfig(dir, name string) (miseConfigDoc, error) {
	data, err := fsx.ReadRootFile(dir, name)
	if err != nil {
		return miseConfigDoc{}, err
	}
	var raw struct {
		Tools map[string]any `toml:"tools"` //allow:dynamic-map go-toml/v2 lacks RawMessage for polymorphic string-or-table [tools]
	}
	if err := toml.Unmarshal(data, &raw); err != nil {
		return miseConfigDoc{}, err
	}
	return miseConfigDoc{Tools: toMiseToolSpecs(raw.Tools)}, nil
}

func readMiseLock(dir, name string) (miseLockDoc, error) {
	data, err := fsx.ReadRootFile(dir, name)
	if err != nil {
		return miseLockDoc{}, err
	}
	var out miseLockDoc
	if err := toml.Unmarshal(data, &out); err != nil {
		return miseLockDoc{}, err
	}
	return out, nil
}

// validateMiseLock enforces pypi python pins, zero orphan tools, and zero orphan sidecar directories.
func validateMiseLock(configuration, configName string, checkOrphanGraphs bool) error {
	cfgDoc, err := readMiseConfig(configuration, configName)
	if err != nil {
		return err
	}
	lockDoc, err := readMiseLock(configuration, "mise.lock")
	if err != nil {
		return err
	}
	var findings []string
	findings = append(findings, checkPyPIPythonPins(cfgDoc.Tools, lockDoc.Tools)...)
	findings = append(findings, findOrphanTools(cfgDoc.Tools, lockDoc.Tools, configName)...)
	if checkOrphanGraphs {
		findings = append(findings, findOrphanLockGraphs(configuration, lockDoc.Tools)...)
	}
	if len(findings) > 0 {
		return errors.New("Incomplete mise lock: " + strings.Join(findings, "; "))
	}
	return nil
}

func checkPyPIPythonPins(declared map[string]miseToolSpec, locked map[string][]miseLockToolEntry) []string {
	py := declared["python"].Version
	if py == "" {
		return nil
	}
	var names []string
	for name := range declared {
		if strings.HasPrefix(name, "pypi:") {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	var findings []string
	for _, name := range names {
		spec := declared[name]
		if !spec.IsTable || spec.Python != py {
			findings = append(findings, fmt.Sprintf("%s: missing python = %q", name, py))
			continue
		}
		if f := checkLockedPyPIPython(name, py, locked[name]); f != "" {
			findings = append(findings, f)
		}
	}
	return findings
}

func checkLockedPyPIPython(name, py string, entries []miseLockToolEntry) string {
	if len(entries) == 0 {
		return name + ": missing from mise.lock"
	}
	for _, entry := range entries {
		if entry.Options.Python != py {
			return fmt.Sprintf("%s: lock options missing python = %q", name, py)
		}
	}
	return ""
}

func findOrphanTools(declared map[string]miseToolSpec, locked map[string][]miseLockToolEntry, configName string) []string {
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

func collectReferencedLocks(locked map[string][]miseLockToolEntry) map[string]struct{} {
	referenced := make(map[string]struct{})
	for _, entries := range locked {
		for _, entry := range entries {
			for _, p := range []string{entry.UV.Path, entry.Aube.Path} {
				if p == "" {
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

func findOrphanLockGraphs(configuration string, locked map[string][]miseLockToolEntry) []string {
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
	cfgDoc, err := readMiseConfig(filepath.Join(root, "dot_config", "mise"), "config.toml")
	if err != nil {
		return "", err
	}
	var unknown []string
	for _, t := range tools {
		if _, ok := cfgDoc.Tools[t]; !ok {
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
