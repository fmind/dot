---
name: dot-development
description: "Develop Go dot CLI, with-secret, dot-tasks, and contract tests."
---

# Develop Dot

Modify Go 1.27 `dot`, `with-secret`, and `dot-tasks` while preserving [CLI contracts](../../../skills/dot-cli/references/contracts.md), Fish completions, and install behavior.

## Workflow

### 1. Locate the owner

- Check the layout table below and search existing Go and Python tests before editing.

```bash
rg -l <symbol> dot tests
```

### 2. Respect package boundaries

- Route config, streams, subprocesses, and fan-out through `state.State`, `runner.Runner`, and `runner.RunParallel`.
- Keep `dot/go.mod` lean (`urfave/cli/v3`, `yaml/v4`, `go-toml/v2`, `golang.org/x/*`) and `CGO_ENABLED=0`.
- Keep [CLI contracts](../../../skills/engineering/references/cli-contracts.md) and native `urfave/cli/v3` Fish completions intact unless changing them intentionally.

### 3. Test with isolated state

- Isolate tests with `t.TempDir()` and fake runners so suites never touch live auth or host state.
- Test provider auth with synthetic probes only, never live login.
- Run targeted tests and affected checks from [AGENTS.md](../../../AGENTS.md).

```bash
cd dot && gotestsum --format pkgname -- -race -count=1 -shuffle=on ./internal/<pkg>
mise run check:go
```

### 4. Verify checkout vs installed binary

- Test checkout code directly via `go -C dot run ./cmd/dot` (passing `..` for repo root since `-C dot` changes cwd to `dot/`) or `./dot/dist/dot` before deploying.
- Run `mise run deploy` only when installation is in scope, since `mise run doctor` checks the installed binary rather than the checkout.

```bash
go -C dot run ./cmd/dot <command>
# when installation is in scope:
mise run deploy
dot --version
```

## Layout and seams

| Path or seam           | Owns                                                                                                                           |
| ---------------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| `dot/cmd/dot/`         | Runtime `dot` CLI (`urfave/cli/v3`, native `completion`, `EPIPE` exit `0`, `SIGINT` `130`, `SIGTERM` `143`).                   |
| `dot/cmd/with-secret/` | Dedicated `with-secret` binary (`--check`, `--list`, `--set`, `--json`, `--no-color`, `execve` child injection).               |
| `dot/cmd/dot-tasks/`   | Repository tasks (`completions`, `mise-refresh`, `repo-checks`, `skill-contracts`, `source-digest`, `theme-pin`).              |
| `dot/internal/<pkg>/`  | Core and domain packages (`config`, `configcmd`, `auth`, `contextbudget`, `doctor`, `privacy`, `repo`, `secret`, `sync`, ...). |
| `tests/`               | Chezmoi, Fish, starter, and skill contract tests (`tests/pyproject.toml`).                                                     |

## Gotchas

- **Output and styling**: Default tables to `internal/report`, keep compact lines for `login` and `trust`, and emit a versioned `schema` for `-j`/`--json`.
- **Color handling**: Emit standard ANSI colors on TTY only, honoring `NO_COLOR`, `FORCE_COLOR`, `CLICOLOR_FORCE`, `TERM=dumb`, and `--no-color`.
- **Fish completions**: `dot completion fish` uses native `urfave/cli/v3` completions (update `dot_config/fish/completions/dot.fish`), and `mise run completions` refreshes external CLI scripts.

## Documentation

- [mise.toml](../../../mise.toml)
- [dot/go.mod](../../../dot/go.mod)
- Companion skills: [dot-cli](../../../skills/dot-cli/SKILL.md), [go](../../../skills/go/SKILL.md), [chezmoi](../chezmoi/SKILL.md), [dot-release](../dot-release/SKILL.md).
