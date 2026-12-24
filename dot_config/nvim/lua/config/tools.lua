-- Mise-shim-aware executable detection for interactive Neovim sessions.
local M = {}

local function shims_dir()
  local data = vim.env.MISE_DATA_DIR
  if not data or data == "" then
    local xdg = vim.env.XDG_DATA_HOME
    if not xdg or xdg == "" then
      xdg = (vim.env.HOME or "") .. "/.local/share"
    end
    data = vim.fs.joinpath(xdg, "mise")
  end
  return vim.fs.normalize(vim.fs.joinpath(data, "shims"))
end

--- Return the path to a usable executable, skipping inactive mise shims in interactive sessions.
function M.resolve_executable(bin)
  if type(bin) ~= "string" or bin == "" then
    return nil
  end
  local path = vim.fn.exepath(bin)
  if path == "" then
    return nil
  end
  local normalized = vim.fs.normalize(path)
  local shims = shims_dir()
  local session = vim.env.__MISE_SESSION
  if vim.fs.dirname(normalized) ~= shims or not session or session == "" then
    return normalized
  end
  local sep = vim.fn.has("win32") == 1 and ";" or ":"
  for _, dir in ipairs(vim.split(vim.env.PATH or "", sep, { plain = true, trimempty = true })) do
    local norm_dir = vim.fs.normalize(dir)
    if norm_dir ~= shims then
      local candidate = vim.fs.normalize(vim.fs.joinpath(norm_dir, bin))
      if vim.fn.executable(candidate) == 1 then
        return candidate
      end
    end
  end
  return nil
end

--- Return true when `bin` resolves to a usable executable, skipping inactive mise shims in interactive sessions.
function M.has_executable(bin)
  return M.resolve_executable(bin) ~= nil
end

return M
