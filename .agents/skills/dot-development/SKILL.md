---
name: dot-development
description: "Develop Go dot CLI, internal packages, and contract tests."
---

# Develop Dot

Modify Go `dot` and repo contract tests while preserving [CLI contracts](../../../skills/dot-cli/references/daily-workflows.md) and install behavior.

## Workflow

### 1. Respect layout and package boundaries

- Locate the owning binary or package in [Layout and seams](#layout-and-seams) and inspect its Go tests before editing.
- Route config, streams, subprocesses, and fan-out through `app.State`, `runctx.State`, `runner.Runner`, and `runner.RunParallel`.
- Keep `dot/go.mod` lean, `CGO_ENABLED=0`, and [CLI contracts](../../../skills/engineering/references/cli-contracts.md) intact.
- Prefer typed structs (`jsontext.Value`, `yaml.Node`) over `map[K]any`, `[]any`, `any`, and `reflect` on known schemas.
- Keep `dot` subcommands focused on deterministic cross-project or workstation helpers, leaving heavy or client-specific tools standalone.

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

| Path or seam          | Owns                                                                                               |
| --------------------- | -------------------------------------------------------------------------------------------------- |
| `dot/cmd/dot/`        | Runtime `dot` CLI (`dot --help` owns commands, flags, and exit codes).                             |
| `dot/cmd/dot-ops/`    | Repo-only maintenance mutators (`sync-guides`, `sync-pins`, `sync-global-lock`, `sync-theme-pin`). |
| `dot/internal/<pkg>/` | Core runtime and domain packages (shared seams in `app`, `runctx`, `runner`, and `report`).        |
| `dot/internal/gws/`   | Standalone `dot.yaml`-free Google Workspace helpers behind `dot gws`.                              |
| `dot/tests/`          | Read-only chezmoi, Fish, starter, pin, and skill contract tests (`workstation/`, `skills/`).       |

## Gotchas

- **Output and JSON contracts**: Follow [dot CLI contracts](../../../skills/dot-cli/references/daily-workflows.md) for streams, exit codes, and JSON error envelopes.
- **Color handling**: Follow [engineering CLI contracts](../../../skills/engineering/references/cli-contracts.md) for TTY detection and color flags/env vars.
- **Shell completions**: `carapace` serves live Fish completions (with `dot_config/carapace/specs/` bridging first-party `urfave/cli` CLIs), while `dot completion` keeps standard `urfave/cli` output.

## Documentation

- [mise.toml](../../../mise.toml)
- [dot/go.mod](../../../dot/go.mod)
- [dot-cli](../../../skills/dot-cli/SKILL.md)
- [go](../../../skills/go/SKILL.md)
- [chezmoi](../chezmoi/SKILL.md)
- [dot-release](../dot-release/SKILL.md)
