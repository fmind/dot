---
name: vendor-skills
description: "Search, pin, vet, and install third-party skill bundles without global installs."
---

# Vendor Skill Packages

Shared review-first policy for third-party skill bundles using `gh skill` first with zero Node runtime ([preview](https://cli.github.com/manual/gh_skill_preview), [install](https://cli.github.com/manual/gh_skill_install)).

Tool guides name only the upstream repo and selection.

## Workflow (`gh skill` Default)

### 1. Pin and preview

- Resolve an immutable release tag or commit SHA on GitHub, then preview the skill before writing anything to disk.

```bash
gh skill preview <owner/repo> <name>@<tag-or-sha>
```

### 2. Vet before installing

- Inspect `SKILL.md` and the pinned commit tree directly for `scripts/`, hooks, MCP configs, symlinks, and linked files per [skill-security-review](../../code-security/references/skill-security-review.md).

### 3. Install project-scoped

- Check [name collisions](#name-collisions) first, then install project-scoped with an immutable pin (never global).

```bash
gh skill install <owner/repo> <name> --pin <tag-or-sha>
```

### 4. Validate and update deliberately

- Confirm installed bytes match the reviewed commit, run `dot context --check`, and run the repo gate.
- Advance pins only on a clean tree after re-vetting the target commit.

## Fallback (Non-GitHub or Lockfile)

- Use `DISABLE_TELEMETRY=1 npx --yes skills@<version>` ephemerally for non-GitHub hosts or `skills-lock.json` ([CLI](https://www.skills.sh/docs/cli)), never exporting it globally.
- Install project-scoped (never `-g` or `--global`), restore CI with `--frozen-lockfile`, and never mix managers on one skill.

```bash
DISABLE_TELEMETRY=1 npx --yes skills@<version> add <snapshot> -s <name> -y
DISABLE_TELEMETRY=1 npx --yes skills@<version> install --frozen-lockfile
```

## Name collisions

- **Check collisions first**: Compare frontmatter `name` against `~/.agents/skills` and `.agents/skills` per [same-name resolution](host-discovery.md#same-name-resolution).
- **Avoid duplicates**: Never install a duplicate where `~/.agents/skills` loads, and preview via `gh skill preview` or `skills use` instead.
- **Isolated workers only**: Install a duplicate only in isolated workers or CI lacking the global catalog, stating the trade-off.
- **Known skipped bundles**: Skip `cli/cli` `gh` (covered by [github](../../github/SKILL.md)), leaving `gh-skill` and `github/awesome-copilot` `github-issues` opt-in.
- **Browser bundles**: Preview `ChromeDevTools/chrome-devtools-mcp` (`chrome-devtools-cli`, `a11y-debugging`, `memory-leak-debugging` only, skipping `chrome-devtools`).
- Preview `microsoft/playwright-cli` (`playwright-cli` only, skipping `openai/skills` `playwright` and auditing `allowed-tools` on `npx`/`npm`).
- Track `GoogleChrome/modern-web-guidance` project-scoped only.
- **Workspace bundle**: Audit [googleworkspace/cli skills](https://github.com/googleworkspace/cli/tree/main/skills) individually before installing alongside [gws](../../gws/SKILL.md).
