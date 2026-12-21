package tasks

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/runner"
)

const (
	themeRepository = "https://github.com/fmind/theme"
	maxArchiveBytes = 64 * 1024 * 1024
)

var (
	sha40Re      = regexp.MustCompile(`^[0-9a-f]{40}$`)
	themeRevRe   = regexp.MustCompile(`(\{\{ \$rev := ")([0-9a-f]{40})(" \}\})`)
	archiveEntRe = regexp.MustCompile(`(    url = "https://github\.com/fmind/theme/archive/\{\{ \$rev \}\}\.tar\.gz"\n    checksum\.sha256 = ")[0-9a-f]{64}(")`)
	themeEntryRe = regexp.MustCompile(`(    url = "\{\{ \$base \}\}/([^"]+)"\n    checksum\.sha256 = ")[0-9a-f]{64}(")`)
)

type copiedThemeSpec struct {
	source   string
	upstream string
	paths    [][]string
}

var copiedThemes = []copiedThemeSpec{
	{"dot_config/ripgrep/config.tmpl", "themes/ripgrep/fmind.ripgreprc", [][]string{{"colors"}}},
	{"dot_config/starship.toml", "themes/starship/fmind.toml", [][]string{{"palette"}, {"palettes"}}},
}

// CopiedThemeSources returns the repo-relative source files whose theme values are copied from fmind/theme.
func CopiedThemeSources() []string {
	out := make([]string, len(copiedThemes))
	for i, spec := range copiedThemes {
		out[i] = spec.source
	}
	return out
}

var rawThemeCopies = map[string]string{
	"dot_agents/typst/packages/local/fmind/0.1.0/fmind.typ": "themes/typst/fmind.typ",
}

// ParseThemeConfig parses a theme or native config in the upstream file's format.
func ParseThemeConfig(text, upstream string) (map[string]any, error) {
	switch filepath.Ext(upstream) {
	case ".toml":
		var out map[string]any
		if err := toml.Unmarshal([]byte(text), &out); err != nil {
			return nil, err
		}
		return out, nil
	case ".ripgreprc":
		colors := []any{}
		for line := range strings.SplitSeq(text, "\n") {
			if strings.HasPrefix(line, "--colors=") {
				colors = append(colors, line)
			}
		}
		return map[string]any{"colors": colors}, nil
	default:
		return nil, errs.New(errs.CodeRuntime, "unsupported theme format: "+upstream)
	}
}

func digMap(m map[string]any, keys []string) (any, bool) {
	var cur any = m
	for _, k := range keys {
		cm, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		v, exists := cm[k]
		if !exists {
			return nil, false
		}
		cur = v
	}
	return cur, true
}

