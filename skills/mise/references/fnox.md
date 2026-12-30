---
name: fnox
description: "Scope project and workstation secrets with fnox: fnox.toml, providers, fnox exec --only, and agent safety."
---

# fnox Secret Management

Use [fnox](https://fnox.jdx.dev/) to inject scoped secrets per process across projects, CI, and workstation tasks without global shell exports.

## Workflow

### 1. Structure config and providers cleanly

- Commit `fnox.toml` with non-secret provider mappings (such as `gcp-sm`, `aws-sm`, `keychain`, or `1password`) and keep zero secrets or `*.age` files in public repos.
- Keep machine-local overrides in gitignored `fnox.local.toml` or `.fnox.local.toml`, and keep personal workstation defaults in `~/.config/fnox/config.toml`.
- Keep `~/.config/fnox/` (`0700`/`0600`) and `FNOX_AGE_KEY_FILE` human-only so agents never read private keys or plaintext overrides.

### 2. Verify without printing values

- Inspect config resolution, provider health, and secret availability using read-only commands that never print secret values.

```bash
fnox config-files
fnox profiles
fnox list
fnox doctor
fnox check --non-interactive
```

### 3. Inject narrowly per command

- Always scope injection with `fnox exec --only <KEYS>` so unrelated secrets and providers are never fetched.
- Place `fnox` options (`-P <profile>`, `--only`, `--if-missing error`, `--no-daemon`, `--non-interactive`) before `--`.
- Wire `fnox exec --only <KEY> -- <cmd>` inside `mise.toml` tasks, or use `fnox proxy` to inject HTTPS credentials without exposing env vars to the child process.
- Require explicit approval before `fnox push` (syncing to write-only stores like GitHub Actions) or writing new secrets with `fnox set`.

```bash
fnox exec --non-interactive --only API_KEY -- ./tool
fnox -P production exec --non-interactive --if-missing error --only DATABASE_URL,'AWS_*' -- ./deploy.sh
fnox exec --non-interactive --only API_TOKEN -- sh -c 'test -n "$API_TOKEN"'
```

## Gotchas

- **Agent secret redaction**: Never run `fnox get`, `fnox env`, `fnox export`, or `fnox edit` in agent sessions because they expose raw secret values.
- **Skip shell activation**: Avoid `fnox activate` so secrets stay scoped to one command instead of leaking into interactive shells or sibling processes.
- **Non-interactive runs**: Pass `--non-interactive` (or export `FNOX_NON_INTERACTIVE=1`) in scripts, CI, and agent shells so auth never hangs on TTY or browser prompts.
- **Config walk-up vs explicit path**: Bare `fnox.toml` and `fnox.local.toml` walk parent directories up to `root = true`, while `-c ./fnox.toml` loads only that file, its imports, and global config.
- **Refresh cached values**: Pass `--refresh <KEY>` or `--no-daemon` when verifying a rotated secret against the live provider instead of the local cache daemon.
