---
name: pup
description: "Query Datadog logs, metrics, traces, monitors, incidents, LLM: pup."
---

# Datadog (`pup`)

Use `pup` with OAuth2 PKCE (`pup auth login --read-only --site <site> [--org <name>]`), never long-lived `DD_API_KEY`/`DD_APP_KEY` env vars unless CI requires service-account keys. `pup` is not globally installed in `fmind/dot`, so pin it per project via `mise use --pin github:DataDog/pup` or verify `command -v pup`. Tokens live in `~/.config/pup/` (`0600`).

## Commands

```bash
pup auth status --site datadoghq.eu
DD_SITE=datadoghq.eu pup --read-only --no-envelope logs search --query "status:error service:api" --from 1h --to now --limit 50
DD_SITE=datadoghq.eu pup --read-only --jq '.data' metrics query --query "avg:system.cpu.user{*}" --from 1h --to now
DD_SITE=datadoghq.eu pup --read-only monitors list --limit 25
```

- Pass `--read-only` on investigative/triage runs to block writes client-side. Wrap `--no-envelope` (`PUP_NO_ENVELOPE=1`) and `--jq '<expr>'` to unwrap `{status, data, metadata}` (keep the envelope or narrow `--from`/`--to` when results hit `--limit`, since `--no-envelope` strips pagination `metadata`).
- Redirected pipes keep JSON (`-o json`), and `--verbose` logs rate-limit headers to stderr. `--site` is accepted only on `pup auth` subcommands; pin `DD_SITE=<site>` and `--org <name>` explicitly on query commands.

## Guardrails

- **Always bound windows and counts**: specify `--from`/`--to` and `--limit` on `logs`, `traces`, `rum`, and `pup llm-obs spans search` (and SQL `LIMIT` inside `ddsql` queries) before summarizing.
- **Never auto-trust unknown gateways**: only pass `--trust-site` after the user explicitly verifies a non-Datadog gateway host.
- **Never dump credentials**: never inspect `~/.config/pup/` or print secrets from `pup auth token`, `pup api-keys`, or `pup app-keys`.
- **Gate vendor-skill installs**: never run `pup skills install` or `pup setup` unapproved. Audit upstream skills statically per [vendor-skill policy](../../agent-harnesses/references/vendor-skills.md).
- **Ask before writes or external AI routing**: require approval before `-y`, creating/mutating `monitors`, `downtime`, `incidents`, `dashboards`, `workflows`, `data-deletion`, or sending internal context to `pup bits` / `pup acp`.

## Documentation

- [Datadog CLI (`pup`)](https://github.com/DataDog/pup) · [Datadog API](https://docs.datadoghq.com/api/latest/) · [pup releases](https://github.com/DataDog/pup/releases)
- Companions: [auth-status](../../dot-cli/references/auth-status/GUIDE.md), [observability](../../python/references/observability.md).
