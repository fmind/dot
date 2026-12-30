package workstation_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fmind/dot/dot/internal/testkit"
)

func runLua(tb testing.TB, tmp, script string, timeout time.Duration, extraEnv ...string) {
	tb.Helper()
	testkit.AcquireHeavy(tb)
	nvim := testkit.RequireNativeBinary(tb, "nvim")
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	luaDir := filepath.Join(testkit.RepoRoot(tb), "dot_config/nvim/lua")
	probe := filepath.Join(tb.TempDir(), "probe.lua")
	body := fmt.Sprintf(
		"package.path = %q .. \"/?.lua;\" .. package.path\n"+
			"local uname = vim.uv.os_uname\n"+
			"vim.uv.os_uname = function()\n"+
			"  local info = uname()\n"+
			"  if vim.env.TEST_KERNEL and vim.env.TEST_KERNEL ~= \"\" then\n"+
			"    info.release = vim.env.TEST_KERNEL\n"+
			"  end\n"+
			"  return info\n"+
			"end\n"+
			"local ok, err = pcall(function()\n%s\nend)\n"+
			"if not ok then io.stderr:write(tostring(err) .. \"\\n\"); vim.cmd.cquit() end\n"+
			"vim.cmd.qa()\n",
		luaDir, script,
	)
	if err := os.WriteFile(probe, []byte(body), 0o600); err != nil {
		tb.Fatal(err)
	}
	env := testkit.BaseEnv(tb, tmp,
		"XDG_CONFIG_HOME="+filepath.Join(tmp, "config"),
		"XDG_DATA_HOME="+filepath.Join(tmp, "data"),
		"XDG_STATE_HOME="+filepath.Join(tmp, "state"),
		"XDG_CACHE_HOME="+filepath.Join(tmp, "cache"),
	)
	env = testkit.EnvWith(env, extraEnv...)
	res := testkit.Run(tb, testkit.RunOpts{Dir: tmp, Env: env, Timeout: timeout}, nvim, "--headless", "-u", "NONE", "-i", "NONE", "-l", probe)
	if res.ExitCode != 0 {
		tb.Fatalf("nvim lua failed (%d):\n%s%s", res.ExitCode, res.Stdout, res.Stderr)
	}
}
