-- Docs: https://www.lazyvim.org/configuration/plugins
-- On Linux, runtime packages ship libsqlite3.so.0 without the unversioned libsqlite3.so dev symlink.
local sqlite3_path
if vim.fn.has("linux") == 1 then
  local ok_ffi, ffi = pcall(require, "ffi")
  if ok_ffi and not pcall(ffi.load, "sqlite3") and pcall(ffi.load, "libsqlite3.so.0") then
    sqlite3_path = "libsqlite3.so.0"
  end
end

return {
  {
    "LazyVim/LazyVim",
    opts = {
      colorscheme = "fmind",
    },
  },
  -- fmind/theme owns the palette. Skip the colorschemes bundled with LazyVim.
  { "folke/tokyonight.nvim", enabled = false },
  { "catppuccin/nvim", name = "catppuccin", enabled = false },
  -- lua_ls is disabled in lsp.lua, so disable lazydev and drop its blink.cmp source below.
  { "folke/lazydev.nvim", enabled = false },
  -- Tab accepts completions and Enter always inserts a newline. LazyVim chains snippet
  -- jumps onto Tab for this preset.
  {
    "saghen/blink.cmp",
    opts = function(_, opts)
      opts.keymap = { preset = "super-tab" }
      if type(opts.sources) == "table" then
        local lua_sources = type(opts.sources.per_filetype) == "table" and opts.sources.per_filetype.lua or nil
        if type(lua_sources) == "table" then
          local filtered = {}
          for key, value in pairs(lua_sources) do
            if type(key) ~= "number" then
              filtered[key] = value
            end
          end
          for _, source in ipairs(lua_sources) do
            if source ~= "lazydev" then
              filtered[#filtered + 1] = source
            end
          end
          opts.sources.per_filetype.lua = (#filtered > 0 or not filtered.inherit_defaults) and filtered or nil
        end
        if type(opts.sources.providers) == "table" then
          opts.sources.providers.lazydev = nil
        end
      end
      return opts
    end,
  },
  -- The util.chezmoi extra applies any opened source file on save, so keep that explicit.
  -- Its <leader>sz picker still edits targets with --watch, like `chezmoi edit --watch`.
  { "xvzc/chezmoi.nvim", init = function() end },
  {
    "folke/which-key.nvim",
    opts = {
      preset = "classic",
    },
  },
  {
    "folke/snacks.nvim",
    opts = {
      -- Keep directory diff mode (`nvim -d`, `git dt`) free for built-in nvim.difftool.
      explorer = { replace_netrw = not vim.o.diff },
      scroll = { enabled = false },
      -- Force Kitty graphics inside Zellij (0.45+ supports it).
      image = { force = vim.env.ZELLIJ ~= nil },
      -- Show open-fold chevrons in the gutter so foldable blocks are visible before closing.
      statuscolumn = {
        folds = {
          open = true,
        },
      },
      picker = {
        db = sqlite3_path and { sqlite3_path = sqlite3_path } or nil,
        sources = {
          grep = { hidden = true },
          grep_word = { hidden = true },
          -- Sort lexicographically on empty prompts, and keep fuzzy score when filtering.
          files = {
            hidden = true,
            matcher = { sort_empty = true },
            sort = { fields = { "score:desc", "file", "idx" } },
          },
        },
      },
    },
  },
}
