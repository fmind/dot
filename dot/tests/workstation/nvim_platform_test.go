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
		{"tmux", "", linuxKernel, "", "", "tmux-socket,1,0", "none"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			binDir := filepath.Join(tmp, "bin")
			testkit.WriteExecutable(t, filepath.Join(binDir, "xclip"), "#!/bin/sh\nexit 0\n", 0o755)
			runLua(t, tmp, `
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

func TestEnterContinuesListsInProseBuffers(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	runLua(t, tmp, `
vim.cmd("filetype plugin indent on")
vim.o.formatoptions = "jcroqlnt"
vim.g.markdown_recommended_style = 0
vim.o.expandtab, vim.o.shiftwidth = true, 2
dofile(vim.env.AUTOCMD_CONFIG)
local function expect(keys, want)
  vim.api.nvim_buf_set_lines(0, 0, -1, false, {})
  vim.api.nvim_feedkeys(vim.api.nvim_replace_termcodes("i" .. keys .. "<Esc>", true, false, true), "xt", false)
  local got = vim.api.nvim_buf_get_lines(0, 0, -1, false)
  assert(vim.deep_equal(got, want), vim.bo.filetype .. ": " .. keys .. " produced " .. vim.inspect(got))
end
vim.filetype.add({ extension = { mdx = "markdown.mdx", typ = "typst" } })
for _, open in ipairs({ "", "edit list.md", "edit doc.mdx", "edit notes.txt", "edit notes.typ", "edit COMMIT_EDITMSG" }) do
  if open ~= "" then vim.cmd(open) end
  expect("- top<CR>second<CR><C-t>nested<CR>deeper<CR><CR>back<CR><CR>after",
    { "- top", "- second", "  - nested", "  - deeper", "- back", "after" })
  expect("9. nine<CR>ten", { "9. nine", "10. ten" })
  expect("- [x] done<CR>todo", { "- [x] done", "- [ ] todo" })
  expect("- [ ]<CR>after", { "after" })
  expect("plain<CR>line", { "plain", "line" })
  expect("- split<Left><Left><CR>", { "- spl", "- it" })
  expect("- x<Home><CR>", { "", "- x" })
  vim.bo.modified = false
end
`, 30*time.Second, "AUTOCMD_CONFIG="+filepath.Join(testkit.RepoRoot(t), "dot_config/nvim/lua/config/autocmds.lua"))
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

func TestLivePreviewGuardsUnnamedBuffer(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	tmp := t.TempDir()
	runLua(t, tmp, `
local started = false
vim.api.nvim_create_user_command("LivePreview", function() started = true end, { nargs = 1 })
package.preload["livepreview"] = function() return { is_running = function() return false end } end
local warned = nil
vim.notify = function(msg, level) warned = { msg = msg, level = level } end
local specs = dofile(vim.env.MARKDOWN_CONFIG)
specs[2].keys[1][2]()
assert(started == false, "LivePreview started on an unnamed buffer")
assert(warned and warned.level == vim.log.levels.WARN, "expected warning for unnamed buffer")
`, 30*time.Second, "MARKDOWN_CONFIG="+filepath.Join(root, "dot_config/nvim/lua/plugins/markdown.lua"))
}
