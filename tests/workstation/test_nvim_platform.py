"""Exercise editor clipboard selection, Python LSP, repository review state, and list editing."""

import os
import shutil
import socket
import subprocess
import tempfile
from pathlib import Path

import pytest

from repo_helpers import ROOT, native_binary


def run_lua(tmp_path: Path, script: str, *, timeout: int = 30, **variables: str) -> None:
    nvim = native_binary("nvim")
    assert nvim, "Neovim is required by the repository gate"
    probe = tmp_path / "probe.lua"
    # TEST_KERNEL fakes the kernel release, which tells Android's Linux terminal VM apart.
    probe.write_text(
        f'package.path = "{ROOT / "dot_config/nvim/lua"}/?.lua;" .. package.path\n'
        "local release = vim.env.TEST_KERNEL\n"
        "if release then\n"
        "  local uname = vim.uv.os_uname\n"
        "  vim.uv.os_uname = function() local info = uname(); info.release = release; return info end\n"
        "end\n"
        "local ok, err = pcall(function()\n"
        + script
        + '\nend)\nif not ok then io.stderr:write(tostring(err) .. "\\n"); vim.cmd.cquit() end\nvim.cmd.qa()\n'
    )
    environment = {
        **os.environ,
        "XDG_CONFIG_HOME": str(tmp_path / "config"),
        "XDG_DATA_HOME": str(tmp_path / "data"),
        "XDG_STATE_HOME": str(tmp_path / "state"),
        "XDG_CACHE_HOME": str(tmp_path / "cache"),
        **variables,
    }
    result = subprocess.run(
        [nvim, "--headless", "-u", "NONE", "-i", "NONE", "-l", str(probe)],
        cwd=tmp_path,
        env=environment,
        capture_output=True,
        text=True,
        timeout=timeout,
        check=False,
    )
    assert result.returncode == 0, result.stdout + result.stderr


LINUX_KERNEL = "6.12.99-generic-fixture"
ANDROID_KERNEL = "6.12.93-android16-6-fixture"


@pytest.mark.parametrize(
    ("platform", "display", "kernel"),
    [
        ("linux", "", LINUX_KERNEL),
        ("linux", ":0", LINUX_KERNEL),
        ("linux", ":0", ANDROID_KERNEL),
        ("mac", ":0", LINUX_KERNEL),
    ],
    ids=["linux-wayland", "wayland-desktop", "android-vm-wayland", "mac"],
)
def test_clipboard_keeps_native_wayland_selection(tmp_path: Path, platform: str, display: str, kernel: str) -> None:
    binary = tmp_path / "bin"
    binary.mkdir()
    for tool in ("xclip", "wl-copy", "wl-paste"):
        path = binary / tool
        path.write_text("#!/bin/sh\nexit 0\n")
        path.chmod(0o755)
    # Use a short directory so the Unix socket path stays below the 108-byte sun_path limit.
    with tempfile.TemporaryDirectory(prefix="wl-") as runtime_dir, socket.socket(socket.AF_UNIX) as sock:
        sock.bind(os.path.join(runtime_dir, "wayland-fixture"))
        run_lua(
            tmp_path,
            """
local has = vim.fn.has
vim.fn.has = function(feature)
  if feature == "linux" or feature == "mac" then return feature == vim.env.TEST_PLATFORM and 1 or 0 end
  return has(feature)
end
dofile(vim.env.OPTIONS_CONFIG)
assert(vim.g.clipboard == nil, "configuration overrode the native clipboard provider")
-- Neovim's Vimscript provider calls the real has('mac'), so only a Linux host reaches Wayland.
if vim.env.TEST_PLATFORM == "linux" and has("linux") == 1 then
  assert(vim.fn["provider#clipboard#Executable"]() == "wl-copy", "Wayland provider was lost")
end
""",
            PATH=f"{binary}:{os.environ['PATH']}",
            DISPLAY=display,
            XDG_RUNTIME_DIR=runtime_dir,
            WAYLAND_DISPLAY="wayland-fixture",
            TEST_KERNEL=kernel,
            TEST_PLATFORM=platform,
            OPTIONS_CONFIG=str(ROOT / "dot_config/nvim/lua/config/options.lua"),
        )


