-- Docs: https://github.com/nvim-treesitter/nvim-treesitter#commands
-- Lazy's build callbacks start asynchronous parser work, so headless tasks must wait.
local ts_log, orig_error, install_err
local ok, err = pcall(function()
  local timeout = 15 * 60 * 1000
  local poll_ms = 200
  local deadline = vim.uv.now() + timeout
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
  local ts_config = require("nvim-treesitter.config")
  local info = ts_config.get_install_dir("parser-info")
  local queries_dir = ts_config.get_install_dir("queries")
  local ok_inst, ts_install = pcall(require, "nvim-treesitter.install")
  local function has_runtime_queries(language)
    if not ok_inst or type(ts_install.get_package_path) ~= "function" then
      return false
    end
    return vim.uv.fs_stat(ts_install.get_package_path("runtime", "queries", language)) ~= nil
  end
  local initially_installed = ts.get_installed("parsers")
  local pending = vim.tbl_filter(function(language)
    return not vim.list_contains(initially_installed, language)
  end, languages)
  -- LazyVim starts missing installs when the module loads. Joining them through
  -- install() has a separate 60s timeout, too short for large grammars such as gitcommit.
  -- Wait only for languages missing at load so an orphan .so without .revision is repaired by update().
  if #pending > 0 then
    local ready = vim.wait(math.max(0, deadline - vim.uv.now()), function()
      if install_err then
        return true
      end
      local installed = ts.get_installed("parsers")
      return vim.iter(pending):all(function(language)
        -- nvim-treesitter writes .so, then .revision, and links queries/<lang> last.
        local has_queries = not queries_dir
          or not has_runtime_queries(language)
          or vim.uv.fs_stat(vim.fs.joinpath(queries_dir, language)) ~= nil
        return vim.list_contains(installed, language)
          and vim.uv.fs_stat(vim.fs.joinpath(info, language .. ".revision")) ~= nil
          and has_queries
      end)
    end, poll_ms)
    if install_err then
      error(install_err)
    end
    assert(ready, "Tree-sitter parsers are still missing after installation")
  end
  -- During `mise run upgrade`, Lazy's build hook may still be updating a large grammar,
  -- causing ts.update() to wait on upstream's 60s per-language INSTALL_TIMEOUT.
  local max_attempts = 3
  local updated = false
  local attempts = 0
  local last_elapsed = 0
  while attempts < max_attempts do
    local remaining = deadline - vim.uv.now()
    if remaining <= 0 then
      break
    end
    attempts = attempts + 1
    local attempt_start = vim.uv.now()
    updated = ts.update(languages, { summary = true }):wait(remaining)
    last_elapsed = vim.uv.now() - attempt_start
    if install_err then
      error(install_err)
    end
    if updated then
      break
    end
    if last_elapsed < 55000 or vim.uv.now() >= deadline or attempts >= max_attempts then
      break
    end
    vim.api.nvim_echo({
      {
        string.format(
          "Tree-sitter parser update timed out after %dms (attempt %d/%d), retrying",
          last_elapsed,
          attempts,
          max_attempts
        ),
        "WarningMsg",
      },
    }, true, {})
  end
  assert(
    updated,
    string.format("Tree-sitter parser update failed after %d attempt(s) (last elapsed %dms)", attempts, last_elapsed)
  )
end)

if ts_log and orig_error then
  ts_log.Logger.error = orig_error
end

if not ok then
  vim.api.nvim_echo({ { tostring(err) } }, true, { err = true })
  vim.cmd.cquit()
end
