-- Docs: https://github.com/mason-org/mason.nvim#configuration
return {
  {
    "mason-org/mason.nvim",
    opts = function(_, opts)
      -- Keep mise/project tools ahead of Mason. options.lua prunes inactive shims in interactive sessions.
      opts.PATH = "append"
      if type(opts.ensure_installed) == "table" then
        -- Skip tools owned by global mise (golangci-lint, shellcheck, shfmt) or replaced by dprint.
        local unused = {
          ["gofumpt"] = true,
          ["goimports"] = true,
          ["golangci-lint"] = true,
          ["markdown-toc"] = true,
          ["markdownlint-cli2"] = true,
          ["shellcheck"] = true,
          ["shfmt"] = true,
        }
        opts.ensure_installed = vim.tbl_filter(function(tool)
          return not unused[tool]
        end, opts.ensure_installed)
      end
      return opts
    end,
  },
}
