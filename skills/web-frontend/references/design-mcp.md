---
name: design-mcp
description: "Use Google Design MCP (Material Symbols, M3 palettes, fonts) and Google Stitch MCP (DESIGN.md prototypes and variants) in web projects."
---

# Google Design MCP and Stitch MCP

Pair Google's two managed remote MCP servers ([overview](https://developers.google.com/design-mcp/overview)) with [ui-design](ui-design.md) for icon lookup, Material 3 palettes, and screen prototyping.

## Choose the Right Server

### Google Design MCP (zero auth, headless primitives)

- `https://design.googleapis.com/mcp` needs no auth and exposes `search_icons`, `icons_instructions`, `generate_color_scheme`, `search_fonts`, and `describe_font`.
- Use `search_icons` and `icons_instructions` to replace plain text placeholder tiles with Material Symbols.
- Use `generate_color_scheme`, `search_fonts`, and `describe_font` for client M3 palettes or font pairings, keeping `~/.agents/DESIGN.md` unchanged on personal sites.

### Google Stitch MCP (keyed screen prototyping)

- Endpoint `https://stitch.googleapis.com/mcp` authenticates with `X-Goog-Api-Key` stored via `dot secret set STITCH_API_KEY` or Google ADC.
- Upload `~/.agents/DESIGN.md` using `upload_design_md` and `create_design_system_from_design_md`.
- Generate and iterate with `create_project`, `generate_screen_from_text`, `generate_variants`, `edit_screens`, `apply_design_system`, and `download_file`.
- Run Pass 1 from [ui-design](ui-design.md#four-pass-autonomous-site-workflow) before prompting Stitch, then translate exported HTML into lean native HTML, `templ`, or standalone Tailwind.

## Project-Scoped Setup and Security

- Add both servers only in repo host MCP config (`.agents/mcp_config.json`, `.mcp.json`, or `.pi/mcp.json`) per [mcp-setup](../../agent-harnesses/references/mcp-setup.md) so non-web sessions stay lean.
- Launch the host via `dot secret exec STITCH_API_KEY -- agy` per [authentication](../../dot-cli/references/authentication.md#scoped-credentials) so `${STITCH_API_KEY}` resolves in memory without hitting files or chat.
- Send only synthetic copy and public brand tokens to remote endpoints, never private customer data or credentials.
- For one-off lookups without MCP registration, send a Streamable HTTP `tools/list` POST directly to either endpoint.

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
