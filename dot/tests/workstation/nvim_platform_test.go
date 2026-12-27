package workstation_test

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fmind/dot/dot/internal/testkit"
)

const (
	linuxKernel   = "6.12.99-generic-fixture"
	androidKernel = "6.12.93-android16-6-fixture"
)

func TestClipboardKeepsNativeWaylandSelection(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, platform, display, kernel string }{
		{"linux-wayland", "linux", "", linuxKernel},
		{"wayland-desktop", "linux", ":0", linuxKernel},
		{"android-vm-wayland", "linux", ":0", androidKernel},
		{"mac", "mac", ":0", linuxKernel},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			binDir := filepath.Join(tmp, "bin")
			for _, tool := range []string{"xclip", "wl-copy", "wl-paste"} {
				testkit.WriteExecutable(t, filepath.Join(binDir, tool), "#!/bin/sh\nexit 0\n", 0o755)
			}
			// Short /tmp path keeps Unix socket below 108-byte sun_path limit.
			runtimeDir, err := os.MkdirTemp("", "wl-*") //nolint:usetesting // sun_path limit requires short prefix.
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(runtimeDir) })
			var lc net.ListenConfig
			ln, err := lc.Listen(t.Context(), "unix", filepath.Join(runtimeDir, "wayland-fixture"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = ln.Close() })

			runLua(t, tmp, `
local has = vim.fn.has
vim.fn.has = function(feature)
  if feature == "linux" or feature == "mac" then return feature == vim.env.TEST_PLATFORM and 1 or 0 end
  return has(feature)
end
dofile(vim.env.OPTIONS_CONFIG)
assert(vim.g.clipboard == nil, "configuration overrode the native clipboard provider")
if vim.env.TEST_PLATFORM == "linux" and has("linux") == 1 then
  assert(vim.fn["provider#clipboard#Executable"]() == "wl-copy", "Wayland provider was lost")
end
`, 30*time.Second,
				"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
				"DISPLAY="+tc.display,
				"XDG_RUNTIME_DIR="+runtimeDir,
				"WAYLAND_DISPLAY=wayland-fixture",
				"TEST_KERNEL="+tc.kernel,
				"TEST_PLATFORM="+tc.platform,
				"OPTIONS_CONFIG="+filepath.Join(testkit.RepoRoot(t), "dot_config/nvim/lua/config/options.lua"),
			)
		})
	}
}

func TestLinuxWithoutWaylandUsesXclipOnX11ElseOSC52(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, display, kernel, wayland, ssh, tmux, expected string }{
		{"no-display", "", linuxKernel, "", "", "", "osc52-write"},
		{"android-vm", ":0", androidKernel, "", "", "", "osc52-write"},
		{"android-vm-missing-wayland", ":0", androidKernel, "wayland-proxy-0", "", "", "osc52-write"},
		{"x11-desktop", ":0", linuxKernel, "", "", "", "xclip"},
		{"x11-missing-wayland", ":0", linuxKernel, "wayland-missing", "", "", "xclip"},
		{"ssh", "", linuxKernel, "", "10.0.0.1 1 10.0.0.2 22", "", "none"},
		{"ssh-missing-wayland", "", linuxKernel, "wayland-missing", "10.0.0.1 1 10.0.0.2 22", "", "none"},
		{"tmux", "", linuxKernel, "", "", "tmux-socket,1,0", "none"},
		{"tmux-missing-wayland", "", linuxKernel, "wayland-missing", "", "tmux-socket,1,0", "none"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			binDir := filepath.Join(tmp, "bin")
			for _, tool := range []string{"xclip", "wl-copy", "wl-paste"} {
				testkit.WriteExecutable(t, filepath.Join(binDir, tool), "#!/bin/sh\nexit 0\n", 0o755)
			}
			runLua(t, tmp, `
vim.fn.has = function(feature) return feature == "linux" and 1 or 0 end
local sent
package.preload["vim.ui.clipboard.osc52"] = function()
  return { copy = function(reg) return function(lines, regtype) sent = { reg, lines, regtype } end end }
end
local had_wayland = (vim.env.WAYLAND_DISPLAY or "") ~= ""
dofile(vim.env.OPTIONS_CONFIG)
if had_wayland then
  assert(vim.env.WAYLAND_DISPLAY == nil, "stale WAYLAND_DISPLAY was not cleared")
end
if vim.env.EXPECTED == "none" then
  assert(vim.g.clipboard == nil, "SSH and tmux must keep Neovim's own clipboard providers")
  assert(vim.fn["provider#clipboard#Executable"]() ~= "wl-copy", "stale Wayland display caused wl-copy fallback")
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
`, 30*time.Second,
				"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
				"DISPLAY="+tc.display,
				"TEST_KERNEL="+tc.kernel,
				"XDG_RUNTIME_DIR="+tmp,
				"WAYLAND_DISPLAY="+tc.wayland,
				"SSH_CONNECTION="+tc.ssh,
				"TMUX="+tc.tmux,
				"EXPECTED="+tc.expected,
				"OPTIONS_CONFIG="+filepath.Join(testkit.RepoRoot(t), "dot_config/nvim/lua/config/options.lua"),
			)
		})
	}
}

