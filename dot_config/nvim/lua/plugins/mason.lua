-- Docs: https://github.com/mason-org/mason.nvim#configuration
return {
  {
    "mason-org/mason.nvim",
    opts = function(_, opts)
      -- Keep mise/project tools ahead of Mason; inactive shims fall through to appended fallbacks.
      opts.PATH = "append"
      if type(opts.ensure_installed) == "table" then
        -- dprint owns Markdown; mise owns golangci-lint (and Go formatting/imports).
        local unused = {
          ["gofumpt"] = true,
          ["goimports"] = true,
          ["golangci-lint"] = true,
          ["gomodifytags"] = true,
          ["impl"] = true,
          ["markdown-toc"] = true,
          ["markdownlint-cli2"] = true,
        }
        opts.ensure_installed = vim.tbl_filter(function(tool)
          return not unused[tool]
        end, opts.ensure_installed)
      end
      return opts
    end,
  },
}
