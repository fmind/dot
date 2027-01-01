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

local function is_file(path)
  local stat = vim.uv.fs_stat(path)
  return stat ~= nil and stat.type == "file"
end

return {
  {
    "neovim/nvim-lspconfig",
    opts = {
      servers = {
        -- Delegate root detection to nvim-lspconfig (supports go.work and GOMODCACHE) while requiring go.mod or go.work.
        gopls = {
          handlers = {
            -- Build-tagged or orphaned files return no package metadata on inlay hints while gopls already publishes an inline go list warning.
            ["textDocument/inlayHint"] = function(err, result, ctx, config)
              if
                err
                and type(err.message) == "string"
                and err.message:find("no package metadata for file", 1, true)
              then
                return vim.lsp.inlay_hint.on_inlayhint(nil, {}, ctx)
              end
              return vim.lsp.handlers["textDocument/inlayHint"](err, result, ctx, config)
            end,
          },
          root_dir = function(bufnr, on_dir)
            local function guarded(root)
              if root and (is_file(vim.fs.joinpath(root, "go.mod")) or is_file(vim.fs.joinpath(root, "go.work"))) then
                on_dir(root)
              end
            end
            local upstream = upstream_gopls_root_dir()
            if upstream then
              return upstream(bufnr, guarded)
            end
            local fname = vim.api.nvim_buf_get_name(bufnr)
            guarded(vim.fs.root(fname, "go.work") or vim.fs.root(fname, "go.mod"))
          end,
        },
        -- Disabled for RAM (~900 MiB). stylua checks Lua formatting.
        lua_ls = { enabled = false },
        -- Start outside the repo so dot_config/ doesn't shadow global mise config. Inherit
        -- nvim-lspconfig's mise-specific root_markers so non-mise TOML files stay unattached.
        mise = {
          mason = false,
          cmd_cwd = vim.env.HOME,
          init_options = { formatting = false, hover = false, completion = false },
        },
        ruff = { mason = false },
        -- OpenTofu language server (configured directly without the terraform extra).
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
  -- ty discovers the project .venv itself.
  { "linux-cultist/venv-selector.nvim", enabled = false },
}
