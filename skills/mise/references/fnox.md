---
name: fnox
description: "Scope project and workstation secrets with fnox: fnox.toml, providers, fnox exec --only, and agent safety."
---

# fnox Secret Management

Use [fnox](https://fnox.jdx.dev/) to inject scoped secrets per process across projects, CI, and workstation tasks without global shell exports.

## Workflow

### 1. Structure config and providers cleanly

- Commit `fnox.toml` with non-secret provider mappings (such as `gcp-sm`, `aws-sm`, `keychain`, or `1password`) and keep zero secrets or `*.age` files in public repos.
- Standardize machine-local overrides on gitignored `fnox.local.toml`, and keep personal workstation defaults in `~/.config/fnox/config.toml` with `if_missing = "error"`, `env = "exec"`, `redact_exec = true`, and `[audit] enabled = true`.
- Keep `~/.config/fnox/age.txt` (`0600`) and `FNOX_AGE_KEY_FILE` human-only so agents never read private keys.

### 2. Verify without printing values

- Inspect config resolution, provider health, access logs, and secret availability using read-only commands that never print secret values.

```bash
fnox config-files
fnox profiles
fnox list --sources
fnox doctor
fnox check --all --strict --non-interactive
fnox audit
```

### 3. Inject narrowly per command

- Always scope injection with `fnox exec --only <KEYS>` so unrelated secrets and providers are never fetched.
- Place `fnox` options (`-P <profile>`, `--only`, `--if-missing error`, `--no-daemon`, `--non-interactive`) before `--`.
- Wire `fnox exec --only <KEY> -- <cmd>` inside `mise.toml` tasks, or use `fnox proxy run --sandbox` to inject HTTPS credentials as placeholders without exposing env vars to untrusted commands.
- Require explicit approval before `fnox push` (syncing to write-only stores like GitHub Actions) or writing new secrets with `fnox set`.

```bash
fnox exec --non-interactive --only API_KEY -- ./tool
fnox -P production exec --non-interactive --if-missing error --only DATABASE_URL,'AWS_*' -- ./deploy.sh
fnox exec --non-interactive --only API_TOKEN -- sh -c 'test -n "$API_TOKEN"'
```

## Gotchas

- **Agent secret redaction**: Never run `fnox get`, `fnox env`, `fnox export`, or `fnox edit` in agent sessions because they expose raw secret values.
- **Fail closed on missing secrets**: **fnox** defaults to `if_missing = "warn"`, so set `if_missing = "error"` globally (or `FNOX_IF_MISSING_DEFAULT=error` / `--if-missing error`) to abort rather than running with empty variables.
- **Piped redaction vs PTY**: `redact_exec = true` / `FNOX_EXEC_REDACT=1` scrubs piped stdout and stderr (such as CI and background jobs), but skips TTY streams (including PTY agent shells) and rejects `--replace` while piped redaction is active.
- **Skip shell activation**: Avoid `fnox activate` and set `env = "exec"` so secrets stay scoped to one command instead of leaking into interactive shells or sibling processes.
- **Non-interactive and audited runs**: Export `FNOX_NON_INTERACTIVE=1` and `FNOX_AUDIT=on` in scripts, CI, and agent shells so auth never hangs and every secret read is logged without values.
- **Config walk-up vs explicit path**: Bare `fnox.toml` and `fnox.local.toml` walk parent directories up to `root = true`, while `-c ./fnox.toml` loads only that file, its imports, and global config.
- **Refresh cached values**: Pass `--refresh <KEY>` or `--no-daemon` when verifying a rotated secret against the live provider instead of the local cache daemon.
