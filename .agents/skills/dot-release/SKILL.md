---
name: dot-release
description: "Qualify, publish, verify, recover fmind/dot releases via mise run release."
license: MIT
metadata:
  kind: task
  author: Médéric HURIER (Fmind)
  source: github.com/fmind/dot/tree/main/.agents/skills/dot-release
  created: "2026-07-08"
  updated: "2026-12-06"
---

# Dot Release

Qualify `fmind/dot` and ship releases through `mise run release`. Run **Qualification** standalone when asked to verify the tree without committing or releasing, and run [publish](references/publish.md) only on `/dot-release` or an explicit release request. The global [release guide](../../../skills/git-delivery/references/release/GUIDE.md) owns generic versioning, while [full-review](../../../skills/full-review/SKILL.md), [docs/repository](../../../skills/docs/references/repository/GUIDE.md), [dot-development](../dot-development/SKILL.md), and [dot-skills](../dot-skills/SKILL.md) own domain checks.

## Qualification

1. **Capture baseline**: record `git status --short`, staged/unstaged diffs, untracked files, and `git fetch` vs `origin/main`. Include commits since the last tag and preserve unrelated work.
1. **Review changes**: inspect `git diff <tag>` plus uncommitted work (excluding generated locks), fanning out read-only subreviews by area (`dot/`, chezmoi/harnesses, docs/skills) on large sets. Verify findings against code or live data and add regression tests for behavior fixes.
1. **Sync docs & metadata**: align `README.md`, `AGENTS.md`, `dot_agents/AGENTS.md`, `SECURITY.md`, `.agents/skills/`, and `skills/` with live `--help`, `mise tasks`, and JSON schemas. Bump `updated:` on edited skills and run `mise run format:skills`.
1. **Run gates**: run `mise run format` (isolated if unrelated edits exist), `mise run all`, `mise run check:completions`, and `mise run test:starters`. Rerun anything invalidated by later fixes.
1. **Smoke-test `dot`** from repo root via `uv run --locked --project dot dot` (`--directory dot` resolves `.` to `dot/`): `--help` on every top-level command, then `audit .`, `doctor`, `doctor --headroom`, `context --check`, `privacy .`, `status`, and `sync --check` (all exit 0 or explained).
1. **Check workstation** when dotfiles or tools changed: `mise run diff` and `mise run doctor` (installed `dot` showing `STALE` is expected before `deploy`/release). Stop here on qualification-only runs and report fixed/deferred items and gate results.

## Gotchas

- **Scope scanner suppressions narrowly**: confirm resolved versions first. Record confirmed false positives in a path-scoped `.trivyignore.yaml` (`statement` + `expired_at`, wired via `ignorefile:` in `dot_config/trivy/trivy.yaml`), never by lowering severity.
- **Fix upstream tool breaks at source**: update repo configs and skills rather than deployed copies when an upgraded CLI changes flags or completions.

## Task guides

<!-- guides:start -->

- [publish](references/publish.md): Commit, push atomic tags, publish via mise run release, and verify CI/CD.
- [recovery](references/recovery.md): Recover failed fmind/dot release preflights, mid-bump gate failures, tags, or pushes.

<!-- guides:end -->

## Documentation

- [git-cliff](https://git-cliff.org/docs/) · [GitHub Releases](https://docs.github.com/en/repositories/releasing-projects-on-github/about-releases) · [fmind/dot releases](https://github.com/fmind/dot/releases) · [changelog](https://github.com/fmind/dot/blob/main/CHANGELOG.md)
- Companions: [dot-development](../dot-development/SKILL.md), [commit messages](../../../skills/git-delivery/SKILL.md#commit-messages).
