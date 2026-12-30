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
      local function assign_ft(filetypes, linters)
        for _, filetype in ipairs(filetypes) do
          opts.linters_by_ft[filetype] = vim.deepcopy(linters)
        end
      end
      local function root_gated(name, bin, markers, spec)
        local linter = spec or {}
        linter.condition = function(ctx)
          local lint = package.loaded.lint
          local target = lint
              and lint.linters
              and type(rawget(lint.linters, name)) == "table"
              and rawget(lint.linters, name)
            or nil
          local function disable()
            if target then
              target.cwd = nil
            end
            return false
          end
          if vim.bo.buftype ~= "" or not ctx.filename or ctx.filename == "" then
            return disable()
          end
          local root = vim.fs.root(ctx.filename, markers)
          if vim.fn.executable(bin) ~= 1 or not root then
            return disable()
          end
          -- LazyVim runs condition(ctx) synchronously right before lint.try_lint(names),
          -- and nvim-lint does not accept a function cwd.
          if target then
            target.cwd = real_path(root)
          end
          return true
        end
        opts.linters[name] = linter
      end
      -- Gate Vale on an explicit project config so code-only repos stay quiet. This also overrides markdownlint-cli2.
      root_gated("vale", "vale", { ".vale.ini", "_vale.ini" })
      assign_ft({ "markdown", "markdown.mdx", "typst" }, { "vale" })
      return opts
    end,
  },
}
