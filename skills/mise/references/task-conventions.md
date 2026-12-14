# Mise Task Conventions

## Task Vocabulary

| Task      | Alias | Purpose                                                                                                                                                    |
| --------- | ----- | ---------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `install` | `i`   | Sync deps and install Git hooks (`lefthook install`).                                                                                                      |
| `format`  | `f`   | Format all sources (`run = [...]` or `format:*` in polyglot repos).                                                                                        |
| `check`   | `c`   | Run all offline static checks (`run = [...]`, or `depends` in polyglot repos).                                                                             |
| `test`    | `t`   | Run the offline test suite (append `--claims-check` once `tests/claims/` has specs).                                                                       |
| `claims`  |       | Run claim specs and regenerate committed `claims/` artifacts (`pytest-claims`).                                                                            |
| `build`   | `b`   | Build/package artifacts (`build:*`).                                                                                                                       |
| `clean`   | `n`   | Remove local build artifacts and tool caches.                                                                                                              |
| `upgrade` | `u`   | Upgrade Python dependencies to latest compatible versions (`UV_MALWARE_CHECK=1`; [upgrade-tools](upgrade-tools/GUIDE.md) owns full multi-ecosystem bumps). |
| `watch`   | `w`   | Live reload or watcher (omit when unused).                                                                                                                 |
| `doctor`  | `do`  | Optional workstation/connector readiness check (offline by default, with `--live` opt-in). Never prints secrets.                                           |
| `all`     | `a`   | `check`, `test`, `build` sequentially without rewriting.                                                                                                   |

## Subtask Naming

Keep single-stack repos flat with direct `run = [...]` arrays in `check` and `format` rather than single-command subtasks. Split `<task>:<x>` only when parts run independently (for example `build:docs`, `serve:docs`, `test:e2e`, or polyglot domain checks where parallelism matters):

- Keep scheduled weekly audits (`betterleaks git`, `uv audit --locked`, `jactionlint --online=strict`, and optional `trivy`) inline in `security.yml` rather than adding hidden `check:*` tasks to `mise.toml`.
- Inline `mise lock --check` inside `check` so lockfile bumps stay verified without adding a separate `check:tasks` subtask (`mise lock --check` already scopes to the project lockfile unless `--global` is passed).
- In polyglot repos that benefit from parallel `depends`, keep fixed domain names like `check:python`, `check:shell`, `check:actions`, `check:leaks`, `check:format`, and `check:tasks`.

## Conventions

- **Keep `check` and `pre-push` strictly offline**:
  - `check` owns fast offline checks (lint, format check, type check, `uv lock --check`, `mise lock --check`, `dprint check`, `jactionlint`, `betterleaks dir .`); keep network vulnerability scans (`uv audit --locked`, optional `trivy`) in weekly `security.yml` and manual runs.
  - In `lefthook.yml`, call fast staged formatters and checks directly in `pre-commit`, delegate `pre-push` to `mise run check` + `mise run test` per [lefthook](../../git-delivery/references/lefthook.md), and use `wait_for` for ordering without forcing execution.
- **Sort `[tools]` and `[tasks.*]` alphabetically** so config files stay scannable as repos grow, and pass `--all-extras` to `uv sync` / `uv run` on packages whose `[project.optional-dependencies]` are tested by default.
- **Declare `sources` and `outputs`** on build tasks so unchanged inputs skip rebuilds.
- **Avoid wrapper arg-forwarding glue**:
  - Call formatters directly on `{staged_files}` inside `lefthook.yml` so `mise.toml` stays free of `usage` + `eval "set -- ..."` boilerplate.
  - When a standalone `mise` task genuinely takes variadic file args, declare `usage = 'arg "[files]..."'` and run `eval "set -- ${usage_files:-}"`.

## Concise Output

Set `[settings.task]` `quiet = true` to hide echoes while keeping child stdout/stderr and prefixes (`MISE_TASK_QUIET=false` restores echoes, and `mise run -n` dry-runs). For noisy pass output (like Trivy or `mise lock --check`), set per-task `output = "summary"` to hide clean output while preserving full diagnostics on failure instead of `if ! out=...` shell wrappers. Never use `silent`, drop stderr, or pipe through truncators. Keep counts, warnings, and findings visible (`--no-banner --verbose --redact=100` on Betterleaks) and verify both pass and fail runs.

## Tool Management

[tool-versions.md](tool-versions.md#select-exact-versions) owns pin selection, and [upgrade-tools](upgrade-tools/GUIDE.md) owns upgrades.

## Additional task gotchas

- **Set `run_auto_install = false`** under `[settings.task]` so missing tools fail fast in hooks.
- **Never symlink project `mise.toml` into `~/.config/mise/conf.d/`**: mise treats `conf.d` files as global, breaking `mise lock` and leaking tasks.
- **Pin `[task_config] dir = "{{config_root}}"`** when parent configs exist, and test from root and subdirs. After committing `mise.lock`, add `[tool_config] locked = true` (overrides global `locked_scopes = ["global"]`) so local and CI installs stay locked.
- **Set `raw = true` for interactive tasks redacting `.env`**: `_.file = { path = ".env", redact = true }` pipes output and nulls `stdin` once `.env` exists.
