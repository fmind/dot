# Mise Task Conventions

## Task Vocabulary

| Task      | Purpose                                                                                         |
| :-------- | :---------------------------------------------------------------------------------------------- |
| `install` | Sync deps and install Git hooks (`lefthook install`).                                           |
| `format`  | Format sources (`run = [...]` or `format:*`).                                                   |
| `check`   | Run offline static checks (`run = [...]` or `depends`).                                         |
| `test`    | Run offline tests and verify `claims/` (`--claims-check` or `go-claims check`).                 |
| `claims`  | Regenerate committed `claims/` artifacts (`pytest-claims` or `go-claims`).                      |
| `build`   | Build or package artifacts (`build:*`).                                                         |
| `clean`   | Remove local build artifacts and tool caches.                                                   |
| `upgrade` | Upgrade deps (`UV_MALWARE_CHECK=1` or `go get -u`) per [upgrade-tools](upgrade-tools/GUIDE.md). |
| `vuln`    | Optional online Go scan (`govulncheck`), kept out of `check`.                                   |
| `watch`   | Live reload or watcher (omit when unused).                                                      |
| `doctor`  | Optional readiness check (offline default, `--live` opt-in, no secrets).                        |
| `all`     | Run `check`, `test`, and `build` sequentially without rewrites.                                 |

## Subtask Naming

Keep single-stack repos flat with direct `run = [...]` arrays and single-word top-level names like `vuln` instead of `check:vuln`, splitting `<task>:<x>` only when parts run independently:

- **Keep weekly audits in CI**: Run `betterleaks git`, `uv audit --locked`, `arbitre --online=strict`, and optional `trivy` inline in `security.yml` instead of hidden `check:*` tasks.
- **Inline `mise lock --check`**: Check the project lockfile inside `check` instead of adding a standalone lock subtask.
- **Polyglot domain tasks**: When parallel `depends` help, keep fixed names like `check:python`, `check:shell`, `check:actions`, `check:leaks`, and `check:format`.

## Conventions

### Offline checks and hooks

- **Keep `check` and `pre-push` offline**: Keep lint, format, type checks, `uv lock --check` or `go mod tidy -diff`, `mise lock --check`, `dprint check`, `arbitre`, and `betterleaks fs .` offline, leaving network scans (`uv audit`, `govulncheck`, `trivy`) to `security.yml` and manual runs.
- **Match Lefthook stages**: Call fast staged checks in `pre-commit` and delegate `pre-push` to `mise run check` and `mise run test` per [lefthook](../../git-delivery/references/lefthook.md), using `wait_for` only for ordering.
- **Disable auto-install in tasks**: Set `task.run_auto_install = false` under `[settings]` so missing tools fail fast in hooks.

### Structure and config hygiene

- **Omit 1-2 letter aliases**: Reserve `alias` only for rare descriptive shortcuts so `mise tasks` stays clean.
- **Sort alphabetically**: Keep `[tools]` and `[tasks.*]` sorted alphabetically as repos grow.
- **Test optional extras**: Pass `--all-extras` to `uv sync` and `uv run` on packages testing `[project.optional-dependencies]` by default.
- **Declare build inputs**: Set `sources` and `outputs` on build tasks so unchanged inputs skip rebuilds.
- **Avoid wrapper arg glue**: Call formatters on `{staged_files}` in `lefthook.yml`, using `usage = 'arg "[files]..."'` and `eval "set -- ${usage_files:-}"` only for standalone variadic tasks.

### Paths and interactive tasks

- **Keep project configs out of `conf.d`**: Never symlink a project `mise.toml` into `~/.config/mise/conf.d/`, which treats it as global and breaks `mise lock`.
- **Pin config root**: Set `[task_config] dir = "{{config_root}}"` when parent configs exist, and test from both root and subdirs.
- **Handle redacted `.env` in interactive tasks**: Set `raw = true`, because `_.file = { path = ".env", redact = true }` pipes output and nulls `stdin` once `.env` exists.

## Concise Output

- **Hide echoes**: Set `task.quiet = true` under `[settings]` while preserving child output (`MISE_TASK_QUIET=false` restores echoes, and `mise run -n` dry-runs).
- **Summarize noisy passes**: Use per-task `output = "summary"` for tools like Trivy or `mise lock --check` instead of `if ! out=...` shell wrappers.
- **Never hide failures**: Avoid `silent`, dropped stderr, or truncators, and keep counts, warnings, and findings visible (`--no-banner --redact=100` on Betterleaks).
- **Verify both paths**: Confirm both passing and failing runs look right.
