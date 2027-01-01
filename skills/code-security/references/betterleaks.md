---
name: betterleaks
description: "Scan the working tree and history for secrets, and handle confirmed exposure."
---

# Betterleaks

Scan working trees and Git history for secrets using [betterleaks.toml](../templates/betterleaks.toml) as `.betterleaks.toml`.

## Commands

### Defaults and safety

- **Explicit config only**: Betterleaks reads `--config`, `BETTERLEAKS_CONFIG`, `BETTERLEAKS_CONFIG_TOML`, or embedded defaults, ignoring repo configs and `GITLEAKS_*` (prefer `env.BETTERLEAKS_CONFIG = ".betterleaks.toml"` on multi-command `mise` tasks).
- **Block remote validation**: Never pass `-v`, `--validate`, `-a`, or `--analyze` in hooks or CI, and set `BETTERLEAKS_VALIDATE=false` and `BETTERLEAKS_ANALYZE=false` when defending against ambient shells.
- **Active config syntax**: Use top-level Expr `prefilter`/`filter` and `--max-commits` or `--revision` (see [betterleaks.toml](../templates/betterleaks.toml)).
- **Output formats**: Emit structured logs with `-o report.json`/`report.jsonl` or `-o - --jsonl`.

```bash
# validate config offline:
betterleaks config check --config .betterleaks.toml
# check: working tree incl. untracked:
betterleaks fs . --config .betterleaks.toml --redact=100 --no-banner
# security.yml: full history, merges, commit messages, and tag messages:
betterleaks git --config .betterleaks.toml --include=history,merges,commit-messages,tag-messages --redact=100 --no-banner
# pre-commit: staged files (Lefthook stashes unstaged hunks):
betterleaks fs --config .betterleaks.toml -l warn --redact=100 --no-banner -- {staged_files}
# JSONL report (umask 077 to untracked 0600 path outside repo):
betterleaks git --config .betterleaks.toml --include=history,merges,commit-messages,tag-messages --redact=100 --no-banner --silent -o "$REPORT_PATH.jsonl"
# outgoing text, fail closed:
betterleaks stdin --redact=100 --no-banner < <file>
```

## Workflow

### 1. Contain exposure

- Treat leaked credentials as compromised even after deletion.
- Prepare rotation with credential or service approval, externalize the secret per [code-review](code-review.md), and rewrite history only on request.

### 2. Filter false positives narrowly

- **Narrow Expr filters**: Scope `filter` by `attributes["git.sha"]`, `attributes["path"] ?? ""` (commit and tag messages omit `path`), `finding.rule_id`, and `finding.line`.
- **Fingerprint ignores**: Prefer SHA-256 hashes in `--ignore-file <path>` over inline `betterleaks:allow`.

```bash
printf '%s' "$SECRET" | betterleaks fingerprint
```

### 3. Reusable custom rules (opt-in)

Add these `[[rules]]` blocks below `[extend]` only in repos handling **GCP**, **Google OAuth**, **Vertex AI**, or **Stripe** credentials.

Check `betterleaks config show ids` first to avoid duplicating built-in detectors.

- **GCP IDs**: Flag `gcp-billing-account-id` (`[0-9A-F]{6}-[0-9A-F]{6}-[0-9A-F]{6}`) and `gcp-organization-id` (8 to 25 digits).
- **Google tokens**: Flag `google-agent-platform-key` (`AQ.`), `google-oauth-access-token` (`ya29.`), and `google-oauth-refresh-token` (`1//0`).
- **Stripe tokens**: Flag `stripe-cli-restricted-key` (`rkcs_`), `stripe-webhook-secret` (`whsec_`), and `stripe-cli-oauth-token` (`oa(ac|rt|k)_`).
- **Noise control**: Add `keywords` plus `entropy(finding["secret"]) < 3.5`, and scope synthetic IDs strictly by `attributes["path"]`.

## Gotchas

- **Keep prefilters `fs`-only**: Reuse the guarded pattern in [betterleaks.toml](../templates/betterleaks.toml) and never skip `.env*` files or Git history.
- **TOML placement**: Place `prefilter` and `filter` above `[extend]` so they parse as top-level keys.
- **Full history and redaction**: Keep `fetch-depth: 0` in `security.yml`, re-run `betterleaks git` after `--no-verify` or history imports, and always `--redact` logs.
- **Trivy secret split**: Keep Trivy's repo `fs` secret scanner disabled per [trivy](trivy.md).
- **Untrusted repos**: Use `fs` only without `--follow-symlinks` and clear `BETTERLEAKS_*`.
- **Inspect defaults live**: Check embedded path prefilters and dummy-secret stopwords live via `betterleaks config show toml`.
- **Audit suppressions**: Check `.betterleaks.toml`, ignore files, and `betterleaks:allow` or `gitleaks:allow` comments.

```bash
# untrusted repo scan (embedded defaults):
env -u BETTERLEAKS_CONFIG -u BETTERLEAKS_CONFIG_TOML -u BETTERLEAKS_IGNORE_FILE -u BETTERLEAKS_VALIDATE -u BETTERLEAKS_ANALYZE \
  betterleaks fs <root> --ignore-file /dev/null --no-allow-signatures --max-archive-depth=8 --redact=100 --no-banner
```
