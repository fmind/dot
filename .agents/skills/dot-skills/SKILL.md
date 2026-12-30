---
name: dot-skills
description: "Maintain fmind/dot skills, context budgets, contracts, installed links."
---

# Maintain Dot Skills

Maintain first-party skills and install links in `fmind/dot`.

Authoring and package shape live in [skillify](../../../skills/skillify/SKILL.md) and [package rules](../../../skills/skillify/references/package-rules.md).

## Workflow

### 1. Check scope and headroom

- Inspect `git diff` and neighboring skills before adding one (`skills/` for reusable, `.agents/skills/` for repo-only).
- Check [context budgets](../../../skills/dot-cli/references/context.md) first, and merge or retire an entry in the same change if global headroom is under ~60 tokens.
- `run_onchange_after_skill-links.sh.tmpl` links every `skills/<name>/SKILL.md` into `~/.agents/skills/<name>` on apply.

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
go -C dot test ./tests/workstation -run TestRepositorySkillsSyncViaOnchangeHook
```

### 3. Check live links, installed state, and behavior

- Check live URLs when adding or editing `https://` links.
- Run `dot context --check --details` without `--source` to verify installed third-party packages.
- Exercise changed behavior per [evaluation and probes](../../../skills/skillify/references/package-rules.md#evaluation-and-probes), and test host discovery when host integration changes.

```bash
# when adding or changing external https:// URLs:
lychee --no-progress --include-fragments=full <edited-files>
dot context --check --details
```

### 4. Rename or remove atomically

- Search all references first, then update the directory, frontmatter `name`, and links together while keeping historical logs intact.
- `run_onchange_after_skill-links.sh.tmpl` prunes broken `~/.agents/skills/<name>` symlinks pointing into this checkout while preserving foreign links and directories.

```bash
rg <old-name> skills .agents/skills dot
```

## Gotchas

- **Keep `~/.agents/skills/` a real directory**: Never use `exact_` or a catalog symlink, since third-party packages coexist there and apply refuses collisions.
- **Dangling foreign links**: `run_onchange_after_skill-links.sh.tmpl` prunes only broken checkout links, while `dot context` fails closed on foreign dangling links.
- **Fix links after checkout relocation**: After moving this repo, verify stale targets with `readlink`, `unlink` only old-checkout links, and re-run `mise run apply`.
- **Standalone export**: Run `gh skill publish --dry-run <path>` when exporting a standalone skill outside this repo.

## Documentation

- [skill_contracts_test.go](../../../dot/tests/skills/skill_contracts_test.go)
- [skillify](../../../skills/skillify/SKILL.md)
- [chezmoi](../chezmoi/SKILL.md)
- [project-setup](../../../skills/agent-harnesses/references/project-setup.md)
- [docs/repository](../../../skills/docs/references/repository/GUIDE.md)