@pytest.mark.parametrize(
    ("display", "kernel", "wayland", "ssh", "tmux", "expected"),
    [
        ("", LINUX_KERNEL, "", "", "", "osc52-write"),
        (":0", ANDROID_KERNEL, "", "", "", "osc52-write"),
        (":0", ANDROID_KERNEL, "wayland-proxy-0", "", "", "osc52-write"),
        (":0", LINUX_KERNEL, "", "", "", "xclip"),
        (":0", LINUX_KERNEL, "wayland-missing", "", "", "xclip"),
        ("", LINUX_KERNEL, "", "10.0.0.1 1 10.0.0.2 22", "", "none"),
        ("", LINUX_KERNEL, "", "", "tmux-socket,1,0", "none"),
    ],
    ids=[
        "no-display",
        "android-vm",
        "android-vm-missing-wayland",
        "x11-desktop",
        "x11-missing-wayland",
        "ssh",
        "tmux",
    ],
)
def test_linux_without_wayland_uses_xclip_on_x11_else_osc52_outside_ssh_and_tmux(
    tmp_path: Path, display: str, kernel: str, wayland: str, ssh: str, tmux: str, expected: str
) -> None:
    binary = tmp_path / "bin"
    binary.mkdir()
    (binary / "xclip").write_text("#!/bin/sh\nexit 0\n")
    (binary / "xclip").chmod(0o755)
    run_lua(
        tmp_path,
        """
vim.fn.has = function(feature) return feature == "linux" and 1 or 0 end
local sent
package.preload["vim.ui.clipboard.osc52"] = function()
  return { copy = function(reg) return function(lines, regtype) sent = { reg, lines, regtype } end end }
end
dofile(vim.env.OPTIONS_CONFIG)
if vim.env.EXPECTED == "none" then
  assert(vim.g.clipboard == nil, "SSH and tmux must keep Neovim's own clipboard providers")
  return
end
if vim.env.EXPECTED == "xclip" then
  assert(vim.g.clipboard.name == "xclip", "an X11 desktop should keep xclip for paste from other apps")
  return
end
assert(vim.g.clipboard.name == vim.env.EXPECTED, "OSC 52 provider not installed")
vim.g.clipboard.copy["+"]({ "x" }, "V")
assert(sent[1] == "+" and sent[2][1] == "x" and sent[3] == "V", "OSC 52 sequence not emitted")
assert(vim.deep_equal(vim.g.clipboard.paste["+"](), { { "x" }, "V" }), "paste cache lost yank or regtype")
assert(vim.deep_equal(vim.g.clipboard.paste["*"](), { {}, "v" }), "primary selection must stay separate")
""",
        PATH=f"{binary}:{os.environ['PATH']}",
        DISPLAY=display,
        TEST_KERNEL=kernel,
        XDG_RUNTIME_DIR=str(tmp_path),
        WAYLAND_DISPLAY=wayland,
        SSH_CONNECTION=ssh,
        TMUX=tmux,
        EXPECTED=expected,
        OPTIONS_CONFIG=str(ROOT / "dot_config/nvim/lua/config/options.lua"),
    )


def test_branch_review_toggles_buffers_from_independent_repositories(tmp_path: Path) -> None:
    run_lua(
        tmp_path,
        """
local toggle
vim.keymap.set = function(_, key, callback)
  if key == "<leader>gm" then toggle = callback end
end
Snacks = { notify = { info = function() end, warn = function(message) error(message) end } }
local buffers = { vim.api.nvim_get_current_buf(), vim.api.nvim_create_buf(true, false) }
local bases = { [buffers[1]] = "aaaaaaaa", [buffers[2]] = "bbbbbbbb" }
local comparisons = {}
LazyVim = { root = { git = function() return bases[vim.api.nvim_get_current_buf()] end } }
vim.system = function(args, opts)
  return { wait = function()
    return { code = 0, stdout = args[2] == "merge-base" and opts.cwd or "origin/main" }
  end }
end
package.preload.gitsigns = function()
  return {
    change_base = function(base, global)
      local selected = global and buffers or { vim.api.nvim_get_current_buf() }
      for _, buf in ipairs(selected) do
        assert(base == bases[buf], "commit from another repository applied to this buffer")
        comparisons[buf] = base
      end
    end,
    reset_base = function(global)
      local selected = global and buffers or { vim.api.nvim_get_current_buf() }
      for _, buf in ipairs(selected) do comparisons[buf] = nil end
    end,
  }
end
dofile(vim.env.KEYMAP_CONFIG)
assert(toggle, "branch review mapping is missing")
toggle()
assert(comparisons[buffers[1]] == bases[buffers[1]] and comparisons[buffers[2]] == nil)
vim.api.nvim_set_current_buf(buffers[2])
toggle()
assert(comparisons[buffers[1]] == bases[buffers[1]] and comparisons[buffers[2]] == bases[buffers[2]])
toggle()
assert(comparisons[buffers[1]] == bases[buffers[1]] and comparisons[buffers[2]] == nil)
vim.api.nvim_set_current_buf(buffers[1])
toggle()
assert(comparisons[buffers[1]] == nil and comparisons[buffers[2]] == nil)
""",
        KEYMAP_CONFIG=str(ROOT / "dot_config/nvim/lua/config/keymaps.lua"),
    )


