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
      -- OpenTofu replaces the terraform extra's terraform_validate; guard both tools on PATH
      -- so projects without local/Mason binaries never trigger ENOENT popups.
      opts.linters.tflint = {
        condition = function()
          return vim.fn.executable("tflint") == 1
        end,
      }
      local tf_linters = { "tflint" }
      if vim.fn.executable("tofu") == 1 then
        table.insert(tf_linters, 1, "tofu")
      end
      for _, filetype in ipairs({ "opentofu", "terraform", "tf" }) do
        opts.linters_by_ft[filetype] = vim.list_extend({}, tf_linters)
      end
      return opts
    end,
  },
}
