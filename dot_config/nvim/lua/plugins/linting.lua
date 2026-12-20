-- Docs: https://www.lazyvim.org/plugins/linting
return {
  {
    "mfussenegger/nvim-lint",
    opts = function(_, opts)
      opts.linters_by_ft = opts.linters_by_ft or {}
      -- Markdown is validated by dprint and repository-specific checks.
      opts.linters_by_ft.markdown = {}
      -- Only lint SQL when a repo declares .sqlfluff so project dialects stay explicit.
      opts.linters = opts.linters or {}
      opts.linters.sqlfluff = {
        condition = function(ctx)
          return vim.fn.executable("sqlfluff") == 1 and vim.fs.root(ctx.filename, { ".sqlfluff" }) ~= nil
        end,
      }
      for _, filetype in ipairs({ "mysql", "plsql", "sql" }) do
        opts.linters_by_ft[filetype] = { "sqlfluff" }
      end
      -- OpenTofu replaces the terraform extra's terraform_validate; guard both tools per buffer
      -- so projects without local/Mason binaries never trigger ENOENT popups.
      opts.linters.tflint = {
        condition = function()
          return vim.fn.executable("tflint") == 1
        end,
      }
      local tofu = require("lint.linters.tofu")()
      tofu.args = {
        function()
          return "-chdir=" .. vim.fn.fnamemodify(vim.api.nvim_buf_get_name(0), ":.:h")
        end,
        "validate",
        "-json",
      }
      tofu.condition = function()
        return vim.fn.executable("tofu") == 1
      end
      opts.linters.tofu = tofu
      for _, filetype in ipairs({ "opentofu", "terraform", "tf" }) do
        opts.linters_by_ft[filetype] = { "tofu", "tflint" }
      end
      return opts
    end,
  },
}
