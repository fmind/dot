# Claims Context

Hand-written background context for the `fmind-dot` CLI package (`dot/`). This file is untouched by `mise run claims` pruning. Per-claim living specifications live in [README.md](README.md) and each generated module report.

## Boundaries & Data Flow

1. **Public entry points (`dot`, `with-secret`)**: Acceptance specs under `dot/tests/claims/` invoke the installed `dot` and `with-secret` console scripts as subprocesses against isolated temporary `$HOME` directories and real local Git repositories.
2. **Black-box discipline**: `[tool.pytest] claims_forbid_fixtures = ["monkeypatch"]` blocks in-process patching inside `dot/tests/claims/`. Fast unit, option-matrix, and property tests remain in `dot/tests/test_*.py`.
3. **Living specifications (`dot/claims/`)**: `mise run claims` regenerates deterministic Markdown and JSON reports under `dot/claims/`, and `mise run test` verifies zero drift via `--claims-check`.

## Agreed Assumptions & Non-Goals

- **Offline and hermetic**: Claim specs run without network access and never touch the caller's real `$HOME`, `~/.config/dot.yaml`, or live provider credentials (`gh`, `gcloud`, `gws`).
- **Minimal runtime surface**: `fmind-dot` depends only on PyYAML and the Python standard library; `pytest-claims` stays strictly in `[dependency-groups].dev`.
- **Non-goals**: Live interactive OAuth logins (`dot login`), live workstation host probes (`dot doctor --deep`), and `agent-chrome` (covered by `tests/workstation/test_agent_chrome.py`) are verified by unit/mocked suites rather than black-box claims.

## Durable Cross-Claim Decisions

- **Fail closed by default**: Invalid `dot.yaml` schemas, symlinked secret or config targets, loose secret permissions, path-escaping sync specs, and conflicting CLI flags fail with deterministic non-zero exit codes (`1` operational failure, `2` usage error).
- **Config-free recovery**: `--help`, `--version`, `context`, `doctor --headroom`, `sync`, and `privacy` stay operational even when `~/.config/dot.yaml` fails strict schema validation.
- **Zero secret leakage**: `with-secret` injects validated secrets only into child process environments (never `argv`), refuses empty-env fallback to personal files, and claim records mask all synthetic secret values.
