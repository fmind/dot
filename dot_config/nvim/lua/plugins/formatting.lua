-- Docs: https://www.lazyvim.org/plugins/formatting
-- dprint owns these filetypes in projects with a dprint config and passes files its
-- config excludes or has no plugin for through unchanged (deliberately, without a per-save
-- probe). Elsewhere Conform falls back to the language server.
local dprint_filetypes = { "json", "jsonc", "markdown", "markdown.mdx", "toml", "yaml" }
local tofu_filetypes = { "hcl", "opentofu", "opentofu-vars", "terraform", "terraform-vars", "tf" }

return {
  {
    "stevearc/conform.nvim",
    opts = function(_, opts)
      opts.formatters = opts.formatters or {}
      opts.formatters.dprint = { require_cwd = true }
      opts.formatters_by_ft = opts.formatters_by_ft or {}
      for _, filetype in ipairs(dprint_filetypes) do
        opts.formatters_by_ft[filetype] = { "dprint", lsp_format = "fallback" }
      end
      -- Ruff is the single Python formatting and import-order owner.
      opts.formatters_by_ft.python = { "ruff_organize_imports", "ruff_format" }
      -- golangci-lint v2 fmt owns both gofumpt and goimports in one precompiled binary.
      -- Omit go.mod so repos without .golangci.* fall back to gopls instead of silent no-op.
      opts.formatters["golangci-lint"] = {
        cwd = require("conform.util").root_file({
          ".golangci.yml",
          ".golangci.yaml",
          ".golangci.toml",
          ".golangci.json",
        }),
        require_cwd = true,
      }
      opts.formatters_by_ft.go = { "golangci-lint", lsp_format = "fallback" }
      -- Projects standardize on OpenTofu (tofu) for Terraform/HCL formatting.
      for _, filetype in ipairs(tofu_filetypes) do
        opts.formatters_by_ft[filetype] = { "tofu_fmt" }
      end
      -- Match repo and lefthook shfmt simplify mode (-s) while keeping upstream indentation logic.
      opts.formatters.shfmt = { prepend_args = { "-s" } }
      return opts
    end,
  },
}
