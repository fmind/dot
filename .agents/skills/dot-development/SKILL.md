---
name: dot-development
description: "Develop Go dot CLI, internal packages, mise file tasks, and contract tests."
---

# Develop Dot

Modify Go `dot` and repo contract tests while preserving [CLI contracts](../../../skills/dot-cli/references/daily-workflows.md), Fish completions, and install behavior.

## Workflow

### 1. Respect layout and package boundaries

- Locate the owning binary or package in [Layout and seams](#layout-and-seams) and inspect its Go tests before editing.
- Route config, streams, subprocesses, and fan-out through `app.State`, `runner.Runner`, and `runner.RunParallel`.
- Keep `dot/go.mod` lean, `CGO_ENABLED=0`, [CLI contracts](../../../skills/engineering/references/cli-contracts.md), and native Fish completions intact.
- Avoid `map[K]any`, `map[K]interface{}`, and aliases. Mark schema-less maps `//allow:dynamic-map <reason>` (`mise run test`).
- Prefer typed structs (`jsontext.Value`, `yaml.Node`) over `[]any`, `any`, and `reflect` on known schemas.
- Admit a new `dot tool` subcommand only for deterministic cross-project helpers using stdlib or lean pure-Go deps. Keep heavy or client-specific tools standalone.

### 2. Test with isolated state

- Isolate tests with `t.TempDir()` and fake runners so suites never touch live auth or host state.
- Compare structs, slices, and maps with `github.com/google/go-cmp/cmp` (`cmp.Diff(want, got)`) in new or touched tests, leaving simple scalars on stdlib.
- Test provider auth with synthetic probes only, never live login.
- Run targeted package tests and `mise run check:go`.

```bash
go -C dot test ./internal/<pkg>
mise run check:go
```

### 3. Verify checkout vs installed binary

- Test uncommitted code via `go -C dot run ./cmd/dot` (pass `..` for repo root since `-C dot` changes cwd) or `./dot/dist/dot` before deploying.
- Run `mise run deploy` only when installation is in scope, since `mise run doctor` checks `~/.local/bin/dot` rather than the checkout.

```bash
go -C dot run ./cmd/dot <command>
# when installation is in scope:
mise run deploy
dot --version
```

## Layout and seams

| Path or seam           | Owns                                                                                                                           |
| ---------------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| `dot/cmd/dot/`         | Runtime `dot` CLI (`dot --help` owns commands, flags, and exit codes).                                                         |
| `dot/internal/secret/` | Secret `exec`, `check`, `delete`, `list`, and `set` behind `dot secret` (`dot secret --help` owns subcommands and exit codes). |
| `dot/internal/<pkg>/`  | Core runtime and domain packages (shared seams in `app`, `runner`, and `report`).                                              |
| `dot/internal/tool/`   | Standalone `dot.yaml`-free helper packages behind `dot tool <domain>`.                                                         |
| `dot/tests/`           | Chezmoi, Fish, starter, pin, and skill contract tests (`workstation/`, `skills/`).                                             |
| `.mise/tasks/`         | Native mise file tasks (`.sh` and `.py`) for build, deploy, lock, upgrade, and online audits.                                  |

## Gotchas

- **Output and JSON contracts**: Follow [dot CLI contracts](../../../skills/dot-cli/references/daily-workflows.md) for streams, exit codes, and JSON error envelopes.
- **Color handling**: Follow [engineering CLI contracts](../../../skills/engineering/references/cli-contracts.md) for TTY detection and color flags/env vars.
- **Fish completions**: `dot completion fish` emits declarative `complete -c dot` rules from the Go command tree (`dot/cmd/dot/completion_fish.go`).
- **Install completions**: `dot sync completions` (via `mise run completions`) installs both `dot.fish` and external CLI completions.

## Documentation

- [mise.toml](../../../mise.toml)
- [dot/go.mod](../../../dot/go.mod)
- [dot-cli](../../../skills/dot-cli/SKILL.md)
- [go](../../../skills/go/SKILL.md)
- [chezmoi](../chezmoi/SKILL.md)
- [dot-release](../dot-release/SKILL.md)