def test_enter_continues_lists_in_prose_buffers_in_typeahead_order(tmp_path: Path) -> None:
    run_lua(
        tmp_path,
        """
vim.cmd("filetype plugin indent on")
-- Mirror LazyVim: comment leaders continue on <CR>, and Markdown keeps a 2-space indent.
vim.o.formatoptions = "jcroqlnt"
vim.g.markdown_recommended_style = 0
vim.o.expandtab, vim.o.shiftwidth = true, 2
dofile(vim.env.AUTOCMD_CONFIG)
local function expect(keys, want)
  vim.api.nvim_buf_set_lines(0, 0, -1, false, {})
  -- One feed puts every key in typeahead at once, like a macro or :normal.
  vim.api.nvim_feedkeys(vim.api.nvim_replace_termcodes("i" .. keys .. "<Esc>", true, false, true), "xt", false)
  local got = vim.api.nvim_buf_get_lines(0, 0, -1, false)
  assert(vim.deep_equal(got, want), vim.bo.filetype .. ": " .. keys .. " produced " .. vim.inspect(got))
end
-- The unnamed startup buffer predates the configuration, as with LazyVim's lazy loading.
for _, open in ipairs({ "", "edit list.md", "edit notes.txt", "edit COMMIT_EDITMSG" }) do
  if open ~= "" then
    vim.cmd(open)
  end
  expect("- top<CR>second<CR><C-t>nested<CR>deeper<CR><CR>back<CR><CR>after",
    { "- top", "- second", "  - nested", "  - deeper", "- back", "after" })
  expect("9. nine<CR>ten", { "9. nine", "10. ten" })
  expect("- [x] done<CR>todo", { "- [x] done", "- [ ] todo" })
  expect("plain<CR>line", { "plain", "line" })
  expect("- split<Left><Left><CR>", { "- spl", "- it" })
  expect("- x<Home><CR>", { "", "- x" })
  vim.bo.modified = false
end
""",
        AUTOCMD_CONFIG=str(ROOT / "dot_config/nvim/lua/config/autocmds.lua"),
    )


def test_secret_buffer_autocmd_disables_persistence_for_secrets_only(tmp_path: Path) -> None:
    run_lua(
        tmp_path,
        """
vim.o.swapfile = true
vim.o.backup = true
vim.o.writebackup = true
vim.o.undofile = true
vim.o.modeline = true
vim.o.shada = "!,'100,<50,s10,h"
dofile(vim.env.AUTOCMD_CONFIG)

-- Safe files must preserve persistence options and shada.
for _, safe in ipairs({ ".env.example", "id_ed25519.pub", "app.py" }) do
  vim.cmd.edit(vim.env.WORK_DIR .. "/" .. safe)
  assert(vim.bo.swapfile == true, safe .. " disabled swapfile")
  assert(vim.bo.undofile == true, safe .. " disabled undofile")
  assert(vim.o.shada ~= "", safe .. " cleared shada")
end

-- Secret paths must disable all local persistence and clear shada.
for _, secret in ipairs({
  ".env",
  ".env.production",
  ".config/dot/secrets/API_KEY",
  ".config/gws/.encryption_key",
  ".config/gws-personal/.encryption_key",
  ".config/gh/hosts.yml",
  ".pi/agent/auth.json",
  ".pi/agent/mcp-auth.json",
  ".sonar/sonarqube-cli/tokens.json",
  ".private.fish",
  "tls.key",
}) do
  vim.o.backup = true
  vim.o.writebackup = true
  vim.o.shada = "!,'100,<50,s10,h"
  vim.cmd.edit(vim.env.WORK_DIR .. "/" .. secret)
  assert(vim.bo.swapfile == false, secret .. " kept swapfile")
  assert(vim.o.backup == false, secret .. " kept backup")
  assert(vim.o.writebackup == false, secret .. " kept writebackup")
  assert(vim.bo.undofile == false, secret .. " kept undofile")
  assert(vim.bo.modeline == false, secret .. " kept modeline")
  assert(vim.o.shada == "", secret .. " kept shada")
end
""",
        AUTOCMD_CONFIG=str(ROOT / "dot_config/nvim/lua/config/autocmds.lua"),
        WORK_DIR=str(tmp_path),
    )


