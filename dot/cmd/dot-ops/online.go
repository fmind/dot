package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/fsx"
)

const (
	themeRepoURL      = "https://github.com/fmind/theme"
	maxThemeArchiveSz = 64 << 20
)

var (
	themeRevRe     = regexp.MustCompile(`\{\{ \$rev := "([0-9a-f]{40})" \}\}`)
	themeTagRefRe  = regexp.MustCompile(`^refs/tags/(v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*))(\^\{\})?$`)
	themeChecksumR = regexp.MustCompile(`^    checksum\.sha256 = "[0-9a-f]{64}"$`)
)

type semver struct {
	major, minor, patch int
}

func (a semver) compare(b semver) int {
	if c := cmp.Compare(a.major, b.major); c != 0 {
		return c
	}
	if c := cmp.Compare(a.minor, b.minor); c != 0 {
		return c
	}
	return cmp.Compare(a.patch, b.patch)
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

func latestThemeTag(lsRemote string) (tag, sha string, err error) {
	type entry struct {
		ver    semver
		sha    string
		peeled bool
	}
	tags := make(map[string]entry)
	for line := range strings.SplitSeq(lsRemote, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || !isLowerHexSHA40(fields[0]) {
			continue
		}
		m := themeTagRefRe.FindStringSubmatch(fields[1])
		if len(m) < 5 {
			continue
		}
		name := m[1]
		peeled := m[5] == "^{}"
		if cur, ok := tags[name]; ok && !peeled && cur.peeled {
			continue
		}
		maj, err1 := strconv.Atoi(m[2])
		minV, err2 := strconv.Atoi(m[3])
		pat, err3 := strconv.Atoi(m[4])
		if err1 != nil || err2 != nil || err3 != nil {
			continue
		}
		tags[name] = entry{ver: semver{maj, minV, pat}, sha: fields[0], peeled: peeled}
	}
	var bestTag string
	var best entry
	for name, e := range tags {
		if bestTag == "" || e.ver.compare(best.ver) > 0 {
			bestTag = name
			best = e
		}
	}
	if bestTag == "" {
		return "", "", errors.New("no vX.Y.Z release tag found in fmind/theme")
	}
	return bestTag, best.sha, nil
}

func rewriteThemePin(tmpl, sha, digest string) (string, error) {
	lines := strings.Split(tmpl, "\n")
	revCount := 0
	sumCount := 0
	prev := ""
	for i, line := range lines {
		if themeRevRe.MatchString(line) {
			lines[i] = `{{ $rev := "` + sha + `" }}`
			revCount++
		} else if themeChecksumR.MatchString(line) && strings.Contains(prev, `fmind/theme/archive/{{ $rev }}.tar.gz"`) {
			lines[i] = `    checksum.sha256 = "` + digest + `"`
			sumCount++
		}
		prev = line
	}
	if revCount != 1 || sumCount != 1 {
		return "", fmt.Errorf("expected 1 $rev and 1 theme checksum in .chezmoiexternal.toml.tmpl, got rev=%d checksum=%d", revCount, sumCount)
	}
	return strings.Join(lines, "\n"), nil
}

type sidecarReport struct {
	Root     string `json:"root"`
	Sidecars []struct {
		Path   string `json:"path"`
		Exists bool   `json:"exists"`
	} `json:"sidecars"`
}

func parseSidecarPaths(rawJSON []byte, stageDir string) ([]string, error) {
	var reports []sidecarReport
	if err := json.Unmarshal(rawJSON, &reports); err != nil {
		return nil, fmt.Errorf("parse mise lock --sidecars --json: %w", err)
	}
	locksRoot := filepath.Clean(filepath.Join(stageDir, "locks"))
	realLocks := fsx.EvalRealAncestor(locksRoot)
	seen := make(map[string]bool)
	var out []string
	for _, rep := range reports {
		for _, sc := range rep.Sidecars {
			if !sc.Exists {
				return nil, fmt.Errorf("missing sidecar directory: %s", sc.Path)
			}
			absPath := sc.Path
			if !filepath.IsAbs(absPath) {
				absPath = filepath.Join(stageDir, absPath)
			}
			absPath = fsx.EvalRealAncestor(absPath)
			rel, ok := fsx.RelWithin(realLocks, absPath)
			if !ok || rel == "." {
				return nil, fmt.Errorf("invalid sidecar path outside locks/: %s", sc.Path)
			}
			slashRel := filepath.ToSlash(rel)
			if !seen[slashRel] {
				seen[slashRel] = true
				out = append(out, slashRel)
			}
		}
	}
	slices.Sort(out)
	return out, nil
}

func copyRegularDir(src, dst string) error {
	srcRoot, err := os.OpenRoot(src)
	if err != nil {
		return err
	}
	defer func() { _ = srcRoot.Close() }()
	return fs.WalkDir(srcRoot.FS(), ".", func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("refusing symlink in sidecar dir: %s", filepath.Join(src, p))
		}
		target := filepath.Join(dst, filepath.FromSlash(p))
		if d.IsDir() {
			return os.MkdirAll(target, 0o750)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		data, err := srcRoot.ReadFile(filepath.FromSlash(p))
		if err != nil {
			return err
		}
		return fsx.WriteAtomicFile(target, data, info.Mode().Perm())
	})
}

