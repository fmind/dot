package claims_test

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/fmind/go-claims"

	"github.com/fmind/dot/dot/internal/testkit"
)

func newIsolatedHome(c *claims.C) (string, []string) {
	c.Helper()
	home := testkit.RealTempDir(c)
	env := testkit.BaseEnv(c, home)
	return home, env
}

func runDot(c *claims.C, dir string, env []string, args ...string) testkit.Result {
	c.Helper()
	bin := testkit.DotBinary(c)
	return testkit.Run(c, testkit.RunOpts{Dir: dir, Env: env}, bin, args...)
}

func writeFile(c *claims.C, path, content string) {
	c.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		c.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		c.Fatalf("write %s: %v", path, err)
	}
}

func runGit(c *claims.C, dir, home string, args ...string) {
	c.Helper()
	res := testkit.Run(c, testkit.RunOpts{Dir: dir, Env: testkit.CleanGitEnv(home, "")}, "git", args...)
	if res.ExitCode != 0 {
		c.Fatalf("git %v (dir=%s) failed (%d):\n%s\n%s", args, dir, res.ExitCode, res.Stdout, res.Stderr)
	}
}

func initGitRepo(c *claims.C, dir, home string) {
	c.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		c.Fatalf("mkdir %s: %v", dir, err)
	}
	runGit(c, dir, home, "init", "-q", "-b", "main")
	writeFile(c, filepath.Join(dir, "README.md"), "# demo\n")
	runGit(c, dir, home, "add", "README.md")
	runGit(c, dir, home, "commit", "-q", "-m", "init")
}

func commitFile(c *claims.C, dir, home, name, content, msg string) {
	c.Helper()
	writeFile(c, filepath.Join(dir, name), content)
	runGit(c, dir, home, "add", name)
	runGit(c, dir, home, "commit", "-q", "-m", msg)
}

func parseHelpCommands(helpOut string) []string {
	var cmds []string
	inCommands := false
	for line := range strings.SplitSeq(helpOut, "\n") {
		if !inCommands {
			if strings.TrimSpace(line) == "COMMANDS:" {
				inCommands = true
			}
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			if len(cmds) > 0 {
				break
			}
			continue
		}
		if strings.HasSuffix(trimmed, ":") {
			break
		}
		fields := strings.Fields(trimmed)
		if len(fields) > 0 && fields[0] != "help," && fields[0] != "help" {
			cmds = append(cmds, strings.TrimSuffix(fields[0], ","))
		}
	}
	return cmds
}
