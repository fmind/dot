---
name: betterleaks
description: "Scan the working tree and history for secrets, and handle confirmed exposure."
---

# Betterleaks

Scan working trees and Git history for secrets. [code-review](code-review/GUIDE.md) orders the full audit. Wire `betterleaks dir .` (using [betterleaks.toml](../templates/betterleaks.toml) as `.betterleaks.toml`) inside `check`, `betterleaks git --staged` in `pre-commit` via [lefthook](../../git-delivery/references/lefthook.md), and `betterleaks git` inline in weekly `security.yml` ([github/ci-cd](../../github/references/ci-cd/GUIDE.md)).

## Commands

- Since 1.10, `.betterleaks.toml` loads only with explicit `--config .betterleaks.toml` (preferred whenever `.betterleaks.toml` exists) or `--unsafe-auto-load-config` (trusted checkouts lacking `.betterleaks.toml` only, never untrusted targets, as it also auto-loads legacy `.gitleaks.toml`).
- Keep `--verbose --redact=100 --no-banner`, never pass `--validation` in hooks or CI so candidate secrets stay local, and validate config edits with `betterleaks config check --config .betterleaks.toml`.
- Commands target Betterleaks 1.x (locked `1.10.1`, with `v2.0.0-rc.16` shipped 2026-11-27). On `2.0.0` final, migrate flags together across this guide, [Python](../../python/references/foundation/templates/mise.toml), [OpenTofu](../../infra/references/opentofu/templates/mise.toml), and [docs](../../docs/references/site/templates/mise.toml) starters, [scanners](skill-security-review/references/scanners.md), and repo `check:leaks` tasks.

```bash
betterleaks dir . --config .betterleaks.toml --redact=100 --verbose --no-banner       # check: working tree incl. untracked
betterleaks git --redact=100 --verbose --no-banner                                    # security.yml: full history
betterleaks git --staged --redact=100 --verbose --no-banner                           # pre-commit: staged diff only
# SARIF report (write with umask 077 to untracked 0600 path outside repo):
betterleaks git --config .betterleaks.toml --redact=100 --report-format sarif --report-path "$REPORT_PATH"
betterleaks stdin --config .betterleaks.toml --redact=100 --no-banner < <file>        # outgoing text, fail closed
```

## Workflow (When a Secret Is Found)

### 1. Contain exposure

- Treat leaked credentials as compromised even if deleted.
- Prepare rotation (execute only with credential or service approval), externalize the secret per [code-review](code-review/GUIDE.md), and rewrite history only on request.

### 2. Allowlist false positives narrowly

- Prefer a narrow `.betterleaks.toml` rule (with `condition = "AND"`, path plus regex, or `commits` scope) or `.betterleaksignore` over inline `betterleaks:allow` (which suppresses every rule on the entire line).

## Gotchas

- **Never add blanket `.env` or generated-directory allowlists to a shared `.betterleaks.toml`**: Any allowlist passed to `betterleaks git` and `--staged` blinds commit and history scans if `.env`, `.venv/`, `dist/`, or `site/` files are force-added (`git add -f`). Keep working-tree skips (`betterleaks dir .`) isolated in a `dir`-only config (or omit `--config` from `git` scans when `.betterleaks.toml` holds only working-tree excludes), and never exclude `.env.example` or `.env.sample`.
- **Untrusted repos require `dir` only (never `git` or `--follow-symlinks`)**: `betterleaks git` shells out to `git`, which can execute untrusted `.git/config` hooks, filters, or fsmonitor, and `--follow-symlinks` can escape the target root. Clear `BETTERLEAKS_*` and `GITLEAKS_*` env vars and scan with an explicit trusted config.
- **Audit suppressions and stopword filters**: Inspect `.betterleaks.toml`, ignore files, and `betterleaks:allow` / `gitleaks:allow` comments, noting test fixtures containing sequential alphabet strings (`abcdefghijklmnopqrstuvwxyz`) are dropped by Betterleaks' built-in global stopword filter.
- **Full history and redaction**: Keep `fetch-depth: 0` in `security.yml` ([github/ci-cd](../../github/references/ci-cd/GUIDE.md)), run a fresh `betterleaks git --redact=100 --verbose --no-banner` after `--no-verify` or foreign history imports, and always `--redact` CI logs and shared reports.

```bash
# scan an untrusted repo safely:
env -u BETTERLEAKS_CONFIG -u BETTERLEAKS_CONFIG_TOML -u GITLEAKS_CONFIG -u GITLEAKS_CONFIG_TOML \
  betterleaks dir <root> --config <trusted-betterleaks.toml> --gitleaks-ignore-path /dev/null --ignore-gitleaks-allow --max-archive-depth=8 --redact=100 --no-banner
```

## Documentation

- [betterleaks](https://github.com/betterleaks/betterleaks) ([releases](https://github.com/betterleaks/betterleaks/releases))
- Companion skills: [code-review](code-review/GUIDE.md), [lefthook](../../git-delivery/references/lefthook.md), [trivy](trivy/GUIDE.md) (keep Trivy's `secret` scanner disabled).