def test_lazy_bootstrap_pins_exact_commit_from_lazy_lock_and_fails_closed(tmp_path: Path) -> None:
    nvim_cfg = tmp_path / "config" / "nvim"
    nvim_cfg.mkdir(parents=True)
    shutil.copyfile(ROOT / "dot_config/nvim/lazy-lock.json", nvim_cfg / "lazy-lock.json")
    run_lua(
        tmp_path,
        """
local calls = {}
local orig_system = vim.fn.system
vim.fn.system = function(cmd)
  table.insert(calls, cmd)
  return ""
end
package.preload.lazy = function() return { setup = function() end } end
dofile(vim.env.LAZY_CONFIG)
vim.fn.system = orig_system
assert(#calls == 2, "expected clone + detached checkout, got " .. tostring(#calls))
assert(calls[1][1] == "git" and calls[1][2] == "clone" and calls[1][4] == "--no-checkout")
assert(calls[2][1] == "git" and calls[2][4] == "checkout" and calls[2][5] == "--detach")
assert(calls[2][6]:match("^[0-9a-f]+$") and #calls[2][6] == 40, "expected 40-char commit SHA")
""",
        LAZY_CONFIG=str(ROOT / "dot_config/nvim/lua/config/lazy.lua"),
    )

    bad_dir = tmp_path / "bad"
    (bad_dir / "config" / "nvim").mkdir(parents=True)
    (bad_dir / "config" / "nvim" / "lazy-lock.json").write_text('{"lazy.nvim": {"commit": "main"}}\n', encoding="utf-8")
    nvim = native_binary("nvim")
    assert nvim
    probe = bad_dir / "probe.lua"
    probe.write_text("dofile(vim.env.LAZY_CONFIG)\n", encoding="utf-8")
    res = subprocess.run(
        [str(nvim), "--headless", "-u", "NONE", "-i", "NONE", "-l", str(probe)],
        env={
            **os.environ,
            "XDG_CONFIG_HOME": str(bad_dir / "config"),
            "XDG_DATA_HOME": str(bad_dir / "data"),
            "LAZY_CONFIG": str(ROOT / "dot_config/nvim/lua/config/lazy.lua"),
        },
        capture_output=True,
        text=True,
        timeout=30,
        check=False,
    )
    assert res.returncode == 1
    assert not (bad_dir / "data" / "nvim" / "lazy" / "lazy.nvim").exists()


def test_ty_refreshes_imports_changed_outside_the_editor(tmp_path: Path) -> None:
    ty = native_binary("ty")
    assert ty, "ty is required by the repository gate"
    (tmp_path / "pyproject.toml").write_text('[project]\nname = "lsp-fixture"\nversion = "0.0.0"\n')
    (tmp_path / "dependency.py").write_text('value: str = "wrong"\n')
    (tmp_path / "main.py").write_text("from dependency import value\nresult: int = value\n")
    run_lua(
        tmp_path,
        """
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
-- Change an unopened dependency without sending didChange from a buffer.
vim.fn.writefile({ "value: int = 42" }, vim.env.LSP_PROJECT .. "/dependency.py")
assert(vim.wait(15000, function() return #type_errors() == 0 end, 50),
  "ty kept stale diagnostics after the dependency changed on disk")
vim.lsp.stop_client(vim.lsp.get_clients())
""",
        timeout=40,
        LSP_CONFIG=str(ROOT / "dot_config/nvim/lua/plugins/lsp.lua"),
        TY_EXECUTABLE=str(ty),
        LSP_PROJECT=str(tmp_path),
    )


