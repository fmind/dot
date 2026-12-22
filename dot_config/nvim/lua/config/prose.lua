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
  if rest then
    local text = rest:match("^%[[ xX]%]%s+(.*)$") or (rest:match("^%[[ xX]%]$") and "")
    if text then
      marker, rest = marker .. "[ ] ", text
    end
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
local prose = { [""] = true, gitcommit = true, markdown = true, ["markdown.mdx"] = true, text = true, typst = true }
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