func replaceExactLocks(srcLocksRoot, dstExactLocks string, rels []string) error {
	if len(rels) == 0 {
		return os.RemoveAll(dstExactLocks)
	}
	parent := filepath.Dir(dstExactLocks)
	staging, err := os.MkdirTemp(parent, ".exact_locks.tmp-*")
	if err != nil {
		return err
	}
	if err := os.Chmod(staging, 0o755); err != nil { //nolint:gosec // G302: staging is a repo directory (exact_locks), not a secret file.
		_ = os.RemoveAll(staging)
		return err
	}
	keepStaging := false
	defer func() {
		if !keepStaging {
			_ = os.RemoveAll(staging)
		}
	}()
	for _, rel := range rels {
		native := filepath.FromSlash(rel)
		if err := copyRegularDir(filepath.Join(srcLocksRoot, native), filepath.Join(staging, native)); err != nil {
			return err
		}
	}
	backup := ""
	if _, statErr := os.Lstat(dstExactLocks); statErr == nil {
		backup = dstExactLocks + ".bak"
		_ = os.RemoveAll(backup)
		if err := os.Rename(dstExactLocks, backup); err != nil {
			return err
		}
	}
	if err := os.Rename(staging, dstExactLocks); err != nil {
		if backup != "" {
			_ = os.Rename(backup, dstExactLocks)
		}
		return err
	}
	keepStaging = true
	if backup != "" {
		_ = os.RemoveAll(backup)
	}
	return nil
}

func runTool(ctx context.Context, timeout time.Duration, dir string, env []string, bin string, args ...string) (string, error) {
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(runCtx, bin, args...) //nolint:gosec // callers invoke fixed mise/git binaries with structured args.
	cmd.Dir = dir
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return stdout.String(), fmt.Errorf("%s %s: %w\nstdout:\n%s\nstderr:\n%s",
			filepath.Base(bin), strings.Join(args, " "), err, stdout.String(), stderr.String())
	}
	return stdout.String(), nil
}

func envWithOverrides(drop []string, set map[string]string) []string {
	dropSet := make(map[string]bool, len(drop))
	for _, k := range drop {
		dropSet[k] = true
	}
	envMap := make(map[string]string)
	for _, entry := range os.Environ() {
		k, v, ok := strings.Cut(entry, "=")
		if !ok || dropSet[k] || strings.HasPrefix(k, "GIT_") {
			continue
		}
		envMap[k] = v
	}
	maps.Copy(envMap, set)
	keys := make([]string, 0, len(envMap))
	for k := range envMap {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, k+"="+envMap[k])
	}
	return out
}

