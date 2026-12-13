---
name: dot-skills
description: "Maintain fmind/dot skills, context budgets, contracts, installed links."
---

# Maintain Dot Skills

Maintain first-party skills and chezmoi install links in `fmind/dot`. [skillify](../../../skills/skillify/SKILL.md) and its [package rules](../../../skills/skillify/references/package-rules.md) own authoring, package shape, and portability.

## Workflow

### 1. Choose the owner

- Inspect `git diff` and `git diff --cached`, and review neighboring descriptions before adding a skill.
- Apply the [admission rule](../../../skills/skillify/references/package-rules.md#categories-and-scope) (`skills/` for reusable skills, `.agents/skills/` for repo-only procedures).

### 2. Register within budget

- Keep `AGENTS.md` plus skill discovery below 5,000 tokens per scope and `supagents` below 2,000 ([context budgets](../../../skills/dot-cli/references/context.md)).
- Check current headroom first, and merge or retire an entry in the same change if global headroom is under about 60 tokens.
- Register every global skill at `dot_agents/skills/symlink_<name>.tmpl` containing `{{ .chezmoi.sourceDir }}/skills/<name>`.

```bash
dot context --source . --project .
```

### 3. Wire resources and sync indexes

- Keep frontmatter to `name` and `description` (plus optional `compatibility`), keep one procedure in `SKILL.md` with optional modes at `references/<name>.md` or `references/<name>/GUIDE.md`, and never nest `SKILL.md`.
- Refresh generated guide indexes and shared `repo-core` starter blocks, and update `AGENTS.md` when ownership shifts while keeping `README.md` user-facing.

```bash
mise run format:skills
```

### 4. Validate locally

- Run skill contract, supagent reference, bytecode hygiene, reference frontmatter, and offline link checks plus edited-file formatters.
- Isolate via [git-worktree](../../../skills/git-delivery/references/git-worktree/GUIDE.md) when unrelated edits exist, and run install-link tests for symlink changes.

```bash
mise run check:skills
# when changing dot_agents/skills/ symlinks:
uv run --locked --project dot pytest -c dot/pyproject.toml -q tests/workstation/test_skill_install_links.py
```

### 5. Check live links and installed context

- Check live external links whenever adding or changing `https://` URLs.
- Run installed context checks without `--source` to verify third-party installs, adding `--details` or `--json` for scope totals.

```bash
# when adding or changing external https:// URLs:
lychee --no-progress --include-fragments=full <edited-files>
# verify installed third-party skills and scope totals:
dot context --check --details
```

### 6. Exercise behavior

- Verify changed guidance per [evaluation](../../../skills/skillify/references/evaluation.md).
- Test host discovery separately whenever host integration changes.

## Rename or remove

### 1. Update atomically

- Search for the old name and path across `skills/`, `.agents/skills/`, docs, host configs, `dot/`, and `tests/`.
- Update the directory, frontmatter `name`, inbound links, and `dot_agents/skills/symlink_*.tmpl` together while keeping historical logs intact.

```bash
rg <old-name> skills .agents/skills dot tests
```

### 2. Retire deployed links

- Add retired `.agents/skills/<name>` entries to `.chezmoiremove` guarded with `lstat` and `readlink` checks pointing to this checkout so third-party packages survive ([chezmoi](../chezmoi/SKILL.md)).
- Use [installed-link recovery](references/installed-links.md) for manual cleanup or checkout relocation.

## Boundaries

- **Keep `~/.agents/skills/` a real shared directory**: Never use `exact_` or a whole-catalog symlink, since third-party packages coexist there and apply refuses collisions instead of overwriting.
- **Know check scope**: `mise run check:skills` validates both catalogs offline via `skill_contracts` and lychee. Run `gh skill publish --dry-run <path>` when exporting a standalone skill outside this repo.

## Documentation

- [Agent Skills specification](https://agentskills.io/specification)
- [gh skill](https://cli.github.com/manual/gh_skill)
- [skill_contracts.py](../../../dot/dot_tasks/skill_contracts.py)
- [test_contracts.py](../../../dot/tests/test_contracts.py)
- Companion skills: [project-setup](../../../skills/agent-harnesses/references/project-setup.md), [docs/repository](../../../skills/docs/references/repository/GUIDE.md).
