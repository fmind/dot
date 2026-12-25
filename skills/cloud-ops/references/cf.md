---
name: cf
description: "Manage Cloudflare DNS, zones, Workers, Pages, R2, D1, Zero Trust: cf."
---

# Cloudflare CLI (`cf`) Guardrails

Pin `npm:cf` per project via `mise use --pin npm:cf` (bare `cf` installs Cloud Foundry).

`fmind/dot` exports `CF_SEND_TELEMETRY=0` globally, so run `cf cli telemetry disable` on unconfigured hosts.

## Auth and Scoping

- **Pin profile and zone**: Pass `--profile <name>`, `-z <zone-id-or-domain>`, and `-q` (`CF_QUIET=1`) to keep stdout clean JSON and avoid cross-account writes.
- **Use live offline schemas**: Run `cf -q docs search`, `cf -q cli search`, and `cf -q schema <service> <resource> <action>` before mutating, and test with `--dry-run` or `--local`.

## Gotchas

- **Keep secrets out of argv**: Avoid `--text` and dotenv parsing (expands `$VAR`), passing a `0600` temp JSON file to `--secrets @<tmpfile>` or using `dot secret`.
- **Piped `cf deploy` skips prompts**: Never pipe stdin into `cf deploy`, and require approval before DNS, deploys, purges, storage writes, WAF/Zero Trust rules, billing calls, or `--force`.

## Documentation

- [Cloudflare CLI (`cf`)](https://github.com/cloudflare/cf)
- [Cloudflare API](https://developers.cloudflare.com/api/)
- [infra/opentofu](../../infra/references/opentofu/GUIDE.md)