func syncGlobalLock(ctx context.Context, root string, bump bool, out io.Writer) error {
	miseBin, err := exec.LookPath("mise")
	if err != nil {
		return fmt.Errorf("locate mise: %w", err)
	}
	physRoot := fsx.EvalReal(root)
	source := filepath.Join(physRoot, "dot_config", "mise")
	wsRaw, err := os.MkdirTemp("", "dot-ops-mise-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(wsRaw) }()
	ws := fsx.EvalReal(wsRaw)
	cfg := filepath.Join(ws, ".config", "mise")
	if err := os.MkdirAll(cfg, 0o750); err != nil {
		return err
	}
	for _, name := range []string{"config.toml", "mise.lock"} {
		data, rerr := fsx.ReadRootFile(source, name)
		if rerr != nil {
			return fmt.Errorf("read %s: %w", name, rerr)
		}
		if werr := fsx.WriteAtomicFile(filepath.Join(cfg, name), data, 0o600); werr != nil {
			return werr
		}
	}
	exactLocks := filepath.Join(source, "exact_locks")
	if info, statErr := os.Stat(exactLocks); statErr == nil && info.IsDir() {
		if err := copyRegularDir(exactLocks, filepath.Join(cfg, "locks")); err != nil {
			return err
		}
	}

	env := envWithOverrides([]string{"MISE_IGNORED_CONFIG_PATHS"}, map[string]string{
		"MISE_CONFIG_DIR":           cfg,
		"MISE_GLOBAL_CONFIG_FILE":   filepath.Join(cfg, "config.toml"),
		"MISE_STATE_DIR":            filepath.Join(ws, "state-mise"),
		"MISE_SYSTEM_CONFIG_DIR":    filepath.Join(ws, "system-mise"),
		"MISE_SYSTEM_CONFIG_FILE":   filepath.Join(ws, "system-mise", "config.toml"),
		"MISE_TRUSTED_CONFIG_PATHS": ws + string(os.PathListSeparator) + physRoot,
		"MISE_LOCKED":               "0",
	})

	lockArgs := []string{"lock", "--global", "--yes"}
	if bump {
		lockArgs = append(lockArgs, "--bump")
	}
	if _, err := runTool(ctx, 600*time.Second, cfg, env, miseBin, lockArgs...); err != nil {
		return err
	}
	if _, err := runTool(ctx, 120*time.Second, cfg, env, miseBin, "lock", "--global", "--check"); err != nil {
		return err
	}
	scOut, err := runTool(ctx, 60*time.Second, cfg, env, miseBin, "lock", "--global", "--sidecars", "--json")
	if err != nil {
		return err
	}
	rels, err := parseSidecarPaths([]byte(scOut), cfg)
	if err != nil {
		return err
	}
	lockBytes, err := fsx.ReadRootFile(cfg, "mise.lock")
	if err != nil {
		return err
	}
	if err := fsx.WriteAtomicFile(filepath.Join(source, "mise.lock"), lockBytes, 0o644); err != nil {
		return err
	}
	if err := replaceExactLocks(filepath.Join(cfg, "locks"), exactLocks, rels); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out, "synced dot_config/mise/mise.lock and %d sidecar(s)\n", len(rels))
	return nil
}

func fetchSHA256(ctx context.Context, archiveURL string) (string, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, archiveURL, http.NoBody)
	if err != nil {
		return "", err
	}
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download %s: HTTP %s", archiveURL, resp.Status)
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(resp.Body, maxThemeArchiveSz+1))
	if err != nil {
		return "", err
	}
	if n > maxThemeArchiveSz {
		return "", fmt.Errorf("download %s exceeds %d byte limit", archiveURL, maxThemeArchiveSz)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func syncThemePin(ctx context.Context, root string, out io.Writer) error {
	gitBin, err := exec.LookPath("git")
	if err != nil {
		return fmt.Errorf("locate git: %w", err)
	}
	tmplBytes, err := fsx.ReadRootFile(root, ".chezmoiexternal.toml.tmpl")
	if err != nil {
		return err
	}
	tmpl := string(tmplBytes)
	gitEnv := envWithOverrides(nil, map[string]string{"GIT_TERMINAL_PROMPT": "0"})
	lsOut, err := runTool(ctx, 60*time.Second, root, gitEnv, gitBin, "ls-remote", "--tags", themeRepoURL)
	if err != nil {
		return err
	}
	tag, sha, err := latestThemeTag(lsOut)
	if err != nil {
		return err
	}
	if strings.Contains(tmpl, `{{ $rev := "`+sha+`" }}`) {
		_, _ = fmt.Fprintf(out, "fmind/theme already pinned to %s (%s)\n", tag, sha)
		return nil
	}
	digest, err := fetchSHA256(ctx, themeRepoURL+"/archive/"+sha+".tar.gz")
	if err != nil {
		return err
	}
	updated, err := rewriteThemePin(tmpl, sha, digest)
	if err != nil {
		return err
	}
	if err := fsx.WriteAtomicFile(filepath.Join(root, ".chezmoiexternal.toml.tmpl"), []byte(updated), 0o644); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out, "fmind/theme pinned to %s (%s)\n", tag, sha)
	return nil
}
