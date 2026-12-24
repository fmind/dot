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
	for _, exe := range []string{"dlv", "golangci-lint", "stylua"} {
		testkit.WriteExecutable(t, filepath.Join(binDir, exe), "#!/bin/sh\nexit 0\n", 0o755)
	}
	runLua(t, tmp, `
local mason_specs = dofile(vim.env.MASON_CONFIG)
local mason_opts = mason_specs[1].opts({}, {
  ensure_installed = { "gopls", "delve", "stylua", "shfmt", "shellcheck", "gofumpt", "goimports", "gomodifytags", "impl", "golangci-lint" },
})
assert(
  vim.deep_equal(mason_opts.ensure_installed, { "gopls", "delve", "stylua", "shfmt", "shellcheck" }),
  vim.inspect(mason_opts.ensure_installed)
)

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

local lint_linters = setmetatable({}, {
  __index = function(_, key)
    if key == "golangcilint" then
      error("linting.lua must not read lint.linters.golangcilint eagerly")
    end
    return nil
  end,
})
package.preload["lint"] = function() return { linters = lint_linters } end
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
vim.bo.modified = true
assert(gci.condition({ filename = vim.env.WORK_DIR .. "/mod/main.go" }) == false, "golangcilint must skip modified buffers")
vim.bo.modified = false
assert(gci.condition({ filename = vim.env.WORK_DIR .. "/mod/main.go" }) == true, "golangcilint must run on unmodified buffers")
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
  vim.bo.modified = true
  assert(linter.condition({ filename = case.inside }) == true, case.name .. " must still lint modified buffers")
  vim.bo.modified = false
end

local registered = {}
local orig_ft_add = vim.filetype.add
vim.filetype.add = function(spec)
  registered[#registered + 1] = spec
  return orig_ft_add(spec)
end
local ts_specs = dofile(vim.env.TS_CONFIG)
vim.filetype.add = orig_ft_add
assert(vim.filetype.match({ filename = "a.tofu" }) == "opentofu", "treesitter.lua must register .tofu")
for _, spec in ipairs(registered) do
  local ext = spec.extension or {}
  assert(ext.mermaid == nil and ext.mmd == nil, "treesitter.lua must not re-register built-in mermaid/mmd filetypes")
end
local ts_opts = ts_specs[1].opts({}, { ensure_installed = { "lua", "tsx" } })
for _, lang in ipairs({ "hcl", "kdl", "sql", "terraform" }) do
  assert(vim.list_contains(ts_opts.ensure_installed, lang), "missing treesitter parser: " .. lang)
end
assert(not vim.list_contains(ts_opts.ensure_installed, "tsx"), "retired tsx parser remained")

local lazyvim = vim.json.decode(table.concat(vim.fn.readfile(vim.env.LAZYVIM_JSON), "\n"))
local extras = lazyvim.extras or {}
for _, dropped in ipairs({
  "lazyvim.plugins.extras.coding.yanky",
  "lazyvim.plugins.extras.dap.core",
  "lazyvim.plugins.extras.editor.refactoring",
  "lazyvim.plugins.extras.lang.sql",
  "lazyvim.plugins.extras.test.core",
}) do
  assert(not vim.list_contains(extras, dropped), "dropped extra remained in lazyvim.json: " .. dropped)
end
local py_specs = dofile(vim.env.PYTHON_CONFIG)
assert(
  #py_specs == 1 and py_specs[1][1] == "linux-cultist/venv-selector.nvim" and py_specs[1].enabled == false,
  "python.lua must keep only disabled venv-selector.nvim: " .. vim.inspect(py_specs)
)
`, 30*time.Second,
		"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"LINTING_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/plugins/linting.lua"),
		"TS_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/plugins/treesitter.lua"),
		"LAZYVIM_JSON="+filepath.Join(root, "dot_config/nvim/lazyvim.json"),
		"PYTHON_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/plugins/python.lua"),
		"WORK_DIR="+tmp,
	)
}

