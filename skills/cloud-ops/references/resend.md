---
name: resend
description: "Operate Resend CLI for email, domains, templates, webhooks, logs, and security checks with send guardrails."
---

# Resend CLI

Operate **Resend** email sending, domains, templates, webhooks, logs, and team security checks via `resend` ([repo](https://github.com/resend/resend-cli)).

## Workflow

### 1. Scope auth and profile safely

- Check available profiles with `resend auth list -q` and pass `-p <name>` (or `RESEND_PROFILE`) explicitly on every command.
- Inject `RESEND_API_KEY` via [fnox](../../mise/references/fnox.md) when running outside stored profiles, keeping `~/.config/resend` human-only.
- Never pass `--api-key <key>` on argv and never pass `--insecure-storage` or `RESEND_CREDENTIAL_STORE=file` unless plaintext storage is explicitly accepted.

### 2. Inspect read-only state first

- Pass `-q` (`--quiet`, which suppresses spinners and implies `--json`) for clean machine-readable reads before proposing any change.

```bash
resend auth list -q
resend domains list -q
resend logs list -q
resend usage -q
resend security-checks -q
```

### 3. Gate external sends and mutations

- Require explicit approval before `resend emails send`, `broadcasts`, `automations`, `domains`, `templates`, `webhooks`, `api-keys`, `suppressions`, or `oauth-grants` writes.
- Shape outgoing email copy with [humanize](../../humanize/SKILL.md) and scan payloads with `betterleaks stdin --redact=100 --no-banner` before sending.

## Gotchas

- **`-q` implies `--json`**: Prefer `-q` over bare `--json` in scripts and agent calls so interactive spinners never corrupt stdout.
- **Env override precedence**: `RESEND_API_KEY` overrides stored profile credentials, and `RESEND_PROFILE` overrides the active default profile.
- **Diagnose delivery cleanly**: Check `resend domains list -q`, `resend suppressions list -q`, and `resend logs list -q` before retrying failed sends.
