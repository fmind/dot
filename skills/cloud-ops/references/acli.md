---
name: acli
description: "Search, update Jira and Confluence with acli."
---

# Atlassian CLI Guardrails

Atlassian ships no `acli` skill and is transitioning toward Teamwork Graph CLI (`twg`), so treat `acli` as legacy-watch.

## Auth and Scoping

- **Pipe tokens on stdin**: Authenticate via `acli auth` (OAuth) or `acli jira auth` / `acli confluence auth`, never passing tokens in argv.
- **Bound reads and verify writes**: Pass JQL limits, explicit `--fields`, and `--json`, scan outbound text with Betterleaks, and read back writes with `comment` included in `--fields`.

## Gotchas

- **Bulk flags mutate every match**: `--jql` and `--filter` on `transition`, `edit`, or `comment` hit every match, and `--yes` never grants authority.
- **Confluence pages are read-only in `acli`**: Use Rovo MCP (`atlassian/atlassian-mcp-server`, `--list` before writes) per [mcp-setup](../../agent-harnesses/references/mcp-setup.md) to search or edit pages.
- **Voice and markup**: Shape copy per [humanize](../../humanize/SKILL.md) and [ADF panels](../../humanize/references/primitives.md#channel-primitives), passing text via `--description-file` and `--body-file`.

## Documentation

- [acli reference](https://developer.atlassian.com/cloud/acli/reference/commands/)
- [acli changelog](https://developer.atlassian.com/cloud/acli/changelog/)
- [gws](../../gws/SKILL.md)
