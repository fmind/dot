---
name: a2a
description: "A2A clients, servers, Agent Cards, task lifecycle, and official guidance."
---

# A2A Guardrails

Use official `a2a-sdk` (`a2aproject/a2a-python`) or `github.com/a2aproject/a2a-go` and pin `github:a2aproject/a2a-cli` per project.

[MCP](mcp/GUIDE.md) owns tools and resources.

## Guardrails

- **Authenticate peers and egress**: Authorize every task read and write per caller, cap timeouts and payloads, and validate advertised and callback URLs per [ssrf-egress](../../code-security/references/code-review/ssrf-egress.md).
- **Persist tasks**: Keep in-memory stores to tests, using `DatabaseTaskStore` plus cluster mode in production and testing restarts.
- **`AgentSkill` != Agent Skill**: Agent Card entries advertise protocol capabilities, not `SKILL.md` packages or authorization.
- **Keep `--proxy` private**: `--proxy` logs live traffic to stderr, and verify protocol version headers across SDK major breaks.

## Go SDK (`github.com/a2aproject/a2a-go`)

- Prefer `a2a-go` for static CLI or service agents, wiring `net/http` handlers with explicit timeouts, auth middleware, and `encoding/json/v2` schemas.
- Share task stores in Postgres or SQLite across restarts instead of in-memory maps.

## Official Skills

- Vet `a2a-cli` from [a2aproject/a2a-cli](https://github.com/a2aproject/a2a-cli) (printable via `a2a skill`) per [vendor-skills](../../agent-harnesses/references/vendor-skills.md).

## Documentation

- [Official SDK](https://github.com/a2aproject/a2a-python)
- [SDK documentation](https://a2a-protocol.org/latest/sdk/python/)
- [A2A CLI](https://github.com/a2aproject/a2a-cli)
