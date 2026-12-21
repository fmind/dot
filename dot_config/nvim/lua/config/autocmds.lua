-- Docs: https://www.lazyvim.org/configuration/general
-- Continue bullet, numbered, and task lists on <CR> in prose buffers (outdent/end on empty items).
local function continue_list()
  local line = vim.api.nvim_get_current_line()
  local row, col = unpack(vim.api.nvim_win_get_cursor(0))
  local indent, marker, rest = line:match("^(%s*)([-*+]%s+)(.*)$")
  if not marker then
    local number, delimiter, space
    indent, number, delimiter, space, rest = line:match("^(%s*)(%d+)([.)])(%s+)(.*)$")
    marker = number and (number + 1) .. delimiter .. space
  end
  local text = rest and rest:match("^%[[ xX]%]%s+(.*)$")
  if text then
    marker, rest = marker .. "[ ] ", text
  end
  if not marker or col < #line - #rest then
    -- Insert ahead of pending keys: appending would reorder macros and :normal.
    vim.api.nvim_feedkeys(vim.keycode("<CR>"), "ni", false)
  elseif rest ~= "" then
    vim.api.nvim_buf_set_lines(0, row - 1, row, true, { line:sub(1, col), indent .. marker .. line:sub(col + 1) })
    vim.api.nvim_win_set_cursor(0, { row + 1, #indent + #marker })
  elseif indent ~= "" then
    vim.api.nvim_feedkeys(vim.keycode("<C-d>"), "ni", false)
  else
    vim.api.nvim_set_current_line("")
  end
end

-- Attach on InsertEnter: LazyVim loads this file after the startup buffer was entered, and
-- unnamed scratch buffers never fire FileType. Clear <CR> if the buffer later becomes code.
local prose = { [""] = true, gitcommit = true, markdown = true, text = true }
vim.api.nvim_create_autocmd("InsertEnter", {
  group = vim.api.nvim_create_augroup("dot_continue_list", { clear = true }),
  callback = function(event)
    if vim.bo[event.buf].buftype == "" and prose[vim.bo[event.buf].filetype] then
      vim.b[event.buf].dot_continue_list = true
      vim.keymap.set("i", "<CR>", continue_list, { buffer = event.buf, desc = "Continue List" })
    elseif vim.b[event.buf].dot_continue_list then
      vim.b[event.buf].dot_continue_list = false
      pcall(vim.keymap.del, "i", "<CR>", { buffer = event.buf })
    end
  end,
})

-- Markdown: no auto-wrap while typing. Soft wrap is set in options.lua (with
-- LazyVim's linebreak default); textwidth stays untouched so EditorConfig drives gq.
vim.api.nvim_create_autocmd("FileType", {
  group = vim.api.nvim_create_augroup("dot_markdown_wrap", { clear = true }),
  pattern = "markdown",
  callback = function()
    vim.opt_local.formatoptions:remove("t")
  end,
})

-- Reload files changed by agents in other panes. LazyVim only checks on FocusGained and
-- terminal exit, which never fire while Neovim keeps focus. Insert mode is left alone.
vim.api.nvim_create_autocmd({ "BufEnter", "CursorHold" }, {
  group = vim.api.nvim_create_augroup("checktime_idle", { clear = true }),
  callback = function()
    if vim.bo.buftype == "" and vim.fn.getcmdwintype() == "" then
      vim.cmd.checktime()
    end
  end,
})

-- Restore expression folding when a buffer preloaded in the background (e.g. via bufload)
-- lands in a window still stuck on LazyVim's global foldmethod = "indent".
vim.api.nvim_create_autocmd("BufWinEnter", {
  group = vim.api.nvim_create_augroup("dot_restore_foldexpr", { clear = true }),
  callback = function(event)
    local buf = event.buf
    if vim.bo[buf].buftype ~= "" then
      return
    end
    local foldmethod, foldexpr
    local clients = vim.lsp.get_clients({ bufnr = buf, method = "textDocument/foldingRange" })
    if #clients > 0 then
      foldmethod = "expr"
      foldexpr = "v:lua.vim.lsp.foldexpr()"
    else
      local ft = vim.bo[buf].filetype
      local lang = ft ~= "" and vim.treesitter.language.get_lang(ft) or nil
      if lang and lang ~= "" and vim.treesitter.query.get(lang, "folds") then
        local ok, parser = pcall(vim.treesitter.get_parser, buf, lang)
        if ok and parser then
          foldmethod = "expr"
          foldexpr = "v:lua.LazyVim.treesitter.foldexpr()"
        end
      end
    end
    if not foldmethod then
      return
    end
    for _, win in ipairs(vim.fn.win_findbuf(buf)) do
      if vim.wo[win][0].foldmethod == "indent" then
        vim.wo[win][0].foldmethod = foldmethod
        vim.wo[win][0].foldexpr = foldexpr
      end
    end
  end,
})

-- Never persist swap, backup, undo, modeline, or shada state when editing secret files.
local secret_templates = {
  [".env.example"] = true,
  [".env.sample"] = true,
  [".env.template"] = true,
  [".env.dist"] = true,
}
vim.api.nvim_create_autocmd({ "BufReadPre", "BufNewFile" }, {
  group = vim.api.nvim_create_augroup("dot_secret_buffer", { clear = true }),
  pattern = {
    "*/.config/dot/secrets/*",
    "*/.config/bf/credentials/*",
    "*/.config/chezmoi/key.txt",
    "*/.config/gws/*",
    "*/.config/gws-*/*",
    "*/.config/gh/hosts.yml",
    "*/.pi/agent/auth.json",
    "*/.pi/agent/mcp-auth.json",
    "*/.sonar/sonarqube-cli/tokens.json",
    "*/.private.fish",
    "*/.ssh/id_*",
    "*/.env",
    "*/.env.*",
    ".env",
    ".env.*",
    "*.pem",
    "*.key",
  },
  callback = function(event)
    local name = vim.fn.fnamemodify(event.match, ":t"):lower()
    if secret_templates[name] or name:sub(-4) == ".pub" then
      return
    end
    vim.opt_local.swapfile = false
    vim.opt_local.undofile = false
    vim.opt_local.modeline = false
    vim.o.backup = false
    vim.o.writebackup = false
    vim.o.shada = ""
  end,
})
