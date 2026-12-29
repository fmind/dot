---
name: a2a
description: "A2A clients, servers, Agent Cards, task lifecycle, and official guidance."
---

# A2A Guardrails

Use official `a2a-sdk` ([a2aproject/a2a-python](https://github.com/a2aproject/a2a-python)) or `github.com/a2aproject/a2a-go` and pin `github:a2aproject/a2a-cli` per project.

[MCP](mcp/GUIDE.md) owns tools and resources.

## Guardrails

- **Authenticate peers and egress**: Authorize every task read and write per caller, cap timeouts and payloads, and validate URLs per [web-security](../../engineering/references/web-security.md#ssrf-egress).
- **Persist tasks**: Keep in-memory stores to tests, using `DatabaseTaskStore` plus cluster mode in production and testing restarts.
- **`AgentSkill` != Agent Skill**: Agent Card entries advertise protocol capabilities, not `SKILL.md` packages or authorization.
- **Keep `--proxy` private**: `--proxy` logs live traffic to stderr, and verify protocol version headers across SDK major breaks.
- **Go SDK (`a2a-go`)**: Wire `net/http` handlers with explicit timeouts, auth middleware, `encoding/json/v2` schemas, and Postgres or SQLite task stores.
- **Upstream skill**: Vet `a2a-cli` (printable via `a2a skill`) from [a2aproject/a2a-cli](https://github.com/a2aproject/a2a-cli) per [vendor-skills](../../agent-harnesses/references/vendor-skills.md).
