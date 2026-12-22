---
name: cf
description: "Manage Cloudflare DNS, zones, Workers, Pages, R2, D1, Zero Trust: cf."
---

# Cloudflare (`cf`)

Manage Cloudflare accounts, DNS, Workers, Pages, R2, D1, and Zero Trust via `cf` (v1.0+ GA).

Pin `npm:cf` per project with `mise use --pin npm:cf` (bare `cf` resolves to Cloud Foundry) or run `npx --yes cf@<version>`.

`CF_SEND_TELEMETRY=0` is set globally in `fmind/dot`, so disable telemetry explicitly on unconfigured hosts.

## Workflow

### 1. Pin account, zone, and quiet JSON output

- Pass `--profile <name>` and `-z <zone-id-or-domain>` on customer work so writes cannot hit the wrong account.
- Pass `-q` (`CF_QUIET=1`) to suppress update banners, since `cf` emits JSON on stdout by default on supported commands.

```bash
# one-time login and profile switch on unconfigured hosts:
cf auth login --use-keyring
cf auth activate <profile>
# verify active account and zones:
cf -q auth whoami
cf -q auth list
cf -q zones list
# disable telemetry on unconfigured hosts:
cf cli telemetry disable
```

### 2. Discover schemas offline and dry-run mutations

- Query offline CLI help, payload schemas, and docs before writing.
- Test mutations with `--dry-run` or `--local`.

```bash
cf -q docs search "workers secrets"
cf -q cli search "workers secrets"
cf -q schema workers secrets update
```

## Gotchas

### Secret handling

- **Keep secrets out of argv**: Avoid `--text ...`, write a `0600` temp JSON file (or use `with-secret`), and remove the temp file right after applying.
- **Prefer JSON over `.env`**: Dotenv parsing in `cf deploy --secrets-file` expands ambient `$VAR` references.

```bash
cf -q workers secrets bulk-edit --worker <script> --secrets @<tmpfile>
```

### Approval gates

- **Piped `cf deploy` skips prompts**: Never pipe stdin accidentally into `cf deploy`.
- **Gate consequential mutations**: Require explicit approval before DNS, Workers or Pages deploys, cache purges, R2/KV/D1 writes, Zero Trust or WAF rules, billing reads or writes, or `-f` and `--force`.

## Documentation

- [Cloudflare CLI (`cf`)](https://github.com/cloudflare/cf)
- [Cloudflare CLI releases](https://github.com/cloudflare/cf/releases)
- [Cloudflare API](https://developers.cloudflare.com/api/)
- [Workers docs](https://developers.cloudflare.com/workers/)
- [auth-status](../../dot-cli/references/auth-status/GUIDE.md)
- [http-probing](../../full-review/references/http-probing.md)
- [infra/opentofu](../../infra/references/opentofu/GUIDE.md)
