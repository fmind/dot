-- Docs: https://github.com/nvim-treesitter/nvim-treesitter#setup
-- Prefer clang over gcc for much faster grammar builds.
if not vim.env.CC and vim.fn.executable("clang") == 1 then
  vim.env.CC = "clang"
end

-- Neovim lacks built-in .tofu filetype detection required by tofu_ls and syntax highlighting.
vim.filetype.add({ extension = { tofu = "opentofu" } })
vim.treesitter.language.register("terraform", "opentofu")

return {
  {
    "nvim-treesitter/nvim-treesitter",
    opts = function(_, opts)
      if type(opts.ensure_installed) == "table" then
        -- Drop unused LazyVim JS/TS defaults and add kdl for Zellij configs.
        local retired = { tsx = true, typescript = true }
        opts.ensure_installed = vim.tbl_filter(function(language)
          return not retired[language]
        end, opts.ensure_installed)
        vim.list_extend(opts.ensure_installed, { "kdl" })
      end
      return opts
    end,
  },
}
