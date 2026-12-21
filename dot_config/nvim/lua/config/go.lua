-- Shared module-root and `go tool` lookup helpers (cached by go.mod mtime).
local M = {}

local tool_cache = {}

function M.module_root(filename)
  if not filename or filename == "" then
    return nil
  end
  return vim.fs.root(filename, "go.mod")
end

--- Return the module directory declaring `tool` via `go tool`, or nil.
--- When `exact_dir` is true, inspect only `filename/go.mod`.
function M.has_go_tool(filename, tool, exact_dir)
  if not filename or filename == "" or vim.fn.executable("go") ~= 1 then
    return nil
  end
  local dir = exact_dir and filename or M.module_root(filename)
  if not dir then
    return nil
  end
  local go_mod = vim.fs.joinpath(dir, "go.mod")
  local stat = vim.uv.fs_stat(go_mod)
  if not stat or stat.type ~= "file" then
    return nil
  end
  local mtime = stat.mtime
  local cached = tool_cache[go_mod]
  if not cached or cached.sec ~= mtime.sec or cached.nsec ~= mtime.nsec then
    local result = vim.system({ "go", "mod", "edit", "-json" }, { cwd = dir, text = true }):wait(3000)
    if not result or result.code ~= 0 then
      return nil
    end
    local ok, mod = pcall(vim.json.decode, result.stdout)
    if not ok or type(mod) ~= "table" then
      return nil
    end
    local tools = {}
    if type(mod.Tool) == "table" then
      for _, declared in ipairs(mod.Tool) do
        local name = declared.Path and declared.Path:match("([^/]+)$")
        if name then
          tools[name] = true
        end
      end
    end
    cached = { sec = mtime.sec, nsec = mtime.nsec, tools = tools }
    tool_cache[go_mod] = cached
  end
  return cached.tools[tool] and dir or nil
end

return M
