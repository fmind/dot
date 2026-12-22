---
name: chrome-devtools
description: "Debug Chrome via DevTools MCP/CLI: screenshots, console, network, CWV/Lighthouse, accessibility."
---

# Chrome DevTools

Live Chrome diagnostics via DevTools MCP or its CLI.

[playwright](playwright.md) owns repeatable E2E journeys, and [web-frontend](../SKILL.md) owns UI implementation.

## Setup & CLI Guardrails

### Isolation and privacy flags

- Prefer scoped CLIs and APIs over browser actuation, keeping debugging headless on loopback in an ephemeral (`--isolated`) or dedicated `0700` profile.
- Workstation sets `CHROME_DEVTOOLS_MCP_NO_USAGE_STATISTICS=1`.
- Keep `--no-usage-statistics`, `--no-performance-crux`, `--redact-network-headers`, and `--no-file-navigations` on external hosts.
- Scope persistent runs with `--allowedUrlPattern` and `--idleTimeout=15m`.

### MCP vs portable CLI

- Use the `chrome-devtools` MCP server as the primary interface per [mcp-setup](../../agent-harnesses/references/mcp-setup.md).
- Register it in project-scoped `.agents/mcp_config.json` rather than global user scope so non-web sessions avoid loading browser tool schemas.
- Check `status` before starting a daemon, never stop or hijack another task's daemon, isolate concurrent runs via `--sessionId=<hex-id>`, and stop only daemons started by this task.

```bash
# portable CLI start (auto-start on first call grants unrestricted file access):
npm exec --yes --package=chrome-devtools-mcp@<version> -- chrome-devtools start \
  --workspace="$PWD" --isolated --headless --no-usage-statistics \
  --no-performance-crux --redact-network-headers --no-file-navigations --idleTimeout=15m
# standalone MCP server:
npx --yes chrome-devtools-mcp@<version> --isolated --headless --no-usage-statistics --no-performance-crux --redact-network-headers --no-file-navigations
```

## Workflow

### 1. Select target, resize viewports, and capture visual states

- Pick the target page ID (`new_page` returns the new ID, never audit `1: about:blank`) and take a fresh accessibility snapshot before using element UIDs.
- Use `get_css_styles` to verify resolved design tokens, and run `resize_page` plus `take_screenshot` across [web-frontend](../SKILL.md) viewports and states.

### 2. Inspect console, network, performance, and memory

- Check console errors and bounded console and network lists for zero JS exceptions, CORS or CSP failures, or broken asset requests.
- Pass `filePath` to `performance_start_trace` and `performance_stop_trace` to measure LCP, INP, and CLS without dumping raw JSON.
- Pair traces with `lighthouse_audit` for a11y, best practices, SEO, and `Agentic Browsing` (reloads unless `mode="snapshot"`, excludes performance).
- Use `take_heapsnapshot` (`compare_heapsnapshots` needs `--memoryDebugging` on MCP), then close task-owned pages.
- Bound token output with `set_logpoints`, `mock_network`, `performance_analyze_custom_track`, and `--screenshotFormat=webp` or `--screenshotMaxWidth`.

## Gotchas

- **Explicit browser mode**: Pass headed or headless explicitly because the CLI defaults to headless plus `--memoryDebugging`, which may differ from an MCP config.
- **Headless Linux VMs**: Drive headless Chrome via MCP or portable CLI instead of `/browser` or headed windows when window forwarding is unavailable.
- **Workspace write roots**: MCP file tools write only inside temp dirs, client MCP roots, or `--workspace=<dir>`.

## Official Skills

- Preview `ChromeDevTools/chrome-devtools-mcp` (`chrome-devtools-cli`, `a11y-debugging`, `memory-leak-debugging`) only, avoiding colliding `chrome-devtools` installs per [vendor-skill policy](../../agent-harnesses/references/vendor-skills.md).

## Documentation

- [Chrome DevTools for agents](https://github.com/ChromeDevTools/chrome-devtools-mcp)
- [Chrome DevTools releases](https://github.com/ChromeDevTools/chrome-devtools-mcp/releases)
- [Tool reference](https://github.com/ChromeDevTools/chrome-devtools-mcp/blob/main/docs/tool-reference.md)
- [CLI docs](https://github.com/ChromeDevTools/chrome-devtools-mcp/blob/main/docs/cli.md)
- [mcp-setup](../../agent-harnesses/references/mcp-setup.md)
- [playwright](playwright.md)
- [web-frontend](../SKILL.md)
- [performance](../../python/references/performance.md)
