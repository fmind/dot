-- Docs: https://github.com/nvim-treesitter/nvim-treesitter#commands
-- Lazy's build callbacks start asynchronous parser work; headless tasks must wait.
local ts_log, orig_error, install_err
local ok, err = pcall(function()
  local timeout = 15 * 60 * 1000
  local poll_ms = 200
  local ok_env, health = LazyVim.treesitter.check()
  if not ok_env then
    local missing = {}
    for tool, available in pairs(health or {}) do
      if not available then
        missing[#missing + 1] = tool
      end
    end
    table.sort(missing)
    error("Missing Tree-sitter build tools: " .. table.concat(missing, ", "))
  end
  local messages = vim.fn.execute("messages")
  local prior_err = messages:match("%[nvim%-treesitter[^%]]*%] error:[^\n]*")
  if prior_err then
    error(prior_err)
  end
  local ts = require("nvim-treesitter")
  ts_log = require("nvim-treesitter.log")
  orig_error = ts_log.Logger.error
  ts_log.Logger.error = function(self, ...)
    local msg = orig_error(self, ...)
    install_err = install_err or tostring(msg)
    return msg
  end
  local languages, seen = {}, {}
  for _, language in ipairs(LazyVim.opts("nvim-treesitter").ensure_installed) do
    if not seen[language] then
      seen[language] = true
      languages[#languages + 1] = language
    end
  end
  local info = require("nvim-treesitter.config").get_install_dir("parser-info")
  -- LazyVim starts missing installs when the module loads. Joining them through
  -- install() has a separate 60s timeout, too short for large grammars such as gitcommit.
  local ready = vim.wait(timeout, function()
    if install_err then
      return true
    end
    local installed = ts.get_installed("parsers")
    return vim.iter(languages):all(function(language)
      -- The shared library appears before queries and revision metadata are published.
      return vim.list_contains(installed, language)
        and vim.uv.fs_stat(vim.fs.joinpath(info, language .. ".revision")) ~= nil
    end)
  end, poll_ms)
  if install_err then
    error(install_err)
  end
  assert(ready, "Tree-sitter parsers are still missing after installation")
  local updated = ts.update(languages, { summary = true }):wait(timeout)
  if install_err then
    error(install_err)
  end
  assert(updated, "Tree-sitter parser update failed")
end)

if ts_log and orig_error then
  ts_log.Logger.error = orig_error
end

if not ok then
  vim.api.nvim_echo({ { tostring(err) } }, true, { err = true })
  vim.cmd.cquit()
end
