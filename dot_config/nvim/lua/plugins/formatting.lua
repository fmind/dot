-- Docs: https://www.lazyvim.org/plugins/formatting
-- dprint owns these filetypes in projects with a dprint config and passes files its
-- config excludes or has no plugin for through unchanged (deliberately, without a per-save
-- probe); elsewhere Conform falls back to the language server.
local dprint_filetypes = { "json", "jsonc", "markdown", "markdown.mdx", "toml", "yaml" }

local go = require("config.go")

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
      -- Require an explicit .sqlfluff or .sqruff config so project SQL dialects are respected.
      opts.formatters.sqlfluff = {
        args = { "format", "-" },
        cwd = require("conform.util").root_file({ ".sqlfluff" }),
        require_cwd = true,
      }
      opts.formatters.sqruff = {
        args = { "fix", "--quiet", "--stdin-filename", "$FILENAME", "-" },
        stdin = true,
        require_cwd = true,
      }
      for _, filetype in ipairs({ "mysql", "plsql", "sql" }) do
        opts.formatters_by_ft[filetype] = { "sqlfluff", "sqruff", stop_after_first = true }
      end
      -- Ruff is the single Python formatting and import-order owner.
      opts.formatters_by_ft.python = { "ruff_organize_imports", "ruff_format" }
      -- golangci-lint v2 fmt owns both gofumpt and goimports in one precompiled binary;
      -- omit go.mod so repos without .golangci.* fall back to gopls instead of silent no-op.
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
      local templ_roots = setmetatable({}, { __mode = "k" })
      local function templ_root(ctx)
        local cached = templ_roots[ctx]
        if cached == nil then
          cached = go.find_tool_root(ctx.filename, go.TEMPL_TOOL) or false
          templ_roots[ctx] = cached
        end
        return cached or nil
      end
      opts.formatters.templ = {
        command = function(_, ctx)
          return templ_root(ctx) and "go" or "templ"
        end,
        prepend_args = function(_, ctx)
          return templ_root(ctx) and { "tool", go.TEMPL_TOOL } or {}
        end,
        cwd = function(_, ctx)
          return templ_root(ctx)
        end,
      }
      opts.formatters_by_ft.templ = { "templ" }
      -- Projects standardize on OpenTofu (tofu) for Terraform/HCL formatting.
      for _, filetype in ipairs({ "hcl", "opentofu", "opentofu-vars", "terraform", "terraform-vars", "tf" }) do
        opts.formatters_by_ft[filetype] = { "tofu_fmt" }
      end
      return opts
    end,
  },
}
