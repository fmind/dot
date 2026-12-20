-- Docs: https://www.lazyvim.org/plugins/lsp · https://mise.jdx.dev/ide-integration.html
local gopls_upstream_root_dir
local function upstream_gopls_root_dir()
  if gopls_upstream_root_dir == nil then
    local path = vim.api.nvim_get_runtime_file("lsp/gopls.lua", false)[1]
    local ok, config = pcall(dofile, path or "")
    gopls_upstream_root_dir = (ok and type(config) == "table" and config.root_dir) or false
  end
  return gopls_upstream_root_dir or nil
end

local function has_go_tool(filename, tool)
  local root = vim.fs.root(filename, "go.mod")
  if not root then
    return nil
  end
  local result = vim.system({ "go", "mod", "edit", "-json" }, { cwd = root, text = true }):wait()
  if result.code ~= 0 then
    return nil
  end
  local ok, mod = pcall(vim.json.decode, result.stdout)
  if not ok or type(mod.Tool) ~= "table" then
    return nil
  end
  for _, declared in ipairs(mod.Tool) do
    local name = declared.Path and declared.Path:match("([^/]+)$")
    if name == tool then
      return root
    end
  end
  return nil
end

return {
  {
    "neovim/nvim-lspconfig",
    opts = {
      servers = {
        -- Require a real go.mod above the buffer so snippets outside modules never fail metadata lookup.
        gopls = {
          root_dir = function(bufnr, on_dir)
            local fname = vim.api.nvim_buf_get_name(bufnr)
            local go_mod = vim.fs.root(fname, "go.mod")
            if not go_mod then
              return
            end
            local upstream = upstream_gopls_root_dir()
            if upstream then
              return upstream(bufnr, on_dir)
            end
            on_dir(vim.fs.root(fname, "go.work") or go_mod)
          end,
        },
        -- Disabled for RAM (~900 MiB); stylua checks Lua formatting.
        lua_ls = { enabled = false },
        -- Start outside the repo so dot_config/ doesn't shadow global mise config; inherit
        -- nvim-lspconfig's mise-specific root_markers so non-mise TOML files stay unattached.
        mise = {
          mason = false,
          cmd_cwd = vim.env.HOME,
          init_options = { formatting = false, hover = false, completion = false },
        },
        ruff = { mason = false },
        -- Attach templ LSP only when templ is declared via `go tool` or installed on PATH.
        templ = {
          mason = false,
          root_dir = function(bufnr, on_dir)
            local fname = vim.api.nvim_buf_get_name(bufnr)
            local root = has_go_tool(fname, "templ")
            if root then
              on_dir(root)
            elseif vim.fn.executable("templ") == 1 then
              on_dir(vim.fs.root(fname, { "go.work", "go.mod", ".git" }))
            end
          end,
          cmd = function(dispatchers, config)
            local cwd = (config and config.root_dir) or vim.fn.getcwd()
            local use_tool = has_go_tool(vim.fs.joinpath(cwd, "go.mod"), "templ") ~= nil
            local command = use_tool and { "go", "tool", "templ", "lsp" } or { "templ", "lsp" }
            return vim.lsp.rpc.start(command, dispatchers, { cwd = cwd })
          end,
        },
        -- Use OpenTofu's language server instead of terraformls.
        terraformls = { enabled = false },
        tofu_ls = {},
        ty = {
          mason = false,
          -- Enable file watching on Linux so ty sees external edits.
          capabilities = {
            workspace = { didChangeWatchedFiles = { dynamicRegistration = true } },
          },
        },
      },
    },
  },
}
