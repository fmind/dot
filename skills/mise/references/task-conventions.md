# Mise Task Conventions

## Task Vocabulary

| Task      | Purpose                                                                                           |
| :-------- | :------------------------------------------------------------------------------------------------ |
| `install` | Sync deps and install Git hooks (`lefthook install`).                                             |
| `format`  | Format sources (`run = [...]` or `format:*`).                                                     |
| `check`   | Run offline static checks (`run = [...]` or `depends`).                                           |
| `test`    | Run offline tests and verify `claims/` (`--claims-check` or `go-claims check`).                   |
| `claims`  | Regenerate committed `claims/` artifacts (`pytest-claims` or `go-claims`).                        |
| `build`   | Build or package artifacts (`build:*`).                                                           |
| `clean`   | Remove local build artifacts and tool caches.                                                     |
| `upgrade` | Upgrade deps (`UV_MALWARE_CHECK=1` or `go get -u`) per [upgrade-tools](upgrade-tools/GUIDE.md).   |
| `vuln`    | Optional online Go scan (`govulncheck`), kept out of `check`.                                     |
| `secure`  | Run online security audits (`vuln`, `caps`, `trivy`, `arbitre --online=strict`, online `lychee`). |
| `watch`   | Live reload or watcher (omit when unused).                                                        |
| `doctor`  | Optional readiness check (offline default, `--live` opt-in, no secrets).                          |
| `all`     | Run `check` and `test` in parallel, then `build` (sequential on `docs` sites).                    |

## Conventions

### Offline checks, hooks, and naming

- **Keep `check` and `pre-push` offline**: Leave network scans (`uv audit`, `govulncheck`, `trivy` on images, `arbitre --online=strict`) to `security.yml` and manual runs.
- **Flat single-stack repos**: Inline `mise lock --check` inside `check`, splitting `<task>:<x>` only when parallel `depends` help (`check:python`, `check:shell`, `check:actions`, `check:leaks`).
- **Match Lefthook stages**: Fast staged format and safety checks in `pre-commit`, and `piped: true` `mise run check` then `mise run test` (or `build` on `docs` sites) in `pre-push` per [lefthook](../../git-delivery/references/lefthook.md).
- **Task settings**: Set `task.run_auto_install = false`, `task.quiet = true`, and `[task_config] dir = "{{config_root}}"`, using `output = "summary"` on noisy passes without hiding failures.

### Structure and interactive quirks

- **Keep configs tidy**: Sort `[tools]` and `[tasks.*]` alphabetically, omit 1-2 letter aliases, declare `sources`/`outputs` on builds, and pass `--all-extras` when optional extras are tested by default.
- **Keep tasks flat and shell-light**: Use direct commands and `run` arrays, avoiding inline loops, `eval`, `mktemp`/`trap`, or hand-picked file lists.
- **Prefer discovery and helpers**: Use tool discovery (`shfmt -f .`, `file_types`), config files (`ty.toml`), or a Go/Python helper (`cmd/tasks` / `cmd/<repo>-ops`).
- **No `conf.d` symlinks**: Never symlink project `mise.toml` into `~/.config/mise/conf.d/` (breaks `mise lock`).
- **Redacted `.env` in interactive tasks**: Set `raw = true`, because `_.file = { path = ".env", redact = true }` pipes output and nulls `stdin` once `.env` exists.
