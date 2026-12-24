-- Docs: https://www.lazyvim.org/plugins/formatting
-- dprint owns these filetypes in projects with a dprint config and passes files its
-- config excludes or has no plugin for through unchanged (deliberately, without a per-save
-- probe); elsewhere Conform falls back to the language server.
local dprint_filetypes = { "json", "jsonc", "markdown", "markdown.mdx", "toml", "yaml" }

local tools = require("config.tools")

local function guarded_formatter(bin, spec)
  local formatter = spec or {}
  local existing_condition = formatter.condition
  formatter.condition = function(self, ctx)
    if not tools.has_executable(bin) then
      return false
    end
    return existing_condition == nil or existing_condition(self, ctx)
  end
  formatter.command = function()
    return tools.resolve_executable(bin) or bin
  end
  return formatter
end

return {
  {
    "stevearc/conform.nvim",
    opts = function(_, opts)
      opts.formatters = opts.formatters or {}
      opts.formatters.dprint = guarded_formatter("dprint", { require_cwd = true })
      opts.formatters_by_ft = opts.formatters_by_ft or {}
      for _, filetype in ipairs(dprint_filetypes) do
        opts.formatters_by_ft[filetype] = { "dprint", lsp_format = "fallback" }
      end
      -- Require an explicit .sqlfluff or .sqruff config so project SQL dialects are respected.
      opts.formatters.sqlfluff = guarded_formatter("sqlfluff", {
        args = { "format", "-" },
        cwd = require("conform.util").root_file({ ".sqlfluff" }),
        require_cwd = true,
      })
      opts.formatters.sqruff = guarded_formatter("sqruff", {
        args = { "fix", "--quiet", "--stdin-filename", "$FILENAME", "-" },
        stdin = true,
        require_cwd = true,
      })
      for _, filetype in ipairs({ "mysql", "plsql", "sql" }) do
        opts.formatters_by_ft[filetype] = { "sqlfluff", "sqruff", stop_after_first = true }
      end
      -- Ruff is the single Python formatting and import-order owner.
      opts.formatters_by_ft.python = { "ruff_organize_imports", "ruff_format" }
      -- golangci-lint v2 fmt owns both gofumpt and goimports in one precompiled binary;
      -- omit go.mod so repos without .golangci.* fall back to gopls instead of silent no-op.
      opts.formatters["golangci-lint"] = guarded_formatter("golangci-lint", {
        cwd = require("conform.util").root_file({
          ".golangci.yml",
          ".golangci.yaml",
          ".golangci.toml",
          ".golangci.json",
        }),
        require_cwd = true,
      })
      opts.formatters_by_ft.go = { "golangci-lint", lsp_format = "fallback" }
      -- Projects standardize on OpenTofu (tofu) for Terraform/HCL formatting.
      opts.formatters.tofu_fmt = guarded_formatter("tofu")
      for _, filetype in ipairs({ "hcl", "opentofu", "opentofu-vars", "terraform", "terraform-vars", "tf" }) do
        opts.formatters_by_ft[filetype] = { "tofu_fmt" }
      end
      return opts
    end,
  },
}
