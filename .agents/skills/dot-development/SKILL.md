---
name: dot-development
description: "Develop fmind_dot CLI, with-secret, dot_tasks, and contract tests."
---

# Develop Dot

Modify `fmind_dot` while preserving CLI, completion, and installation contracts. Use [dot-cli](../../../skills/dot-cli/SKILL.md) to operate the CLI, and follow [python](../../../skills/python/references/foundation/GUIDE.md) and [argparse](../../../skills/python/references/argparse/GUIDE.md#defaults-for-new-clis) for Python packaging and CLI design.

## Workflow

### 1. Locate the owner

- Inspect the layout below and read the current implementation before choosing a seam.
- Search tests to find existing owners before editing.

```bash
rg -l <symbol> dot/tests tests
```

### 2. Preserve the CLI surface

- Keep [CLI contracts](../../../skills/python/references/argparse/GUIDE.md#defaults-for-new-clis) and Fish completions intact unless changing them intentionally.
- Test config failures through the public CLI.
- Remember that `--help`, `context`, `doctor --headroom`, and `sync` ignore `dot.yaml`, while `privacy` skips schema validation but reads `dot.yaml` tokens.

### 3. Use existing boundaries

- Route config, streams, subprocesses, and fan-out through `State`, `Runner`, and `run_parallel`.
- Keep the runtime dependency strictly to PyYAML alongside `@dataclass`, strict validators, and the Python stdlib.
- Isolate tests with temp homes and fake runners so suites never touch live auth or host state.

### 4. Test and qualify

- Run targeted tests covering changed paths and failure modes, plus the static checks listed in `AGENTS.md`.
- Isolate formatters to edited files when unrelated edits exist in the working tree.

```bash
uv run --locked --project dot pytest -c dot/pyproject.toml -q dot/tests/<test_file>.py
```

### 5. Verify the right binary

- Test checkout code directly via `uv run` before deploying.
- Run `mise run deploy` when installation is in scope, which installs `dot` via `uv tool install` locked to `dot/uv.lock`.
- Remember that `mise run doctor` checks workstation health rather than checkout code.

```bash
uv run --locked --project dot dot <command>
# when installation is in scope:
mise run deploy
dot --version
```

## Layout and seams

- **Directories**: `dot/src/fmind_dot/` holds the runtime CLI, `dot/dot_tasks/` holds repo maintenance tasks, `dot/tests/` holds CLI and task unit tests (`test_<module>.py` when 1:1), and root `tests/` holds chezmoi, Fish, starter, and skill contract tests.
- **CLI registration**: `cli.build_parser()` registers subcommands alphabetically via `Parser.command()` and `Parser.group()` with `handler(state, args)` raising `UsageError` (exit `2`).
- **Fish completions**: `command.FISH_COMPLETION` invokes `dot` with `_DOT_COMPLETE` for live completion, and `mise run completions` refreshes generated Fish completions.
- **Output and styling**: Default human reports to aligned tables via `reporting.write_table`, keep compact status lines for interactive flows like `login` and `trust`, and expose `--json` with a versioned `schema` for agents.
- **Color handling**: Apply standard ANSI colors on TTY only, and honor `NO_COLOR`, `TERM=dumb`, and `--no-color`.
- **Auth and `with-secret`**: Test provider auth with synthetic probes only and never use live login as a test gate. `~/.local/bin/with-secret` supports `--check`, `--set`, and child-env injection while rejecting `UV_PUBLISH_TOKEN` because PyPI uses Trusted Publishing.

## Documentation

- [Project tasks](../../../mise.toml)
- [Package config](../../../dot/pyproject.toml)
- [Releases](https://github.com/fmind/dot/releases)
- [Changelog](https://github.com/fmind/dot/blob/main/CHANGELOG.md)
- Companion skills: [chezmoi](../chezmoi/SKILL.md), [dot-release](../dot-release/SKILL.md).
