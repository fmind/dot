---
name: dot-release
description: "Qualify, publish, verify, and recover fmind/dot releases."
---

# Dot Release

Qualify `fmind/dot` and ship releases using the two-phase workflow (push `main`, wait for CI green, then push a signed annotated tag so CD publishes).

Run **Qualification** standalone without committing, and run [publish](references/publish.md) only on `/dot-release` or an explicit release request.

## Qualification

### 1. Capture baseline

- Record working tree state and `origin/main` divergence, covering all commits since the last release tag while preserving unrelated work.

```bash
git status --short
git fetch origin
```

### 2. Review changes

- Inspect `git diff <tag>` plus uncommitted work, skipping generated lockfiles.
- Fan out read-only subreviews by area on large diffs, verify findings against live code, and add regression tests for behavior fixes.

### 3. Sync docs and indexes

- Align `README.md`, `AGENTS.md`, `dot_agents/AGENTS.md`, and skills with live `--help`, `mise tasks`, and JSON schemas.
- Refresh generated guide indexes.

```bash
mise run format:skills
```

### 4. Run quality gates

- Run formatting, the full check and test suite, completion checks, and starter tests, rerunning any gate invalidated by later fixes.

```bash
mise run format
mise run all
mise run check:completions
mise run test:starters
```

### 5. Smoke-test checkout `dot` from repo root

- Invoke checkout `dot` via `go -C dot run ./cmd/dot` (pass `..` for repo root since `-C dot` changes cwd to `dot/`) or run `./dot/dist/dot` directly.
- Verify `--help` on every top-level command, then run read-only smoke commands.

```bash
go -C dot run ./cmd/dot config --json
go -C dot run ./cmd/dot doctor
go -C dot run ./cmd/dot doctor --headroom
go -C dot run ./cmd/dot context --project .. --check
go -C dot run ./cmd/dot privacy ..
go -C dot run ./cmd/dot status
go -C dot run ./cmd/dot sync --source .. --check
```

### 6. Check workstation state

- Run diff and doctor when dotfiles or tools changed (`STALE` on installed `dot` is expected before deploy or release).
- Stop here on qualification-only runs and report fixed items, deferred items, and gate results.

```bash
mise run diff
mise run doctor
```

## Gotchas

- **Scope Trivy suppressions narrowly**: Confirm resolved versions first, then record false positives in a path-scoped `.trivyignore.yaml` with `statement` and `expired_at` via `--ignorefile .trivyignore.yaml` in `check:network`.
- **Single Trivy config source**: `check:network` reads `skills/code-security/references/trivy/templates/trivy.yaml` directly; do not add a duplicate copy under `dot_config/`.
- **Fix upstream tool breaks at source**: Update repo configs and skills rather than deployed copies when an upgraded CLI changes flags or completions.

## Task guides

<!-- guides:start -->

- [publish](references/publish.md): Bump version, push main, wait for CI, push signed tag, verify CD release, and recover failures.

<!-- guides:end -->

## Documentation

- [fmind/dot releases](https://github.com/fmind/dot/releases)
- Companion skills: [release guide](../../../skills/git-delivery/references/release/GUIDE.md), [full-review](../../../skills/full-review/SKILL.md), [dot-development](../dot-development/SKILL.md), [dot-skills](../dot-skills/SKILL.md).