func TestSecretBufferAutocmdDisablesPersistenceForSecretsOnly(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	runLua(t, tmp, `
vim.o.swapfile = true
vim.o.backup = true
vim.o.writebackup = true
vim.o.undofile = true
vim.o.modeline = true
vim.o.shada = "!,'100,<50,s10,h"
dofile(vim.env.AUTOCMD_CONFIG)

for _, safe in ipairs({ ".env.example", "id_ed25519.pub", "app.py" }) do
  vim.cmd.edit(vim.env.WORK_DIR .. "/" .. safe)
  assert(vim.bo.swapfile == true, safe .. " disabled swapfile")
  assert(vim.bo.undofile == true, safe .. " disabled undofile")
  assert(vim.o.shada ~= "", safe .. " cleared shada")
end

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
  ".npmrc",
  ".netrc",
  ".kube/config",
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

-- Off-window bufload must still protect the target buffer without mutating the current buffer.
local safe_buf = vim.api.nvim_get_current_buf()
vim.cmd.edit(vim.env.WORK_DIR .. "/app.py")
safe_buf = vim.api.nvim_get_current_buf()
local bg_buf = vim.fn.bufadd(vim.env.WORK_DIR .. "/.env.bg")
vim.fn.bufload(bg_buf)
assert(vim.bo[bg_buf].swapfile == false, "off-window bufload kept swapfile")
assert(vim.bo[bg_buf].undofile == false, "off-window bufload kept undofile")
assert(vim.bo[safe_buf].swapfile == true, "off-window bufload clobbered current buffer swapfile")

-- Saving a safe buffer to a secret path via BufWritePre must trigger protection.
vim.o.backup = true
vim.o.writebackup = true
vim.o.shada = "!,'100,<50,s10,h"
local save_buf = vim.api.nvim_create_buf(true, false)
vim.api.nvim_buf_set_name(save_buf, vim.env.WORK_DIR .. "/.env.saved")
vim.api.nvim_exec_autocmds("BufWritePre", { buffer = save_buf })
assert(vim.bo[save_buf].swapfile == false, "BufWritePre kept swapfile")
assert(vim.bo[save_buf].undofile == false, "BufWritePre kept undofile")
assert(vim.bo[save_buf].modeline == false, "BufWritePre kept modeline")
assert(vim.o.shada == "", "BufWritePre kept shada")
`, 30*time.Second,
		"AUTOCMD_CONFIG="+filepath.Join(testkit.RepoRoot(t), "dot_config/nvim/lua/config/autocmds.lua"),
		"WORK_DIR="+tmp,
	)
}

