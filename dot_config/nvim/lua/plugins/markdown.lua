-- Docs: https://github.com/brianhuster/live-preview.nvim
-- Browser preview in pure Lua: live updates while typing, sync scroll, KaTeX, and Mermaid,
-- without markdown-preview.nvim's Node build. The server binds to 127.0.0.1 only.
-- Markdown fences use the bundled Mermaid 11.3.0. Standalone .mmd buffers render offline
-- through the local Mermaid 13 CLI into a cached HTML page that reloads on save.

-- File the browser was last opened on: <leader>cp closes the preview on that file and
-- retargets it from any other, since the browser tab cannot follow buffer switches.
-- Each start binds a fresh ephemeral port to avoid port 5500 collisions across Neovim
-- instances and same-URL ETag/WebSocket collisions when dynamic_root is enabled.
-- Deleting that buffer (:bd, <leader>bd) also closes the preview.
local previewed
local render_seq = 0

local html_escapes = {
  ["&"] = "&amp;",
  ["<"] = "&lt;",
  [">"] = "&gt;",
  ['"'] = "&quot;",
  ["'"] = "&#39;",
}

local function html_escape(text)
  return (text:gsub("[&<>\"']", html_escapes))
end

local function read_host_css()
  local home = vim.uv.os_homedir()
  if not home or home == "" then
    return ""
  end
  local path = vim.fs.joinpath(home, ".agents", "themes", "mermaid", "fmind.css")
  local fd = io.open(path, "r")
  if not fd then
    return ""
  end
  local css = fd:read("*a") or ""
  fd:close()
  return css:gsub("</style>", "<\\/style>")
end

local function build_mermaid_html(title, svg)
  local body = svg:gsub("^%s*<%?xml[^>]*%?>%s*", "")
  local host_css = read_host_css()
  return table.concat({
    "<!DOCTYPE html>",
    '<html lang="en">',
    "<head>",
    '<meta charset="UTF-8">',
    '<meta name="viewport" content="width=device-width, initial-scale=1.0">',
    "<title>" .. html_escape(title) .. "</title>",
    "<style>",
    "*{box-sizing:border-box}",
    "body{margin:0;min-height:100vh;padding:24px;display:flex;justify-content:center;align-items:flex-start;background:#ffffff;color:#202124}",
    "main{max-width:100%}",
    "svg{display:block;max-width:100%;height:auto;cursor:zoom-in}",
    "body.full{justify-content:flex-start;overflow:auto}",
    "body.full main{max-width:none}",
    "body.full svg{max-width:none;cursor:zoom-out}",
    host_css,
    "</style>",
    "</head>",
    "<body>",
    "<main>" .. body .. "</main>",
    '<script>document.querySelector("main").addEventListener("click",function(){var s=this.querySelector("svg"),f=document.body.classList.toggle("full");if(s&&s.viewBox&&s.viewBox.baseVal.width){s.style.width=f?s.viewBox.baseVal.width+"px":""}});</script>',
    "</body>",
    "</html>",
  }, "\n")
end

local function write_mermaid_html(html)
  local dir = vim.fs.joinpath(vim.fn.stdpath("cache"), "mermaid-preview")
  vim.fn.mkdir(dir, "p")
  local target = vim.fs.joinpath(dir, "preview.html")
  local tmp = target .. ".tmp"
  local fd, open_err = io.open(tmp, "wb")
  if not fd then
    return nil, open_err
  end
  local ok, write_err = fd:write(html)
  fd:close()
  if not ok then
    vim.uv.fs_unlink(tmp)
    return nil, write_err
  end
  local renamed, rename_err = vim.uv.fs_rename(tmp, target)
  if not renamed then
    vim.uv.fs_unlink(tmp)
    return nil, rename_err
  end
  return target, nil
end

local function is_listening()
  local server = require("livepreview").serverObj
  local handle = server and server.server
  return handle ~= nil and handle:getsockname() ~= nil
end

local function pick_free_port(host)
  local probe = vim.uv.new_tcp()
  if not probe then
    return nil, "failed to create TCP socket"
  end
  local bind_ok, bind_err = probe:bind(host, 0)
  if bind_ok ~= 0 then
    probe:close()
    return nil, bind_err or "failed to bind ephemeral port"
  end
  local sock = probe:getsockname()
  local port = sock and sock.port
  probe:close()
  if not port then
    return nil, "failed to read ephemeral port"
  end
  return port, nil
