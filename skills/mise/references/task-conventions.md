# Mise Task Conventions

## Task Vocabulary

| Task      | Purpose                                                                          |
| :-------- | :------------------------------------------------------------------------------- |
| `install` | Sync deps and install Git hooks (`lefthook install`).                            |
| `format`  | Format sources (`run = [...]` or `format:*`).                                    |
| `check`   | Run offline static checks (`run = [...]` or `depends`).                          |
| `test`    | Run offline tests (`-race -shuffle=on` in Go, `pytest` in Python).               |
| `build`   | Build or package artifacts (`build:*`).                                          |
| `clean`   | Remove local build artifacts and tool caches.                                    |
| `upgrade` | Bump deps, Actions, and formatter plugins per [upgrade-tools](upgrade-tools.md). |
| `vuln`    | Online dependency vulnerability scan, kept out of `check`.                       |
| `secure`  | Run online security, dependency, workflow, and link audits.                      |
| `all`     | Run `check` and `test` in parallel, then `build` (sequential on `docs` sites).   |

## Conventions

### Offline checks, hooks, and naming

- **Keep `check` and `pre-push` offline**: Keep online dependency, container, workflow, and link audits in `mise run secure` (`security.yml`) and manual runs.
- **Keep project tasks portable**: Never depend on workstation-only tools like `dot` in `mise.toml` or `.mise/tasks/`.
- **Flat single-stack repos**: Inline `mise lock --check` in `check`, splitting `<task>:<x>` only for parallel `depends` (`check:go`, `check:lint`, `check:security`).
- **Task settings**: Reuse shared `[settings]` and `[task_config]` defaults from [repo-core.toml](../templates/repo-core.toml).
- **Noisy passes**: Use `output = "summary"` on verbose green tasks without hiding failure output.

### Structure and interactive quirks

- **Match Lefthook stages**: Delegate staged checks to `pre-commit` and `mise run check`/`test` to `pre-push` per [lefthook](../../git-delivery/references/lefthook.md).
- **Keep configs tidy**: Sort `[tools]` and `[tasks.*]` alphabetically, omit 1-2 letter aliases, and declare `sources`/`outputs` on builds.
- **Keep tasks flat and shell-light**: Use direct commands and `run` arrays, avoiding inline loops, `eval`, `mktemp`/`trap`, or hand-picked file lists.
- **Prefer discovery and file tasks**: Use tool discovery (`shfmt -f .`, `file_types`), native `.mise/tasks/` scripts, or repo tests.
- **No `conf.d` symlinks**: Never symlink project `mise.toml` into `~/.config/mise/conf.d/` (breaks `mise lock`).
- **Redacted `.env` in interactive tasks**: Set `raw = true`, because `_.file = { path = ".env", redact = true }` pipes output and nulls `stdin` once `.env` exists.
