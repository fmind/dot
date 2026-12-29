---
name: update-ignores
description: "Audit and fix .gitignore, .ignore, .dockerignore, and tool excludes for the stack."
---

# Update Ignores

Align ignore and exclude configs with the repository's actual stack and tasks.

Edit ignore rules only, never deleting or untracking files.

## Workflow

### 1. Inventory ignore files and manifests

- Inspect `git status --short --ignored` and ignore configs (`.gitignore`, `.ignore`, `.dockerignore`, `dprint.jsonc`, `ruff.toml`, pytest, and coverage).
- Also check manifests (`pyproject.toml`, `mise.toml`, `Dockerfile`, `*.tf`).

### 2. Audit gitignore-syntax files

- Check which rule matches tracked, untracked, or ignored paths with native Git commands and compare `rg --files` against `rg --no-ignore --files` to inspect `.ignore`.

```bash
git status --short --ignored=matching
git check-ignore -v <paths>
all_files="$(mktemp)" && vis_files="$(mktemp)" && trap 'rm -f "$all_files" "$vis_files"' EXIT
rg --no-config --no-ignore --files | sort > "$all_files"
rg --no-config --files | sort > "$vis_files"
comm -23 "$all_files" "$vis_files"
```

### 3. Prune stale rules and add stack caches

- Drop zero-hit foreign-stack, dead-tool, duplicate, and shadowed rules while keeping preventive secret and state rules (`.env`, `*.tfstate`, `*.pem`, `.terraform/`).
- Keep personal OS and editor noise in `~/.config/git/ignore`.

| Stack  | Cache paths                                                                            |
| ------ | -------------------------------------------------------------------------------------- |
| Python | `.venv/`, `__pycache__/`, `.pytest_cache/`, `.ruff_cache/`, `.ty_cache/`, `.coverage*` |
| Go     | `bin/`, `coverage.out`, `*.test`, `*.prof`                                             |
| Shared | `dist/`, `site/`, `node_modules/`                                                      |

### 4. Keep `.ignore` scoped to search noise

- List only low-signal tracked files (locks, generated `*_templ.go`, snapshots, vendored assets), never duplicating `.gitignore`.
- Never exclude Python tests or fixtures in `.ignore`, because Ruff and ty also skip `.ignore` matches.
- Lead comment-capable files with their doc URL ([gitignore](https://git-scm.com/docs/gitignore), [ripgrep filtering](https://github.com/BurntSushi/ripgrep/blob/master/GUIDE.md#automatic-filtering)).

### 5. Verify globs and tracked files

- Test globs against tracked and working-tree files (`.dockerignore` uses Go `filepath.Match` per [containerize](../../infra/references/containerize/templates/.dockerignore)).
- Confirm zero newly ignored tracked files, and report changes.

```bash
git ls-files -- ':(glob)<pattern>'
fd --glob '<pattern>'
git ls-files -ci --exclude-standard
```

## Gotchas

- **`RIPGREP_CONFIG_PATH` and `fd` filtering**: Audit lockfiles or ignored paths with `rg --no-config -uuu` or `fd -HI`, since `fd -H` skips `.gitignore` and `.ignore`.
- **Ask before untracking**: Ignore rules never untrack committed files.
