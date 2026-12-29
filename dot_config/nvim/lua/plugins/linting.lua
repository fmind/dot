-- Docs: https://www.lazyvim.org/plugins/linting
local gci_severities = {
  error = vim.diagnostic.severity.ERROR,
  warning = vim.diagnostic.severity.WARN,
  refactor = vim.diagnostic.severity.INFO,
  convention = vim.diagnostic.severity.HINT,
}

local function decode_json(output)
  if not output or vim.trim(output) == "" then
    return nil
  end
  local ok_json, decoded = pcall(vim.json.decode, output)
  return ok_json and type(decoded) == "table" and decoded or nil
end

local function real_path(path)
  local abs = vim.fn.fnamemodify(path, ":p")
  return vim.fs.normalize(vim.uv.fs_realpath(abs) or abs)
end

local function zero_based(n)
  local v = tonumber(n)
  return v and v > 0 and v - 1 or 0
end

local function matches_buffer(bufnr, cwd, filename)
  if not filename or filename == "" then
    return false
  end
  local bufname = vim.api.nvim_buf_get_name(bufnr)
  if bufname == "" then
    return false
  end
  local cur = real_path(bufname)
  return cur == real_path(filename) or cur == real_path(vim.fs.joinpath(cwd or "", filename))
end

return {
  {
    "mfussenegger/nvim-lint",
    opts = function(_, opts)
      opts.linters_by_ft = opts.linters_by_ft or {}
      opts.linters = opts.linters or {}
      local function assign_ft(filetypes, linters)
        for _, filetype in ipairs(filetypes) do
          opts.linters_by_ft[filetype] = vim.deepcopy(linters)
        end
      end
      local function root_gated(name, bin, markers, spec, gate_opts)
        local disk_only = gate_opts and gate_opts.disk_only or false
        local linter = spec or {}
        linter.condition = function(ctx)
          local lint = package.loaded.lint
          local target = lint
              and lint.linters
              and type(rawget(lint.linters, name)) == "table"
              and rawget(lint.linters, name)
            or nil
          local function disable()
            if target then
              target.cwd = nil
            end
            return false
          end
          if vim.bo.buftype ~= "" or not ctx.filename or ctx.filename == "" then
            return disable()
          end
          if disk_only and vim.bo.modified then
            return disable()
          end
          local root = vim.fs.root(ctx.filename, markers)
          if vim.fn.executable(bin) ~= 1 or not root then
            return disable()
          end
          -- LazyVim runs condition(ctx) synchronously right before lint.try_lint(names),
          -- and nvim-lint does not accept a function cwd.
          if target then
            target.cwd = real_path(root)
          end
          return true
        end
        opts.linters[name] = linter
      end
      -- Gate Vale on an explicit project config so code-only repos stay quiet. This also overrides markdownlint-cli2.
      root_gated("vale", "vale", { ".vale.ini", "_vale.ini" })
      assign_ft({ "markdown", "markdown.mdx", "typst" }, { "vale" })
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
            return real_path(vim.fs.dirname(vim.api.nvim_buf_get_name(0)))
          end,
        },
        parser = function(output, bufnr, cwd)
          local decoded = decode_json(output)
          if not decoded or type(decoded.Issues) ~= "table" then
            return {}
          end
          local diagnostics = {}
          for _, item in ipairs(decoded.Issues) do
            local pos = item.Pos
            if pos and matches_buffer(bufnr, cwd, pos.Filename) then
              local line = zero_based(pos.Line)
              local col = zero_based(pos.Column)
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
          return diagnostics
        end,
      }
      package.loaded["lint.linters.golangcilint"] = golangcilint
      if
        package.loaded.lint
        and package.loaded.lint.linters
        and rawget(package.loaded.lint.linters, "golangcilint") == nil
      then
        rawset(package.loaded.lint.linters, "golangcilint", golangcilint)
      end
      root_gated("golangcilint", "golangci-lint", "go.mod", golangcilint, { disk_only = true })
      return opts
    end,
  },
}
