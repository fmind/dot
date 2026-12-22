# Vendor Skill Packages

Shared review-first policy for third-party skill bundles.

Tool guides name only the upstream repo and selection.

Run `skills` ephemerally via `SKILLS="DISABLE_TELEMETRY=1 npx --yes skills@<version>"` (or a project-pinned `mise.toml` entry) rather than installing globally, and never export `DISABLE_TELEMETRY=1` globally.

## Workflow

### 1. Search and pin a snapshot

- Find candidates or list a repo's skills, then resolve the release tag or commit SHA to `https://github.com/<owner>/<repo>/tree/<full-commit>`.

```bash
DISABLE_TELEMETRY=1 npx --yes skills@<version> find <query>
# List a specific repo as JSON:
DISABLE_TELEMETRY=1 npx --yes skills@<version> add <source> --list --json
```

### 2. Vet before installing

- Preview `SKILL.md` and inspect the pinned commit tree directly for `scripts/`, hooks, MCP configs, symlinks, and linked files per [skill-security-review](../../code-security/references/skill-security-review/GUIDE.md).

```bash
DISABLE_TELEMETRY=1 npx --yes skills@<version> use <snapshot>@<name>
```

### 3. Install project-scoped

- Check [name collisions](#name-collisions) first, install project-scoped (never `-g` or `--global`, using `-a` for host targets and `--copy` to write files), and restore lockfiles on clean CI setups.

```bash
DISABLE_TELEMETRY=1 npx --yes skills@<version> add <snapshot> -s <name> -y
# Restore from lockfile on clean CI/setup:
DISABLE_TELEMETRY=1 npx --yes skills@<version> install --frozen-lockfile
```

### 4. Validate and update deliberately

- Inspect installed skills, `.agents/skills/`, and `skills-lock.json`, confirm bytes match the reviewed commit, and run the repo gate.
- Run updates only on a clean tree after re-vetting the target commit.

```bash
DISABLE_TELEMETRY=1 npx --yes skills@<version> list --json
# Update only after re-vetting on a clean tree:
DISABLE_TELEMETRY=1 npx --yes skills@<version> update -p -y
```

## Name collisions

- **Check collisions first**: Compare frontmatter `name` against `~/.agents/skills` and `.agents/skills` per [same-name resolution](host-discovery.md#same-name-resolution).
- **Avoid duplicates**: Never install a duplicate where `~/.agents/skills` loads, and preview via `skills use` or `gh skill preview` instead.
- **Isolated workers only**: Install a duplicate only in isolated workers or CI lacking the global catalog, stating the trade-off.

## Version Policy

- **Immutable pins**: `gh skill preview <owner/repo> <name>@<version>` and `gh skill install <owner/repo> <name> --pin <version>` enforce immutable pins without mixing managers on one skill.
- **First-party validation**: `fmind/dot` validates first-party skills via `mise run check:skills` for offline contracts and links.

## Documentation

- [skills CLI](https://www.skills.sh/docs/cli)
- [gh skill preview](https://cli.github.com/manual/gh_skill_preview)
- [gh skill install](https://cli.github.com/manual/gh_skill_install)
