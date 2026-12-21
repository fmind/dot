---
name: betterleaks
description: "Scan the working tree and history for secrets, and handle confirmed exposure."
---

# Betterleaks

Scan working trees and Git history for secrets. [code-review](code-review/GUIDE.md) orders the full audit. Wire `betterleaks fs .` (using [betterleaks.toml](../templates/betterleaks.toml) as `.betterleaks.toml`) inside `check`, `betterleaks fs -l warn --redact=100 --no-banner -- {staged_files}` in `pre-commit` via [lefthook](../../git-delivery/references/lefthook.md) (or piped `git diff --cached | betterleaks stdin --git-diff` when strict index-only diffing is needed without `stage_fixed`), and `betterleaks git` inline in weekly `security.yml` ([github/ci-cd](../../github/references/ci-cd/GUIDE.md)).

## Commands

- Betterleaks 2.0+ resolves one config explicitly (`--config`, `BETTERLEAKS_CONFIG`, `BETTERLEAKS_CONFIG_TOML`, or embedded defaults); target-local `.betterleaks.toml` and `.betterleaksignore` files are never auto-loaded, and `GITLEAKS_*` env vars are ignored.
- Never pass `-v` / `--validate` or `-a` / `--analyze` in hooks or CI: v2 removed `--verbose` (findings print by default) and repurposed `-v` to send candidate secrets to external provider APIs. Validate config edits offline with `betterleaks config check --config .betterleaks.toml`.
- Legacy `[[allowlists]]`, `--log-opts`, and SARIF/CSV/JUnit reporters are removed in v2: write top-level Expr `prefilter`/`filter` above `[extend]`, replace `--log-opts` with `--max-commits` or `--revision`, and emit JSON/JSONL via `-o report.json` or `-o report.jsonl` (format is inferred from the `.json`/`.jsonl` suffix) or `-o -` with `--jsonl`.

```bash
betterleaks fs . --config .betterleaks.toml --redact=100 --no-banner                    # check: working tree incl. untracked
betterleaks git --redact=100 --no-banner                                               # security.yml: full history (in-process, no git shell-out)
betterleaks fs -l warn --redact=100 --no-banner -- {staged_files}                       # pre-commit: staged files (with stage_fixed stash)
set -o pipefail
git diff --cached --no-ext-diff --no-textconv --no-color --src-prefix=a/ --dst-prefix=b/ \
  | betterleaks stdin --git-diff --redact=100 --no-banner                              # pre-commit fallback: strict index-only diff
# JSONL report (write with umask 077 to untracked 0600 path outside repo; omit fs-only config):
betterleaks git --redact=100 --no-banner --silent -o "$REPORT_PATH.jsonl"
betterleaks stdin --redact=100 --no-banner < <file>                                    # outgoing text, fail closed
```

## Workflow (When a Secret Is Found)

### 1. Contain exposure

- Treat leaked credentials as compromised even if deleted.
- Prepare rotation (execute only with credential or service approval), externalize the secret per [code-review](code-review/GUIDE.md), and rewrite history only on request.

### 2. Filter false positives narrowly

- Prefer a narrow top-level Expr `filter` (scoped by `attributes["git.sha"]`, `attributes["path"]`, `finding.rule_id`, and `finding.line`) or exact SHA-256 secret fingerprints via `--ignore-file <path>` (`printf '%s' "$SECRET" | betterleaks fingerprint`) over inline `betterleaks:allow` (which suppresses every rule on the entire line).

## Gotchas

- **Never add blanket `.env` or generated-directory prefilters to a shared `.betterleaks.toml`**: Any prefilter passed to `betterleaks git` blinds commit and history scans if `.env`, `.venv/`, `dist/`, or `site/` files are force-added (`git add -f`). Keep working-tree skips (`betterleaks fs .`, guarded via `!("git.sha" in attributes) && startsWithAny(trimPrefix(attributes["path"], "./"), [".git/", ...])` because v2 `fs` scans `.git` by default and prefixes `./`) isolated from Git history, list nested subprojects explicitly instead of using `(?:^|/)`, and never exclude `.env.example` or `.env.sample`.
- **Untrusted repos require `fs` only (never `--follow-symlinks`)**: `--follow-symlinks` can escape the target root. Clear `BETTERLEAKS_*` env vars, pass `--ignore-file /dev/null --no-allow-signatures` to use embedded defaults, and note Betterleaks' built-in default `prefilter` still skips `node_modules/`, `venv/lib`, and `.svg`.
- **Audit suppressions and stopword filters**: Inspect `.betterleaks.toml`, ignore files, and `betterleaks:allow` / `gitleaks:allow` comments, noting test fixtures containing sequential alphabet strings (`abcdefghijklmnopqrstuvwxyz`) are dropped by Betterleaks' built-in global stopword filter.
- **TOML table placement**: Place `prefilter = '''...'''` and `filter = '''...'''` **above** `[extend]` in TOML so they parse as top-level keys rather than unknown fields under `extend.*`.
- **Full history and redaction**: Keep `fetch-depth: 0` in `security.yml` ([github/ci-cd](../../github/references/ci-cd/GUIDE.md)), run a fresh `betterleaks git --redact=100 --no-banner` after `--no-verify` or foreign history imports, and always `--redact` CI logs and shared reports.

```bash
# scan an untrusted repo safely (embedded defaults; skips node_modules/, venv/lib, .svg):
env -u BETTERLEAKS_CONFIG -u BETTERLEAKS_CONFIG_TOML -u BETTERLEAKS_IGNORE_FILE -u BETTERLEAKS_VALIDATE -u BETTERLEAKS_ANALYZE \
  betterleaks fs <root> --ignore-file /dev/null --no-allow-signatures --max-archive-depth=8 --redact=100 --no-banner
```

## Documentation

- [betterleaks](https://github.com/betterleaks/betterleaks) ([v2 migration](https://github.com/betterleaks/betterleaks/blob/main/docs/v2_migration.md), [releases](https://github.com/betterleaks/betterleaks/releases))
- Companion skills: [code-review](code-review/GUIDE.md), [lefthook](../../git-delivery/references/lefthook.md), [trivy](trivy/GUIDE.md) (keep Trivy's `secret` scanner disabled).