// FetchThemeArchiveSHA256 downloads the GitHub tarball over HTTPS and returns its SHA-256 hex digest.
func FetchThemeArchiveSHA256(ctx context.Context, revision string) (string, error) {
	if !sha40Re.MatchString(revision) {
		return "", errs.New(errs.CodeRuntime, "invalid theme revision: "+revision)
	}
	u := themeRepository + "/archive/" + revision + ".tar.gz"
	client := &http.Client{
		Timeout: 60 * time.Second,
		CheckRedirect: func(req *http.Request, _ []*http.Request) error {
			if req.URL.Scheme != "https" {
				return errs.New(errs.CodeRuntime, "unexpected archive redirect scheme: "+req.URL.String())
			}
			return nil
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", errs.New(errs.CodeRuntime, fmt.Sprintf("theme archive HTTP %d", resp.StatusCode))
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(resp.Body, maxArchiveBytes+1))
	if err != nil {
		return "", err
	}
	if n > maxArchiveBytes {
		return "", errs.New(errs.CodeRuntime, fmt.Sprintf("theme archive exceeds %d bytes", maxArchiveBytes))
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// PinTheme rewrites the revision and every theme checksum in .chezmoiexternal.toml.tmpl.
func PinTheme(tmpl, revision string, readUpstream func(string) ([]byte, error), archiveDigestFn func(string) (string, error)) (string, error) {
	if !themeRevRe.MatchString(tmpl) {
		return "", errs.New(errs.CodeRuntime, "theme revision variable not found")
	}
	hasArchive := archiveEntRe.MatchString(tmpl)
	hasEntries := themeEntryRe.MatchString(tmpl)
	if !hasArchive && !hasEntries {
		return "", errs.New(errs.CodeRuntime, "no checksummed theme entries found")
	}
	pinned := themeRevRe.ReplaceAllStringFunc(tmpl, func(m string) string {
		sm := themeRevRe.FindStringSubmatch(m)
		return sm[1] + revision + sm[3]
	})
	if hasArchive {
		digest, err := archiveDigestFn(revision)
		if err != nil {
			return "", err
		}
		pinned = archiveEntRe.ReplaceAllStringFunc(pinned, func(m string) string {
			sm := archiveEntRe.FindStringSubmatch(m)
			return sm[1] + digest + sm[2]
		})
	}
	var pinErr error
	pinned = themeEntryRe.ReplaceAllStringFunc(pinned, func(m string) string {
		if pinErr != nil {
			return m
		}
		sm := themeEntryRe.FindStringSubmatch(m)
		data, err := readUpstream(sm[2])
		if err != nil {
			pinErr = err
			return m
		}
		sum := sha256.Sum256(data)
		return sm[1] + hex.EncodeToString(sum[:]) + sm[3]
	})
	return pinned, pinErr
}

// RunThemePin advances .chezmoiexternal.toml.tmpl to upstream main (or an explicit 40-char SHA).
func RunThemePin(ctx context.Context, root string, r runner.Runner, revision string, stdout, stderr io.Writer) error {
	if revision != "" && !sha40Re.MatchString(revision) {
		return errs.NewUsage("expected a full 40-character lowercase commit SHA")
	}
	extPath := filepath.Join(root, ".chezmoiexternal.toml.tmpl")
	// #nosec G304 -- checkout .chezmoiexternal.toml.tmpl.
	tmplBytes, err := os.ReadFile(extPath)
	if err != nil {
		return err
	}
	tmpl := string(tmplBytes)
	tmp, err := os.MkdirTemp("", "dot-theme-pin-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	repoDir := filepath.Join(tmp, "theme")
	gitEnv := map[string]string{"GIT_TERMINAL_PROMPT": "0"}
	runGit := func(cwd string, args ...string) (string, error) {
		res, err := r.Run(ctx, append([]string{"git"}, args...), runner.RunOptions{Dir: cwd, Env: gitEnv, UnsetEnv: runner.LocalGitEnvVars(), Timeout: 60 * time.Second, Check: true})
		return strings.TrimSpace(res.Stdout), err
	}
	sha, err := checkoutThemeRepo(runGit, repoDir, revision)
	if err != nil {
		return err
	}
	openRoot, err := os.OpenRoot(repoDir)
	if err != nil {
		return err
	}
	defer func() { _ = openRoot.Close() }()
	readUpstream := func(rel string) ([]byte, error) {
		data, err := openRoot.ReadFile(filepath.FromSlash(rel))
		if err != nil {
			return nil, fmt.Errorf("upstream theme file missing: %s", rel)
		}
		return data, nil
	}
	stale, err := checkCopiedThemeBlocks(ctx, root, r, readUpstream)
	if err != nil {
		return err
	}
	if len(stale) > 0 {
		for _, s := range stale {
			_, _ = io.WriteString(stderr, s+"\n")
		}
		_, _ = fmt.Fprintf(stderr, "Copy the upstream blocks from %s, then rerun.\n", sha)
		return errors.New("stale copied theme blocks")
	}
	updated, err := PinTheme(tmpl, sha, readUpstream, func(rev string) (string, error) {
		return FetchThemeArchiveSHA256(ctx, rev)
	})
	if err != nil {
		return err
	}
	synced, err := syncRawThemeCopies(root, readUpstream)
	if err != nil {
		return err
	}
	if updated != tmpl {
		if err := fsx.WriteAtomicFile(extPath, []byte(updated), 0o644); err != nil {
			return err
		}
	}
	for _, s := range synced {
		_, _ = fmt.Fprintf(stdout, "synced %s\n", s)
	}
	_, _ = fmt.Fprintf(stdout, "fmind/theme pinned to %s\n", sha)
	return nil
}

func checkoutThemeRepo(runGit func(string, ...string) (string, error), repoDir, revision string) (string, error) {
	if revision == "" {
		if _, err := runGit("", "clone", "--quiet", "--depth", "1", "--branch", "main", themeRepository, repoDir); err != nil {
			return "", err
		}
	} else {
		if err := os.MkdirAll(repoDir, 0o755); err != nil { // #nosec G301 -- temp clone dir
			return "", err
		}
		if _, err := runGit(repoDir, "init", "-q"); err != nil {
			return "", err
		}
		if _, err := runGit(repoDir, "fetch", "--quiet", "--depth", "1", themeRepository, revision); err != nil {
			return "", err
		}
		if _, err := runGit(repoDir, "checkout", "--quiet", "--detach", "FETCH_HEAD"); err != nil {
			return "", err
		}
	}
	sha, err := runGit(repoDir, "rev-parse", "HEAD")
	if err != nil || !sha40Re.MatchString(sha) {
		return "", errs.New(errs.CodeRuntime, "cannot resolve "+themeRepository)
	}
	return sha, nil
}

func checkCopiedThemeBlocks(ctx context.Context, root string, r runner.Runner, readUpstream func(string) ([]byte, error)) ([]string, error) {
	var stale []string
	for _, spec := range copiedThemes {
		upBytes, err := readUpstream(spec.upstream)
		if err != nil {
			return nil, err
		}
		themeMap, err := ParseThemeConfig(string(upBytes), spec.upstream)
		if err != nil {
			return nil, err
		}
		localPath := filepath.Join(root, filepath.FromSlash(spec.source))
		// #nosec G304 -- reading local themed config file.
		localBytes, err := os.ReadFile(localPath)
		if err != nil {
			return nil, err
		}
		localText := string(localBytes)
		if filepath.Ext(localPath) == ".tmpl" {
			res, err := r.Run(ctx, []string{"chezmoi", "--source", ".", "execute-template"}, runner.RunOptions{Dir: root, Input: localText, Timeout: 30 * time.Second, Check: true})
			if err != nil {
				return nil, err
			}
			localText = res.Stdout
		}
		localMap, err := ParseThemeConfig(localText, spec.upstream)
		if err != nil {
			return nil, err
		}
		for _, pathKeys := range spec.paths {
			exp, ok := digMap(themeMap, pathKeys)
			got, _ := digMap(localMap, pathKeys)
			if !ok || !reflect.DeepEqual(got, exp) {
				stale = append(stale, fmt.Sprintf("%s: %s differs from %s", spec.source, strings.Join(pathKeys, "."), spec.upstream))
			}
		}
	}
	return stale, nil
}

func syncRawThemeCopies(root string, readUpstream func(string) ([]byte, error)) ([]string, error) {
	var synced []string
	for srcRel, upRel := range rawThemeCopies {
		expected, err := readUpstream(upRel)
		if err != nil {
			return nil, err
		}
		target := filepath.Join(root, filepath.FromSlash(srcRel))
		cur, err := os.ReadFile(target) // #nosec G304 -- vendored theme copy
		if err != nil || !bytes.Equal(cur, expected) {
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil { // #nosec G301 -- repo typst dir
				return nil, err
			}
			if err := fsx.WriteAtomicFile(target, expected, 0o644); err != nil {
				return nil, err
			}
			synced = append(synced, srcRel)
		}
	}
	return synced, nil
}
