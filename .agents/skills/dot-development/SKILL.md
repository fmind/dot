---
name: dot-development
description: "Develop fmind_dot CLI, with-secret, dot_tasks, and contract tests."
---

# Develop Dot

Modify `fmind_dot`, `with-secret`, and `dot_tasks` while preserving [CLI contracts](../../../skills/dot-cli/references/contracts.md), Fish completions, and install behavior.

## Workflow

### 1. Locate the owner

- Check the layout table below and search existing tests before editing.

```bash
rg -l <symbol> dot/tests tests
```

### 2. Respect package boundaries

- Route config, streams, subprocesses, and fan-out through `State`, `Runner`, and `run_parallel`.
- Keep runtime dependencies strictly to PyYAML alongside `@dataclass`, strict validators, and the Python stdlib.
- Keep [argparse defaults](../../../skills/python/references/argparse/GUIDE.md#defaults-for-new-clis) and Fish completions intact unless changing them intentionally.

### 3. Test with isolated state

- Isolate tests with temp homes and fake runners so suites never touch live auth or host state.
- Test provider auth with synthetic probes only, never live login.
- Run targeted tests, regenerate `dot/claims/` after public CLI boundary changes (`mise run claims`), and run affected checks from [AGENTS.md](../../../AGENTS.md).

```bash
uv run --locked --project dot pytest -c dot/pyproject.toml -q dot/tests/<test_file>.py
mise run claims
```

### 4. Verify checkout vs installed binary

- Test checkout code directly via `uv run` before deploying.
- Run `mise run deploy` only when installation is in scope, since `mise run doctor` checks the installed binary rather than the checkout.

```bash
uv run --locked --project dot dot <command>
# when installation is in scope:
mise run deploy
dot --version
```

## Layout and seams

| Path or seam                        | Owns                                                                                                                                                                       |
| ----------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `dot/src/fmind_dot/`                | Runtime CLI (`dot`, `with-secret`, `agent-chrome`); `cli.build_parser()` registers subcommands alphabetically with `handler(state, args)` raising `UsageError` (exit `2`). |
| `dot/dot_tasks/`                    | Repository tasks (`release`, `completions`, `skill_contracts`, `skill_resources`, `mise_locks`, `mise_refresh`, `repo_checks`, `theme_pin`).                               |
| `dot/tests/`                        | CLI and task unit tests (`test_<module>.py` when 1:1).                                                                                                                     |
| `dot/tests/claims/` & `dot/claims/` | Black-box `pytest-claims` CLI specs (`monkeypatch` forbidden) and generated Markdown/JSON reports (`mise run claims`).                                                     |
| `tests/`                            | Chezmoi, Fish, starter, and skill contract tests.                                                                                                                          |
| `dot/src/fmind_dot/agent_chrome.py` | Fail-closed headless Chrome DevTools CLI wrapper (`agent-chrome`).                                                                                                         |
| `dot/src/fmind_dot/with_secret.py`  | `--check`, `--set`, and child-env injection (rejects `UV_PUBLISH_TOKEN` because PyPI uses Trusted Publishing).                                                             |

## Gotchas

- **Output and styling**: Default tables to `reporting.write_table`, keep compact lines for `login` and `trust`, and emit a versioned `schema` for `--json`.
- **Color handling**: Emit standard ANSI colors on TTY only, honoring `NO_COLOR`, `TERM=dumb`, and `--no-color`.
- **Fish completions**: `command.FISH_COMPLETION` calls `dot` with `_DOT_COMPLETE`, and `mise run completions` refreshes generated scripts.

## Documentation

- [mise.toml](../../../mise.toml)
- [dot/pyproject.toml](../../../dot/pyproject.toml)
- Companion skills: [dot-cli](../../../skills/dot-cli/SKILL.md), [python](../../../skills/python/references/foundation/GUIDE.md), [chezmoi](../chezmoi/SKILL.md), [dot-release](../dot-release/SKILL.md).
