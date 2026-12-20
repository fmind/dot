---
name: chrome-devtools
description: "Debug Chrome via DevTools MCP/CLI: screenshots, console, network, CWV/Lighthouse, accessibility."
---

# Chrome DevTools

Live Chrome diagnostics via DevTools MCP or its CLI. [playwright](playwright.md) owns repeatable E2E journeys, and [web-frontend](../SKILL.md) owns UI implementation.

## Setup & CLI Guardrails

- Prefer scoped CLIs and APIs over browser actuation whenever available. Keep debugging headless on loopback in an ephemeral (`--isolated`) or dedicated `0700` Agent profile (`~/.local/share/agent-chrome`), never a personal browser profile.
- Workstation sets `CHROME_DEVTOOLS_MCP_NO_USAGE_STATISTICS=1`. Keep `--no-usage-statistics`, `--no-performance-crux`, `--redact-network-headers` (`Cookie`, `Set-Cookie`, `Authorization`, `ETag`, `Content-Length` masked), and `--no-file-navigations` on external hosts, scoping persistent runs with `--allowedUrlPattern` (Chrome 149+) and `--idleTimeout=15m`.
- On managed workstations, use `agent-chrome <command>` (wraps mise-locked `chrome-devtools` from `npm:chrome-devtools-mcp` with session ID `a9e47c01`, `0700` `~/.local/share/agent-chrome`, headless guardrails, `--no-file-navigations`, and a running-daemon check). Portably, run `npm exec --yes --package=chrome-devtools-mcp@1.17.0 -- chrome-devtools <command>` (or register MCP via [mcp-setup](../../agent-harnesses/references/mcp-setup.md)).
- Respect running daemons: check `status` first, never stop or hijack another task's daemon, isolate concurrent sessions via `AGENT_CHROME_SESSION_ID=<hex-id>` on `agent-chrome` (rejects `--sessionId` with exit `2`) or `--sessionId=<hex-id>` on portable `chrome-devtools`, and stop only daemons started by this task.

```bash
# workstation wrapper (add --isolated, --no-js, --block, --idle, or --chrome-arg=--no-sandbox in restricted containers):
agent-chrome start --workspace="$PWD" --allow="https://example.com/*"
# portable CLI start (auto-start on first call grants unrestricted file access):
npm exec --yes --package=chrome-devtools-mcp@1.17.0 -- chrome-devtools start \
  --workspace="$PWD" --isolated --headless --no-usage-statistics \
  --no-performance-crux --redact-network-headers --no-file-navigations --idleTimeout=15m
# standalone MCP server:
npx --yes chrome-devtools-mcp@1.17.0 --isolated --headless --no-usage-statistics --no-performance-crux --redact-network-headers --no-file-navigations
```

## Workflow

### 1. Select target, resize viewports, and capture visual states

- Pick the target page ID (`new_page` returns the new ID, never audit `1: about:blank`) and take a fresh accessibility snapshot before using element UIDs (navigation invalidates them).
- Use `get_css_styles` (resolves CSS custom properties inline) to verify design tokens, and run `resize_page` plus `take_screenshot` across [web-frontend](../SKILL.md) viewports and states.

### 2. Inspect console, network, performance, and memory

- Check console errors surfaced on tool calls plus bounded console and network lists, confirming zero unhandled JS exceptions, CORS or CSP failures, or broken asset requests.
- Pass `filePath` to `performance_start_trace` and `performance_stop_trace` to measure LCP, INP, and CLS without dumping raw JSON, and pair with `lighthouse_audit` for a11y, best practices, SEO, and `Agentic Browsing` (reloads unless `mode="snapshot"`, excludes performance).
- Use `take_heapsnapshot` (enabled by default, while `compare_heapsnapshots` and deeper analysis require `--memoryDebugging` on MCP), then close task-owned pages after verification.
- For token-bounded debugging, use `set_logpoints`, `mock_network`, `performance_analyze_custom_track`, and `--screenshotFormat=webp` / `--screenshotMaxWidth`.

## Gotchas

- **Explicit browser mode**: Pass headed or headless explicitly (the CLI defaults to headless plus `--memoryDebugging`, which may differ from an MCP config).
- **Headless Linux VMs**: When desktop window forwarding is unavailable, drive headless Chrome via the CLI or `agent-chrome` instead of `/browser` or headed windows.
- **Workspace write roots**: MCP file tools write only inside temp dirs, client MCP roots, or `--workspace=<dir>` (`is not within any of the configured workspace roots` otherwise).

## Official Skills

- Upstream: `ChromeDevTools/chrome-devtools-mcp` (`chrome-devtools-cli`, `a11y-debugging`, `memory-leak-debugging`, preview only). Avoid overlapping-trigger `chrome-devtools` installs per [vendor-skill policy](../../agent-harnesses/references/vendor-skills.md).

## Documentation

- [Chrome DevTools for agents](https://github.com/ChromeDevTools/chrome-devtools-mcp) ([releases](https://github.com/ChromeDevTools/chrome-devtools-mcp/releases))
- [Tool reference](https://github.com/ChromeDevTools/chrome-devtools-mcp/blob/main/docs/tool-reference.md)
- [CLI docs](https://github.com/ChromeDevTools/chrome-devtools-mcp/blob/main/docs/cli.md)
- Companion skills: [mcp-setup](../../agent-harnesses/references/mcp-setup.md), [playwright](playwright.md), [web-frontend](../SKILL.md), [performance](../../python/references/performance.md).
