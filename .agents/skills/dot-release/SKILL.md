---
name: dot-release
description: "Qualify, publish, verify, and recover fmind/dot releases."
---

# Dot Release

Qualify `fmind/dot` and ship releases by pushing `main` and a signed annotated tag so CD gates, publishes, and attests the exact tagged commit.

Run **Qualification** standalone without committing, and run [publish](references/publish.md) only on `/dot-release` or an explicit release request.

## Qualification

### 1. Review changes since the last tag

- Check working tree state and `origin/main` divergence while preserving unrelated work.
- Inspect `git diff <tag>` plus uncommitted work, skipping generated lockfiles.
- Fan out read-only subreviews by area on large diffs, verify findings against live code, and add regression tests for behavior fixes.

```bash
git status --short
git fetch --tags origin
```

### 2. Sync docs and run quality gates

- Align `README.md`, `AGENTS.md`, `dot_agents/AGENTS.md`, and skills with live `--help`, `mise tasks`, and JSON schemas.
- Run formatting (which also refreshes guide indexes), the full check and test suite, completion checks, and starter tests, rerunning any gate invalidated by later fixes.
- Run a periodic Python dead-code probe with Vulture and confirm every hit with `rg` before removing anything.

```bash
mise run format
mise run all
mise run check:completions
mise run check:deadcode
mise run test:starters
```

### 3. Smoke-test checkout `dot`

- Verify `--help` on top-level commands, then run read-only smoke commands against `./dot/dist/dot` built by `mise run all` (or `go -C dot run ./cmd/dot` with `..` if skipping `build`).

```bash
./dot/dist/dot config --json
./dot/dist/dot doctor
./dot/dist/dot doctor --headroom
./dot/dist/dot context --project . --check
./dot/dist/dot privacy .
./dot/dist/dot status
./dot/dist/dot sync --source . --check
```

### 4. Check workstation state

- Run diff and doctor when dotfiles or tools changed (`STALE` on installed `dot` is expected before deploy or release).
- Stop here on qualification-only runs and report fixed items, deferred items, and gate results.

```bash
mise run diff
mise run doctor
```

## Gotchas

- **Scope Trivy suppressions narrowly**: Confirm resolved versions first, then record false positives in a path-scoped `.trivyignore.yaml` with `statement` and `expired_at` via `--ignorefile .trivyignore.yaml` in `secure`.
- **Single Trivy config source**: `secure` reads `skills/code-security/references/trivy/templates/trivy.yaml` directly, so do not add a duplicate copy under `dot_config/`.
- **Fix upstream tool breaks at source**: Update repo configs and skills rather than deployed copies when an upgraded CLI changes flags or completions.

## Task guides

<!-- guides:start -->

- [publish](references/publish.md): Compute tag, push main and signed tag, verify CD release, and recover failures.

<!-- guides:end -->

## Documentation

- [fmind/dot releases](https://github.com/fmind/dot/releases)
- Companion skills: [release guide](../../../skills/git-delivery/references/release/GUIDE.md), [full-review](../../../skills/full-review/SKILL.md), [dot-development](../dot-development/SKILL.md), [dot-skills](../dot-skills/SKILL.md).
