-- Docs: https://www.lazyvim.org/plugins/lsp · https://mise.jdx.dev/ide-integration.html
return {
  {
    "neovim/nvim-lspconfig",
    opts = {
      servers = {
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
