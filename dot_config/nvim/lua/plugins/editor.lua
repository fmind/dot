-- Docs: https://www.lazyvim.org/configuration/plugins
return {
  {
    "LazyVim/LazyVim",
    opts = {
      colorscheme = "fmind",
    },
  },
  -- fmind/theme owns the palette; skip the colorschemes bundled with LazyVim.
  { "folke/tokyonight.nvim", enabled = false },
  { "catppuccin/nvim", name = "catppuccin", enabled = false },
  -- Tab accepts completions and Enter always inserts a newline. LazyVim chains snippet
  -- jumps onto Tab for this preset.
  {
    "saghen/blink.cmp",
    opts = {
      keymap = { preset = "super-tab" },
    },
  },
  -- The util.chezmoi extra applies any opened source file on save; keep that explicit.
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
        sources = {
          grep = { hidden = true },
          grep_word = { hidden = true },
          -- Sort lexicographically on empty prompts; keep fuzzy score when filtering.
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
