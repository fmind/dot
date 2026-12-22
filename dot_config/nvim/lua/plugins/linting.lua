-- Docs: https://www.lazyvim.org/plugins/linting
local gci_severities = {
  error = vim.diagnostic.severity.ERROR,
  warning = vim.diagnostic.severity.WARN,
  refactor = vim.diagnostic.severity.INFO,
  convention = vim.diagnostic.severity.HINT,
}

local tf_severities = {
  warning = vim.diagnostic.severity.WARN,
  error = vim.diagnostic.severity.ERROR,
  notice = vim.diagnostic.severity.INFO,
}

local function decode_json(output)
  if not output or vim.trim(output) == "" then
    return nil
  end
  local ok_json, decoded = pcall(vim.json.decode, output)
  return ok_json and type(decoded) == "table" and decoded or nil
end

local function norm_path(path)
  return vim.fs.normalize(vim.fn.fnamemodify(path, ":p"))
end

local function safe_json_parser(parser)
  return function(output, bufnr, cwd)
    if not decode_json(output) then
      return {}
    end
    return parser(output, bufnr, cwd)
  end
end

return {
  {
    "mfussenegger/nvim-lint",
    opts = function(_, opts)
      opts.linters_by_ft = opts.linters_by_ft or {}
      local ok, lint = pcall(require, "lint")
      opts.linters = opts.linters or {}
      local function assign_ft(filetypes, linters)
        for _, filetype in ipairs(filetypes) do
          opts.linters_by_ft[filetype] = linters
        end
      end
      local function root_gated(name, bin, markers, spec)
        local linter = spec or {}
        linter.condition = function(ctx)
          local root = vim.fs.root(ctx.filename, markers)
          if vim.fn.executable(bin) ~= 1 or not root then
            if ok and lint.linters and type(rawget(lint.linters, name)) == "table" then
              rawget(lint.linters, name).cwd = nil
            end
            return false
          end
          -- LazyVim runs condition(ctx) synchronously right before lint.try_lint(names),
          -- and nvim-lint does not accept a function cwd.
          if ok and lint.linters and type(rawget(lint.linters, name)) == "table" then
            rawget(lint.linters, name).cwd = root
          end
          return true
        end
        opts.linters[name] = linter
      end
      -- Gate Vale on an explicit project config so code-only repos stay quiet; this also overrides markdownlint-cli2.
      root_gated("vale", "vale", { ".vale.ini", "_vale.ini" })
      assign_ft({ "markdown", "markdown.mdx", "typst" }, { "vale" })
      -- Only lint SQL when a repo declares .sqlfluff or .sqruff so project dialects stay explicit.
      root_gated("sqlfluff", "sqlfluff", { ".sqlfluff" })
      root_gated("sqruff", "sqruff", { ".sqruff" })
      assign_ft({ "mysql", "plsql", "sql" }, { "sqlfluff", "sqruff" })
      -- Define golangci-lint v2 directly so nvim-lint's lazy __index never spawns
      -- `golangci-lint version` and `go env GOMOD` during LazyFile startup.
      local golangcilint = {
        cmd = "golangci-lint",
        append_fname = false,
        stream = "stdout",
        args = {
          "run",
          "--output.json.path=stdout",
          "--output.text.path=",
          "--output.tab.path=",
          "--output.html.path=",
          "--output.checkstyle.path=",
          "--output.code-climate.path=",
          "--output.junit-xml.path=",
          "--output.teamcity.path=",
          "--output.sarif.path=",
          "--issues-exit-code=0",
          "--show-stats=false",
          "--path-mode=abs",
          "--allow-parallel-runners",
          function()
            return vim.fs.dirname(vim.api.nvim_buf_get_name(0))
          end,
        },
        parser = function(output, bufnr, cwd)
          local decoded = decode_json(output)
          if not decoded or type(decoded.Issues) ~= "table" then
            return {}
          end
          local cur = norm_path(vim.api.nvim_buf_get_name(bufnr))
          local diagnostics = {}
          for _, item in ipairs(decoded.Issues) do
            local pos = item.Pos
            if pos and pos.Filename then
              local abs = norm_path(pos.Filename)
              local rel = norm_path((cwd or "") .. "/" .. pos.Filename)
              if cur == abs or cur == rel then
                local line = pos.Line > 0 and pos.Line - 1 or 0
                local col = pos.Column > 0 and pos.Column - 1 or 0
                diagnostics[#diagnostics + 1] = {
                  lnum = line,
                  col = col,
                  end_lnum = line,
                  end_col = col,
                  severity = gci_severities[item.Severity] or gci_severities.warning,
                  source = item.FromLinter,
                  message = item.Text,
                }
              end
            end
          end
          return diagnostics
        end,
      }
      if ok and lint.linters then
        lint.linters.golangcilint = golangcilint
      end
      root_gated("golangcilint", "golangci-lint", "go.mod", golangcilint)
      -- OpenTofu replaces terraform_validate; gate both tools per module root
      -- so projects without local/Mason binaries or roots never fail or scan all of cwd.
      local tflint_ok, tflint_mod = pcall(require, "lint.linters.tflint")
      local tflint = tflint_ok and vim.deepcopy(tflint_mod) or {}
      tflint.parser = function(output, bufnr, cwd)
        local decoded = decode_json(output)
        if not decoded or type(decoded.issues) ~= "table" then
          return {}
        end
        local cur = norm_path(vim.api.nvim_buf_get_name(bufnr))
        local diagnostics = {}
        for _, issue in ipairs(decoded.issues) do
          local range = issue.range
          if range and range.filename then
            local abs = norm_path(range.filename)
            local rel = norm_path((cwd or "") .. "/" .. range.filename)
            if cur == abs or cur == rel then
              diagnostics[#diagnostics + 1] = {
                lnum = assert(tonumber(range.start.line)),
                end_lnum = assert(tonumber(range["end"].line)),
                col = assert(tonumber(range.start.column)),
                end_col = assert(tonumber(range["end"].column)),
                severity = tf_severities[issue.rule.severity] or vim.diagnostic.severity.WARN,
                source = "tflint",
                message = string.format("%s (%s)\nReference: %s", issue.message, issue.rule.name, issue.rule.link),
              }
            end
          end
        end
        return diagnostics
      end
      if ok and lint.linters then
        lint.linters.tflint = tflint
      end
      root_gated("tflint", "tflint", { ".terraform", ".git" }, tflint)
      local tofu_ok, tofu_mod = pcall(require, "lint.linters.tofu")
      if tofu_ok then
        local tofu = tofu_mod()
        tofu.args = {
          function()
            return "-chdir=" .. vim.fn.fnamemodify(vim.api.nvim_buf_get_name(0), ":.:h")
          end,
          "validate",
          "-json",
        }
        tofu.condition = function()
          return vim.fn.executable("tofu") == 1
        end
        tofu.parser = safe_json_parser(tofu.parser)
        opts.linters.tofu = tofu
      end
      assign_ft({ "opentofu", "terraform", "tf" }, tofu_ok and { "tofu", "tflint" } or { "tflint" })
      return opts
    end,
  },
  -- Keep tflint Mason-managed when absent from PATH (without the terraform extra).
  { "mason-org/mason.nvim", opts = { ensure_installed = { "tflint" } } },
}
