---
name: pup
description: "Query Datadog logs, metrics, traces, monitors, incidents, LLM: pup."
---

# Datadog CLI (`pup`) Guardrails

Pin `github:DataDog/pup` per project (not installed globally in `fmind/dot`). Tokens live in `~/.config/pup/` (`0600`).

## Auth and Scoping

- **Prefer OAuth2 PKCE**: Use `pup auth login --read-only --site <site> --org <name>` instead of long-lived API/app keys unless CI requires service accounts.
- **Bound read-only queries**: Pass `--read-only`, `DD_SITE=<site>` (`--site` works only on `pup auth`), `--org <name>`, `--from`, `--to`, and `--limit`, keeping the response envelope when checking pagination.

## Gotchas

- **Never auto-trust or dump secrets**: Pass `--trust-site` only after verifying non-Datadog gateways, and never read `~/.config/pup/` or run `pup auth token`, `pup api-keys`, or `pup app-keys`.
- **Gate mutations and AI routing**: Require approval before `-y`, writes, `pup bits`, or `pup acp`, and never run `pup skills install` or `pup setup` unapproved per [vendor-skills](../../agent-harnesses/references/vendor-skills.md).

## Documentation

- [Datadog CLI (`pup`)](https://github.com/DataDog/pup)
- [Datadog API](https://docs.datadoghq.com/api/latest/)
- [auth-status](../../dot-cli/references/auth-status/GUIDE.md)
