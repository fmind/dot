-- Docs: https://www.lazyvim.org/plugins/linting
-- Go live diagnostics stay on gopls, formatting on conform.nvim, and full golangci-lint on lefthook/CI.
local function real_path(path)
  local abs = vim.fn.fnamemodify(path, ":p")
  return vim.fs.normalize(vim.uv.fs_realpath(abs) or abs)
end

return {
  {
    "mfussenegger/nvim-lint",
    opts = function(_, opts)
      opts.linters_by_ft = opts.linters_by_ft or {}
      opts.linters = opts.linters or {}
      -- Gate Vale on an explicit project config so code-only repos stay quiet. This also overrides markdownlint-cli2.
      opts.linters.vale = {
        condition = function(ctx)
          local lint = package.loaded.lint
          local target = lint and lint.linters and rawget(lint.linters, "vale")
          local root = vim.bo.buftype == ""
            and ctx.filename
            and ctx.filename ~= ""
            and vim.fn.executable("vale") == 1
            and vim.fs.root(ctx.filename, { ".vale.ini", "_vale.ini" })
          if type(target) == "table" then
            target.cwd = root and real_path(root) or nil
          end
          return root ~= nil and root ~= false
        end,
      }
      for _, ft in ipairs({ "markdown", "markdown.mdx", "typst" }) do
        opts.linters_by_ft[ft] = { "vale" }
      end
      return opts
    end,
  },
}
