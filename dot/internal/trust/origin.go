package trust

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/repo"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/state"
)

const (
	originTimeout     = 10 * time.Second
	originConcurrency = 8
)

var (
	githubRepoPathRe  = regexp.MustCompile(`^([A-Za-z0-9-]+)/[^/]+/?$`)
	githubSCPOriginRe = regexp.MustCompile(`(?i)^[^@/:]+@github\.com:(.+)$`)
)

func parseGitHubURLPath(cleaned, after string) (string, bool) {
	authority, _, _ := strings.Cut(after, "/")
	if strings.Count(authority, "@") > 1 || strings.Contains(cleaned, "%") {
		return "", false
	}
	u, err := url.Parse(cleaned)
	if err != nil {
		return "", false
	}
	if u.Scheme != "https" && u.Scheme != "ssh" {
		return "", false
	}
	if u.User != nil {
		if u.User.Username() == "" {
			return "", false
		}
		if _, hasPass := u.User.Password(); hasPass {
			return "", false
		}
	}
	defaultPort := "443"
	if u.Scheme == "ssh" {
		defaultPort = "22"
	}
	lowHost := strings.ToLower(u.Host)
	if lowHost != "github.com" && lowHost != "github.com:"+defaultPort {
		return "", false
	}
	if !strings.HasPrefix(u.Path, "/") {
		return "", false
	}
	return u.Path[1:], true
}

// GitHubOwner extracts the GitHub owner from a validated HTTPS, SSH, or SCP remote URL.
func GitHubOwner(origin string) (string, bool) {
	cleaned := strings.TrimSpace(origin)
	if cleaned == "" || strings.ContainsAny(cleaned, "?#\\") {
		return "", false
	}
	for _, r := range cleaned {
		if unicode.IsSpace(r) || r < 32 || r == 127 {
			return "", false
		}
	}
	var repoPath string
	if _, after, hasScheme := strings.Cut(cleaned, "://"); hasScheme {
		var ok bool
		repoPath, ok = parseGitHubURLPath(cleaned, after)
		if !ok {
			return "", false
		}
	} else {
		m := githubSCPOriginRe.FindStringSubmatch(cleaned)
		if m == nil {
			return "", false
		}
		repoPath = m[1]
	}
	m := githubRepoPathRe.FindStringSubmatch(repoPath)
	if m == nil {
		return "", false
	}
	return m[1], true
}

func allowedOrigin(ctx context.Context, s *state.State, repository string, owners []string) (bool, error) {
	res, err := s.Runner.Run(ctx, []string{"git", "remote", "get-url", "origin"}, runner.RunOptions{
		Dir:      repository,
		UnsetEnv: runner.LocalGitEnvVars(),
		Timeout:  originTimeout,
		Check:    false,
	})
	if err != nil {
		if errors.Is(err, context.Canceled) || ctx.Err() != nil {
			return false, context.Canceled
		}
		return false, nil
	}
	if res.ReturnCode != 0 {
		return false, nil
	}
	owner, ok := GitHubOwner(res.Stdout)
	if !ok {
		return false, nil
	}
	for _, allowed := range owners {
		if strings.EqualFold(allowed, owner) {
			return true, nil
		}
	}
	return false, nil
}

func forbiddenSet(home string) map[string]struct{} {
	out := map[string]struct{}{home: {}}
	cur := home
	for {
		parent := filepath.Dir(cur)
		out[parent] = struct{}{}
		if parent == cur {
			break
		}
		cur = parent
	}
	return out
}

func targetFolders(ctx context.Context, s *state.State, target, home string, forbidden map[string]struct{}, owners []string) (folders, skipped []string, err error) {
	if target == "all" {
		return collectAllAllowedRepos(ctx, s, owners)
	}
	p := fsx.EvalReal(config.ExpandPath(target, home))
	info, err := os.Stat(p)
	if err != nil || !info.IsDir() {
		return nil, nil, errs.New(errs.CodeRuntime, p+" is not a directory")
	}
	if _, bad := forbidden[p]; bad {
		return nil, nil, errs.New(errs.CodeRuntime, "refusing to trust "+p+": it contains the home directory")
	}
	repos, err := repo.FindGitRepositories(ctx, s, []string{p})
	if err != nil {
		if _, isNotGit := errors.AsType[*errs.NotGitWorkTreeError](err); isNotGit {
			return []string{p}, nil, nil
		}
		return nil, nil, err
	}
	return repos, nil, nil
}

func collectAllAllowedRepos(ctx context.Context, s *state.State, owners []string) (trusted, skipped []string, err error) {
	candidates, err := repo.FindGitRepositories(ctx, s, nil)
	if err != nil {
		return nil, nil, err
	}
	allowed, err := runner.RunParallel(ctx, originConcurrency, candidates, func(c context.Context, r string) (bool, error) {
		return allowedOrigin(c, s, r, owners)
	})
	if err != nil {
		return nil, nil, err
	}
	for i, r := range candidates {
		if allowed[i] {
			trusted = append(trusted, r)
		} else {
			skipped = append(skipped, r)
		}
	}
	slices.Sort(trusted)
	return trusted, skipped, nil
}
