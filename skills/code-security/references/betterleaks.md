---
name: betterleaks
description: "Scan the working tree and history for secrets. Handle confirmed exposure."
---

# Betterleaks

Scan working trees and Git history for secrets. [code-review](code-review/GUIDE.md) orders the full audit.

## Commands

```bash
betterleaks dir . --config .betterleaks.toml --redact=100 --verbose --no-banner   # check:leaks: working tree, including untracked files
betterleaks git --config .betterleaks.toml --redact=100 --verbose --no-banner     # check:leaks:full: complete history, the scheduled audit
betterleaks git --staged --config .betterleaks.toml --redact=100 --verbose --no-banner # check:leaks:staged: only the change about to be committed
# Write SARIF reports with umask 077 to an untracked 0600 path outside the repo
betterleaks git --config .betterleaks.toml --redact=100 --report-format sarif --report-path "$REPORT_PATH"
betterleaks stdin --config .betterleaks.toml --redact=100 --no-banner < <file> # outgoing text: PR bodies, prompts, diffs; fail closed
```

Since 1.10, `.betterleaks.toml` loads only with explicit `--config .betterleaks.toml` (preferred whenever `.betterleaks.toml` exists) or `--unsafe-auto-load-config` (trusted checkouts lacking `.betterleaks.toml` only, never untrusted targets, as it also auto-loads legacy `.gitleaks.toml`). Keep `--verbose --redact=100 --no-banner` and never pass `--validation` in hooks/CI so candidate secrets stay local. Validate config changes with `betterleaks config check --config .betterleaks.toml`. Commands target Betterleaks 1.x (locked `1.10.1`, with `v2.0.0-rc.16` shipped 2026-11-27). On `2.0.0` final, migrate flags together across this guide, [Python](../../python/references/foundation/templates/mise.toml), [OpenTofu](../../infra/references/opentofu/templates/mise.toml), and [docs](../../docs/references/site/templates/mise.toml) starters, [scanners](skill-security-review/references/scanners.md), and repo `check:leaks` tasks.

## Mise Task

Wire `check:leaks` (using [betterleaks.toml](../templates/betterleaks.toml) as `.betterleaks.toml` to scan the working tree including untracked/gitignored `.env` unless excluded), `check:leaks:staged` (scans staged Git blobs pre-commit via [lefthook](../../git-delivery/references/lefthook.md)), and `check:leaks:full` (scheduled history audit) per [mise](../../mise/SKILL.md).

## When a Secret Is Found

1. **Contain exposure**: treat leaked credentials as compromised even if deleted. Prepare rotation (execute only with credential/service approval), externalize the secret per [code-review](code-review/GUIDE.md), and rewrite history only on request.
1. **Allowlist false positives**: prefer a narrow `.betterleaks.toml` rule (with `condition = "AND"`, path + regex, or `commits` scope) or `.betterleaksignore` over inline `betterleaks:allow` (which suppresses every rule on the entire line).

## Gotchas

- **Never add blanket `.env` or generated-directory allowlists to a shared `.betterleaks.toml`**: any allowlist in a config passed to `betterleaks git` and `--staged` blinds commit and history scans if `.env`, `.venv/`, `dist/`, or `site/` files are force-added (`git add -f`). Keep working-tree skips (`betterleaks dir .`) isolated in a `dir`-only config (or omit `--config .betterleaks.toml` from `git` scans when `.betterleaks.toml` holds only working-tree excludes), and never exclude `.env.example`/`.env.sample`.
- **Untrusted repos require `dir` only (never `git` or `--follow-symlinks`)**: `betterleaks git` shells out to `git`, which can execute untrusted `.git/config` hooks/filters/fsmonitor, and `--follow-symlinks` can escape the target root. Clear `BETTERLEAKS_*` and `GITLEAKS_*` env vars and run `env -u BETTERLEAKS_CONFIG -u BETTERLEAKS_CONFIG_TOML -u GITLEAKS_CONFIG -u GITLEAKS_CONFIG_TOML betterleaks dir <root> --config <trusted-betterleaks.toml> --gitleaks-ignore-path /dev/null --ignore-gitleaks-allow --max-archive-depth=8 --redact=100 --no-banner`.
- **Audit suppressions**: inspect `.betterleaks.toml`, ignore files, and `betterleaks:allow` / `gitleaks:allow` comments. Test fixtures containing sequential alphabet strings (`abcdefghijklmnopqrstuvwxyz`) are dropped by Betterleaks' built-in global stopword filter.
- **Full history needs `fetch-depth: 0`** in `security.yml` ([github/ci-cd](../../github/references/ci-cd/GUIDE.md)) and a fresh `check:leaks:full` after `--no-verify` or foreign history imports.
- **Always `--redact`** CI logs and shared reports.

## Documentation

- [betterleaks](https://github.com/betterleaks/betterleaks) · [releases](https://github.com/betterleaks/betterleaks/releases)
- Companion skills: [code-review](code-review/GUIDE.md), [lefthook](../../git-delivery/references/lefthook.md), [trivy](trivy/GUIDE.md) (keep Trivy's `secret` scanner disabled).
