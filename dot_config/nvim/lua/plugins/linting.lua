-- Docs: https://www.lazyvim.org/plugins/linting
return {
  {
    "mfussenegger/nvim-lint",
    opts = function(_, opts)
      opts.linters_by_ft = opts.linters_by_ft or {}
      -- Markdown is validated by dprint and repository-specific checks.
      opts.linters_by_ft.markdown = {}
      -- Only lint SQL when a repo declares .sqlfluff so project dialects stay explicit.
      local ok, lint = pcall(require, "lint")
      opts.linters = opts.linters or {}
      opts.linters.sqlfluff = {
        condition = function(ctx)
          local root = vim.fs.root(ctx.filename, { ".sqlfluff" })
          if vim.fn.executable("sqlfluff") ~= 1 or not root then
            return false
          end
          opts.linters.sqlfluff.cwd = root
          if ok and lint.linters and type(lint.linters.sqlfluff) == "table" then
            lint.linters.sqlfluff.cwd = root
          end
          return true
        end,
      }
      for _, filetype in ipairs({ "mysql", "plsql", "sql" }) do
        opts.linters_by_ft[filetype] = { "sqlfluff" }
      end
      -- Only lint Go buffers inside a module when golangci-lint is installed, running from go.mod root.
      if ok and lint.linters and lint.linters.golangcilint then
        local golangcilint = vim.deepcopy(lint.linters.golangcilint)
        golangcilint.condition = function(ctx)
          local root = vim.fs.root(ctx.filename, "go.mod")
          if vim.fn.executable("golangci-lint") ~= 1 or not root then
            return false
          end
          golangcilint.cwd = root
          if type(lint.linters.golangcilint) == "table" then
            lint.linters.golangcilint.cwd = root
          end
          return true
        end
        if type(golangcilint.args) == "table" and #golangcilint.args > 0 then
          if not vim.list_contains(golangcilint.args, "--allow-parallel-runners") then
            table.insert(golangcilint.args, #golangcilint.args, "--allow-parallel-runners")
          end
          golangcilint.args[#golangcilint.args] = function()
            return vim.fs.dirname(vim.api.nvim_buf_get_name(0))
          end
        end
        opts.linters.golangcilint = golangcilint
      end
      opts.linters_by_ft.go = { "golangcilint" }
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
