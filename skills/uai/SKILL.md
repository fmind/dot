---
name: uai
description: "Consume and produce Universal Agentic Interface (github.com/fmind/uai) adapters: Go SDKs, agent-first CLIs, MCP, HTTP APIs, skills, prompts, and Agent Plugins."
---

# Universal Agentic Interface (UAI)

`github.com/fmind/uai` wraps APIs, SDKs, local tools, and single-user web portals once in Go and projects a 2-dependency Go SDK, agent-first CLI, stateless MCP server, curated HTTP API, embedded Agent Skill, prompts, and Agent Plugins 1.1.0 ([repo](https://github.com/fmind/uai)).

Skip services that already ship complete native agent stacks (Resend, Stripe, GitHub, Cloudflare).

## Workflow

### Choose consume vs produce

- **Consume a UAI**: Prefer CLI plus embedded skill for coding agents, falling back to MCP, HTTP `api agent`, or the pure Go root SDK per [consume](references/consume.md).
- **Produce a UAI**: Scaffold with `cmd/uai init`, keep the 2-dependency root SDK isolated from `surfaces/`, and test via `surfaces/uaitest` per [produce](references/produce.md).
- **Verify any UAI**: Run `cmd/uai check` in read-only black-box mode against any UAI binary, repository, or HTTP endpoint.

```bash
# Consume: discover embedded skill and runtime JSON Schema 2020-12 before calling
<tool> skill show && <tool> schema && <tool> schema <op-id>

# Produce: scaffold minimal, sdk, local, portal, or OpenAPI-wired adapter
go run github.com/fmind/uai/cmd/uai@latest init <name> --template sdk --module <module>

# Verify: read-only black-box conformance check on binary, repo, or HTTP URL
go run github.com/fmind/uai/cmd/uai@latest check --bin ./<tool> --dir .
```

## Gotchas

- **No secrets in flags or inputs**: Resolve secrets via `fnox` env, `0600` XDG files, `auth login`, or `--secret-stdin`, never CLI flags or `Op` input structs.
- **Fail-closed `LocalOnly`**: Single-user web-portal adapters (`app.LocalOnly = true`, `surfaces.MainLocal`) refuse `api agent` and non-loopback `mcp http`.
- **Pure core isolation**: Keep downstream root SDK packages free of `github.com/fmind/uai/surfaces` imports so callers pull only 2 runtime deps (`jsonschema-go` and `yaml/v4`).
- **Reserved root commands**: Never bind operations to `api`, `auth`, `completion`, `help`, `manifest`, `mcp`, `prompt`, `schema`, `skill`, or `version`.

## Task guides

<!-- guides:start -->

- [consume](references/consume.md): Operate UAI CLIs, pure Go SDKs, MCP and HTTP surfaces, local auth sessions, and black-box verification.
- [produce](references/produce.md): Scaffold, design, harden, test, and package Go UAI adapters with github.com/fmind/uai and surfaces/uaitest.

<!-- guides:end -->

## Documentation

- [go](../go/SKILL.md)
- [agent-frameworks](../agent-frameworks/SKILL.md)
- [engineering](../engineering/SKILL.md)
- [agent-harnesses](../agent-harnesses/SKILL.md)
- [code-security](../code-security/SKILL.md)
