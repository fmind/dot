---
name: chrome-devtools
description: "Debug Chrome via DevTools MCP/CLI: screenshots, console, network, CWV/Lighthouse, accessibility."
---

# Chrome DevTools

Live Chrome diagnostics via [Chrome DevTools MCP](https://github.com/ChromeDevTools/chrome-devtools-mcp) or its portable CLI.

[playwright](playwright.md) owns repeatable E2E journeys, and [web-frontend](../SKILL.md) owns UI implementation.

## Setup & CLI Guardrails

- Keep debugging headless on loopback in an ephemeral (`--isolated`) or `0700` profile, disabling telemetry, CrUX, and `file://` navs and redacting headers (`--help`).
- Scope persistent runs with URL allowlists and idle timeouts, isolate concurrent daemons by session ID, check `status` first, and stop only daemons started by this task.
- Register `chrome-devtools` MCP project-scoped per [mcp-setup](../../agent-harnesses/references/mcp-setup.md) so non-web sessions avoid browser tool schemas.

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

- Select the target page explicitly (never audit `about:blank`) and take a fresh accessibility snapshot before using element UIDs.
- Inspect resolved CSS tokens, resize viewports, and capture screenshots across [web-frontend](../SKILL.md) viewports and states (inspect live MCP `tools/list` for exact tool names).

### 2. Inspect console, network, performance, and memory

- Check bounded console and network lists for zero JS exceptions, CORS or CSP failures, or broken requests.
- Write performance traces to disk for LCP, INP, and CLS without dumping raw JSON, pairing them with Lighthouse audits (a11y, best practices, SEO) and heap snapshots.
- Bound screenshot format and width, use targeted logpoints or network mocks where helpful, and close task-owned pages.

## Gotchas

- **Explicit browser mode**: Pass headed or headless explicitly rather than relying on CLI versus MCP defaults.
- **Headless Linux VMs**: Drive headless Chrome via MCP or portable CLI instead of `/browser` or headed windows when window forwarding is unavailable.
- **Workspace write roots**: MCP file tools write only inside temp dirs, client MCP roots, or `--workspace=<dir>`.
