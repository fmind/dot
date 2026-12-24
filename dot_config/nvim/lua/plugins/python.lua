-- Docs: https://www.lazyvim.org/extras/lang/python
-- The ruff and ty language servers live in lsp.lua with the other servers.
return {
  -- ty discovers the project .venv itself.
  { "linux-cultist/venv-selector.nvim", enabled = false },
}