def test_linting_tofu_preserves_cmd_and_parser_after_lazyvim_merge(tmp_path: Path) -> None:
    run_lua(
        tmp_path,
        """
package.preload["lint.linters.tofu"] = function()
  return function()
    return {
      cmd = "tofu",
      args = { "-chdir=.", "validate", "-json" },
      parser = function() return {} end,
    }
  end
end
local specs = dofile(vim.env.LINTING_CONFIG)
local opts = specs[1].opts({}, {})
local tofu = opts.linters.tofu
assert(type(tofu) == "table", "tofu linter must be a complete table, not a partial override")
assert(tofu.cmd == "tofu", "tofu linter lost cmd")
assert(type(tofu.parser) == "function", "tofu linter lost parser")
assert(type(tofu.condition) == "function", "tofu linter lost condition")
assert(type(tofu.args) == "table" and type(tofu.args[1]) == "function", "tofu linter lost dynamic -chdir arg")
""",
        LINTING_CONFIG=str(ROOT / "dot_config/nvim/lua/plugins/linting.lua"),
    )


def test_go_mason_lsp_formatting_and_linting_guards(tmp_path: Path) -> None:
    (tmp_path / "outside.go").write_text("package main\n", encoding="utf-8")
    mod_dir = tmp_path / "mod"
    mod_dir.mkdir()
    (mod_dir / "go.mod").write_text("module example.com/demo\n\ngo 1.27\n", encoding="utf-8")
    (mod_dir / "main.go").write_text("package main\n", encoding="utf-8")
    mod_cfg_dir = tmp_path / "mod_with_cfg"
    (mod_cfg_dir / "sub").mkdir(parents=True)
    (mod_cfg_dir / "go.mod").write_text("module example.com/cfgdemo\n\ngo 1.27\n", encoding="utf-8")
    (mod_cfg_dir / ".golangci.yml").write_text('version: "2"\n', encoding="utf-8")
    (mod_cfg_dir / "sub" / "a.go").write_text("package sub\n", encoding="utf-8")

    bin_dir = tmp_path / "bin"
    bin_dir.mkdir()
    for exe in ("dlv", "golangci-lint"):
        p = bin_dir / exe
        p.write_text("#!/bin/sh\nexit 0\n", encoding="utf-8")
        p.chmod(0o755)

    run_lua(
        tmp_path,
        """
-- mason.lua skips redundant Go formatters and maps delve -> dlv.
local mason_specs = dofile(vim.env.MASON_CONFIG)
local mason_opts = mason_specs[1].opts({}, {
  ensure_installed = { "gopls", "delve", "gofumpt", "goimports", "gomodifytags", "impl", "golangci-lint" },
})
assert(vim.deep_equal(mason_opts.ensure_installed, { "gopls" }), vim.inspect(mason_opts.ensure_installed))

-- lsp.lua refuses gopls outside go.mod and attaches inside go.mod.
local lsp_specs = dofile(vim.env.LSP_CONFIG)
local gopls_root = lsp_specs[1].opts.servers.gopls.root_dir
local attached = nil
vim.cmd.edit(vim.env.WORK_DIR .. "/outside.go")
gopls_root(0, function(dir) attached = dir end)
assert(attached == nil, "gopls attached outside go.mod")
vim.cmd.edit(vim.env.WORK_DIR .. "/mod/main.go")
gopls_root(0, function(dir) attached = dir end)
assert(attached == vim.env.WORK_DIR .. "/mod", "gopls did not attach at go.mod")

-- formatting.lua sets golangci-lint cwd to .golangci.* with LSP fallback for config-less modules.
package.preload["conform.util"] = function()
  return {
    root_file = function(files)
      return function(_, ctx)
        return vim.fs.root(ctx.filename, files)
      end
    end,
  }
end
local fmt_specs = dofile(vim.env.FMT_CONFIG)
local fmt_opts = fmt_specs[1].opts({}, {})
assert(vim.deep_equal(fmt_opts.formatters_by_ft.go, { "golangci-lint", lsp_format = "fallback" }))
local gci_fmt = fmt_opts.formatters["golangci-lint"]
assert(type(gci_fmt) == "table" and gci_fmt.require_cwd == true, "golangci-lint formatter must require_cwd")
assert(gci_fmt.cwd(nil, { filename = vim.env.WORK_DIR .. "/mod_with_cfg/sub/a.go" }) == vim.env.WORK_DIR .. "/mod_with_cfg")
assert(gci_fmt.cwd(nil, { filename = vim.env.WORK_DIR .. "/mod/main.go" }) == nil)
assert(vim.deep_equal(fmt_opts.formatters_by_ft.templ, { "templ" }))

-- linting.lua guards golangcilint behind executable + go.mod, sets cwd, and allows parallel runners.
local raw_gci = { cmd = "golangci-lint", args = { "--path-mode=abs", "PLACEHOLDER" } }
package.preload["lint"] = function()
  return { linters = { golangcilint = raw_gci } }
end
package.preload["lint.linters.tofu"] = function()
  return function() return { cmd = "tofu", args = { "-chdir=.", "validate", "-json" }, parser = function() end } end
end
local lint_specs = dofile(vim.env.LINTING_CONFIG)
local lint_opts = lint_specs[1].opts({}, {})
local gci = lint_opts.linters.golangcilint
assert(gci.condition({ filename = vim.env.WORK_DIR .. "/outside.go" }) == false)
assert(gci.condition({ filename = vim.env.WORK_DIR .. "/mod_with_cfg/sub/a.go" }) == true)
assert(gci.cwd == vim.env.WORK_DIR .. "/mod_with_cfg")
assert(raw_gci.cwd == vim.env.WORK_DIR .. "/mod_with_cfg")
local has_parallel = false
for i = 1, #gci.args - 1 do
  if gci.args[i] == "--allow-parallel-runners" then
    has_parallel = true
  end
end
assert(has_parallel, "golangcilint args missing --allow-parallel-runners: " .. vim.inspect(gci.args))
assert(gci.condition({ filename = vim.env.WORK_DIR .. "/mod/main.go" }) == true)
assert(gci.cwd == vim.env.WORK_DIR .. "/mod")
assert(raw_gci.cwd == vim.env.WORK_DIR .. "/mod")
assert(gci.args[#gci.args]() == vim.env.WORK_DIR .. "/mod")
""",
        PATH=f"{bin_dir}:{os.environ['PATH']}",
        MASON_CONFIG=str(ROOT / "dot_config/nvim/lua/plugins/mason.lua"),
        LSP_CONFIG=str(ROOT / "dot_config/nvim/lua/plugins/lsp.lua"),
        FMT_CONFIG=str(ROOT / "dot_config/nvim/lua/plugins/formatting.lua"),
        LINTING_CONFIG=str(ROOT / "dot_config/nvim/lua/plugins/linting.lua"),
        WORK_DIR=str(tmp_path),
    )


