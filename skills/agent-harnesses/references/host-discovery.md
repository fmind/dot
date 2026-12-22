# Host Discovery

Where managed hosts load the persona, global skills (`~/.agents/skills`), and workspace skills, plus their read-only check:

| Host        | Persona                                                      | Global skills                                                          | Workspace skills                                         | Read-only listing                                      |
| ----------- | ------------------------------------------------------------ | ---------------------------------------------------------------------- | -------------------------------------------------------- | ------------------------------------------------------ |
| Antigravity | `~/.gemini/{AGENTS,GEMINI}.md` (or `~/.gemini/config/`)      | `~/.agents/skills` and `~/.gemini/config/skills` -> `~/.agents/skills` | `.agents/skills` (walks up to repo root)                 | `/skills` in-session (`/skills reload` refreshes)      |
| Copilot     | `~/.copilot/copilot-instructions.md`                         | `~/.copilot/skills` or `~/.agents/skills`                              | `.github/skills`, `.agents/skills`, or `.claude/skills`  | `copilot skill list --json`, `instruction list --json` |
| Pi          | `~/.pi/agent/AGENTS.md` (symlinked to `~/.agents/AGENTS.md`) | `~/.agents/skills` (native) or `~/.pi/agent/skills`                    | `.agents/skills` (walks up to repo root) or `.pi/skills` | `/skill:` autocomplete, `pi config`                    |

## Reading the output

### Antigravity discovery and manifests

- **Global skill precedence**: `agy` discovers user-global `~/.agents/skills` alongside the managed `~/.gemini/config/skills` symlink, and `~/.gemini` wins on name collisions.
- **Extra global paths**: The CLI also loads `~/.gemini/antigravity-cli/skills/` and `~/.gemini/skills/`, which override workspace and personal skills and ignore manifest `exclude`.
- **Workspace scans**: Scans run one level deep from CWD (plus `--add-dir`) up to the repo root, never downward into subfolders.
- **Cumulative rules and namespacing**: Rules are cumulative, plugin skills namespace `<plugin>:<skill>`, and a `SKILL.md` without `name` defaults to its folder.
- **Manifests**: `skills.json`, `rules.json`, `agents.json`, `plugins.json`, and `workflows.json` register paths via `entries`, `inherits`, and `exclude` (supporting leading `~/`, exact names without `/`, and suffix matches unless anchored with leading `/`), and `.gemini/config.json` `personal_customization_dir` enables per-user repo folders.

### Cross-host verification limits

- **`gh skill list`**: Preview command with `--agent`, `--scope`, and `--json` that scans host directories on disk without proving runtime loading.
- **External and client repos**: Preserve existing third-party host layouts, keep `AGENTS.md` and `.agents/skills` primary, and remember cloud workers see only project or image-installed packages.
- **Proof boundary**: Listings prove discovery only, captured model inputs prove prompt inclusion, and instrumented tests prove behavioral compliance.
- **Native plugin catalogs**: Vet executable packages per [skill-security-review](../../code-security/references/skill-security-review/GUIDE.md) and [vendor-skills](vendor-skills.md) without dumping whole catalogs into `~/.agents/skills`.

## Same-name resolution

Observed precedence when skills or commands collide:

| Host        | Global vs project skill                              | Built-in command vs skill                          |
| ----------- | ---------------------------------------------------- | -------------------------------------------------- |
| Antigravity | Project overrides global                             | Print built-ins win, interactive untested          |
| Copilot     | Project > `--plugin-dir` > personal, silently        | Built-in keeps `/name`, skill loses slash shortcut |
| Pi          | Project (`.agents/skills` / `.pi/skills`) > personal | Skills use `/skill:<name>`, built-ins keep `/name` |

Keep skill names unique across global and project scopes and host built-ins.

`dot context --check` flags duplicates between `~/.agents/skills` and `.agents/skills`.
