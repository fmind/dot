---
name: chrome-devtools
description: "Debug Chrome via DevTools MCP/CLI: screenshots, console, network, CWV/Lighthouse, accessibility."
---

# Chrome DevTools

Live Chrome diagnostics via DevTools MCP or its CLI ([playwright](playwright.md) owns repeatable E2E journeys, and [web-frontend](../SKILL.md) owns UI implementation).

## Setup

Requires Node.js LTS, `npm`/`npx`, and Chrome. Reuse an active MCP server if connected, default to the CLI below when none is configured (`dot` deploys none), or register MCP via [mcp-setup](../../agent-harnesses/references/mcp-setup.md):

```bash
npx --yes chrome-devtools-mcp@1.15.0 --isolated --headless --no-usage-statistics --no-performance-crux --redact-network-headers
```

Keep debugging on loopback in a dedicated profile (pages, bodies, cookies, screenshots, and traces may hold sensitive data). Workstation sets `CHROME_DEVTOOLS_MCP_NO_USAGE_STATISTICS=1`. Keep `--no-usage-statistics`, `--no-performance-crux`, and `--redact-network-headers` (`Cookie`, `Set-Cookie`, `Authorization`, `ETag`, `Content-Length` masked) on external hosts.

## CLI without MCP

1. **Run via pinned package**: `npm exec --yes --package=chrome-devtools-mcp@1.15.0 -- chrome-devtools <command>` (check `--help` and `start --help`).
1. **Respect running daemons**: check `status` first and never stop or hijack another task's daemon.
1. **Start scoped**: `start --workspace="$PWD" --isolated --no-usage-statistics --no-performance-crux --redact-network-headers` (auto-start on first tool call grants unrestricted file access). Pass `--chromeArg="--no-sandbox"` only in restricted Linux containers without user namespaces.
1. **Tear down**: close task-owned pages and `stop` only daemons started by this task.

## Workflow

1. **Select target, resize viewports, and capture visual states**: pick the target page ID (`new_page` returns the new ID, and do not audit `1: about:blank`), take a fresh accessibility snapshot before using element UIDs (navigation/rerenders invalidate them), use `get_css_styles` (returns computed styles and resolves CSS custom properties inline) to verify design tokens, and run `resize_page` + `take_screenshot` across required [web-frontend](../SKILL.md) viewports and states.
1. **Console and network**: check console errors surfaced on tool calls plus bounded console/network lists, verifying zero unhandled JS exceptions, CORS/CSP failures, or broken asset requests.
1. **Performance and Lighthouse**: pass `filePath` to `performance_start_trace` / `performance_stop_trace` to measure LCP, INP, and CLS without dumping raw JSON. Pair with `lighthouse_audit` for a11y, best practices, SEO, and `Agentic Browsing` (reloads unless `mode="snapshot"`, and excludes performance).
1. **Memory**: `take_heapsnapshot` is enabled by default. `compare_heapsnapshots` and deeper analysis require `--memoryDebugging` on MCP.
1. **Clean up**: close task-owned pages after verification.

## Gotchas

- **Explicit browser mode**: pass headed/headless explicitly (the CLI defaults to headless + `--memoryDebugging`, which may differ from an MCP config).
- **Workspace write roots**: MCP file tools write only inside temp dirs, client MCP roots, or `--workspace=<dir>` (`is not within any of the configured workspace roots` otherwise).

## Official Skills

Upstream: `ChromeDevTools/chrome-devtools-mcp` (`chrome-devtools-cli`, `a11y-debugging`, `memory-leak-debugging`, preview only). Avoid overlapping-trigger `chrome-devtools` installs per [vendor-skill policy](../../agent-harnesses/references/vendor-skills.md).

## Documentation

- [Chrome DevTools for agents](https://github.com/ChromeDevTools/chrome-devtools-mcp) · [Tool reference](https://github.com/ChromeDevTools/chrome-devtools-mcp/blob/main/docs/tool-reference.md) · [CLI](https://github.com/ChromeDevTools/chrome-devtools-mcp/blob/main/docs/cli.md)
- Releases: [chrome-devtools-mcp](https://github.com/ChromeDevTools/chrome-devtools-mcp/releases)
- Companion skills: [mcp-setup](../../agent-harnesses/references/mcp-setup.md), [playwright](playwright.md), [web-frontend](../SKILL.md), [performance](../../python/references/performance.md).
