-- Docs: https://www.lazyvim.org/configuration/general

-- Markdown: no auto-wrap while typing. Soft wrap is set in options.lua (with
-- LazyVim's linebreak default); textwidth stays untouched so EditorConfig drives gq.
vim.api.nvim_create_autocmd("FileType", {
  group = vim.api.nvim_create_augroup("dot_markdown_wrap", { clear = true }),
  pattern = "markdown",
  callback = function()
    vim.opt_local.formatoptions:remove("t")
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
    local indent_wins = {}
    for _, win in ipairs(vim.fn.win_findbuf(buf)) do
      if vim.wo[win][0].foldmethod == "indent" then
        indent_wins[#indent_wins + 1] = win
      end
    end
    if #indent_wins == 0 then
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
    for _, win in ipairs(indent_wins) do
      vim.wo[win][0].foldmethod = foldmethod
      vim.wo[win][0].foldexpr = foldexpr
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
vim.api.nvim_create_autocmd({ "BufReadPre", "BufNewFile", "BufWritePre", "FileReadPre" }, {
  group = vim.api.nvim_create_augroup("dot_secret_buffer", { clear = true }),
  pattern = {
    "*/.aws/credentials",
    "*/.cache/huggingface/*",
    "*/.config/antigravity/plugin-secrets.json",
    "*/.config/bf/credentials/*",
    "*/.config/chezmoi/key.txt",
    "*/.config/configstore/firebase-tools.json",
    "*/.config/dot/secrets/*",
    "*/.config/gcloud/*",
    "*/.config/gh/hosts.yml",
    "*/.config/gws/*",
    "*/.config/gws-*/*",
    "*/.config/pup/*",
    "*/.copilot/*",
    "*/.docker/config.json",
    "*/.gemini/antigravity-cli/*",
    "*/.gemini/antigravity/mcp_oauth_tokens.json",
    "*/.gemini/oauth_creds.json",
    "*/.git-credentials",
    "*/.gnupg/*",
    "*/.kube/config",
    "*/.netrc",
    "*/.npmrc",
    "*/.pgpass",
    "*/.pi/agent/auth.json",
    "*/.pi/agent/mcp-auth.json",
    "*/.private.fish",
    "*/.pypirc",
    "*/.sonar/sonarqube-cli/tokens.json",
    "*/.ssh/id_*",
    "*/.terraform.d/credentials.tfrc.json",
    "*/.vault-token",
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
    vim.bo[event.buf].swapfile = false
    vim.bo[event.buf].undofile = false
    vim.bo[event.buf].modeline = false
    vim.o.backup = false
    vim.o.writebackup = false
    vim.o.shada = ""
  end,
})
