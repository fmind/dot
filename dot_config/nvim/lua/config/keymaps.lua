-- Docs: https://www.lazyvim.org/configuration/general
local map = vim.keymap.set

-- Access literal (physical) line movement via gj/gk.
-- Plain j/k are left to LazyVim's count-aware default (v:count == 0 ? 'gj' : 'j'),
-- so {count}j/{count}k keep jumping real lines with relativenumber.
map({ "n", "x" }, "gj", "j", { desc = "Down (physical line)", silent = true })
map({ "n", "x" }, "gk", "k", { desc = "Up (physical line)", silent = true })

-- Keep forward buffer order while Snacks preserves splits and prompts before deletion.
local function bdelete_next()
  local buf = vim.api.nvim_get_current_buf()
  local win = vim.api.nvim_get_current_win()
  local buffers = vim.fn.getbufinfo({ buflisted = 1 })
  local next_buf
  for _, info in ipairs(buffers) do
    if info.bufnr > buf then
      next_buf = info.bufnr
      break
    end
  end
  next_buf = next_buf or (buffers[1] and buffers[1].bufnr)
  Snacks.bufdelete(buf)
  -- Cancellation leaves the original buffer displayed in the current window (even if unlisted).
  if vim.api.nvim_win_is_valid(win) and vim.api.nvim_win_get_buf(win) == buf then
    return
  end
  if next_buf and next_buf ~= buf and vim.api.nvim_buf_is_valid(next_buf) and vim.api.nvim_win_is_valid(win) then
    vim.api.nvim_win_set_buf(win, next_buf)
  end
end
map("n", "<leader>bd", bdelete_next, { desc = "Delete Buffer (next)" })

map("n", "<leader>fh", function()
  local path = vim.fn.expand("%:p")
  if vim.bo.buftype ~= "" or path == "" then
    vim.notify("Buffer has no file path", vim.log.levels.WARN, { title = "File Path" })
    return
  end
  vim.fn.setreg("+", path)
  vim.fn.setreg('"', path)
  vim.notify(path, vim.log.levels.INFO, { title = "Full Path (Copied)" })
end, { desc = "Show and Copy Full Path" })
