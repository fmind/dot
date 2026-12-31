---
name: dot-skills
description: "Maintain fmind/dot skills, context budgets, contracts, installed links."
---

# Maintain Dot Skills

Maintain first-party skills and install links in `fmind/dot`.

Portable skill authoring lives in [skillify](../../../skills/skillify/SKILL.md).

`TestSkillContracts` enforces frontmatter keys (`name` matching folder, `description` 1-180 chars), synced `guides:start`/`guides:end` indexes, valid `fmind-review-*` refs, safe UTF-8, standard resource dirs without symlinks or bytecode, portable `skills/*/scripts/` and `skills/*/templates/` free of workstation-only `dot` CLI deps, and context budgets.

Repo conventions: keep capability-phrased descriptions without volatile versions, keep every reference guide flat at `references/<name>.md` with frontmatter, order tails `## Gotchas` -> `## Task guides` -> `## Documentation` (on `SKILL.md` routers only, using `<skill>/<guide>` labels), use sentence case for H2/H3 and `1.` lists, and keep templates structure-only (`latest` selectors, major action tags, empty plugin lists).

## Workflow

### 1. Check scope and headroom

- Inspect `git diff` and neighboring skills before adding one (`skills/` for reusable, `.agents/skills/` for repo-only).
- Check [context budgets](../../../skills/workstation/references/daily-workflows.md#context-budgets) first, and merge or retire an entry in the same change if global headroom is under ~60 tokens.
- `run_after_setup.sh` links every `skills/<name>/SKILL.md` into `~/.agents/skills/<name>` on apply.

```bash
dot context --source . --project .
```

### 2. Sync indexes and validate locally

- Refresh generated guide indexes, and update `AGENTS.md` if ownership shifts while keeping `README.md` user-facing.
- `mise run check:agents` runs supagent, offline link, and prose gates, while `TestSkillContracts` validates skill contracts in `mise run test`.
- Run skill contract checks locally, plus install-link tests when skill link syncing changes (and use `dot-release` for releases).

```bash
mise run format
mise run check:agents
go -C dot test ./tests/skills -run TestSkillContracts
# when changing skill link sync behavior:
go -C dot test ./tests/workstation -run TestRepositorySkillsSyncViaHook
```

### 3. Check live links, installed state, and behavior

- Check live URLs when adding or editing `https://` links.
- Run `dot context --check --details` without `--source` to verify installed third-party packages.
- Check neighboring `description:` lines for overlap (`rg -m1 '^description:'`), and run a targeted live trigger spot-check only when fixing a real routing collision or host discovery change.

```bash
# when adding or changing external https:// URLs:
lychee --no-progress --include-fragments=full <edited-files>
dot context --check --details
```

### 4. Rename or remove atomically

- Search all references first, then update the directory, frontmatter `name`, and links together while keeping historical logs intact.
- `run_after_setup.sh` prunes broken `~/.agents/skills/<name>` symlinks pointing into this checkout while preserving foreign links and directories.

```bash
rg <old-name> skills .agents/skills dot
```

## Gotchas

- **Keep `~/.agents/skills/` a real directory**: Never use `exact_` or a catalog symlink, since third-party packages coexist there and apply refuses collisions.
- **Dangling foreign links**: `run_after_setup.sh` prunes only broken checkout links, while `dot context` fails closed on foreign dangling links.
- **Fix links after checkout relocation**: After moving this repo, verify stale targets with `readlink`, `unlink` only old-checkout links, and re-run `mise run apply`.
- **Standalone export**: Run `gh skill publish --dry-run <repo-root>` on a publishable repo root (`skills/*/SKILL.md` or `*/SKILL.md`, not an individual skill dir or `.agents/skills/`).

## Documentation

- [skill_contracts_test.go](../../../dot/tests/skills/skill_contracts_test.go)
- [skillify](../../../skills/skillify/SKILL.md)
- [chezmoi](../chezmoi/SKILL.md)
- [agent-harnesses/project-setup](../../../skills/agent-harnesses/references/project-setup.md)
- [docs/repository](../../../skills/docs/references/repository.md)