def test_snacks_enables_open_fold_indicators_and_autocmds_restore_foldexpr(tmp_path: Path) -> None:
    run_lua(
        tmp_path,
        """
-- snacks.lua must enable open-fold indicators in the statuscolumn.
local specs = dofile(vim.env.SNACKS_CONFIG)
assert(specs[1].opts.statuscolumn.folds.open == true, "statuscolumn.folds.open must be true")

-- autocmds.lua must restore expr folding when entering a buffer stuck on foldmethod=indent.
vim.o.foldmethod = "indent"
vim.o.foldexpr = "0"
dofile(vim.env.AUTOCMD_CONFIG)

-- Case 1: LSP client supporting textDocument/foldingRange restores vim.lsp.foldexpr().
local lsp_buf = vim.api.nvim_create_buf(true, false)
vim.api.nvim_buf_set_name(lsp_buf, vim.env.WORK_DIR .. "/workflow.yml")
local orig_get_clients = vim.lsp.get_clients
vim.lsp.get_clients = function(filter)
  if filter and filter.bufnr == lsp_buf and filter.method == "textDocument/foldingRange" then
    return { { id = 1, name = "yamlls" } }
  end
  return {}
end
vim.api.nvim_set_current_buf(lsp_buf)
assert(vim.wo.foldmethod == "expr", "LSP buffer stayed on " .. vim.wo.foldmethod)
assert(vim.wo.foldexpr == "v:lua.vim.lsp.foldexpr()", "unexpected LSP foldexpr: " .. vim.wo.foldexpr)
assert(vim.go.foldmethod == "indent", "global foldmethod leaked: " .. vim.go.foldmethod)
assert(vim.go.foldexpr == "0", "global foldexpr leaked: " .. vim.go.foldexpr)

-- Case 2: Intentional local foldmethod = "manual" on the target window is never overridden.
local manual_buf = vim.api.nvim_create_buf(true, false)
vim.lsp.get_clients = function() return { { id = 1, name = "yamlls" } } end
vim.api.nvim_set_current_buf(manual_buf)
vim.wo[0][0].foldmethod = "manual"
vim.wo[0][0].foldexpr = "0"
vim.api.nvim_exec_autocmds("BufWinEnter", { buffer = manual_buf })
assert(vim.wo[0][0].foldmethod == "manual", "manual foldmethod was overwritten")

-- Case 3: Treesitter folds query + parser restores LazyVim.treesitter.foldexpr() when no LSP supports folding.
vim.lsp.get_clients = function() return {} end
local ts_buf = vim.api.nvim_create_buf(true, false)
vim.bo[ts_buf].filetype = "yaml"
local orig_get_lang = vim.treesitter.language.get_lang
local orig_query_get = vim.treesitter.query.get
local orig_get_parser = vim.treesitter.get_parser
vim.treesitter.language.get_lang = function(ft) return ft == "yaml" and "yaml" or nil end
vim.treesitter.query.get = function(lang, name) return (lang == "yaml" and name == "folds") and {} or nil end
vim.treesitter.get_parser = function(buf, lang) return (buf == ts_buf and lang == "yaml") and {} or nil end
vim.wo[0][0].foldmethod = "indent"
vim.wo[0][0].foldexpr = "0"
vim.api.nvim_set_current_buf(ts_buf)
assert(vim.wo[0][0].foldmethod == "expr", "Treesitter buffer stayed on " .. vim.wo[0][0].foldmethod)
assert(vim.wo[0][0].foldexpr == "v:lua.LazyVim.treesitter.foldexpr()", "unexpected TS foldexpr: " .. vim.wo[0][0].foldexpr)
assert(vim.go.foldmethod == "indent", "global foldmethod leaked after TS: " .. vim.go.foldmethod)
assert(vim.go.foldexpr == "0", "global foldexpr leaked after TS: " .. vim.go.foldexpr)

-- Case 4: Non-current window opened via nvim_open_win is updated without touching current window.
local cur_win = vim.api.nvim_get_current_win()
vim.wo[cur_win][0].foldmethod = "manual"
vim.wo[cur_win][0].foldexpr = "0"
local other_buf = vim.api.nvim_create_buf(true, false)
vim.lsp.get_clients = function(filter)
  if filter and filter.bufnr == other_buf and filter.method == "textDocument/foldingRange" then
    return { { id = 2, name = "yamlls" } }
  end
  return {}
end
local other_win = vim.api.nvim_open_win(other_buf, false, { split = "right" })
assert(vim.wo[other_win][0].foldmethod == "expr", "non-current window stayed on " .. vim.wo[other_win][0].foldmethod)
assert(vim.wo[other_win][0].foldexpr == "v:lua.vim.lsp.foldexpr()", "unexpected non-current foldexpr: " .. vim.wo[other_win][0].foldexpr)
assert(vim.wo[cur_win][0].foldmethod == "manual", "current window foldmethod was overwritten by non-current BufWinEnter")
vim.api.nvim_win_close(other_win, true)

-- Case 5: Non-empty buftype (e.g. nofile) is never touched.
local nofile_buf = vim.api.nvim_create_buf(true, false)
vim.bo[nofile_buf].buftype = "nofile"
vim.wo[0][0].foldmethod = "indent"
vim.wo[0][0].foldexpr = "0"
vim.lsp.get_clients = function() return { { id = 1, name = "yamlls" } } end
vim.api.nvim_set_current_buf(nofile_buf)
assert(vim.wo[0][0].foldmethod == "indent", "nofile buffer foldmethod was overwritten")

vim.lsp.get_clients = orig_get_clients
vim.treesitter.language.get_lang = orig_get_lang
vim.treesitter.query.get = orig_query_get
vim.treesitter.get_parser = orig_get_parser
""",
        SNACKS_CONFIG=str(ROOT / "dot_config/nvim/lua/plugins/snacks.lua"),
        AUTOCMD_CONFIG=str(ROOT / "dot_config/nvim/lua/config/autocmds.lua"),
        WORK_DIR=str(tmp_path),
    )
