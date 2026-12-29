package runner

import (
	"context"
	"maps"
)

// GitArgs builds argv for a hardened, non-interactive git command against root
// (omitting -C when root is empty so callers can pass RunOptions.Dir instead).
func GitArgs(root string, args ...string) []string {
	capLen := len(args) + 7
	if root != "" {
		capLen += 2
	}
	cmd := make([]string, 0, capLen)
	cmd = append(cmd, "git", "-c", "core.fsmonitor=false", "-c", "core.untrackedCache=false", "-c", "core.pager=cat")
	if root != "" {
		cmd = append(cmd, "-C", root)
	}
	return append(cmd, args...)
}

// RunGit runs git with hardened config flags, LC_ALL=C (unless caller overrides it),
// and LocalGitEnvVars unset (unless caller overrides opts.UnsetEnv).
func RunGit(ctx context.Context, r Runner, root string, opts RunOptions, args ...string) (CommandResult, error) {
	env := maps.Clone(opts.Env)
	if env == nil {
		env = make(map[string]string, 1)
	}
	if _, ok := env["LC_ALL"]; !ok {
		env["LC_ALL"] = "C"
	}
	opts.Env = env
	if opts.UnsetEnv == nil {
		opts.UnsetEnv = LocalGitEnvVars()
	}
	return r.Run(ctx, GitArgs(root, args...), opts)
}
