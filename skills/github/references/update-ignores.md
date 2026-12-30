---
name: update-ignores
description: "Audit and fix .gitignore, .ignore, .dockerignore, and tool excludes for the stack."
---

# Update Ignores

Align `.gitignore`, `.ignore`, `.dockerignore`, and tool excludes with the repository's actual stack without deleting or untracking committed files.

## Workflow

### 1. Audit against real files

- Inspect `git status --short --ignored=matching` and check specific paths with `git check-ignore -v <path>`.
- Drop zero-hit foreign-stack, dead-tool, and duplicate rules while keeping secret and state guards (`.env`, `fnox.local.toml`, `.fnox.local.toml`, `*.tfstate`, `*.pem`, `.terraform/`).
- Keep personal OS and editor noise in `~/.config/git/ignore`.

| Stack  | Cache paths                                                                            |
| ------ | -------------------------------------------------------------------------------------- |
| Go     | `bin/`, `coverage.out`, `*.test`, `*.prof`                                             |
| Python | `.venv/`, `__pycache__/`, `.pytest_cache/`, `.ruff_cache/`, `.ty_cache/`, `.coverage*` |
| Shared | `dist/`, `site/`, `node_modules/`                                                      |

### 2. Verify globs and tool boundaries

- Confirm zero newly ignored tracked files (`git ls-files -ci --exclude-standard`).

```bash
git status --short --ignored=matching
git check-ignore -v <paths>
git ls-files -ci --exclude-standard
```

## Gotchas

- **Ruff and ty read `.ignore`**: Keep `.ignore` scoped to tracked search noise (locks, generated `*_templ.go`, vendored assets).
- **Never hide Python tests**: Never exclude Python tests or fixtures in `.ignore`.
- **`.dockerignore` syntax**: Uses Go `filepath.Match` per [containerize](../../infra/references/containerize.md), not full `.gitignore` negation semantics.
- **`fd -H` still filters ignores**: Audit ignored or hidden files with `rg --no-config -uuu` or `fd -HI`.
- **Ask before untracking**: Ignore edits never remove already-committed files from Git.
