package workstation_test

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fmind/dot/dot/internal/policy"
	"github.com/fmind/dot/dot/internal/testkit"
)

const (
	linuxKernel   = "6.12.99-generic-fixture"
	androidKernel = "6.12.93-android16-6-fixture"
)

func TestClipboardKeepsNativeWaylandSelection(t *testing.T) {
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
local orig_has = vim.fn.has
local cases = {
  { name = "linux-wayland", platform = "linux", display = "", kernel = vim.env.LINUX_KERNEL },
  { name = "wayland-desktop", platform = "linux", display = ":0", kernel = vim.env.LINUX_KERNEL },
  { name = "android-vm-wayland", platform = "linux", display = ":0", kernel = vim.env.ANDROID_KERNEL },
  { name = "mac", platform = "mac", display = ":0", kernel = vim.env.LINUX_KERNEL },
}
for _, tc in ipairs(cases) do
  vim.g.clipboard = nil
  package.loaded["config.clipboard"] = nil
  vim.env.DISPLAY = tc.display ~= "" and tc.display or nil
  vim.env.XDG_RUNTIME_DIR = vim.env.WL_RUNTIME_DIR
  vim.env.WAYLAND_DISPLAY = "wayland-fixture"
  vim.env.TEST_KERNEL = tc.kernel
  vim.fn.has = function(feature)
    if feature == "linux" or feature == "mac" then return feature == tc.platform and 1 or 0 end
    return orig_has(feature)
  end
  dofile(vim.env.OPTIONS_CONFIG)
  assert(vim.g.clipboard == nil, tc.name .. ": configuration overrode the native clipboard provider")
  if tc.platform == "linux" and vim.fn.has("linux") == 1 then
    assert(vim.fn["provider#clipboard#Executable"]() == "wl-copy", tc.name .. ": Wayland provider was lost")
  end
end
`, 30*time.Second,
		"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"WL_RUNTIME_DIR="+runtimeDir,
		"LINUX_KERNEL="+linuxKernel,
		"ANDROID_KERNEL="+androidKernel,
		"OPTIONS_CONFIG="+filepath.Join(testkit.RepoRoot(t), "dot_config/nvim/lua/config/options.lua"),
	)
}

func TestLinuxWithoutWaylandUsesXclipOnX11ElseOSC52(t *testing.T) {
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
local cases = {
  { name = "no-display", display = "", kernel = vim.env.LINUX_KERNEL, wayland = "", ssh = "", tmux = "", expected = "osc52-write" },
  { name = "android-vm", display = ":0", kernel = vim.env.ANDROID_KERNEL, wayland = "", ssh = "", tmux = "", expected = "osc52-write" },
  { name = "android-vm-missing-wayland", display = ":0", kernel = vim.env.ANDROID_KERNEL, wayland = "wayland-proxy-0", ssh = "", tmux = "", expected = "osc52-write" },
  { name = "x11-desktop", display = ":0", kernel = vim.env.LINUX_KERNEL, wayland = "", ssh = "", tmux = "", expected = "xclip" },
  { name = "x11-missing-wayland", display = ":0", kernel = vim.env.LINUX_KERNEL, wayland = "wayland-missing", ssh = "", tmux = "", expected = "xclip" },
  { name = "ssh", display = "", kernel = vim.env.LINUX_KERNEL, wayland = "", ssh = "10.0.0.1 1 10.0.0.2 22", tmux = "", expected = "none" },
  { name = "ssh-missing-wayland", display = "", kernel = vim.env.LINUX_KERNEL, wayland = "wayland-missing", ssh = "10.0.0.1 1 10.0.0.2 22", tmux = "", expected = "none" },
  { name = "tmux", display = "", kernel = vim.env.LINUX_KERNEL, wayland = "", ssh = "", tmux = "tmux-socket,1,0", expected = "none" },
  { name = "tmux-missing-wayland", display = "", kernel = vim.env.LINUX_KERNEL, wayland = "wayland-missing", ssh = "", tmux = "tmux-socket,1,0", expected = "none" },
}
for _, tc in ipairs(cases) do
  sent = nil
  vim.g.clipboard = nil
  package.loaded["config.clipboard"] = nil
  vim.env.DISPLAY = tc.display ~= "" and tc.display or nil
  vim.env.TEST_KERNEL = tc.kernel
  vim.env.XDG_RUNTIME_DIR = vim.env.WORK_DIR
  vim.env.WAYLAND_DISPLAY = tc.wayland ~= "" and tc.wayland or nil
  vim.env.SSH_CONNECTION = tc.ssh ~= "" and tc.ssh or nil
  vim.env.TMUX = tc.tmux ~= "" and tc.tmux or nil
  local had_wayland = tc.wayland ~= ""
  dofile(vim.env.OPTIONS_CONFIG)
  if had_wayland then
    assert(vim.env.WAYLAND_DISPLAY == nil, tc.name .. ": stale WAYLAND_DISPLAY was not cleared")
  end
  if tc.expected == "none" then
    assert(vim.g.clipboard == nil, tc.name .. ": SSH and tmux must keep Neovim's own clipboard providers")
    assert(vim.fn["provider#clipboard#Executable"]() ~= "wl-copy", tc.name .. ": stale Wayland display caused wl-copy fallback")
  elseif tc.expected == "xclip" then
    assert(vim.g.clipboard.name == "xclip", tc.name .. ": an X11 desktop should keep xclip for paste from other apps")
  else
    assert(vim.g.clipboard.name == tc.expected, tc.name .. ": OSC 52 provider not installed")
    vim.g.clipboard.copy["+"]({ "x" }, "V")
    assert(sent[1] == "+" and sent[2][1] == "x" and sent[3] == "V", tc.name .. ": OSC 52 sequence not emitted")
    assert(vim.deep_equal(vim.g.clipboard.paste["+"](), { { "x" }, "V" }), tc.name .. ": paste cache lost yank or regtype")
    assert(vim.deep_equal(vim.g.clipboard.paste["*"](), { {}, "v" }), tc.name .. ": primary selection must stay separate")
  end
end
`, 30*time.Second,
		"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"WORK_DIR="+tmp,
		"LINUX_KERNEL="+linuxKernel,
		"ANDROID_KERNEL="+androidKernel,
		"OPTIONS_CONFIG="+filepath.Join(testkit.RepoRoot(t), "dot_config/nvim/lua/config/options.lua"),
	)
}

