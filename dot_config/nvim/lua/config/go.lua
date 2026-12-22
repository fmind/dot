-- Trusted `go.mod` `tool` directive helpers (no subprocess or cache).
local M = {}

M.TEMPL_TOOL = "github.com/a-h/templ/cmd/templ"

local function trusted_read(path)
  local ok, content = pcall(vim.secure.read, path)
  if ok and type(content) == "string" then
    return content
  end
  return nil
end

local function workspace_trusted(dir)
  local gowork = vim.env.GOWORK
  if gowork == "off" then
    return true
  end
  if gowork and gowork ~= "" and gowork ~= "auto" then
    return trusted_read(gowork) ~= nil
  end
  local work_root = vim.fs.root(dir, "go.work")
  if work_root then
    return trusted_read(vim.fs.joinpath(work_root, "go.work")) ~= nil
  end
  return true
end

local function unquote(entry)
  return (entry:gsub('^"(.*)"$', "%1"))
end

--- Return true when a trusted `dir/go.mod` (and any enclosing `go.work`) declares the exact `tool` path.
function M.dir_has_tool(dir, tool)
  if not dir or dir == "" or not tool or tool == "" then
    return false
  end
  if not workspace_trusted(dir) then
    return false
  end
  local content = trusted_read(vim.fs.joinpath(dir, "go.mod"))
  if not content then
    return false
  end
  local in_block = false
  for _, raw in ipairs(vim.split(content, "\r?\n")) do
    local line = raw:gsub("//.*", ""):match("^%s*(.-)%s*$")
    if in_block then
      if line:match("^%)") then
        in_block = false
      elseif line ~= "" and unquote(line) == tool then
        return true
      end
    elseif line:match("^tool%s*%(") then
      in_block = not line:match("%)%s*$")
    else
      local entry = line:match("^tool%s+(.+)$")
      if entry and unquote(entry) == tool then
        return true
      end
    end
  end
  return false
end

--- Return the nearest enclosing trusted `go.mod` directory declaring the exact `tool` path, or nil.
function M.find_tool_root(filename, tool)
  if not filename or filename == "" or not tool or tool == "" then
    return nil
  end
  local root = vim.fs.root(filename, "go.mod")
  return root and M.dir_has_tool(root, tool) and root or nil
end

return M
