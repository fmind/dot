-- Docs: https://github.com/mason-org/mason.nvim#configuration
return {
  {
    "mason-org/mason.nvim",
    opts = function(_, opts)
      -- Keep mise/project tools ahead of Mason, including previously installed copies.
      opts.PATH = "append"
      if type(opts.ensure_installed) == "table" then
        -- dprint owns Markdown; golangci-lint owns Go formatting/imports; projects pin sqlfluff.
        local unused = {
          ["gofumpt"] = true,
          ["goimports"] = true,
          ["gomodifytags"] = true,
          ["impl"] = true,
          ["markdown-toc"] = true,
          ["markdownlint-cli2"] = true,
          ["sqlfluff"] = true,
        }
        -- Mason package names can differ from their binary (e.g. delve -> dlv).
        local binaries = { delve = "dlv" }
        opts.ensure_installed = vim.tbl_filter(function(tool)
          local bin = binaries[tool] or tool
          return not unused[tool] and vim.fn.executable(bin) == 0
        end, opts.ensure_installed)
      end
      return opts
    end,
  },
}
