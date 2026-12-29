-- Docs: https://www.lazyvim.org/configuration/general
vim.g.lazyvim_python_lsp = "ty"

for _, provider in ipairs({ "node", "perl", "python3", "ruby" }) do
  vim.g["loaded_" .. provider .. "_provider"] = 0
end

-- Remove inactive mise shims from PATH in interactive sessions so Mason fallbacks stay reachable.
local function prune_inactive_mise_shims()
  if not vim.env.__MISE_SESSION or vim.env.__MISE_SESSION == "" then
    return
  end
  local data = vim.env.MISE_DATA_DIR
  if not data or data == "" then
    local xdg = vim.env.XDG_DATA_HOME
    if not xdg or xdg == "" then
      xdg = (vim.env.HOME or "") .. "/.local/share"
    end
    data = vim.fs.joinpath(xdg, "mise")
  end
  local shims = vim.fs.normalize(vim.fs.joinpath(data, "shims"))
  local sep = vim.fn.has("win32") == 1 and ";" or ":"
  local filtered = {}
  for _, dir in ipairs(vim.split(vim.env.PATH or "", sep, { plain = true, trimempty = true })) do
    if vim.fs.normalize(dir) ~= shims then
      filtered[#filtered + 1] = dir
    end
  end
  vim.env.PATH = table.concat(filtered, sep)
end

prune_inactive_mise_shims()

local opt = vim.opt
opt.wrap = true
opt.scrolloff = 15
opt.timeoutlen = 400

if vim.o.diff then
  vim.cmd.packadd("nvim.difftool")
end

require("config.clipboard")
