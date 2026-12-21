-- Docs: https://github.com/folke/snacks.nvim#configuration
return {
  {
    "folke/snacks.nvim",
    opts = {
      scroll = { enabled = false },
      -- Force Kitty graphics inside Zellij (0.45+ supports it).
      image = { enabled = true, force = vim.env.ZELLIJ ~= nil },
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
