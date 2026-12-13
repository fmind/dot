# Host Discovery

Where managed hosts load the persona, global skills (`~/.agents/skills`), and workspace skills, plus their read-only check:

| Host        | Persona                                                      | Global skills                                                                          | Workspace skills                                         | Read-only listing                                      |
| ----------- | ------------------------------------------------------------ | -------------------------------------------------------------------------------------- | -------------------------------------------------------- | ------------------------------------------------------ |
| Antigravity | `~/.gemini/{AGENTS,GEMINI}.md` (or `~/.gemini/config/`)      | `~/.agents/skills` (native `1.5.16+`) & `~/.gemini/config/skills` → `~/.agents/skills` | `.agents/skills` (walks up to repo root)                 | `/skills` in-session (`/skills reload` refreshes)      |
| Copilot     | `~/.copilot/copilot-instructions.md`                         | `~/.copilot/skills` or `~/.agents/skills`                                              | `.github/skills`, `.agents/skills`, or `.claude/skills`  | `copilot skill list --json`, `instruction list --json` |
| Pi          | `~/.pi/agent/AGENTS.md` (symlinked to `~/.agents/AGENTS.md`) | `~/.agents/skills` (native) or `~/.pi/agent/skills`                                    | `.agents/skills` (walks up to repo root) or `.pi/skills` | `/skill:` autocomplete, `pi config`                    |

## Reading the output

- **Antigravity global skills**:
  - `agy 1.5.16+` natively discovers user-global `~/.agents/skills` alongside the managed `~/.gemini/config/skills` symlink (`~/.gemini` wins on name collisions).
  - CLI also loads `~/.gemini/antigravity-cli/skills/` and `~/.gemini/skills/`, which override workspace/personal skills and ignore manifest `exclude`.
- **Antigravity workspace scans**: scans one level deep from CWD (plus `--add-dir`) up to repo root, never downward into subfolders. Rules are cumulative, plugin skills namespace `<plugin>:<skill>`, and `SKILL.md` without `name` defaults to its folder.
- **Antigravity manifests**:
  - `skills.json`, `rules.json`, `agents.json`, `plugins.json`, and `workflows.json` register paths via `entries`, `inherits`, and `exclude`, and `.gemini/config.json` `personal_customization_dir` supports per-user repo folders.
  - `agy 1.5.30+` expands leading `~/`; entries without `/` match exact names, while `/` entries match suffixes unless anchored with leading `/`.
- **`gh skill list`** (preview, supporting `--agent`, `--scope`, and `--json`) scans host directories on disk without proving runtime loading.
- **External/client repos**: preserve existing third-party host layouts. `AGENTS.md` + `.agents/skills` stay primary, and cloud workers see only project or image-installed packages, not local `~` files.
- **Listings prove discovery only**: captured model inputs prove prompt inclusion, and instrumented test cases prove behavioral compliance.

## Same-name resolution

Observed precedence when skills or commands collide:

| Host        | Global vs project skill                              | Built-in command vs skill                          |
| ----------- | ---------------------------------------------------- | -------------------------------------------------- |
| Antigravity | Project overrides global                             | Print built-ins win, interactive untested          |
| Copilot     | Project > `--plugin-dir` > personal, silently        | Built-in keeps `/name`, skill loses slash shortcut |
| Pi          | Project (`.agents/skills` / `.pi/skills`) > personal | Skills use `/skill:<name>`, built-ins keep `/name` |

Keep skill names unique across global/project scopes and host built-ins. `dot context --check` flags duplicates between `~/.agents/skills` and `.agents/skills`.

## Native plugin catalogs

Check native host discovery before adding plugins, vet executable packages via [skill-security-review](../../code-security/references/skill-security-review/GUIDE.md), keep project vs user scope intact, and never dump a whole catalog into `~/.agents/skills`.
