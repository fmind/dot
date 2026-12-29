# Mise Task Conventions

## Task Vocabulary

| Task      | Purpose                                                                                   |
| :-------- | :---------------------------------------------------------------------------------------- |
| `install` | Sync deps and install Git hooks (`lefthook install`).                                     |
| `format`  | Format sources (`run = [...]` or `format:*`).                                             |
| `check`   | Run offline static checks (`run = [...]` or `depends`).                                   |
| `test`    | Run offline tests and verify `claims/` (`--claims-check` or `go-claims check`).           |
| `claims`  | Regenerate committed `claims/` artifacts (`pytest-claims` or `go-claims`).                |
| `build`   | Build or package artifacts (`build:*`).                                                   |
| `clean`   | Remove local build artifacts and tool caches.                                             |
| `upgrade` | Upgrade deps (`UV_MALWARE_CHECK=1` or `go get -u`) per [upgrade-tools](upgrade-tools.md). |
| `vuln`    | Optional online Go scan (`govulncheck`), kept out of `check`.                             |
| `secure`  | Run online security audits (`vuln`, `trivy`, `arbitre --online=strict`, online `lychee`). |
| `watch`   | Live reload or watcher (omit when unused).                                                |
| `doctor`  | Optional readiness check (offline default, `--live` opt-in, no secrets).                  |
| `all`     | Run `check` and `test` in parallel, then `build` (sequential on `docs` sites).            |

## Conventions

### Offline checks, hooks, and naming

- **Keep `check` and `pre-push` offline**: Move `uv audit`, `govulncheck`, image `trivy`, and `arbitre --online=strict` to `security.yml` and manual runs.
- **Keep project tasks portable**: Never depend on workstation-only tools like `dot` in `mise.toml` or `.mise/tasks/` outside `fmind/dot`.
- **Flat single-stack repos**: Inline `mise lock --check` in `check`, splitting `<task>:<x>` only for parallel `depends` (`check:python`, `check:shell`, `check:actions`).
- **Task settings**: Set `task.run_auto_install = false`, `task.quiet = true`, and `[task_config] dir = "{{config_root}}"`.
- **Noisy passes**: Use `output = "summary"` on verbose green tasks without hiding failure output.

### Structure and interactive quirks

- **Match Lefthook stages**: Delegate staged checks to `pre-commit` and `mise run check`/`test` to `pre-push` per [lefthook](../../git-delivery/references/lefthook.md).
- **Keep configs tidy**: Sort `[tools]` and `[tasks.*]` alphabetically, omit 1-2 letter aliases, and declare `sources`/`outputs` on builds.
- **Optional extras**: Pass `--all-extras` when optional extras are part of the default test suite.
- **Keep tasks flat and shell-light**: Use direct commands and `run` arrays, avoiding inline loops, `eval`, `mktemp`/`trap`, or hand-picked file lists.
- **Prefer discovery and file tasks**: Use tool discovery (`shfmt -f .`, `file_types`), config files (`ty.toml`), native `.mise/tasks/` scripts, or repo tests.
- **No `conf.d` symlinks**: Never symlink project `mise.toml` into `~/.config/mise/conf.d/` (breaks `mise lock`).
- **Redacted `.env` in interactive tasks**: Set `raw = true`, because `_.file = { path = ".env", redact = true }` pipes output and nulls `stdin` once `.env` exists.