func TestSecretBufferAutocmdDisablesPersistenceForSecretsOnly(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	var catalogPaths strings.Builder
	for _, spec := range policy.WorkstationSecrets {
		rel := strings.TrimPrefix(spec.Path, "~/")
		if spec.Kind == policy.SecretDir {
			rel += "/secret"
		}
		catalogPaths.WriteString(`  "` + rel + `",` + "\n")
	}
	customGcloud := filepath.Join(tmp, "alt-gcloud")
	customXDG := filepath.Join(tmp, "alt-xdg")
	runLua(t, tmp, `
vim.o.swapfile = true
vim.o.backup = true
vim.o.writebackup = true
vim.o.undofile = true
vim.o.modeline = true
vim.o.shada = "!,'100,<50,s10,h"
dofile(vim.env.AUTOCMD_CONFIG)

for _, safe in ipairs({
  ".env.example",
  ".ssh/id_ed25519.pub",
  "app.py",
  ".copilot/settings.json",
  ".gemini/antigravity-cli/settings.json",
  ".config/gcloud/configurations/config_default",
}) do
  vim.cmd.edit(vim.env.WORK_DIR .. "/" .. safe)
  assert(vim.bo.swapfile == true, safe .. " disabled swapfile")
  assert(vim.bo.undofile == true, safe .. " disabled undofile")
  assert(vim.o.shada ~= "", safe .. " cleared shada")
end

local secrets = {
  ".env",
  ".env.production",
  ".config/gcloud/legacy_credentials/user@example.com/adc.json",
  ".config/gws-personal/.encryption_key",
  "tls.key",
`+catalogPaths.String()+`}
for _, secret in ipairs(secrets) do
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

-- Env overrides must also be protected.
for _, override in ipairs({
  vim.env.CLOUDSDK_CONFIG .. "/credentials.db",
  vim.env.CUSTOM_XDG .. "/gh/hosts.yml",
  vim.env.CUSTOM_XDG .. "/dot/secrets/API_KEY",
}) do
  vim.o.backup = true
  vim.o.writebackup = true
  vim.o.shada = "!,'100,<50,s10,h"
  vim.cmd.edit(override)
  assert(vim.bo.swapfile == false, override .. " kept swapfile")
  assert(vim.bo.undofile == false, override .. " kept undofile")
  assert(vim.o.shada == "", override .. " kept shada")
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
		"CLOUDSDK_CONFIG="+customGcloud,
		"CUSTOM_XDG="+customXDG,
		"XDG_CONFIG_HOME="+customXDG,
	)
}

func TestLazyBootstrapPinsExactCommitAndFailsClosed(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	tmp := t.TempDir()
	testkit.CopyFile(t, filepath.Join(root, "dot_config/nvim/lazy-lock.json"), filepath.Join(tmp, "config/nvim/lazy-lock.json"))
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

-- A throwing treesitter.query.get must not bubble out of BufWinEnter or call get_parser.
vim.lsp.get_clients = function() return {} end
local parser_calls = 0
vim.treesitter.language.get_lang = function(ft) return ft == "broken" and "broken" or nil end
vim.treesitter.query.get = function(lang)
  if lang == "broken" then error("bad query") end
  return nil
end
vim.treesitter.get_parser = function()
  parser_calls = parser_calls + 1
  return {}
end
local broken_buf = vim.api.nvim_create_buf(true, false)
vim.bo[broken_buf].filetype = "broken"
vim.wo[0][0].foldmethod = "indent"
vim.api.nvim_set_current_buf(broken_buf)
assert(vim.wo[0][0].foldmethod == "indent", "broken query must leave foldmethod unchanged")
assert(parser_calls == 0, "broken query must not call get_parser")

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
	savedMD := filepath.Join(tmp, "saved.md")
	if err := os.WriteFile(savedMD, []byte("# Hi\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runLua(t, tmp, `
local specs = dofile(vim.env.EDITOR_CONFIG)
local by_name = {}
for _, spec in ipairs(specs) do
  by_name[spec[1]] = spec
end
assert(by_name["folke/lazydev.nvim"] and by_name["folke/lazydev.nvim"].enabled == false, "lazydev.nvim must stay disabled")
assert(by_name["iamcco/markdown-preview.nvim"] == nil, "markdown-preview.nvim disable must live in markdown.lua")
local blink = by_name["saghen/blink.cmp"]
assert(type(blink) == "table" and type(blink.opts) == "function", "blink.cmp opts must be a function")

local only_lazydev = blink.opts({}, {
  sources = {
    per_filetype = { lua = { inherit_defaults = true, "lazydev" } },
    providers = { lazydev = { module = "lazydev.integrations.blink" }, lsp = {} },
  },
})
assert(only_lazydev.keymap and only_lazydev.keymap.preset == "super-tab", "blink.cmp must keep super-tab preset")
assert(only_lazydev.sources.per_filetype.lua == nil, "inherit_defaults + lazydev only must collapse to nil")
assert(only_lazydev.sources.providers.lazydev == nil, "blink.cmp must clear lazydev provider")
assert(only_lazydev.sources.providers.lsp ~= nil, "blink.cmp must keep other providers")

local mixed = blink.opts({}, {
  sources = {
    per_filetype = { lua = { inherit_defaults = true, "lazydev", "path" } },
    providers = { lazydev = {}, path = {} },
  },
})
assert(mixed.sources.per_filetype.lua.inherit_defaults == true, "mixed lua sources must keep inherit_defaults")
assert(vim.deep_equal(mixed.sources.per_filetype.lua, { inherit_defaults = true, "path" }), vim.inspect(mixed.sources.per_filetype.lua))

local no_inherit = blink.opts({}, {
  sources = {
    per_filetype = { lua = { "lazydev" } },
    providers = { lazydev = {} },
  },
})
assert(vim.deep_equal(no_inherit.sources.per_filetype.lua, {}), "non-inheriting lua sources must keep empty list")

local md_specs = dofile(vim.env.MARKDOWN_CONFIG)
local md_by_name = {}
for _, spec in ipairs(md_specs) do
  md_by_name[spec[1]] = spec
end
assert(md_by_name["iamcco/markdown-preview.nvim"] and md_by_name["iamcco/markdown-preview.nvim"].enabled == false, "markdown-preview.nvim must stay disabled in markdown.lua")
local lp = md_by_name["brianhuster/live-preview.nvim"]
assert(lp and lp.keys and lp.keys[1], "live-preview.nvim keymap missing")
assert(not vim.list_contains(lp.keys[1].ft, "markdown.mdx"), "live-preview.nvim must not bind unsupported markdown.mdx")

local toggle = lp.keys[1][2]
local running = false
local started = 0
local notifications = {}
vim.notify = function(msg, level) notifications[#notifications + 1] = { msg = msg, level = level } end
package.loaded["livepreview"] = { is_running = function() return running end }
vim.cmd.LivePreview = function(arg)
  if arg == "start" then started = started + 1 end
  if arg == "close" then running = false end
end

vim.cmd.edit(vim.env.WORK_DIR .. "/missing.md")
toggle()
assert(started == 0 and #notifications == 1, "toggle must reject unsaved/nonexistent file")

vim.cmd.edit(vim.env.SAVED_MD)
toggle()
assert(started == 1, "toggle must call LivePreview start on saved file")
local function preview_autocmds()
  local ok, list = pcall(vim.api.nvim_get_autocmds, { group = "dot_live_preview_buffer" })
  return ok and #list or 0
end
assert(preview_autocmds() == 0, "failed start must not register BufDelete autocmd")

running = false
vim.cmd.LivePreview = function(arg)
  if arg == "start" then
    started = started + 1
    running = true
  elseif arg == "close" then
    running = false
  end
end
toggle()
assert(started == 2 and running == true)
assert(preview_autocmds() == 1, "running start must register BufDelete autocmd")
toggle()
assert(running == false, "second toggle on same file must close preview")
assert(preview_autocmds() == 0, "close must clear BufDelete autocmd")

-- Closing a preview must still work if the file was deleted from disk while open.
local ephemeral = vim.env.WORK_DIR .. "/ephemeral.md"
vim.fn.writefile({ "# Temp" }, ephemeral)
vim.cmd.edit(ephemeral)
toggle()
assert(running == true and preview_autocmds() == 1)
vim.fn.delete(ephemeral)
toggle()
assert(running == false, "toggle must close preview even after file deletion")
assert(preview_autocmds() == 0, "close after deletion must clear BufDelete autocmd")
`, 30*time.Second,
		"EDITOR_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/plugins/editor.lua"),
		"MARKDOWN_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/plugins/markdown.lua"),
		"SAVED_MD="+savedMD,
		"WORK_DIR="+tmp,
	)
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
assert(vim.fn.maparg("gj", "n", false, true).desc ~= "", "gj must have a description")
assert(vim.fn.maparg("gk", "n", false, true).desc ~= "", "gk must have a description")

-- Test bdelete_next: advances to next listed buffer on delete and stays on modified unlisted buffer on cancel.
local bdelete = vim.fn.maparg("<leader>bd", "n", false, true).callback
local b1 = vim.api.nvim_create_buf(true, false)
local b2 = vim.api.nvim_create_buf(true, false)
local b3 = vim.api.nvim_create_buf(true, false)
local win = vim.api.nvim_get_current_win()
vim.api.nvim_win_set_buf(win, b2)
_G.Snacks = {
  bufdelete = function(buf)
    vim.api.nvim_win_set_buf(win, b1)
    vim.api.nvim_buf_delete(buf, { force = true })
  end,
}
bdelete()
assert(vim.api.nvim_win_get_buf(win) == b3, "bdelete_next must advance to next listed buffer")

local unlisted = vim.api.nvim_create_buf(false, true)
vim.api.nvim_win_set_buf(win, unlisted)
_G.Snacks = { bufdelete = function() end }
bdelete()
assert(vim.api.nvim_win_get_buf(win) == unlisted, "cancelled bdelete on unlisted buffer must keep current buffer")

-- Test <leader>fh copies full path on regular file and warns on unnamed or nofile buffer.
local copy_path = vim.fn.maparg("<leader>fh", "n", false, true).callback
local notes = {}
vim.notify = function(msg, level) notes[#notes + 1] = { msg = msg, level = level } end
vim.fn.setreg('"', "stale")
local unnamed = vim.api.nvim_create_buf(true, false)
vim.api.nvim_win_set_buf(win, unnamed)
copy_path()
assert(#notes == 1 and notes[1].level == vim.log.levels.WARN, "unnamed buffer must warn")
assert(vim.fn.getreg('"') == "stale", "unnamed buffer must not overwrite register")

local file_path = vim.env.WORK_DIR .. "/sample.txt"
local file_buf = vim.api.nvim_create_buf(true, false)
vim.api.nvim_buf_set_name(file_buf, file_path)
vim.api.nvim_win_set_buf(win, file_buf)
vim.bo[file_buf].buftype = "nofile"
copy_path()
assert(#notes == 2 and notes[2].level == vim.log.levels.WARN, "nofile buffer must warn")
vim.bo[file_buf].buftype = ""
copy_path()
assert(#notes == 3 and notes[3].level == vim.log.levels.INFO, "file buffer must notify info")
assert(vim.fn.getreg('"') == file_path, "file buffer must copy full path")

dofile(vim.env.AUTOCMD_CONFIG)
for _, ft in ipairs({ "markdown", "markdown.mdx" }) do
  vim.opt_local.formatoptions = "tcqlt"
  vim.bo.filetype = ft
  vim.api.nvim_exec_autocmds("FileType", { pattern = ft })
  assert(not vim.opt_local.formatoptions:get().t, ft .. " must remove formatoptions t")
end
`, 30*time.Second,
		"KEYMAPS_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/config/keymaps.lua"),
		"AUTOCMD_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/config/autocmds.lua"),
		"WORK_DIR="+tmp,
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

	t.Run("orphan-so-repairs-without-waiting", func(t *testing.T) {
		t.Parallel()
		elapsed := runProbe(t, `
local updated_langs
_G.LazyVim = {
  opts = function() return { ensure_installed = { "lua" } } end,
  treesitter = { check = function() return true, {} end },
}
package.preload["nvim-treesitter"] = function()
  return {
    get_installed = function() return { "lua" } end,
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
  return { Logger = { error = function(_, msg) return msg end } }
end
dofile(vim.env.SYNC_SCRIPT)
assert(vim.deep_equal(updated_langs, { "lua" }), "orphan .so without .revision must call update: " .. vim.inspect(updated_langs))
`, 0, "")
		if elapsed >= 5*time.Second {
			t.Fatalf("took %s, expected immediate repair under 5s", elapsed)
		}
	})

	t.Run("waits-for-queries-after-revision", func(t *testing.T) {
		t.Parallel()
		elapsed := runProbe(t, `
local queries_ready = false
local installed = false
local updated_after_queries = false
local rt_queries = vim.fs.joinpath(vim.env.INFO_DIR, "rt-queries")
local out_queries = vim.fs.joinpath(vim.env.INFO_DIR, "out-queries")
vim.fn.mkdir(vim.fs.joinpath(rt_queries, "lua"), "p")
vim.fn.mkdir(out_queries, "p")
_G.LazyVim = {
  opts = function() return { ensure_installed = { "lua" } } end,
  treesitter = { check = function() return true, {} end },
}
package.preload["nvim-treesitter"] = function()
  return {
    get_installed = function() return installed and { "lua" } or {} end,
    update = function()
      updated_after_queries = queries_ready
      return { wait = function() return true end }
    end,
  }
end
package.preload["nvim-treesitter.config"] = function()
  return {
    get_install_dir = function(kind)
      if kind == "queries" then return out_queries end
      return vim.env.INFO_DIR
    end,
  }
end
package.preload["nvim-treesitter.install"] = function()
  return {
    get_package_path = function(...)
      local parts = { ... }
      return vim.fs.joinpath(rt_queries, parts[#parts])
    end,
  }
end
package.preload["nvim-treesitter.log"] = function()
  return { Logger = { error = function(_, msg) return msg end } }
end
vim.defer_fn(function()
  installed = true
  local f = assert(io.open(vim.fs.joinpath(vim.env.INFO_DIR, "lua.revision"), "w"))
  f:write("rev")
  f:close()
end, 50)
vim.defer_fn(function()
  queries_ready = true
  vim.fn.mkdir(vim.fs.joinpath(out_queries, "lua"), "p")
end, 350)
dofile(vim.env.SYNC_SCRIPT)
assert(updated_after_queries, "sync-parsers.lua must wait for queries/<lang> after .revision")
`, 0, "")
		if elapsed >= 5*time.Second {
			t.Fatalf("took %s, expected completion under 5s", elapsed)
		}
	})

	t.Run("update-retries-after-timeout-then-succeeds", func(t *testing.T) {
		t.Parallel()
		runProbe(t, `
local clock = 0
local calls = 0
vim.uv.now = function() return clock end
_G.LazyVim = {
  opts = function() return { ensure_installed = { "lua" } } end,
  treesitter = { check = function() return true, {} end },
}
package.preload["nvim-treesitter"] = function()
  return {
    get_installed = function() return { "lua" } end,
    update = function()
      calls = calls + 1
      return {
        wait = function()
          clock = clock + 60000
          return calls == 2
        end,
      }
    end,
  }
end
package.preload["nvim-treesitter.config"] = function()
  return { get_install_dir = function() return vim.env.INFO_DIR end }
end
package.preload["nvim-treesitter.log"] = function()
  return { Logger = { error = function(_, msg) return msg end } }
end
local f = assert(io.open(vim.fs.joinpath(vim.env.INFO_DIR, "lua.revision"), "w"))
f:write("rev")
f:close()
dofile(vim.env.SYNC_SCRIPT)
assert(calls == 2, "expected retry after >= 55s timeout, got calls=" .. tostring(calls))
`, 0, "")
	})

	t.Run("update-breaks-fast-without-retry", func(t *testing.T) {
		t.Parallel()
		runProbe(t, `
local clock = 0
local calls = 0
vim.uv.now = function() return clock end
_G.LazyVim = {
  opts = function() return { ensure_installed = { "lua" } } end,
  treesitter = { check = function() return true, {} end },
}
package.preload["nvim-treesitter"] = function()
  return {
    get_installed = function() return { "lua" } end,
    update = function()
      calls = calls + 1
      return {
        wait = function()
          clock = clock + 1000
          return false
        end,
      }
    end,
  }
end
package.preload["nvim-treesitter.config"] = function()
  return { get_install_dir = function() return vim.env.INFO_DIR end }
end
package.preload["nvim-treesitter.log"] = function()
  return { Logger = { error = function(_, msg) return msg end } }
end
dofile(vim.env.SYNC_SCRIPT)
`, 1, "failed after 1 attempt(s) (last elapsed 1000ms)")
	})

	t.Run("update-aborts-on-install-error", func(t *testing.T) {
		t.Parallel()
		runProbe(t, `
local clock = 0
local logger = { error = function(_, msg) return msg end }
vim.uv.now = function() return clock end
_G.LazyVim = {
  opts = function() return { ensure_installed = { "lua" } } end,
  treesitter = { check = function() return true, {} end },
}
package.preload["nvim-treesitter"] = function()
  return {
    get_installed = function() return { "lua" } end,
    update = function()
      return {
        wait = function()
          clock = clock + 60000
          logger:error("compile boom")
          return false
        end,
      }
    end,
  }
end
package.preload["nvim-treesitter.config"] = function()
  return { get_install_dir = function() return vim.env.INFO_DIR end }
end
package.preload["nvim-treesitter.log"] = function()
  return { Logger = logger }
end
dofile(vim.env.SYNC_SCRIPT)
`, 1, "compile boom")
	})

	t.Run("update-exhausts-max-attempts", func(t *testing.T) {
		t.Parallel()
		runProbe(t, `
local clock = 0
vim.uv.now = function() return clock end
_G.LazyVim = {
  opts = function() return { ensure_installed = { "lua" } } end,
  treesitter = { check = function() return true, {} end },
}
package.preload["nvim-treesitter"] = function()
  return {
    get_installed = function() return { "lua" } end,
    update = function()
      return {
        wait = function()
          clock = clock + 60000
          return false
        end,
      }
    end,
  }
end
package.preload["nvim-treesitter.config"] = function()
  return { get_install_dir = function() return vim.env.INFO_DIR end }
end
package.preload["nvim-treesitter.log"] = function()
  return { Logger = { error = function(_, msg) return msg end } }
end
dofile(vim.env.SYNC_SCRIPT)
`, 1, "failed after 3 attempt(s) (last elapsed 60000ms)")
	})
}
