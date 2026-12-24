-- Docs: https://www.lazyvim.org/configuration/general
vim.g.lazyvim_python_lsp = "ty"

for _, provider in ipairs({ "node", "perl", "python3", "ruby" }) do
  vim.g["loaded_" .. provider .. "_provider"] = 0
end

local opt = vim.opt
opt.wrap = true
opt.scrolloff = 15
opt.timeoutlen = 400

if vim.o.diff then
  vim.cmd.packadd("nvim.difftool")
end

require("config.clipboard")
