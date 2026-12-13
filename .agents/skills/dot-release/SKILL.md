---
name: dot-release
description: "Qualify, publish, verify, recover fmind/dot releases via mise run release."
---

# Dot Release

Qualify `fmind/dot` and ship releases via `mise run release`. Run **Qualification** standalone to verify the tree without committing, and run [publish](references/publish.md) only on `/dot-release` or an explicit release request.

Generic versioning lives in [release guide](../../../skills/git-delivery/references/release/GUIDE.md), while domain checks live in [full-review](../../../skills/full-review/SKILL.md), [docs/repository](../../../skills/docs/references/repository/GUIDE.md), [dot-development](../dot-development/SKILL.md), and [dot-skills](../dot-skills/SKILL.md).

## Qualification

### 1. Capture baseline

- Record working tree status, staged and unstaged diffs, untracked files, and `origin/main` divergence.
- Include all commits since the last release tag, and preserve unrelated work.

```bash
git status --short
git fetch origin
```

### 2. Review changes

- Inspect `git diff <tag>` plus uncommitted work, excluding generated lockfiles.
- Fan out read-only subreviews by area (`dot/`, chezmoi and harnesses, docs and skills) on large change sets.
- Verify findings against code or live data, and add regression tests for behavior fixes.

### 3. Sync docs and indexes

- Align `README.md`, `AGENTS.md`, `dot_agents/AGENTS.md`, `SECURITY.md`, `.agents/skills/`, and `skills/` with live `--help`, `mise tasks`, and JSON schemas.
- Refresh generated guide indexes and starter blocks.

```bash
mise run format:skills
```

### 4. Run quality gates

- Run formatting, the full check and test suite, completion checks, and starter tests.
- Isolate formatters to edited files when unrelated edits exist, and rerun any gate invalidated by later fixes.

```bash
mise run format
mise run all
mise run check:completions
mise run test:starters
```

### 5. Smoke-test `dot` from repo root

- Run checkout `dot` via `uv run --locked --project dot dot`, since `--directory dot` resolves `.` to `dot/`.
- Verify `--help` on every top-level command, then run read-only smoke commands.

```bash
uv run --locked --project dot dot doctor
uv run --locked --project dot dot doctor --headroom
uv run --locked --project dot dot context --check
uv run --locked --project dot dot privacy .
uv run --locked --project dot dot status
uv run --locked --project dot dot sync --source . --check
```

### 6. Check workstation state

- Run diff and doctor checks when dotfiles or tools changed, noting that installed `dot` showing `STALE` is expected before `deploy` or release.
- Stop here on qualification-only runs and report fixed items, deferred items, and gate results.

```bash
mise run diff
mise run doctor
```

## Gotchas

- **Scope scanner suppressions narrowly**: Confirm resolved versions first, then record confirmed false positives in a path-scoped `.trivyignore.yaml` with `statement` and `expired_at` passed via `--ignorefile .trivyignore.yaml` in `mise.toml`'s `[tasks."check:network"]`.
- **Keep `dot_config/trivy/trivy.yaml` byte-aligned**: Never edit `dot_config/trivy/trivy.yaml` manually, since it must stay aligned with the Trivy skill template.
- **Fix upstream tool breaks at source**: Update repo configs and skills rather than deployed copies when an upgraded CLI changes flags or completions.

## Task guides

<!-- guides:start -->

- [publish](references/publish.md): Commit, push atomic tags, publish via mise run release, and verify CI/CD.
- [recovery](references/recovery.md): Recover failed fmind/dot release preflights, mid-bump gate failures, tags, or pushes.

<!-- guides:end -->

## Documentation

- [git-cliff](https://git-cliff.org/docs/)
- [GitHub Releases](https://docs.github.com/en/repositories/releasing-projects-on-github/about-releases)
- [fmind/dot releases](https://github.com/fmind/dot/releases)
- [Changelog](https://github.com/fmind/dot/blob/main/CHANGELOG.md)
- Companion skills: [dot-development](../dot-development/SKILL.md), [commit messages](../../../skills/git-delivery/SKILL.md#commit-messages).
