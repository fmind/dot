-- Docs: https://www.lazyvim.org/configuration/general

-- Markdown: no auto-wrap while typing. Soft wrap is set in options.lua (with
-- LazyVim's linebreak default). Textwidth stays untouched so EditorConfig drives gq.
vim.api.nvim_create_autocmd("FileType", {
  group = vim.api.nvim_create_augroup("dot_markdown_wrap", { clear = true }),
  pattern = { "markdown", "markdown.mdx" },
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
    local foldexpr
    local clients = vim.lsp.get_clients({ bufnr = buf, method = "textDocument/foldingRange" })
    if #clients > 0 then
      foldexpr = "v:lua.vim.lsp.foldexpr()"
    else
      local ft = vim.bo[buf].filetype
      local lang = ft ~= "" and vim.treesitter.language.get_lang(ft) or nil
      if lang and lang ~= "" then
        local ok_q, query = pcall(vim.treesitter.query.get, lang, "folds")
        if ok_q and query then
          local ok_p, parser = pcall(vim.treesitter.get_parser, buf, lang)
          if ok_p and parser then
            foldexpr = "v:lua.LazyVim.treesitter.foldexpr()"
          end
        end
      end
    end
    if not foldexpr then
      return
    end
    for _, win in ipairs(indent_wins) do
      vim.wo[win][0].foldmethod = "expr"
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

local function build_secret_patterns()
  local patterns = {
    "*/.aws/credentials",
    "*/.aws/sso/cache/*",
    "*/.azure/accessTokens.json",
    "*/.azure/msal_token_cache.json",
    "*/.cache/huggingface/*",
    "*/.config/age/*",
    "*/.config/antigravity/plugin-secrets.json",
    "*/.config/bf/credentials/*",
    "*/.config/chezmoi/key.txt",
    "*/.config/configstore/firebase-tools.json",
    "*/.config/dot/secrets/*",
    "*/.config/fnox/*",
    "*/.config/gcloud/access_tokens.db",
    "*/.config/gcloud/application_default_credentials.json",
    "*/.config/gcloud/credentials.db",
    "*/.config/gcloud/legacy_credentials/*",
    "*/.config/gh/hosts.yml",
    "*/.config/gws/*",
    "*/.config/gws-*/*",
    "*/.config/pup/*",
    "*/.config/resend/*",
    "*/.config/sops/*",
    "*/.copilot/apps.json",
    "*/.copilot/hosts.json",
    "*/.databrickscfg",
    "*/.docker/config.json",
    "*/.gemini/antigravity-cli/antigravity-oauth-token",
    "*/.gemini/antigravity/mcp_oauth_tokens.json",
    "*/.gemini/oauth_creds.json",
    "*/.git-credentials",
    "*/.gnupg/*",
    "*/.kaggle/kaggle.json",
    "*/.kube/config",
    "*/.my.cnf",
    "*/.netrc",
    "*/.npmrc",
    "*/.pgpass",
    "*/.pi/agent/auth.json",
    "*/.pi/agent/mcp-auth.json",
    "*/.private.fish",
    "*/.pypirc",
    "*/.sonar/sonarqube-cli/*",
    "*/.ssh/id_*",
    "*/.terraform.d/credentials.tfrc.json",
    "*/.vault-token",
    ".env",
    ".env.*",
    ".fnox.local.toml",
    "fnox.local.toml",
    "*.pem",
    "*.key",
  }
  local function add_env(name, suffix)
    local raw = vim.env[name]
    if raw and raw ~= "" then
      local norm = vim.fs.normalize(raw)
      patterns[#patterns + 1] = norm .. suffix
    end
  end
  add_env("CLOUDSDK_CONFIG", "/*")
  add_env("FNOX_AGE_KEY_FILE", "")
  add_env("GOOGLE_WORKSPACE_CLI_CONFIG_DIR", "/*")
  add_env("GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE", "")
  add_env("SONARQUBE_CLI_KEYCHAIN_FILE", "")
  local xdg = vim.env.XDG_CONFIG_HOME
  if xdg and xdg ~= "" then
    local norm = vim.fs.normalize(xdg)
    if vim.fs.basename(norm) ~= ".config" then
      local base_count = #patterns
      for i = 1, base_count do
        local rel = patterns[i]:match("^%*/%.config(/.+)$")
        if rel then
          patterns[#patterns + 1] = norm .. rel
        end
      end
    end
  end
  return patterns
end

vim.api.nvim_create_autocmd({ "BufReadPre", "BufNewFile", "BufWritePre", "FileReadPre" }, {
  group = vim.api.nvim_create_augroup("dot_secret_buffer", { clear = true }),
  pattern = build_secret_patterns(),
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
