package workstation_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fmind/dot/dot/internal/testkit"
)

func TestTyRefreshesImportsChangedOutsideEditor(t *testing.T) {
	t.Parallel()
	ty := testkit.RequireNativeBinary(t, "ty")
	tmp := testkit.RealTempDir(t)
	if err := os.WriteFile(filepath.Join(tmp, "pyproject.toml"), []byte("[project]\nname = \"lsp-fixture\"\nversion = \"0.0.0\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "dependency.py"), []byte("value: str = \"wrong\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "main.py"), []byte("from dependency import value\nresult: int = value\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runLua(t, tmp, `
local specs = dofile(vim.env.LSP_CONFIG)
local config = specs[1].opts.servers.ty
config.cmd = { vim.env.TY_EXECUTABLE, "server" }
config.filetypes = { "python" }
config.root_dir = vim.env.LSP_PROJECT
vim.lsp.config("ty", config)
vim.lsp.enable("ty")
vim.cmd.edit(vim.env.LSP_PROJECT .. "/main.py")
vim.bo.filetype = "python"
local function type_errors()
  return vim.tbl_filter(function(diagnostic)
    return diagnostic.code == "invalid-assignment"
  end, vim.diagnostic.get(0))
end
assert(vim.wait(15000, function() return #type_errors() == 1 end, 50),
  "ty did not report the initial imported type error")
vim.fn.writefile({ "value: int = 42" }, vim.env.LSP_PROJECT .. "/dependency.py")
assert(vim.wait(15000, function() return #type_errors() == 0 end, 50),
  "ty kept stale diagnostics after the dependency changed on disk")
vim.lsp.stop_client(vim.lsp.get_clients())
`, 40*time.Second,
		"LSP_CONFIG="+filepath.Join(testkit.RepoRoot(t), "dot_config/nvim/lua/plugins/lsp.lua"),
		"TY_EXECUTABLE="+ty,
		"LSP_PROJECT="+tmp,
	)
}

func TestLintingTofuPreservesCmdAndParserAfterLazyVimMerge(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	tmp := testkit.RealTempDir(t)
	binDir := filepath.Join(tmp, "bin")
	testkit.WriteExecutable(t, filepath.Join(binDir, "tflint"), "#!/bin/sh\nexit 0\n", 0o755)
	tfRoot := filepath.Join(tmp, "tf_proj")
	if err := os.MkdirAll(filepath.Join(tfRoot, ".terraform"), 0o755); err != nil {
		t.Fatal(err)
	}
	subDir := filepath.Join(tfRoot, "envs/dev")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	tfFile := filepath.Join(subDir, "main.tf")
	for _, p := range []string{tfFile, filepath.Join(tmp, "bare.tf")} {
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	runLua(t, tmp, `
local raw_linters = {}
package.preload["lint"] = function() return { linters = raw_linters } end
package.preload["lint.linters.tofu"] = function()
  return function()
    return {
      cmd = "tofu",
      args = { "-chdir=.", "validate", "-json" },
      parser = function(output) return vim.json.decode(output).diagnostics or {} end,
    }
  end
end
package.preload["lint.linters.tflint"] = function()
  return {
    cmd = "tflint",
    args = { "--format=json", "--recursive" },
    parser = function(output, bufnr)
      local decoded = vim.json.decode(output) or {}
      local buf_path = vim.fn.fnamemodify(vim.api.nvim_buf_get_name(bufnr), ":.")
      local out = {}
      for _, issue in ipairs(decoded.issues or {}) do
        if issue.range.filename == buf_path then out[#out + 1] = { message = issue.message } end
      end
      return out
    end,
  }
end
local specs = dofile(vim.env.LINTING_CONFIG)
assert(
  type(specs[2]) == "table" and specs[2][1] == "mason-org/mason.nvim"
    and vim.deep_equal(specs[2].opts.ensure_installed, { "tflint" }),
  "linting.lua spec[2] must keep tflint Mason-managed"
)
local opts = specs[1].opts({}, {})
local tofu = opts.linters.tofu
assert(type(tofu) == "table", "tofu linter must be a complete table, not a partial override")
assert(tofu.cmd == "tofu", "tofu linter lost cmd")
assert(type(tofu.parser) == "function", "tofu linter lost parser")
assert(type(tofu.condition) == "function", "tofu linter lost condition")
assert(type(tofu.args) == "table" and type(tofu.args[1]) == "function", "tofu linter lost dynamic -chdir arg")
assert(vim.deep_equal(tofu.parser("", 0), {}), "tofu parser must return {} on empty output")
assert(vim.deep_equal(tofu.parser("not-json", 0), {}), "tofu parser must return {} on invalid JSON")

local tflint = opts.linters.tflint
assert(type(tflint) == "table" and tflint.cmd == "tflint", "tflint linter must keep cmd")
assert(tflint.condition({ filename = vim.env.WORK_DIR .. "/bare.tf" }) == false, "tflint ran outside module root")
assert(tflint.condition({ filename = vim.env.TF_FILE }) == true, "tflint skipped inside .terraform root")
assert(raw_linters.tflint and raw_linters.tflint.cwd == vim.env.TF_ROOT, "tflint cwd not set to module root")
assert(vim.deep_equal(tflint.parser("", 0, vim.env.TF_ROOT), {}), "tflint parser must return {} on empty output")
assert(vim.deep_equal(tflint.parser("{bad", 0, vim.env.TF_ROOT), {}), "tflint parser must return {} on invalid JSON")
vim.cmd.edit(vim.env.TF_FILE)
local tflint_diags = tflint.parser(
  vim.json.encode({
    issues = {
      {
        message = "unused var",
        rule = { name = "terraform_unused_declarations", severity = "warning", link = "https://example.com" },
        range = {
          filename = "envs/dev/main.tf",
          start = { line = 1, column = 1 },
          ["end"] = { line = 1, column = 5 },
        },
      },
    },
  }),
  0,
  vim.env.TF_ROOT
)
assert(#tflint_diags == 1, "tflint parser dropped cwd-relative diagnostic: " .. vim.inspect(tflint_diags))
`, 30*time.Second,
		"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"LINTING_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/plugins/linting.lua"),
		"WORK_DIR="+tmp,
		"TF_ROOT="+tfRoot,
		"TF_FILE="+tfFile,
	)
}

func TestGoMasonLSPFormattingAndLintingGuards(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	tmp := testkit.RealTempDir(t)
	for _, dir := range []string{filepath.Join(tmp, "mod"), filepath.Join(tmp, "mod_with_cfg/sub"), filepath.Join(tmp, "dir_gomod/go.mod")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		"outside.go":                 "package main\n",
		"dir_gomod/fake.go":          "package main\n",
		"mod/go.mod":                 "module example.com/demo\n\ngo 1.27\n",
		"mod/main.go":                "package main\n",
		"mod_with_cfg/go.mod":        "module example.com/cfgdemo\n\ngo 1.27\n",
		"mod_with_cfg/.golangci.yml": "version: \"2\"\n",
		"mod_with_cfg/sub/a.go":      "package sub\n",
	}
	for rel, content := range files {
		if err := os.WriteFile(filepath.Join(tmp, rel), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	binDir := filepath.Join(tmp, "bin")
	for _, exe := range []string{"dlv", "golangci-lint"} {
		testkit.WriteExecutable(t, filepath.Join(binDir, exe), "#!/bin/sh\nexit 0\n", 0o755)
	}
	runLua(t, tmp, `
local mason_specs = dofile(vim.env.MASON_CONFIG)
local mason_opts = mason_specs[1].opts({}, {
  ensure_installed = { "gopls", "delve", "gofumpt", "goimports", "gomodifytags", "impl", "golangci-lint" },
})
assert(vim.deep_equal(mason_opts.ensure_installed, { "gopls" }), vim.inspect(mason_opts.ensure_installed))

local lsp_specs = dofile(vim.env.LSP_CONFIG)
local gopls_root = lsp_specs[1].opts.servers.gopls.root_dir
local attached = nil
vim.cmd.edit(vim.env.WORK_DIR .. "/outside.go")
gopls_root(0, function(dir) attached = dir end)
assert(attached == nil, "gopls attached outside go.mod")
vim.cmd.edit(vim.env.WORK_DIR .. "/dir_gomod/fake.go")
attached = nil
gopls_root(0, function(dir) attached = dir end)
assert(attached == nil, "gopls attached to directory named go.mod")
vim.cmd.edit(vim.env.WORK_DIR .. "/mod/main.go")
gopls_root(0, function(dir) attached = dir end)
assert(attached == vim.env.WORK_DIR .. "/mod", "gopls did not attach at go.mod")

package.preload["conform.util"] = function()
  return { root_file = function(files) return function(_, ctx) return vim.fs.root(ctx.filename, files) end end }
end
local fmt_specs = dofile(vim.env.FMT_CONFIG)
local fmt_opts = fmt_specs[1].opts({}, {})
assert(vim.deep_equal(fmt_opts.formatters_by_ft.go, { "golangci-lint", lsp_format = "fallback" }))
local gci_fmt = fmt_opts.formatters["golangci-lint"]
assert(type(gci_fmt) == "table" and gci_fmt.require_cwd == true, "golangci-lint formatter must require_cwd")
assert(gci_fmt.cwd(nil, { filename = vim.env.WORK_DIR .. "/mod_with_cfg/sub/a.go" }) == vim.env.WORK_DIR .. "/mod_with_cfg")
assert(gci_fmt.cwd(nil, { filename = vim.env.WORK_DIR .. "/mod/main.go" }) == nil)
assert(vim.deep_equal(fmt_opts.formatters_by_ft.templ, { "templ" }))

local lint_linters = setmetatable({}, {
  __index = function(_, key)
    if key == "golangcilint" then
      error("linting.lua must not read lint.linters.golangcilint eagerly")
    end
    return nil
  end,
})
package.preload["lint"] = function() return { linters = lint_linters } end
package.preload["lint.linters.tofu"] = function()
  return function() return { cmd = "tofu", args = { "-chdir=.", "validate", "-json" }, parser = function() end } end
end
local lint_specs = dofile(vim.env.LINTING_CONFIG)
local lint_opts = lint_specs[1].opts({}, {})
local gci = lint_opts.linters.golangcilint
local active_gci = lint_linters.golangcilint
assert(type(active_gci) == "table", "golangcilint must be registered on lint.linters without reading __index")
assert(gci.condition({ filename = vim.env.WORK_DIR .. "/outside.go" }) == false)
assert(active_gci.cwd == nil)
assert(gci.condition({ filename = vim.env.WORK_DIR .. "/mod_with_cfg/sub/a.go" }) == true)
assert(active_gci.cwd == vim.env.WORK_DIR .. "/mod_with_cfg")
local has_parallel = false
for i = 1, #gci.args - 1 do
  if gci.args[i] == "--allow-parallel-runners" then has_parallel = true end
end
assert(has_parallel, "golangcilint args missing --allow-parallel-runners: " .. vim.inspect(gci.args))
assert(gci.condition({ filename = vim.env.WORK_DIR .. "/mod/main.go" }) == true)
assert(active_gci.cwd == vim.env.WORK_DIR .. "/mod")
assert(gci.condition({ filename = vim.env.WORK_DIR .. "/outside.go" }) == false)
assert(active_gci.cwd == nil)
assert(gci.args[#gci.args]() == vim.env.WORK_DIR .. "/mod")
assert(vim.deep_equal(gci.parser("", 0, vim.env.WORK_DIR .. "/mod"), {}))
assert(vim.deep_equal(gci.parser("{bad", 0, vim.env.WORK_DIR .. "/mod"), {}))
assert(vim.deep_equal(gci.parser('{"Issues":null}', 0, vim.env.WORK_DIR .. "/mod"), {}))
local gci_file = vim.env.WORK_DIR .. "/mod/main.go"
vim.cmd.edit(gci_file)
local gci_diags = gci.parser(
  vim.json.encode({
    Issues = {
      {
        FromLinter = "govet",
        Text = "unreachable code",
        Severity = "warning",
        Pos = { Filename = gci_file, Line = 1, Column = 1 },
      },
    },
  }),
  0,
  vim.env.WORK_DIR .. "/mod"
)
assert(#gci_diags == 1 and gci_diags[1].source == "govet", vim.inspect(gci_diags))
`, 30*time.Second,
		"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"MASON_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/plugins/mason.lua"),
		"LSP_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/plugins/lsp.lua"),
		"FMT_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/plugins/formatting.lua"),
		"LINTING_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/plugins/linting.lua"),
		"WORK_DIR="+tmp,
	)
}

func TestGoToolLookupParsesGoModWithoutSubprocess(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	tmp := testkit.RealTempDir(t)
	for _, dir := range []string{
		"parent/sub", "parent/child_git/.git", "parent/child_mod", "single", "ws/svc", "dir_gomod/go.mod",
	} {
		if err := os.MkdirAll(filepath.Join(tmp, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		"parent/go.mod":               "module example.com/parent\n\n// tool github.com/a-h/templ/cmd/templ\ntool (\n  github.com/a-h/templ/cmd/templ // inline comment\n  \"example.com/pkg/mytool/v2\"\n)\n",
		"parent/sub/page.templ":       "package sub\n",
		"parent/child_git/page.templ": "package child\n",
		"parent/child_mod/go.mod":     "module example.com/child\n\ntool evil.example/repo/cmd/templ\n",
		"parent/child_mod/page.templ": "package child\n",
		"single/go.mod":               "module example.com/single\n\ntool github.com/a-h/templ/cmd/templ\n",
		"ws/go.work":                  "go 1.27\n\nuse ./svc\n",
		"ws/svc/go.mod":               "module example.com/ws\n\ntool github.com/a-h/templ/cmd/templ\n",
	}
	for rel, content := range files {
		if err := os.WriteFile(filepath.Join(tmp, rel), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	runLua(t, tmp, `
local orig_system = vim.system
vim.system = function() error("config.go must not spawn subprocesses") end

local go = require("config.go")
assert(go.TEMPL_TOOL == "github.com/a-h/templ/cmd/templ")
assert(go.module_root == nil and go.has_go_tool == nil)
assert(type(go.dir_has_tool) == "function" and type(go.find_tool_root) == "function")

local parent = vim.env.WORK_DIR .. "/parent"
local child_mod = parent .. "/child_mod"
local single = vim.env.WORK_DIR .. "/single"
local ws_root = vim.env.WORK_DIR .. "/ws"
local ws_mod = ws_root .. "/svc"

assert(go.dir_has_tool(parent, go.TEMPL_TOOL) == false)
assert(go.find_tool_root(parent .. "/sub/page.templ", go.TEMPL_TOOL) == nil)
assert(go.dir_has_tool(vim.env.WORK_DIR .. "/dir_gomod", go.TEMPL_TOOL) == false)
assert(go.dir_has_tool(vim.env.WORK_DIR .. "/missing", go.TEMPL_TOOL) == false)
assert(go.dir_has_tool(nil, go.TEMPL_TOOL) == false)
assert(go.dir_has_tool("", go.TEMPL_TOOL) == false)
assert(go.dir_has_tool(parent, "") == false)

package.preload["conform.util"] = function()
  return { root_file = function() return function() return nil end end }
end
local fmt_opts = dofile(vim.env.FMT_CONFIG)[1].opts({}, {})
local templ_fmt = fmt_opts.formatters.templ
local untrusted_ctx = { filename = parent .. "/sub/page.templ" }
assert(templ_fmt.command(nil, untrusted_ctx) == "templ")
assert(vim.deep_equal(templ_fmt.prepend_args(nil, untrusted_ctx), {}))
assert(templ_fmt.cwd(nil, untrusted_ctx) == nil)

local templ_lsp = dofile(vim.env.LSP_CONFIG)[1].opts.servers.templ
local captured_cmd = nil
local orig_rpc_start = vim.lsp.rpc.start
vim.lsp.rpc.start = function(cmd) captured_cmd = cmd; return {} end
templ_lsp.cmd({}, { root_dir = parent })
assert(vim.deep_equal(captured_cmd, { "templ", "lsp" }), vim.inspect(captured_cmd))

vim.secure.trust({ action = "allow", path = parent .. "/go.mod" })
vim.secure.trust({ action = "allow", path = child_mod .. "/go.mod" })
vim.secure.trust({ action = "allow", path = single .. "/go.mod" })
vim.secure.trust({ action = "allow", path = ws_mod .. "/go.mod" })

assert(go.dir_has_tool(parent, go.TEMPL_TOOL) == true)
assert(go.dir_has_tool(parent, "example.com/pkg/mytool/v2") == true)
assert(go.dir_has_tool(parent, "templ") == false)
assert(go.dir_has_tool(child_mod, go.TEMPL_TOOL) == false)
assert(go.dir_has_tool(single, go.TEMPL_TOOL) == true)
assert(go.dir_has_tool(parent .. "/child_git", go.TEMPL_TOOL) == false)

assert(go.dir_has_tool(ws_mod, go.TEMPL_TOOL) == false)
vim.secure.trust({ action = "allow", path = ws_root .. "/go.work" })
assert(go.dir_has_tool(ws_mod, go.TEMPL_TOOL) == true)

assert(go.find_tool_root(parent .. "/sub/page.templ", go.TEMPL_TOOL) == parent)
assert(go.find_tool_root(child_mod .. "/page.templ", go.TEMPL_TOOL) == nil)
assert(go.find_tool_root(nil, go.TEMPL_TOOL) == nil)
assert(go.find_tool_root("", go.TEMPL_TOOL) == nil)

local read_calls = 0
local orig_secure_read = vim.secure.read
vim.secure.read = function(...) read_calls = read_calls + 1; return orig_secure_read(...) end
local shared_ctx = { filename = parent .. "/sub/page.templ" }
assert(templ_fmt.command(nil, shared_ctx) == "go")
assert(vim.deep_equal(templ_fmt.prepend_args(nil, shared_ctx), { "tool", go.TEMPL_TOOL }))
assert(templ_fmt.cwd(nil, shared_ctx) == parent)
assert(read_calls == 1, "expected 1 cached secure.read call per ctx, got " .. tostring(read_calls))
vim.secure.read = orig_secure_read

local child_ctx = { filename = child_mod .. "/page.templ" }
assert(templ_fmt.command(nil, child_ctx) == "templ")
assert(vim.deep_equal(templ_fmt.prepend_args(nil, child_ctx), {}))
assert(templ_fmt.cwd(nil, child_ctx) == nil)

vim.cmd.edit(parent .. "/sub/page.templ")
local got_root = nil
templ_lsp.root_dir(0, function(dir) got_root = dir end)
assert(got_root == parent)
templ_lsp.cmd({}, { root_dir = parent })
assert(vim.deep_equal(captured_cmd, { "go", "tool", go.TEMPL_TOOL, "lsp" }))
templ_lsp.cmd({}, { root_dir = parent .. "/child_git" })
assert(vim.deep_equal(captured_cmd, { "templ", "lsp" }))
vim.lsp.rpc.start = orig_rpc_start
vim.system = orig_system
`, 30*time.Second,
		"XDG_STATE_HOME="+filepath.Join(tmp, "state"),
		"FMT_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/plugins/formatting.lua"),
		"LSP_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/plugins/lsp.lua"),
		"WORK_DIR="+tmp,
	)
}

func TestLintingRootGuardsAndOpenTofuTreesitter(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	tmp := testkit.RealTempDir(t)
	binDir := filepath.Join(tmp, "bin")
	for _, exe := range []string{"vale", "sqlfluff", "sqruff"} {
		testkit.WriteExecutable(t, filepath.Join(binDir, exe), "#!/bin/sh\nexit 0\n", 0o755)
	}
	for _, dir := range []string{"bare", "vale_proj/docs", "sql_proj/queries", "sqruff_proj/queries"} {
		if err := os.MkdirAll(filepath.Join(tmp, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for rel, content := range map[string]string{
		"bare/doc.md":         "hello\n",
		"vale_proj/.vale.ini": "",
		"sql_proj/.sqlfluff":  "",
		"sqruff_proj/.sqruff": "",
	} {
		if err := os.WriteFile(filepath.Join(tmp, rel), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	runLua(t, tmp, `
local raw = { vale = {}, sqlfluff = {}, sqruff = {} }
package.preload["lint"] = function() return { linters = raw } end
package.preload["lint.linters.tofu"] = function()
  return function() return { cmd = "tofu", args = { "-chdir=.", "validate", "-json" }, parser = function() end } end
end
local specs = dofile(vim.env.LINTING_CONFIG)
local opts = specs[1].opts({}, {})
local cases = {
  { name = "vale", inside = vim.env.WORK_DIR .. "/vale_proj/docs/a.md", root = vim.env.WORK_DIR .. "/vale_proj" },
  { name = "sqlfluff", inside = vim.env.WORK_DIR .. "/sql_proj/queries/a.sql", root = vim.env.WORK_DIR .. "/sql_proj" },
  { name = "sqruff", inside = vim.env.WORK_DIR .. "/sqruff_proj/queries/a.sql", root = vim.env.WORK_DIR .. "/sqruff_proj" },
}
for _, case in ipairs(cases) do
  local linter = opts.linters[case.name]
  assert(linter.condition({ filename = vim.env.WORK_DIR .. "/bare/doc.md" }) == false)
  assert(raw[case.name].cwd == nil)
  assert(linter.condition({ filename = case.inside }) == true)
  assert(raw[case.name].cwd == case.root)
end

local ts_specs = dofile(vim.env.TS_CONFIG)
local ts_opts = ts_specs[1].opts({}, { ensure_installed = { "lua", "tsx" } })
for _, lang in ipairs({ "hcl", "kdl", "templ", "terraform" }) do
  assert(vim.list_contains(ts_opts.ensure_installed, lang), "missing treesitter parser: " .. lang)
end
assert(not vim.list_contains(ts_opts.ensure_installed, "tsx"), "retired tsx parser remained")
`, 30*time.Second,
		"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"LINTING_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/plugins/linting.lua"),
		"TS_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/plugins/treesitter.lua"),
		"WORK_DIR="+tmp,
	)
}
