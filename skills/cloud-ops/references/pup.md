---
name: pup
description: "Query Datadog logs, metrics, traces, monitors, incidents, LLM: pup."
---

# Datadog (`pup`)

Query Datadog logs, metrics, traces, monitors, incidents, and LLM observability via `pup`.

`pup` is not globally installed in `fmind/dot`, so pin it per project with `mise use --pin github:DataDog/pup` or verify `command -v pup`.

Tokens live in `~/.config/pup/` (`0600`).

## Workflow

### 1. Authenticate with OAuth2 PKCE

- Prefer OAuth2 PKCE over long-lived `DD_API_KEY` or `DD_APP_KEY` env vars unless CI requires service-account keys.

```bash
pup auth login --read-only --site <site> --org <name>
pup auth status --site datadoghq.eu
```

### 2. Run bounded read-only queries

- Pass `--read-only` on investigative and triage runs to block writes client-side.
- Pin `DD_SITE=<site>` plus `--org <name>` explicitly on query commands because `--site` is accepted only on `pup auth` subcommands.
- Use `--no-envelope` (`PUP_NO_ENVELOPE=1`) and `--jq '<expr>'` to unwrap `{status, data, metadata}`.
- Keep the envelope or narrow `--from` and `--to` when results hit `--limit` because `--no-envelope` strips pagination `metadata`.
- Redirected pipes keep JSON (`-o json`) and `--verbose` logs rate-limit headers to stderr.

```bash
DD_SITE=datadoghq.eu pup --read-only --no-envelope logs search --query "status:error service:api" --from 1h --to now --limit 50
DD_SITE=datadoghq.eu pup --read-only --jq '.data' metrics query --query "avg:system.cpu.user{*}" --from 1h --to now
DD_SITE=datadoghq.eu pup --read-only monitors list --limit 25
```

## Gotchas

- **Always bound windows and counts**: Specify `--from`, `--to`, and `--limit` on `logs`, `traces`, `rum`, and `pup llm-obs spans search` (and SQL `LIMIT` inside `ddsql`).
- **Never auto-trust unknown gateways**: Pass `--trust-site` only after the user explicitly verifies a non-Datadog gateway host.
- **Never dump credentials**: Never inspect `~/.config/pup/` or print secrets from `pup auth token`, `pup api-keys`, or `pup app-keys`.
- **Gate vendor-skill installs**: Never run `pup skills install` or `pup setup` unapproved, and audit upstream skills statically per [vendor-skill policy](../../agent-harnesses/references/vendor-skills.md).
- **Ask before writes or external AI routing**: Require approval before `-y`, mutating `monitors`, `downtime`, `incidents`, `dashboards`, `workflows`, `data-deletion`, or calling `pup bits` or `pup acp`.

## Documentation

- [Datadog CLI (`pup`)](https://github.com/DataDog/pup)
- [Datadog CLI releases](https://github.com/DataDog/pup/releases)
- [Datadog API](https://docs.datadoghq.com/api/latest/)
- [auth-status](../../dot-cli/references/auth-status/GUIDE.md)
- [observability](../../python/references/observability.md)
