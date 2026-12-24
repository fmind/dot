package tasks

import (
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
	"strconv"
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
	archiveEntRe = regexp.MustCompile(`(    url = "` + regexp.QuoteMeta(themeRepository) + `/archive/\{\{ \$rev \}\}\.tar\.gz"\n    checksum\.sha256 = ")[0-9a-f]{64}(")`)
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
		return nil, errors.New("unsupported theme format: " + upstream)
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

func validateArchiveRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects fetching theme archive")
	}
	if req.URL.Scheme != "https" {
		return errors.New("unexpected archive redirect scheme: " + req.URL.String())
	}
	host := strings.ToLower(req.URL.Hostname())
	if host != "github.com" && host != "codeload.github.com" {
		return errors.New("unexpected archive redirect host: " + host)
	}
	return nil
}

func fetchThemeArchiveSHA256(ctx context.Context, client *http.Client, rawURL string, maxBytes int64) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("theme archive HTTP %d", resp.StatusCode)
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return "", err
	}
	if n > maxBytes {
		return "", fmt.Errorf("theme archive exceeds %d bytes", maxBytes)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// FetchThemeArchiveSHA256 downloads the GitHub tarball over HTTPS and returns its SHA-256 hex digest.
func FetchThemeArchiveSHA256(ctx context.Context, revision string) (string, error) {
	if !sha40Re.MatchString(revision) {
		return "", errors.New("invalid theme revision: " + revision)
	}
	u := themeRepository + "/archive/" + revision + ".tar.gz"
	client := &http.Client{
		Timeout:       60 * time.Second,
		CheckRedirect: validateArchiveRedirect,
	}
	return fetchThemeArchiveSHA256(ctx, client, u, maxArchiveBytes)
}

// PinTheme rewrites the revision and archive checksum in .chezmoiexternal.toml.tmpl.
func PinTheme(tmpl, revision string, archiveDigestFn func(string) (string, error)) (string, error) {
	if !themeRevRe.MatchString(tmpl) {
		return "", errors.New("theme revision variable not found")
	}
	if !archiveEntRe.MatchString(tmpl) {
		return "", errors.New("no checksummed theme archive found")
	}
	pinned := themeRevRe.ReplaceAllStringFunc(tmpl, func(m string) string {
		sm := themeRevRe.FindStringSubmatch(m)
		return sm[1] + revision + sm[3]
	})
	digest, err := archiveDigestFn(revision)
	if err != nil {
		return "", err
	}
	pinned = archiveEntRe.ReplaceAllStringFunc(pinned, func(m string) string {
		sm := archiveEntRe.FindStringSubmatch(m)
		return sm[1] + digest + sm[2]
	})
	return pinned, nil
}

// RunThemePin advances .chezmoiexternal.toml.tmpl to upstream main (or an explicit 40-char SHA).
func RunThemePin(ctx context.Context, root string, r runner.Runner, revision string, stdout, stderr io.Writer) error {
	return runThemePinWithFetcher(ctx, root, r, revision, func(rev string) (string, error) {
		return FetchThemeArchiveSHA256(ctx, rev)
	}, stdout, stderr)
}

func runThemePinWithFetcher(ctx context.Context, root string, r runner.Runner, revision string, fetchDigest func(string) (string, error), stdout, stderr io.Writer) error {
	if revision != "" && !sha40Re.MatchString(revision) {
		return errs.NewUsage("expected a full 40-character lowercase commit SHA")
	}
	repoRoot, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer func() { _ = repoRoot.Close() }()
	extPath := filepath.Join(root, ".chezmoiexternal.toml.tmpl")
	tmplBytes, err := repoRoot.ReadFile(".chezmoiexternal.toml.tmpl")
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
	if err := VerifyExternalThemeIncludes(tmpl, openRoot); err != nil {
		return err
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
	updated, err := PinTheme(tmpl, sha, fetchDigest)
	if err != nil {
		return err
	}
	if updated != tmpl {
		if err := fsx.WriteAtomicFile(extPath, []byte(updated), 0o644); err != nil {
			return err
		}
	}
	_, _ = fmt.Fprintf(stdout, "fmind/theme pinned to %s\n", sha)
	return nil
}

func checkoutThemeRepo(runGit func(string, ...string) (string, error), repoDir, revision string) (string, error) {
	if err := fetchThemeCheckout(runGit, repoDir, revision); err != nil {
		return "", err
	}
	sha, err := runGit(repoDir, "rev-parse", "HEAD")
	if err != nil || !sha40Re.MatchString(sha) {
		return "", errors.New("cannot resolve " + themeRepository)
	}
	return sha, nil
}

func fetchThemeCheckout(runGit func(string, ...string) (string, error), repoDir, revision string) error {
	if revision == "" {
		_, err := runGit("", "clone", "--quiet", "--depth", "1", "--branch", "main", themeRepository, repoDir)
		return err
	}
	if err := os.MkdirAll(repoDir, 0o755); err != nil { //nolint:gosec // G301: temp clone dir
		return err
	}
	for _, args := range [][]string{
		{"init", "-q"},
		{"fetch", "--quiet", "--depth", "1", themeRepository, revision},
		{"checkout", "--quiet", "--detach", "FETCH_HEAD"},
	} {
		if _, err := runGit(repoDir, args...); err != nil {
			return err
		}
	}
	return nil
}

// VerifyExternalThemeIncludes verifies every concrete path in the .agents include list exists in openRoot.
func VerifyExternalThemeIncludes(tmpl string, openRoot *os.Root) error {
	paths, err := parseExternalThemeIncludes(tmpl)
	if err != nil {
		return err
	}
	for _, rel := range paths {
		if _, err := openRoot.Stat(filepath.FromSlash(rel)); err != nil {
			return errors.New("external theme include missing upstream: " + rel)
		}
	}
	return nil
}

func parseExternalThemeIncludes(tmpl string) ([]string, error) {
	inAgents := false
	inInclude := false
	var out []string
	for raw := range strings.SplitSeq(tmpl, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			inAgents = line == `[".agents"]`
			inInclude = false
			continue
		}
		if !inAgents {
			continue
		}
		if !inInclude {
			inInclude = strings.HasPrefix(line, "include = [")
			continue
		}
		if strings.HasPrefix(line, "]") {
			break
		}
		entry, err := strconv.Unquote(strings.TrimSuffix(line, ","))
		if err != nil {
			return nil, errors.New("invalid .agents include entry: " + line)
		}
		if strings.Contains(entry, "{") || !strings.HasPrefix(entry, "*/") {
			continue
		}
		out = append(out, strings.TrimPrefix(entry, "*/"))
	}
	if len(out) == 0 {
		return nil, errors.New("no concrete .agents include entries found")
	}
	return out, nil
}

func checkCopiedThemeBlocks(ctx context.Context, root string, r runner.Runner, readUpstream func(string) ([]byte, error)) ([]string, error) {
	repoRoot, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer func() { _ = repoRoot.Close() }()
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
		localRel := filepath.FromSlash(spec.source)
		localBytes, err := repoRoot.ReadFile(localRel)
		if err != nil {
			return nil, err
		}
		localText := string(localBytes)
		if filepath.Ext(localRel) == ".tmpl" {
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
