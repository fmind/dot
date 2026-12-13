---
name: cf
description: "Manage Cloudflare DNS, zones, Workers, Pages, R2, D1, Zero Trust: cf."
---

# Cloudflare (`cf`)

Manage Cloudflare accounts, DNS, Workers, Pages, R2, D1, and Zero Trust via `cf` (`v1.0+` GA). It is not globally installed in `fmind/dot`, so pin it per project via `mise use --pin npm:cf` (bare `cf` resolves to Cloud Foundry) or run `npx --yes cf@<version>`. `CF_SEND_TELEMETRY=0` is set globally in `fmind/dot`, and on unconfigured hosts run `cf cli telemetry disable`.

## Workflow

### 1. Pin account, zone, and quiet JSON output

- Pass `--profile <name>` and `-z <zone-id-or-domain>` (or `cf auth activate <profile>`) on customer work so writes cannot hit the wrong account, preferring `cf auth login --use-keyring`.
- Pass `-q` (`CF_QUIET=1`) to suppress update banners, noting `cf` emits JSON on stdout by default on supported commands.

```bash
cf -q auth whoami
cf -q auth list
cf -q zones list
```

### 2. Discover schemas offline and dry-run mutations

- Query offline CLI help, payload schemas, and docs before writing, and test mutations with `--dry-run` or `--local`.

```bash
cf -q docs search "workers secrets"
cf -q cli search "workers secrets"
cf -q schema workers secrets update
```

## Secrets and Guardrails

- **Keep secrets out of argv**: Avoid `--text ...`, writing a `0600` temp JSON file (or using `with-secret`), applying `cf -q workers secrets bulk-edit --worker <script> --secrets @<tmpfile>`, and removing the temp file. For `cf deploy --secrets-file`, prefer JSON over `.env` files because dotenv parsing expands ambient `$VAR` references.
- **Piped `cf deploy` skips prompts**: Never pipe stdin accidentally into `cf deploy`. Require explicit approval before DNS, Workers or Pages deploys, cache purges, R2/KV/D1 writes, Zero Trust or WAF rules, billing reads or writes, or `-f`/`--force`.

## Documentation

- [Cloudflare CLI (`cf`)](https://github.com/cloudflare/cf) ([releases](https://github.com/cloudflare/cf/releases))
- [Cloudflare API](https://developers.cloudflare.com/api/)
- [Workers docs](https://developers.cloudflare.com/workers/)
- Companion skills: [auth-status](../../dot-cli/references/auth-status/GUIDE.md), [http-probing](../../full-review/references/http-probing.md), [infra/opentofu](../../infra/references/opentofu/GUIDE.md).