func TestLazyBootstrapPinsExactCommitAndFailsClosed(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	tmp := t.TempDir()
	copyFile(t, filepath.Join(root, "dot_config/nvim/lazy-lock.json"), filepath.Join(tmp, "config/nvim/lazy-lock.json"))
	runLua(t, tmp, `
local calls = {}
local setup_opts
local orig_system = vim.fn.system
vim.fn.system = function(cmd)
  table.insert(calls, cmd)
  return ""
end
package.preload.lazy = function() return { setup = function(opts) setup_opts = opts end } end
dofile(vim.env.LAZY_CONFIG)
vim.fn.system = orig_system
assert(#calls == 2, "expected clone + detached checkout, got " .. tostring(#calls))
assert(calls[1][1] == "git" and calls[1][2] == "clone" and calls[1][4] == "--no-checkout")
assert(calls[2][1] == "git" and calls[2][4] == "checkout" and calls[2][5] == "--detach")
assert(calls[2][6]:match("^[0-9a-f]+$") and #calls[2][6] == 40, "expected 40-char commit SHA")
local disabled = setup_opts and setup_opts.performance and setup_opts.performance.rtp and setup_opts.performance.rtp.disabled_plugins or {}
assert(vim.list_contains(disabled, "zip"), "disabled_plugins must disable Neovim 0.13 zip plugin: " .. vim.inspect(disabled))
assert(not vim.list_contains(disabled, "zipPlugin"), "disabled_plugins must not keep obsolete zipPlugin: " .. vim.inspect(disabled))
assert(not vim.list_contains(disabled, "tohtml"), "disabled_plugins must not keep removed tohtml: " .. vim.inspect(disabled))
`, 30*time.Second, "LAZY_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/config/lazy.lua"))

	testkit.AcquireHeavy(t)
	badDir := filepath.Join(tmp, "bad")
	if err := os.MkdirAll(filepath.Join(badDir, "config/nvim"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(badDir, "config/nvim/lazy-lock.json"), []byte(`{"lazy.nvim": {"commit": "main"}}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	probe := filepath.Join(badDir, "probe.lua")
	if err := os.WriteFile(probe, []byte("dofile(vim.env.LAZY_CONFIG)\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	nvim := testkit.RequireNativeBinary(t, "nvim")
	res := testkit.Run(t, testkit.RunOpts{
		Env: testkit.BaseEnv(t, badDir,
			"XDG_CONFIG_HOME="+filepath.Join(badDir, "config"),
			"XDG_DATA_HOME="+filepath.Join(badDir, "data"),
			"XDG_STATE_HOME="+filepath.Join(badDir, "state"),
			"XDG_CACHE_HOME="+filepath.Join(badDir, "cache"),
			"LAZY_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/config/lazy.lua"),
		),
	}, nvim, "--headless", "-u", "NONE", "-i", "NONE", "-l", probe)
	low := strings.ToLower(res.Stderr)
	if res.ExitCode != 1 || (!strings.Contains(low, "commit") && !strings.Contains(low, "pin") && !strings.Contains(low, "sha")) {
		t.Fatalf("expected pin failure exit 1, got %d stderr=%q", res.ExitCode, res.Stderr)
	}
	if _, err := os.Stat(filepath.Join(badDir, "data/nvim/lazy/lazy.nvim")); err == nil {
		t.Fatal("lazy.nvim must not be cloned on bad pin")
	}
}

func TestSnacksEnablesOpenFoldIndicatorsAndAutocmdsRestoreFoldexpr(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	tmp := t.TempDir()
	runLua(t, tmp, `
local specs = dofile(vim.env.EDITOR_CONFIG)
local snacks_spec
for _, spec in ipairs(specs) do
  if spec[1] == "folke/snacks.nvim" then snacks_spec = spec; break end
end
assert(snacks_spec and snacks_spec.opts.statuscolumn.folds.open == true, "statuscolumn.folds.open must be true")

vim.o.foldmethod = "indent"
vim.o.foldexpr = "0"
dofile(vim.env.AUTOCMD_CONFIG)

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

local manual_buf = vim.api.nvim_create_buf(true, false)
vim.lsp.get_clients = function() return { { id = 1, name = "yamlls" } } end
vim.api.nvim_set_current_buf(manual_buf)
vim.wo[0][0].foldmethod = "manual"
vim.wo[0][0].foldexpr = "0"
vim.api.nvim_exec_autocmds("BufWinEnter", { buffer = manual_buf })
assert(vim.wo[0][0].foldmethod == "manual", "manual foldmethod was overwritten")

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
`, 30*time.Second,
		"EDITOR_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/plugins/editor.lua"),
		"AUTOCMD_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/config/autocmds.lua"),
		"WORK_DIR="+tmp,
	)
}

func TestDiffModeLoadsBuiltinDifftoolAndDisablesSnacksHijack(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	optionsCfg := filepath.Join(root, "dot_config/nvim/lua/config/options.lua")
	editorCfg := filepath.Join(root, "dot_config/nvim/lua/plugins/editor.lua")

	t.Run("normal-mode", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()
		runLua(t, tmp, `
dofile(vim.env.OPTIONS_CONFIG)
assert(vim.g.loaded_difftool == nil, "normal mode must not load nvim.difftool")
local specs = dofile(vim.env.EDITOR_CONFIG)
local snacks_spec
for _, spec in ipairs(specs) do
  if spec[1] == "folke/snacks.nvim" then snacks_spec = spec; break end
end
assert(snacks_spec and snacks_spec.opts.explorer and snacks_spec.opts.explorer.replace_netrw == true, "normal mode must keep snacks explorer replace_netrw enabled")
`, 30*time.Second, "OPTIONS_CONFIG="+optionsCfg, "EDITOR_CONFIG="+editorCfg)
	})

	t.Run("diff-mode", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()
		runLua(t, tmp, `
vim.o.diff = true
dofile(vim.env.OPTIONS_CONFIG)
assert(vim.g.loaded_difftool == true, "diff mode must load built-in nvim.difftool")
local specs = dofile(vim.env.EDITOR_CONFIG)
local snacks_spec
for _, spec in ipairs(specs) do
  if spec[1] == "folke/snacks.nvim" then snacks_spec = spec; break end
end
assert(snacks_spec and snacks_spec.opts.explorer and snacks_spec.opts.explorer.replace_netrw == false, "diff mode must disable snacks explorer replace_netrw")
`, 30*time.Second, "OPTIONS_CONFIG="+optionsCfg, "EDITOR_CONFIG="+editorCfg)
	})

	t.Run("git-nvimdiff-dirs", func(t *testing.T) {
		t.Parallel()
		testkit.AcquireHeavy(t)
		tmp := t.TempDir()
		d1 := filepath.Join(tmp, "d1")
		d2 := filepath.Join(tmp, "d2")
		for _, dir := range []string{d1, d2} {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(d1, "a.txt"), []byte("old\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d2, "a.txt"), []byte("new\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		nvim := testkit.RequireNativeBinary(t, "nvim")
		res := testkit.Run(t, testkit.RunOpts{
			Dir:     tmp,
			Timeout: 30 * time.Second,
			Env: testkit.BaseEnv(t, tmp,
				"XDG_CONFIG_HOME="+filepath.Join(tmp, "config"),
				"XDG_DATA_HOME="+filepath.Join(tmp, "data"),
				"XDG_STATE_HOME="+filepath.Join(tmp, "state"),
				"XDG_CACHE_HOME="+filepath.Join(tmp, "cache"),
				"LUA_DIR="+filepath.Join(root, "dot_config/nvim/lua"),
				"OPTIONS_CONFIG="+optionsCfg,
			),
		}, nvim, "--headless", "-u", "NONE", "-i", "NONE", "-R", "-f", "-d",
			"--cmd", `lua package.path = vim.env.LUA_DIR .. "/?.lua;" .. package.path; dofile(vim.env.OPTIONS_CONFIG)`,
			"-c", `lua vim.api.nvim_create_autocmd("VimEnter", { callback = function() local ok, err = pcall(function() vim.wait(2000, function() return #vim.fn.getqflist() > 0 end, 20); assert(vim.g.loaded_difftool == true, "loaded_difftool=" .. tostring(vim.g.loaded_difftool)); assert(#vim.api.nvim_list_wins() == 3, "wins=" .. tostring(#vim.api.nvim_list_wins())); assert(#vim.fn.getqflist() == 1, "qf=" .. tostring(#vim.fn.getqflist())) end); if not ok then io.stderr:write(tostring(err) .. "\n"); vim.cmd.cquit() end; vim.cmd.qa({ bang = true }) end })`,
			d1, d2)
		if res.ExitCode != 0 {
			t.Fatalf("nvim -R -f -d failed (exit %d):\nstdout=%s\nstderr=%s", res.ExitCode, res.Stdout, res.Stderr)
		}
	})
}

func TestEditorDisablesLazydevAndMarkdownPreview(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	tmp := t.TempDir()
	runLua(t, tmp, `
local specs = dofile(vim.env.EDITOR_CONFIG)
local by_name = {}
for _, spec in ipairs(specs) do
  by_name[spec[1]] = spec
end
assert(by_name["folke/lazydev.nvim"] and by_name["folke/lazydev.nvim"].enabled == false, "lazydev.nvim must stay disabled")
assert(by_name["iamcco/markdown-preview.nvim"] and by_name["iamcco/markdown-preview.nvim"].enabled == false, "markdown-preview.nvim must stay disabled")
local blink = by_name["saghen/blink.cmp"]
assert(type(blink) == "table" and type(blink.opts) == "function", "blink.cmp opts must be a function")
local blink_opts = blink.opts({}, {
  sources = {
    per_filetype = { lua = { inherit_defaults = true, "lazydev" } },
    providers = { lazydev = { module = "lazydev.integrations.blink" }, lsp = {} },
  },
})
assert(blink_opts.keymap and blink_opts.keymap.preset == "super-tab", "blink.cmp must keep super-tab preset")
assert(not vim.list_contains(blink_opts.sources.per_filetype.lua, "lazydev"), "blink.cmp must drop lazydev from lua sources")
assert(blink_opts.sources.providers.lazydev == nil, "blink.cmp must clear lazydev provider")
assert(blink_opts.sources.providers.lsp ~= nil, "blink.cmp must keep other providers")
`, 30*time.Second, "EDITOR_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/plugins/editor.lua"))
}

func TestKeymapsAndAutocmdsCleanups(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	tmp := t.TempDir()
	runLua(t, tmp, `
dofile(vim.env.KEYMAPS_CONFIG)
assert(vim.fn.maparg("gj", "n") == "j", "gj must map to j in normal mode")
assert(vim.fn.maparg("gj", "x") == "j", "gj must map to j in visual mode")
assert(vim.fn.maparg("gk", "n") == "k", "gk must map to k in normal mode")
assert(vim.fn.maparg("gk", "x") == "k", "gk must map to k in visual mode")
assert(vim.fn.maparg("gj", "s") == "", "gj must not map in select mode")
assert(vim.fn.maparg("gk", "s") == "", "gk must not map in select mode")

dofile(vim.env.AUTOCMD_CONFIG)
assert(vim.fn.exists("#checktime_idle") == 0, "redundant checktime_idle augroup must be removed")
`, 30*time.Second,
		"KEYMAPS_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/config/keymaps.lua"),
		"AUTOCMD_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/config/autocmds.lua"),
	)
}

