---
name: vendor-skills
description: "Search, pin, vet, and install third-party skill bundles without global installs."
---

# Vendor Skill Packages

Shared review-first policy for third-party skill bundles using `gh skill` with zero Node runtime ([preview](https://cli.github.com/manual/gh_skill_preview), [install](https://cli.github.com/manual/gh_skill_install)).

Tool guides name only the upstream repo and selection.

## Workflow

### 1. Pin and preview

- Resolve an immutable release tag or commit SHA on GitHub, then preview the skill before writing anything to disk.

```bash
gh skill preview <owner/repo> <name>@<tag-or-sha>
```

### 2. Vet before installing

- Inspect `SKILL.md` and the pinned commit tree directly for `scripts/`, hooks, MCP configs, symlinks, and linked files per [skill-security-review](../../code-security/references/skill-security-review.md).

### 3. Install project-scoped

- Check [name collisions](#name-collisions) first, then install project-scoped with an immutable pin (never `--scope user`), using `--from-local` for reviewed non-GitHub snapshots.

```bash
gh skill install <owner/repo> <name> --pin <tag-or-sha>
gh skill install <local-dir> <name> --from-local
```

### 4. Validate and update deliberately

- Confirm installed bytes match the reviewed commit, run `dot context --check`, and run the repo gate.
- Advance pins only on a clean tree after re-vetting the target commit.

## Vetted upstream catalogs

Pin project-scoped skills from official or audited repositories only when a project needs depth beyond the global catalog, still vetting every commit per steps 1 to 3.

- **First-party product skills**: Keep `fmind/dot`'s `skills/` focused on cross-cutting workflows. Ship `fmind/theme`'s `skills/theme/SKILL.md` through its pinned chezmoi tarball, and install other first-party product skills (`fmind/go-claims`, `fmind/pytest-claims`, `fmind/supagents`, `fmind/brain-framework`, `fmind/cli`) on demand via `gh skill install` instead of copying them into `fmind/dot`.

- **`google/skills`** ([github.com/google/skills](https://github.com/google/skills), Apache-2.0): Product-specific GCP, BigQuery, Cloud Armor, SecOps, Gemini, and ADK recipes beyond global [gcloud](../../gcloud/SKILL.md) and [agent-frameworks](../../agent-frameworks/SKILL.md).
- **`cloudflare/security-audit-skill`** ([github.com/cloudflare/security-audit-skill](https://github.com/cloudflare/security-audit-skill), MIT): Multi-agent codebase audit harness (`advise.cjs`, coverage ledgers, finding validators) for full security engagements beyond lightweight [deep-audit](../../code-security/references/deep-audit.md).
- **`anthropics/skills`** ([github.com/anthropics/skills](https://github.com/anthropics/skills), Apache-2.0): Local binary document skills (`pdf`, `docx`, `pptx`, `xlsx`) only on repos needing offline Office or PDF editing outside [gws](../../gws/SKILL.md) and [write](../../write/SKILL.md).
- **Public directories and leaderboards**: Treat raw install counts and trending rankings on public registries (`skills.sh`, crawlers) as untrusted signals. Always inspect the pinned GitHub commit tree (`SKILL.md`, `scripts/`, hooks, and license) before installing.

## Name collisions

- **Check collisions first**: Compare frontmatter `name` against `~/.agents/skills` and `.agents/skills` per [same-name resolution](project-setup.md#same-name-resolution).
- **Avoid duplicates**: Never install a duplicate where `~/.agents/skills` loads, and preview via `gh skill preview` instead.
- **Isolated workers only**: Install a duplicate only in isolated workers or CI lacking the global catalog, stating the trade-off.
- **Known repo overlaps**: Preview rather than duplicate overlapping skills from `cli/cli` ([github](../../github/SKILL.md)) or [googleworkspace/cli skills](https://github.com/googleworkspace/cli/tree/main/skills) ([gws](../../gws/SKILL.md)).
- **Browser bundle overlaps**: Preview overlapping browser bundles (`ChromeDevTools/chrome-devtools-mcp`, `microsoft/playwright-cli`, `openai/skills`) and audit `allowed-tools` on `npx`/`npm`.
- **Project-only web bundle**: Keep `GoogleChrome/modern-web-guidance` project-scoped only.
