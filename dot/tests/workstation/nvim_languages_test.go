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
  ensure_installed = { "gopls", "delve", "stylua", "shfmt", "shellcheck", "gofumpt", "goimports", "golangci-lint" },
})
assert(
  vim.deep_equal(mason_opts.ensure_installed, { "gopls", "delve", "stylua" }),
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
assert(vim.deep_equal(fmt_opts.formatters.dprint, { require_cwd = true }), "dprint override must only set require_cwd")
assert(fmt_opts.formatters.dprint.command == nil, "dprint override must not clobber upstream command")
assert(vim.deep_equal(fmt_opts.formatters.shfmt, { prepend_args = { "-s" } }), "shfmt override must prepend -s")
assert(vim.deep_equal(fmt_opts.formatters_by_ft.python, { "ruff_organize_imports", "ruff_format" }))
assert(vim.deep_equal(fmt_opts.formatters_by_ft.go, { "golangci-lint", lsp_format = "fallback" }))
assert(vim.deep_equal(fmt_opts.formatters_by_ft.opentofu, { "tofu_fmt" }))
assert(vim.deep_equal(fmt_opts.formatters_by_ft.tf, { "tofu_fmt" }))
local gci_fmt = fmt_opts.formatters["golangci-lint"]
assert(type(gci_fmt) == "table" and gci_fmt.require_cwd == true, "golangci-lint formatter must require_cwd")
assert(gci_fmt.cwd(nil, { filename = vim.env.WORK_DIR .. "/mod_with_cfg/sub/a.go" }) == vim.env.WORK_DIR .. "/mod_with_cfg")
assert(gci_fmt.cwd(nil, { filename = vim.env.WORK_DIR .. "/mod/main.go" }) == nil)

package.loaded["lint"] = { linters = {} }
local lint_specs = dofile(vim.env.LINTING_CONFIG)
local lint_opts = lint_specs[1].opts({}, {})
assert(lint_opts.linters.golangcilint == nil, "linting.lua must not register golangcilint")
assert(lint_opts.linters_by_ft.go == nil, "linting.lua must leave Go diagnostics to gopls")
assert(lint_opts.linters_by_ft.markdown ~= lint_opts.linters_by_ft.typst, "linters_by_ft entries must not alias one table")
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
	for _, exe := range []string{"vale"} {
		testkit.WriteExecutable(t, filepath.Join(binDir, exe), "#!/bin/sh\nexit 0\n", 0o755)
	}
	for _, dir := range []string{"bare", "vale_proj/docs"} {
		if err := os.MkdirAll(filepath.Join(tmp, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for rel, content := range map[string]string{
		"bare/doc.md":         "hello\n",
		"vale_proj/.vale.ini": "",
	} {
		if err := os.WriteFile(filepath.Join(tmp, rel), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	runLua(t, tmp, `
local raw = { vale = {} }
package.loaded["lint"] = { linters = raw }
local specs = dofile(vim.env.LINTING_CONFIG)
local opts = specs[1].opts({}, {})
local vale = opts.linters.vale
assert(vale.condition({ filename = vim.env.WORK_DIR .. "/bare/doc.md" }) == false)
assert(raw.vale.cwd == nil)
vim.cmd.cd(vim.env.WORK_DIR .. "/vale_proj")
assert(vale.condition({ filename = "" }) == false, "vale must skip unnamed buffers")
assert(raw.vale.cwd == nil)
vim.bo.buftype = "nofile"
assert(vale.condition({ filename = vim.env.WORK_DIR .. "/vale_proj/docs/a.md" }) == false, "vale must skip non-file buffers")
vim.bo.buftype = ""
assert(vale.condition({ filename = vim.env.WORK_DIR .. "/vale_proj/docs/a.md" }) == true)
assert(raw.vale.cwd == vim.env.WORK_DIR .. "/vale_proj")
vim.bo.modified = true
assert(vale.condition({ filename = vim.env.WORK_DIR .. "/vale_proj/docs/a.md" }) == true, "vale must still lint modified buffers")
vim.bo.modified = false

local registered = {}
local orig_ft_add = vim.filetype.add
vim.filetype.add = function(spec)
  registered[#registered + 1] = spec
  return orig_ft_add(spec)
end
local ts_specs = dofile(vim.env.TS_CONFIG)
vim.filetype.add = orig_ft_add
assert(vim.filetype.match({ filename = "a.tf" }) == "terraform", "treesitter.lua must map .tf to terraform")
assert(vim.filetype.match({ filename = "a.tofu" }) == "opentofu", "treesitter.lua must register .tofu")
assert(vim.treesitter.language.get_lang("opentofu") == "terraform", "opentofu must use terraform parser")
assert(vim.treesitter.language.get_lang("opentofu-vars") == "terraform", "opentofu-vars must use terraform parser")
for _, spec in ipairs(registered) do
  local ext = spec.extension or {}
  assert(ext.mermaid == nil and ext.mmd == nil, "treesitter.lua must not re-register built-in mermaid/mmd filetypes")
end
local ts_opts = ts_specs[1].opts({}, { ensure_installed = { "lua" } })
for _, lang in ipairs({ "hcl", "kdl", "mermaid", "sql", "terraform" }) do
  assert(vim.list_contains(ts_opts.ensure_installed, lang), "missing treesitter parser: " .. lang)
end

local lsp_specs = dofile(vim.env.LSP_CONFIG)
local found_venv_disabled = false
for _, spec in ipairs(lsp_specs) do
  if spec[1] == "linux-cultist/venv-selector.nvim" and spec.enabled == false then
    found_venv_disabled = true
  end
end
assert(found_venv_disabled, "lsp.lua must disable venv-selector.nvim")
`, 30*time.Second,
		"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"LINTING_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/plugins/linting.lua"),
		"TS_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/plugins/treesitter.lua"),
		"LSP_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/plugins/lsp.lua"),
		"WORK_DIR="+tmp,
	)
}

func TestMiseShimAwareToolDetection(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	tmp := testkit.RealTempDir(t)
	shimDir := filepath.Join(tmp, "data/mise/shims")
	fallbackDir := filepath.Join(tmp, "fallback")
	realBinDir := filepath.Join(tmp, "real_bin")
	for _, dir := range []string{shimDir, fallbackDir, realBinDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, bin := range []string{"stylua", "dprint", "tofu"} {
		testkit.WriteExecutable(t, filepath.Join(shimDir, bin), "#!/bin/sh\nexit 1\n", 0o755)
	}
	for _, bin := range []string{"stylua", "dprint"} {
		testkit.WriteExecutable(t, filepath.Join(fallbackDir, bin), "#!/bin/sh\nexit 0\n", 0o755)
	}
	testkit.WriteExecutable(t, filepath.Join(realBinDir, "stylua"), "#!/bin/sh\nexit 0\n", 0o755)

	t.Run("interactive-prunes-shims", func(t *testing.T) {
		t.Parallel()
		runDir := testkit.RealTempDir(t)
		runLua(t, runDir, `
local sep = vim.fn.has("win32") == 1 and ";" or ":"
vim.env.__MISE_SESSION = "active"
vim.env.PATH = vim.env.REAL_BIN_DIR .. sep .. vim.env.SHIM_DIR .. sep .. vim.env.FALLBACK_DIR
dofile(vim.env.OPTIONS_CONFIG)
assert(vim.fn.exepath("stylua") == vim.fs.normalize(vim.env.REAL_BIN_DIR .. "/stylua"), "active install must stay ahead of fallback")
assert(vim.fn.exepath("dprint") == vim.fs.normalize(vim.env.FALLBACK_DIR .. "/dprint"), "dead shim must fall through to fallback")
assert(vim.fn.executable("tofu") == 0, "dead shim with no fallback must be unavailable")
assert(not vim.env.PATH:find(vim.env.SHIM_DIR, 1, true), "SHIM_DIR must be pruned in interactive session")
`, 30*time.Second,
			"MISE_DATA_DIR="+filepath.Join(tmp, "data/mise"),
			"XDG_STATE_HOME="+filepath.Join(runDir, "state"),
			"SHIM_DIR="+shimDir,
			"FALLBACK_DIR="+fallbackDir,
			"REAL_BIN_DIR="+realBinDir,
			"OPTIONS_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/config/options.lua"),
		)
	})

	t.Run("non-interactive-keeps-shims", func(t *testing.T) {
		t.Parallel()
		runDir := testkit.RealTempDir(t)
		runLua(t, runDir, `
vim.env.__MISE_SESSION = ""
vim.env.PATH = vim.env.SHIM_DIR
dofile(vim.env.OPTIONS_CONFIG)
assert(vim.fn.executable("tofu") == 1, "non-interactive session must keep mise shims")
assert(vim.fn.exepath("tofu") == vim.fs.normalize(vim.env.SHIM_DIR .. "/tofu"))
`, 30*time.Second,
			"MISE_DATA_DIR="+filepath.Join(tmp, "data/mise"),
			"XDG_STATE_HOME="+filepath.Join(runDir, "state"),
			"SHIM_DIR="+shimDir,
			"OPTIONS_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/config/options.lua"),
		)
	})
}