func TestMiseShimAwareToolDetection(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	tmp := testkit.RealTempDir(t)
	shimDir := filepath.Join(tmp, "data/mise/shims")
	fallbackDir := filepath.Join(tmp, "fallback")
	shadowDir := filepath.Join(tmp, "shadow")
	realBinDir := filepath.Join(tmp, "real_bin")
	valeDir := filepath.Join(tmp, "vale_proj")
	for _, dir := range []string{shimDir, fallbackDir, shadowDir, realBinDir, valeDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, bin := range []string{"vale", "dprint", "sqlfluff", "sqruff", "golangci-lint", "tofu"} {
		testkit.WriteExecutable(t, filepath.Join(shimDir, bin), "#!/bin/sh\nexit 1\n", 0o755)
	}
	testkit.WriteExecutable(t, filepath.Join(fallbackDir, "vale"), "#!/bin/sh\nexit 0\n", 0o755)
	for _, bin := range []string{"dprint", "sqlfluff", "sqruff", "golangci-lint", "tofu"} {
		testkit.WriteExecutable(t, filepath.Join(shadowDir, bin), "#!/bin/sh\nexit 0\n", 0o755)
	}
	testkit.WriteExecutable(t, filepath.Join(realBinDir, "vale"), "#!/bin/sh\nexit 0\n", 0o755)
	if err := os.WriteFile(filepath.Join(valeDir, ".vale.ini"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(valeDir, "doc.md"), []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runLua(t, tmp, `
local tools = require("config.tools")
package.preload["conform.util"] = function()
  return { root_file = function() return function() return nil end end }
end
local raw_linters = { vale = {} }
package.preload["lint"] = function() return { linters = raw_linters } end
local fmt_opts = dofile(vim.env.FMT_CONFIG)[1].opts({}, {})
local lint_opts = dofile(vim.env.LINTING_CONFIG)[1].opts({}, {})
local vale_file = vim.env.WORK_DIR .. "/vale_proj/doc.md"
local any_ctx = { filename = vale_file }
local sep = vim.fn.has("win32") == 1 and ";" or ":"

vim.cmd.edit(vale_file)
vim.env.__MISE_SESSION = "active"
vim.env.PATH = vim.env.SHIM_DIR .. sep .. vim.env.FALLBACK_DIR
assert(tools.has_executable("dprint") == false, "dead mise shim must not count as executable in interactive session")
assert(tools.resolve_executable("dprint") == nil, "dead mise shim must resolve to nil")
assert(tools.has_executable("vale") == true, "shim with fallback binary later on PATH must count as executable")
assert(tools.resolve_executable("vale") == vim.fs.normalize(vim.env.FALLBACK_DIR .. "/vale"), "must resolve fallback binary past shim")

assert(lint_opts.linters.vale.condition({ filename = vale_file }) == true, "vale must enable via fallback binary")
assert(raw_linters.vale.cmd == vim.fs.normalize(vim.env.FALLBACK_DIR .. "/vale"), "vale cmd must bypass dead shim")

vim.env.PATH = vim.env.SHIM_DIR
for _, spec in ipairs({
  { "dprint", "dprint" },
  { "sqlfluff", "sqlfluff" },
  { "sqruff", "sqruff" },
  { "golangci-lint", "golangci-lint" },
  { "tofu_fmt", "tofu" },
}) do
  local f = fmt_opts.formatters[spec[1] ]
  assert(type(f) == "table" and type(f.condition) == "function", spec[1] .. " must define condition")
  assert(f.condition(nil, any_ctx) == false, spec[1] .. " must skip dead mise shim")
end

vim.env.PATH = vim.env.SHIM_DIR .. sep .. vim.env.SHADOW_DIR
for _, spec in ipairs({
  { "dprint", "dprint" },
  { "sqlfluff", "sqlfluff" },
  { "sqruff", "sqruff" },
  { "golangci-lint", "golangci-lint" },
  { "tofu_fmt", "tofu" },
}) do
  local f = fmt_opts.formatters[spec[1] ]
  assert(f.condition(nil, any_ctx) == true, spec[1] .. " must enable with fallback past shim")
  assert(f.command(nil, any_ctx) == vim.fs.normalize(vim.env.SHADOW_DIR .. "/" .. spec[2]), spec[1] .. " must execute resolved fallback path")
end

vim.env.__MISE_SESSION = ""
vim.env.PATH = vim.env.SHIM_DIR
assert(tools.has_executable("vale") == true, "non-interactive session must allow mise shims")

vim.env.__MISE_SESSION = "active"
vim.env.PATH = vim.env.REAL_BIN_DIR .. sep .. vim.env.SHIM_DIR
assert(tools.has_executable("vale") == true, "active install ahead of shim must count as executable")
assert(lint_opts.linters.vale.condition({ filename = vale_file }) == true, "vale must enable for active install")
assert(raw_linters.vale.cmd == vim.fs.normalize(vim.env.REAL_BIN_DIR .. "/vale"), "vale must execute active install")
`, 30*time.Second,
		"MISE_DATA_DIR="+filepath.Join(tmp, "data/mise"),
		"XDG_STATE_HOME="+filepath.Join(tmp, "state"),
		"SHIM_DIR="+shimDir,
		"FALLBACK_DIR="+fallbackDir,
		"SHADOW_DIR="+shadowDir,
		"REAL_BIN_DIR="+realBinDir,
		"FMT_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/plugins/formatting.lua"),
		"LINTING_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/plugins/linting.lua"),
		"WORK_DIR="+tmp,
	)
}
