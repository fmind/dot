package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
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
	semverTagRe  = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	themeRevRe   = regexp.MustCompile(`(\{\{ \$rev := ")([0-9a-f]{40})(" \}\})`)
	archiveEntRe = regexp.MustCompile(`(    url = "` + regexp.QuoteMeta(themeRepository) + `/archive/\{\{ \$rev \}\}\.tar\.gz"\n    checksum\.sha256 = ")[0-9a-f]{64}(")`)
)

type semverTag struct {
	tag   string
	sha   string
	major int
	minor int
	patch int
}

func parseSemverTag(name string) (major, minor, patch int, ok bool) {
	sm := semverTagRe.FindStringSubmatch(name)
	if sm == nil {
		return 0, 0, 0, false
	}
	var err error
	if major, err = strconv.Atoi(sm[1]); err != nil {
		return 0, 0, 0, false
	}
	if minor, err = strconv.Atoi(sm[2]); err != nil {
		return 0, 0, 0, false
	}
	if patch, err = strconv.Atoi(sm[3]); err != nil {
		return 0, 0, 0, false
	}
	return major, minor, patch, true
}

func resolveThemeTag(runGit func(string, ...string) (string, error), wanted string) (semverTag, error) {
	out, err := runGit("", "ls-remote", "--tags", themeRepository)
	if err != nil {
		return semverTag{}, err
	}
	return selectThemeTag(out, wanted)
}

func selectThemeTag(lsRemoteOut, wanted string) (semverTag, error) {
	type tagEntry struct {
		sha    string
		peeled bool
		major  int
		minor  int
		patch  int
	}
	tags := make(map[string]tagEntry)
	for raw := range strings.SplitSeq(lsRemoteOut, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		sha, ref, ok := strings.Cut(line, "\t")
		if !ok || !sha40Re.MatchString(sha) {
			continue
		}
		name, ok := strings.CutPrefix(ref, "refs/tags/")
		if !ok {
			continue
		}
		peeled := strings.HasSuffix(name, "^{}")
		name = strings.TrimSuffix(name, "^{}")
		major, minor, patch, ok := parseSemverTag(name)
		if !ok {
			continue
		}
		prev, exists := tags[name]
		if !exists || peeled || !prev.peeled {
			tags[name] = tagEntry{sha: sha, peeled: peeled, major: major, minor: minor, patch: patch}
		}
	}
	if wanted != "" {
		entry, ok := tags[wanted]
		if !ok {
			return semverTag{}, fmt.Errorf("release tag %s not found in %s", wanted, themeRepository)
		}
		return semverTag{tag: wanted, sha: entry.sha, major: entry.major, minor: entry.minor, patch: entry.patch}, nil
	}
	var best semverTag
	found := false
	for name, entry := range tags {
		if !found || compareSemver(entry.major, entry.minor, entry.patch, best.major, best.minor, best.patch) > 0 {
			best = semverTag{tag: name, sha: entry.sha, major: entry.major, minor: entry.minor, patch: entry.patch}
			found = true
		}
	}
	if !found {
		return semverTag{}, errors.New("no vX.Y.Z release tags found in " + themeRepository)
	}
	return best, nil
}

func compareSemver(aMaj, aMin, aPat, bMaj, bMin, bPat int) int {
	if aMaj != bMaj {
		return aMaj - bMaj
	}
	if aMin != bMin {
		return aMin - bMin
	}
	return aPat - bPat
}

type copiedThemeSpec struct {
	source   string
	upstream string
	paths    [][]string
}

var copiedThemes = []copiedThemeSpec{
	{"dot_config/ripgrep/config.tmpl", "themes/ripgrep/fmind.ripgreprc", [][]string{{"colors"}}},
	{"dot_config/starship.toml", "themes/starship/fmind.toml", [][]string{{"palette"}, {"palettes"}}},
}

// parseThemeConfig parses a theme or native config in the upstream file's format.
func parseThemeConfig(text, upstream string) (map[string]any, error) { //allow:dynamic-map decodes arbitrary theme JSON/YAML palette trees
	switch filepath.Ext(upstream) {
	case ".toml":
		var out map[string]any //allow:dynamic-map decodes arbitrary theme JSON/YAML palette trees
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
		return map[string]any{"colors": colors}, nil //allow:dynamic-map decodes arbitrary theme JSON/YAML palette trees
	default:
		return nil, errors.New("unsupported theme format: " + upstream)
	}
}

