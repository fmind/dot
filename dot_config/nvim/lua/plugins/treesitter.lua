-- Docs: https://github.com/nvim-treesitter/nvim-treesitter#setup
-- Prefer clang over gcc for much faster grammar builds.
if not vim.env.CC and vim.fn.executable("clang") == 1 then
  vim.env.CC = "clang"
end

-- Neovim lacks built-in .tofu filetype detection required by LSPs and syntax highlighting.
vim.filetype.add({
  extension = {
    tofu = "opentofu",
  },
})
vim.treesitter.language.register("terraform", "opentofu")

return {
  {
    "nvim-treesitter/nvim-treesitter",
    opts = function(_, opts)
      if type(opts.ensure_installed) == "table" then
        -- Drop unused JSX/TSX default; keep sql without lang.sql and add hcl/terraform for OpenTofu and kdl for Zellij.
        local retired = { tsx = true }
        opts.ensure_installed = vim.tbl_filter(function(language)
          return not retired[language]
        end, opts.ensure_installed)
        vim.list_extend(opts.ensure_installed, { "hcl", "kdl", "mermaid", "sql", "terraform" })
      end
      return opts
    end,
  },
}