func TestSyncParsersFailsFastOnErrors(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	syncScript := filepath.Join(root, "dot_config/nvim/lua/config/sync-parsers.lua")

	runProbe := func(t *testing.T, lua string, wantExit int, wantErr string) time.Duration {
		t.Helper()
		testkit.AcquireHeavy(t)
		tmp := t.TempDir()
		infoDir := filepath.Join(tmp, "parser-info")
		if err := os.MkdirAll(infoDir, 0o755); err != nil {
			t.Fatal(err)
		}
		probe := filepath.Join(tmp, "probe.lua")
		if err := os.WriteFile(probe, []byte(lua), 0o600); err != nil {
			t.Fatal(err)
		}
		nvim := testkit.RequireNativeBinary(t, "nvim")
		start := time.Now()
		res := testkit.Run(t, testkit.RunOpts{
			Dir:     tmp,
			Timeout: 10 * time.Second,
			Env: testkit.BaseEnv(t, tmp,
				"XDG_CONFIG_HOME="+filepath.Join(tmp, "config"),
				"XDG_DATA_HOME="+filepath.Join(tmp, "data"),
				"XDG_STATE_HOME="+filepath.Join(tmp, "state"),
				"XDG_CACHE_HOME="+filepath.Join(tmp, "cache"),
				"SYNC_SCRIPT="+syncScript,
				"INFO_DIR="+infoDir,
			),
		}, nvim, "--headless", "-u", "NONE", "-i", "NONE", "-l", probe)
		elapsed := time.Since(start)
		if res.ExitCode != wantExit {
			t.Fatalf("exit=%d (want %d) in %s\nstdout=%s\nstderr=%s", res.ExitCode, wantExit, elapsed, res.Stdout, res.Stderr)
		}
		if wantErr != "" && !strings.Contains(res.Stderr, wantErr) {
			t.Fatalf("stderr %q missing %q", res.Stderr, wantErr)
		}
		return elapsed
	}

	t.Run("missing-build-prereqs", func(t *testing.T) {
		t.Parallel()
		elapsed := runProbe(t, `
_G.LazyVim = {
  opts = function() return { ensure_installed = { "lua" } } end,
  treesitter = {
    check = function() return false, { ["C compiler"] = false, tar = true } end,
  },
}
package.preload["nvim-treesitter"] = function()
  return {
    get_installed = function() return {} end,
    update = function() error("must not call update") end,
  }
end
package.preload["nvim-treesitter.config"] = function()
  return { get_install_dir = function() return vim.env.INFO_DIR end }
end
package.preload["nvim-treesitter.log"] = function()
  return { Logger = { error = function(_, msg) return msg end } }
end
dofile(vim.env.SYNC_SCRIPT)
`, 1, "Missing Tree-sitter build tools")
		if elapsed >= 5*time.Second {
			t.Fatalf("took %s, expected fail-fast under 5s", elapsed)
		}
	})

	t.Run("async-logger-error", func(t *testing.T) {
		t.Parallel()
		elapsed := runProbe(t, `
local logger = {
  error = function(_, fmt, ...) return string.format(fmt, ...) end,
}
_G.LazyVim = {
  opts = function() return { ensure_installed = { "lua" } } end,
  treesitter = { check = function() return true, {} end },
}
package.preload["nvim-treesitter"] = function()
  return {
    get_installed = function() return {} end,
    update = function() error("must not call update") end,
  }
end
package.preload["nvim-treesitter.config"] = function()
  return { get_install_dir = function() return vim.env.INFO_DIR end }
end
package.preload["nvim-treesitter.log"] = function()
  return { Logger = logger }
end
vim.defer_fn(function()
  logger:error("install failed for %s", "lua")
end, 50)
dofile(vim.env.SYNC_SCRIPT)
`, 1, "install failed for lua")
		if elapsed >= 5*time.Second {
			t.Fatalf("took %s, expected fail-fast under 5s", elapsed)
		}
	})

	t.Run("preexisting-message-error", func(t *testing.T) {
		t.Parallel()
		elapsed := runProbe(t, `
_G.LazyVim = {
  opts = function() return { ensure_installed = { "lua" } } end,
  treesitter = { check = function() return true, {} end },
}
package.preload["nvim-treesitter"] = function()
  return {
    get_installed = function() return {} end,
    update = function() error("must not call update") end,
  }
end
package.preload["nvim-treesitter.config"] = function()
  return { get_install_dir = function() return vim.env.INFO_DIR end }
end
package.preload["nvim-treesitter.log"] = function()
  return { Logger = { error = function(_, msg) return msg end } }
end
vim.api.nvim_echo({ { "[nvim-treesitter/install] error: boom", "ErrorMsg" } }, true, {})
dofile(vim.env.SYNC_SCRIPT)
`, 1, "boom")
		if elapsed >= 5*time.Second {
			t.Fatalf("took %s, expected fail-fast under 5s", elapsed)
		}
	})

	t.Run("deduplicates-and-succeeds", func(t *testing.T) {
		t.Parallel()
		runProbe(t, `
local orig_error = function(_, msg) return msg end
local logger = { error = orig_error }
local updated_langs
_G.LazyVim = {
  opts = function() return { ensure_installed = { "git_config", "lua", "git_config" } } end,
  treesitter = { check = function() return true, {} end },
}
package.preload["nvim-treesitter"] = function()
  return {
    get_installed = function() return { "git_config", "lua" } end,
    update = function(langs)
      updated_langs = langs
      return { wait = function() return true end }
    end,
  }
end
package.preload["nvim-treesitter.config"] = function()
  return { get_install_dir = function() return vim.env.INFO_DIR end }
end
package.preload["nvim-treesitter.log"] = function()
  return { Logger = logger }
end
for _, lang in ipairs({ "git_config", "lua" }) do
  local f = assert(io.open(vim.fs.joinpath(vim.env.INFO_DIR, lang .. ".revision"), "w"))
  f:write("rev")
  f:close()
end
dofile(vim.env.SYNC_SCRIPT)
assert(vim.deep_equal(updated_langs, { "git_config", "lua" }), "expected deduplicated langs: " .. vim.inspect(updated_langs))
assert(logger.error == orig_error, "sync-parsers.lua must restore Logger.error")
`, 0, "")
	})
}