func digMap(m map[string]any, keys []string) (any, bool) { //allow:dynamic-map decodes arbitrary theme JSON/YAML palette trees
	var cur any = m
	for _, k := range keys {
		cm, ok := cur.(map[string]any) //allow:dynamic-map decodes arbitrary theme JSON/YAML palette trees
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

func fetchArchiveSHA256(ctx context.Context, client *http.Client, rawURL string, maxBytes int64) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, http.NoBody)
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

// fetchThemeArchiveSHA256 downloads the GitHub tarball over HTTPS and returns its SHA-256 hex digest.
func fetchThemeArchiveSHA256(ctx context.Context, revision string) (string, error) {
	if !sha40Re.MatchString(revision) {
		return "", errors.New("invalid theme revision: " + revision)
	}
	u := themeRepository + "/archive/" + revision + ".tar.gz"
	dialer := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
	}
	client := &http.Client{
		Timeout:       60 * time.Second,
		Transport:     transport,
		CheckRedirect: validateArchiveRedirect,
	}
	return fetchArchiveSHA256(ctx, client, u, maxArchiveBytes)
}

// pinTheme rewrites the revision and archive checksum in .chezmoiexternal.toml.tmpl.
func pinTheme(tmpl, revision string, archiveDigestFn func(string) (string, error)) (string, error) {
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

// runThemePin advances .chezmoiexternal.toml.tmpl to the latest vX.Y.Z release tag (or an explicit SHA or tag).
func runThemePin(ctx context.Context, root string, r runner.Runner, revision string, stdout, stderr io.Writer) error {
	return runThemePinWithFetcher(ctx, root, r, revision, func(rev string) (string, error) {
		return fetchThemeArchiveSHA256(ctx, rev)
	}, stdout, stderr)
}

func runThemePinWithFetcher(ctx context.Context, root string, r runner.Runner, revision string, fetchDigest func(string) (string, error), stdout, stderr io.Writer) error {
	if revision != "" && !sha40Re.MatchString(revision) && !semverTagRe.MatchString(revision) {
		return errs.NewUsage("expected a full 40-character lowercase commit SHA or vX.Y.Z release tag")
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
	targetRev := revision
	label := revision
	if revision == "" || semverTagRe.MatchString(revision) {
		resolved, err := resolveThemeTag(runGit, revision)
		if err != nil {
			return err
		}
		targetRev = resolved.sha
		label = fmt.Sprintf("%s (%s)", resolved.tag, resolved.sha)
	}
	sha, err := checkoutThemeRepo(runGit, repoDir, targetRev)
	if err != nil {
		return err
	}
	if label == "" {
		label = sha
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
	if err := verifyExternalThemeIncludes(tmpl, openRoot); err != nil {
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
	updated, err := pinTheme(tmpl, sha, fetchDigest)
	if err != nil {
		return err
	}
	if updated != tmpl {
		if err := fsx.WriteAtomicFile(extPath, []byte(updated), 0o644); err != nil {
			return err
		}
	}
	_, _ = fmt.Fprintf(stdout, "fmind/theme pinned to %s\n", label)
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
	if sha40Re.MatchString(revision) && sha != revision {
		return "", fmt.Errorf("checked out %s does not match requested %s", sha, revision)
	}
	return sha, nil
}

func fetchThemeCheckout(runGit func(string, ...string) (string, error), repoDir, revision string) error {
	if revision == "" {
		return errors.New("missing theme revision")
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

// verifyExternalThemeIncludes verifies every concrete path in the .agents include list exists in openRoot.
func verifyExternalThemeIncludes(tmpl string, openRoot *os.Root) error {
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
		themeMap, err := parseThemeConfig(string(upBytes), spec.upstream)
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
			tmp, _, cfg, state, cerr := initTempChezmoiConfig(ctx, root, r)
			if cerr != nil {
				return nil, cerr
			}
			res, err := r.Run(ctx, []string{"chezmoi", "--source", ".", "--config", cfg, "--persistent-state", state, "execute-template"}, runner.RunOptions{Dir: root, Input: localText, Timeout: 30 * time.Second, Check: true})
			_ = os.RemoveAll(tmp)
			if err != nil {
				return nil, err
			}
			localText = res.Stdout
		}
		localMap, err := parseThemeConfig(localText, spec.upstream)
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
