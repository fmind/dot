---
name: design-mcp
description: "Use Google Design MCP (Material Symbols, M3 palettes, fonts) and Google Stitch MCP (DESIGN.md prototypes and variants) in web projects."
---

# Google Design MCP and Stitch MCP

Pair Google's two managed remote MCP servers with [ui-design](ui-design/GUIDE.md) and [copy](ui-design/copy.md) for icon lookup, Material 3 palettes, and rapid screen prototyping without global context bloat.

## Choose the Right Server

### Google Design MCP (zero auth, headless primitives)

- Endpoint `https://design.googleapis.com/mcp` needs no API key or OAuth and exposes five read-only tools: `search_icons`, `icons_instructions`, `generate_color_scheme`, `search_fonts`, and `describe_font`.
- Use `search_icons` and `icons_instructions` on any site to replace plain text placeholder tiles with real Material Symbols.
- Use `generate_color_scheme`, `search_fonts`, and `describe_font` when creating Material 3 palettes or font pairings for customer brands, keeping Fmind's fixed `~/.agents/DESIGN.md` palette unchanged on personal sites.

### Google Stitch MCP (keyed screen prototyping)

- Endpoint `https://stitch.googleapis.com/mcp` authenticates with `X-Goog-Api-Key` stored via `dot secret set STITCH_API_KEY` or Google ADC.
- Upload `~/.agents/DESIGN.md` using `upload_design_md` and `create_design_system_from_design_md`.
- Generate and iterate with `create_project`, `generate_screen_from_text`, `generate_variants`, `edit_screens`, `apply_design_system`, and `download_file`.
- Run Pass 1 from [copy](ui-design/copy.md) before prompting Stitch so prototypes carry clean outcome copy, then translate exported HTML into lean native HTML, `templ`, or standalone Tailwind instead of shipping raw generated markup.

## Project-Scoped Setup and Security

### Register per web repository

- Add both servers only in the repo's host MCP config (`.agents/mcp_config.json`, `.mcp.json`, or `.pi/mcp.json`) per [mcp-setup](../../agent-harnesses/references/mcp-setup.md) so non-web sessions avoid extra tool schemas.
- Launch the coding host through `dot secret exec STITCH_API_KEY -- agy` per [authentication](../../dot-cli/references/authentication.md#scoped-credentials) so `${STITCH_API_KEY}` resolves in memory without storing secrets in files or chat.
- Send only synthetic copy and public brand tokens to remote Stitch or Design MCP endpoints, never private customer data or credentials.

```json
{
  "mcpServers": {
    "google-design": {
      "serverUrl": "https://design.googleapis.com/mcp"
    },
    "stitch": {
      "serverUrl": "https://stitch.googleapis.com/mcp",
      "headers": {
        "X-Goog-Api-Key": "${STITCH_API_KEY}"
      }
    }
  }
}
```

### Direct JSON-RPC probe without MCP registration

- Query `tools/list` over Streamable HTTP when a headless task only needs a one-off lookup without registering MCP servers.

```bash
curl -sS --max-time 10 -X POST "https://design.googleapis.com/mcp" \
  -H "Content-Type: application/json" \
  -H "Accept: application/json, text/event-stream" \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}'

dot secret exec STITCH_API_KEY -- sh -c 'printf "header = \"X-Goog-Api-Key: %s\"\n" "$STITCH_API_KEY" | curl -sS --max-time 10 -K - -X POST "https://stitch.googleapis.com/mcp" \
  -H "Content-Type: application/json" \
  -H "Accept: application/json, text/event-stream" \
  -d "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/list\",\"params\":{}}"'
```

## Documentation

- [Google Design MCP Overview](https://developers.google.com/design-mcp/overview)
- [ui-design](ui-design/GUIDE.md)
- [copy](ui-design/copy.md)
- [mcp-setup](../../agent-harnesses/references/mcp-setup.md)
