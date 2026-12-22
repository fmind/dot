---
name: update-ignores
description: "Audit and fix .gitignore, .ignore, .dockerignore, and tool excludes for the stack."
---

# Update Ignores

Align ignore and exclude configs with the repository's actual stack and tasks.

Edit ignore rules only, never deleting or untracking files ([full-review](../../SKILL.md)).

## Workflow

### 1. Inventory ignore files and manifests

- Check `git status --short --ignored`, existing ignore and exclude configs (`.gitignore`, `.ignore`, `.dockerignore`, `dprint.jsonc`, `ruff.toml`, pytest and coverage), and manifests (`pyproject.toml`, `mise.toml`, `Dockerfile`, `*.tf`).

### 2. Audit gitignore-syntax files

- Run [audit.py](scripts/audit.py) to map tracked, untracked, and collapsed-ignored paths to their deciding rule.
- Pass `.ignore` explicitly so `.gitignore`-shadowed rules surface as unused.

```bash
# audit every non-ignored .gitignore:
python3 -I ~/.agents/skills/full-review/references/update-ignores/scripts/audit.py
# audit .ignore explicitly:
python3 -I ~/.agents/skills/full-review/references/update-ignores/scripts/audit.py .ignore --json
```

### 3. Prune stale rules and add stack caches

- Drop zero-hit foreign-stack, dead-tool, duplicate, and shadowed rules while keeping preventive secret and state rules (`.env`, `*.tfstate`, `*.pem`, `.terraform/`).
- Keep personal OS and editor noise in `~/.config/git/ignore`.

| Stack  | Cache paths                                                                            |
| ------ | -------------------------------------------------------------------------------------- |
| Python | `.venv/`, `__pycache__/`, `.pytest_cache/`, `.ruff_cache/`, `.ty_cache/`, `.coverage*` |
| Go     | `bin/`, `coverage.out`, `*.test`, `*.prof`, `*_templ.go`                               |
| Shared | `dist/`, `site/`, `node_modules/`                                                      |

### 4. Keep `.ignore` scoped to search noise

- List only low-signal tracked files (locks, generated schemas, snapshots, minified or vendored assets), never duplicating `.gitignore` or excluding Python tests or fixtures (which Ruff and ty also skip).
- Lead comment-capable files with their doc URL ([gitignore](https://git-scm.com/docs/gitignore), [ripgrep filtering](https://github.com/BurntSushi/ripgrep/blob/master/GUIDE.md#automatic-filtering)).

### 5. Verify globs and tracked files

- Test globs against tracked and working-tree files (`.dockerignore` uses Go `filepath.Match` per [containerize](../../../infra/references/containerize/templates/.dockerignore)).
- Rerun `audit.py`, confirm zero newly ignored tracked files, and report changes.

```bash
git ls-files -- ':(glob)<pattern>'
fd --glob '<pattern>'
git ls-files -ci --exclude-standard
```

## Gotchas

- **`.ignore` audit limits**: `audit.py` evaluates `.ignore` as `core.excludesFile` (`!` negations re-including gitignored files report `n/a`, and nested `.ignore` warns).
- **`RIPGREP_CONFIG_PATH` and `fd` filtering**: Run `rg --no-config -uuu` or `fd -HI` (`fd -u`) when auditing lockfiles or ignored paths because `fd -H` still skips `.gitignore` and `.ignore`.
- **Ask before untracking**: Ignore rules never untrack committed files.

## Documentation

- [gitignore](https://git-scm.com/docs/gitignore)
- [git check-ignore](https://git-scm.com/docs/git-check-ignore)
- [Docker build context](https://docs.docker.com/build/concepts/context/#dockerignore-files)
- [bootstrap](../../../github/references/bootstrap.md)
