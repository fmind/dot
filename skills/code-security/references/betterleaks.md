---
name: betterleaks
description: "Scan the working tree and history for secrets, and handle confirmed exposure."
---

# Betterleaks

Scan working trees and Git history for secrets using [betterleaks.toml](../templates/betterleaks.toml) as `.betterleaks.toml`.

## Commands

### Version 2 defaults

- **Explicit config only**: Betterleaks resolves `--config`, `BETTERLEAKS_CONFIG`, `BETTERLEAKS_CONFIG_TOML`, or embedded defaults, ignoring target-local configs and `GITLEAKS_*` env vars.
- **Block remote validation**: Never pass `-v`, `--validate`, `-a`, or `--analyze` in hooks or CI because v2 repurposed `-v` to send candidate secrets to external APIs.
- **Replaced v1 syntax**: Use top-level Expr `prefilter`/`filter` instead of `[[allowlists]]`, and `--max-commits` or `--revision` instead of `--log-opts`.
- **Output formats**: Emit structured logs with `-o report.json`/`report.jsonl` or `-o - --jsonl`.

```bash
# validate config offline:
betterleaks config check --config .betterleaks.toml
# check: working tree incl. untracked:
betterleaks fs . --config .betterleaks.toml --redact=100 --no-banner
# security.yml: full history in-process:
betterleaks git --config .betterleaks.toml --redact=100 --no-banner
# pre-commit: staged files (matches repo and starter lefthook.yml; Lefthook stashes unstaged hunks when stage_fixed runs):
betterleaks fs --config .betterleaks.toml -l warn --redact=100 --no-banner -- {staged_files}
# optional stricter index-only alternative when stage_fixed is unused or force-staged prefilter-skipped paths (e.g. dist/) matter:
set -o pipefail
git -c core.quotepath=false diff --cached --text --no-ext-diff --no-textconv --no-color --src-prefix=a/ --dst-prefix=b/ \
  | betterleaks stdin --git-diff --config .betterleaks.toml -l warn --redact=100 --no-banner
# JSONL report (umask 077 to untracked 0600 path outside repo; omit --config only on unguarded fs-only configs or untrusted repos):
betterleaks git --config .betterleaks.toml --redact=100 --no-banner --silent -o "$REPORT_PATH.jsonl"
# outgoing text, fail closed:
betterleaks stdin --redact=100 --no-banner < <file>
```

## Workflow

### 1. Contain exposure

- Treat leaked credentials as compromised even after deletion.
- Prepare rotation with credential or service approval, externalize the secret per [code-review](code-review/GUIDE.md), and rewrite history only on request.

### 2. Filter false positives narrowly

- **Narrow Expr filters**: Scope `filter` by `attributes["git.sha"]`, `attributes["path"]`, `finding.rule_id`, and `finding.line`.
- **Fingerprint ignores**: Prefer SHA-256 hashes in `--ignore-file <path>` over inline `betterleaks:allow`.

```bash
# compute SHA-256 fingerprint for --ignore-file:
printf '%s' "$SECRET" | betterleaks fingerprint
```

## Gotchas

### History and prefilters

- **Keep prefilters `fs`-only**: Reuse the guarded pattern in [betterleaks.toml](../templates/betterleaks.toml) and never skip `.env*` files or Git history.
- **TOML placement**: Place `prefilter` and `filter` above `[extend]` so they parse as top-level keys.
- **Full history and redaction**: Keep `fetch-depth: 0` in `security.yml`, re-run `betterleaks git` after `--no-verify` or history imports, and always `--redact` logs.

### Untrusted repos and suppressions

- **Scan untrusted repos with `fs` only**: Never pass `--follow-symlinks`, clear `BETTERLEAKS_*` env vars, and note built-in defaults still skip `node_modules/`, `venv/lib`, and `.svg`.
- **Audit suppressions**: Check `.betterleaks.toml`, ignore files, and `betterleaks:allow` or `gitleaks:allow` comments.
- **Built-in stopwords**: Sequential alphabets like `abcdefghijklmnopqrstuvwxyz` are ignored by default.

```bash
# untrusted repo scan (embedded defaults):
env -u BETTERLEAKS_CONFIG -u BETTERLEAKS_CONFIG_TOML -u BETTERLEAKS_IGNORE_FILE -u BETTERLEAKS_VALIDATE -u BETTERLEAKS_ANALYZE \
  betterleaks fs <root> --ignore-file /dev/null --no-allow-signatures --max-archive-depth=8 --redact=100 --no-banner
```

## Documentation

- [betterleaks](https://github.com/betterleaks/betterleaks)
- [v2 migration](https://github.com/betterleaks/betterleaks/blob/main/docs/v2_migration.md)
- [betterleaks releases](https://github.com/betterleaks/betterleaks/releases)
- [code-review](code-review/GUIDE.md)
- [lefthook](../../git-delivery/references/lefthook.md)
- [github/ci-cd](../../github/references/ci-cd/GUIDE.md)
- [trivy](trivy/GUIDE.md): keep Trivy's repo `fs` secret scanner disabled.
