# AGENTS.md

`fmind/dot` manages chezmoi and mise dotfiles for AI-CLI, Python, and Go development on Linux and macOS.

It provides reproducible, user-space developer environments and shared agent workflows from one declarative source tree.

## Principles

### Sources and privacy

- **Edit sources, never `$HOME`**: `chezmoi apply --force` overwrites deployed targets ([chezmoi](.agents/skills/chezmoi/SKILL.md)).
- **Exclude local config**: Keep `~/.config/dot.yaml`, `~/.config/git/config.*`, and private IDs out of this public repo.
- **Zero secrets in Git**: Never commit secrets or `*.age` files, and scope runtime keys via `with-secret`.

### Tools and locks

- **Stay in user space**: Never use `sudo`, and install tools with `mise` instead.
- **Run checks in parallel**: Fan out independent probes with `runner.RunParallel`.
- **Keep global tools minimal**: Put cross-project CLIs, harnesses, and core tools in `dot_config/mise/config.toml` without replacing project pins.
- **Document tool exceptions**: Comment project tools kept global and non-obvious picks.
- **Regenerate locks only**: Never hand-edit or format `mise.lock`, `dot_config/mise/mise.lock`, `dot_config/mise/exact_locks/`, `dot/go.sum`, or `tests/uv.lock` ([mise](skills/mise/SKILL.md)).

### Ownership

- **One owner for docs**: Keep [README.md](README.md) user-facing and procedures in skills ([docs](skills/docs/SKILL.md)).
- **Upstream themes**: [fmind/theme](https://github.com/fmind/theme) owns palettes, themes, and `DESIGN.md` via `.chezmoiexternal.toml.tmpl`.

## Commands

### Iterate and apply

- Run targeted checks before previewing and applying dotfile changes.
- Redeploy the installed `dot` CLI after edits under `dot/`.
- List every available task with `mise tasks`.

```bash
mise run diff
mise run apply
# after edits under dot/:
mise run deploy
# list all tasks:
mise tasks
```

### Docs, skills, and persona

- Run lint, skill contracts, offline link checks, and Vale alongside a source context budget check ([dot-skills](.agents/skills/dot-skills/SKILL.md)).

```bash
mise run check:lint ::: check:skills
dot context --source . --project .
```

### Supagents

- Validate supagent compilation with `check:skills` and run the reviewer subagent suite ([subagent](skills/subagent/SKILL.md)).
- `chezmoi apply` compiles global profiles on apply.

```bash
mise run check:skills
uv run --locked --project tests pytest -c tests/pyproject.toml -q tests/workstation/test_reviewer_subagents.py
```

### Code and templates

- Run targeted Go tests (`gotestsum`) or Python tests (`pytest`) and the affected `check:*` tasks ([dot-development](.agents/skills/dot-development/SKILL.md)).

```bash
cd dot && gotestsum --format pkgname -- -race -count=1 -shuffle=on ./...
uv run --locked --project tests pytest -c tests/pyproject.toml -q <test_file>.py
mise run check:go ::: check:python ::: check:chezmoi
```

### Tools and releases

- Alphabetize `[tools]` in `dot_config/mise/config.toml` before regenerating lockfiles and syncing the workstation.
- Follow [dot-release](.agents/skills/dot-release/SKILL.md) for qualification and releases.

```bash
mise run lock
mise run full
```

## Layout

### Runtime and configs

- **`configs/`**: Declarative JSON/JSONC specs and `shell.yaml` blocks synced into host-shared files by `dot sync`, which also manages `~/.agents/skills/` links.
- **`dot/` & `tests/`**: Go 1.27 `dot` CLI, `with-secret`, and `dot-tasks` (`dot/cmd/`, `dot/internal/`), plus Python repository, Fish, starter, and skill contract tests (`tests/`).
- **`dot_config/`**: Tool configs and `vale` prose rules.

### Agent layer

- **`dot_agents/`**: Global `AGENTS.md`, `supagents/` (compiled on apply), and `typst/` (`@local/fmind:0.1.0`, with `fmind.typ` upstream-pinned).
- **`skills/` & `.agents/skills/`**: Global reusable skills and repo-local workflow skills (`chezmoi`, `dot-development`, `dot-skills`, `dot-release`).