end

local function close()
  render_seq = render_seq + 1
  vim.api.nvim_create_augroup("dot_live_preview_buffer", { clear = true })
  previewed = nil
  if require("livepreview").is_running() then
    vim.cmd.LivePreview("close")
  end
end

local function bind_buffer_lifecycle(buf, file, on_save)
  local group = vim.api.nvim_create_augroup("dot_live_preview_buffer", { clear = true })
  vim.api.nvim_create_autocmd("BufDelete", {
    group = group,
    buffer = buf,
    once = true,
    callback = vim.schedule_wrap(close),
  })
  if on_save then
    vim.api.nvim_create_autocmd("BufWritePost", {
      group = group,
      buffer = buf,
      callback = function()
        if is_listening() and previewed == file then
          on_save()
        end
      end,
    })
  end
end

local function start_preview(buf, file, target_path, on_save)
  local lp_config = require("livepreview.config")
  local host = lp_config.config.address or "127.0.0.1"
  local port, port_err = pick_free_port(host)
  if not port then
    vim.notify("Live Preview port allocation failed: " .. tostring(port_err), vim.log.levels.ERROR, {
      title = "Live Preview",
    })
    return false
  end
  lp_config.set({ port = port })
  if target_path then
    vim.cmd.LivePreview({ "start", vim.fn.fnameescape(target_path) })
  else
    -- `start` restarts a running server on the current file and opens its tab.
    vim.cmd.LivePreview("start")
  end
  if not is_listening() then
    close()
    vim.notify(("Live Preview failed to listen on %s:%d"):format(host, port), vim.log.levels.ERROR, {
      title = "Live Preview",
    })
    return false
  end
  previewed = file
  bind_buffer_lifecycle(buf, file, on_save)
  return true
end

local function render_mermaid(buf, file, on_ready)
  if vim.fn.executable("mermaid") ~= 1 then
    vim.notify("mermaid CLI not found in PATH", vim.log.levels.ERROR, { title = "Live Preview" })
    return
  end
  render_seq = render_seq + 1
  local seq = render_seq
  local source = table.concat(vim.api.nvim_buf_get_lines(buf, 0, -1, false), "\n")
  vim.system(
    { "mermaid", "render", "-", "--format", "svg" },
    { stdin = source, text = true },
    vim.schedule_wrap(function(res)
      if seq ~= render_seq or not vim.api.nvim_buf_is_valid(buf) then
        return
      end
      local svg = res.stdout or ""
      if res.code ~= 0 or vim.trim(svg) == "" then
        local err = vim.trim(res.stderr or "")
        vim.notify(err ~= "" and err or "mermaid render failed", vim.log.levels.ERROR, { title = "Live Preview" })
        return
      end
      local html_path, write_err = write_mermaid_html(build_mermaid_html(vim.fs.basename(file), svg))
      if not html_path then
        vim.notify(tostring(write_err), vim.log.levels.ERROR, { title = "Live Preview" })
        return
      end
      if on_ready then
        on_ready(html_path)
      end
    end)
  )
end

local function toggle()
  local buf = vim.api.nvim_get_current_buf()
  local file = vim.api.nvim_buf_get_name(buf)
  if is_listening() and previewed == file then
    return close()
  end
  if file == "" or vim.uv.fs_stat(file) == nil then
    vim.notify("Save the buffer before starting Live Preview", vim.log.levels.WARN, { title = "Live Preview" })
    return
  end
  if vim.bo[buf].filetype == "mermaid" then
    render_mermaid(buf, file, function(html_path)
      start_preview(buf, file, html_path, function()
        render_mermaid(buf, file)
      end)
    end)
    return
  end
  render_seq = render_seq + 1
  start_preview(buf, file)
end

return {
  -- Replace markdown-preview.nvim (declared by lang.markdown with a Node build hook) with live-preview.nvim.
  { "iamcco/markdown-preview.nvim", enabled = false },
  {
    "brianhuster/live-preview.nvim",
    cmd = "LivePreview",
    opts = {
      -- Serve each previewed file from its own directory so files outside cwd do not open /nil.
      dynamic_root = true,
    },
    config = function(_, opts)
      require("livepreview.config").set(opts)
    end,
    keys = {
      {
        "<leader>cp",
        toggle,
        ft = { "markdown", "asciidoc", "html", "svg", "mermaid" },
        desc = "Live Preview (toggle or switch file)",
      },
    },
  },
}
