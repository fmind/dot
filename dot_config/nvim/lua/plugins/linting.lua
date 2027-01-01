-- Docs: https://www.lazyvim.org/plugins/linting
-- Go live diagnostics stay on gopls, formatting on conform.nvim, and full golangci-lint on lefthook/CI.
local function real_path(path)
  local abs = vim.fn.fnamemodify(path, ":p")
  return vim.fs.normalize(vim.uv.fs_realpath(abs) or abs)
end

local function is_personal_path(path)
  local home = vim.uv.os_homedir()
  if not home or home == "" then
    return false
  end
  local target = real_path(path)
  for _, rel in ipairs({ "fmind", "brain", "aaif", ".local/share/chezmoi" }) do
    local prefix = real_path(home .. "/" .. rel)
    if target == prefix or vim.startswith(target, prefix .. "/") then
      return true
    end
  end
  return false
end

local function has_global_vale_config()
  local env_cfg = vim.env.VALE_CONFIG_PATH
  if env_cfg and env_cfg ~= "" and vim.uv.fs_stat(env_cfg) ~= nil then
    return true
  end
  local xdg = vim.env.XDG_CONFIG_HOME
  local base = (xdg and xdg ~= "") and xdg or ((vim.uv.os_homedir() or "") .. "/.config")
  return vim.uv.fs_stat(base .. "/vale/.vale.ini") ~= nil
end

return {
  {
    "mfussenegger/nvim-lint",
    opts = function(_, opts)
      opts.linters_by_ft = opts.linters_by_ft or {}
      opts.linters = opts.linters or {}
      -- Override LazyVim's lang.go extra so golangci-lint stays on lefthook/CI.
      opts.linters_by_ft.go = {}
      -- Run Vale in personal trees (global ~/.config/vale/.vale.ini + optional local .vale.ini, local winning) or any repo with a local config. This also overrides markdownlint-cli2.
      opts.linters.vale = {
        condition = function(ctx)
          if vim.bo.buftype ~= "" or not ctx.filename or ctx.filename == "" or vim.fn.executable("vale") ~= 1 then
            return false
          end
          local lint = package.loaded.lint
          local target = lint and lint.linters and rawget(lint.linters, "vale")
          local local_root = vim.fs.root(ctx.filename, { ".vale.ini", "_vale.ini" })
          local active = local_root ~= nil and local_root ~= false
          local root = local_root
          if not active and is_personal_path(ctx.filename) and has_global_vale_config() then
            active = true
            root = vim.fs.root(ctx.filename, { ".git" }) or vim.fs.dirname(ctx.filename)
          end
          if type(target) == "table" then
            target.cwd = (active and root) and real_path(root) or nil
          end
          return active
        end,
      }
      for _, ft in ipairs({ "markdown", "markdown.mdx", "typst" }) do
        opts.linters_by_ft[ft] = { "vale" }
      end
      return opts
    end,
  },
}
