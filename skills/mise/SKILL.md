---
name: mise
description: "Configure mise.toml tasks, pins, mise.lock, env, and fnox secrets. Format with dprint and upgrade repo tools and deps."
---

# Mise

One project `mise.toml` owns tool pins and task commands, while Git hooks and CI choose when to run them.

Start from [repo-core.toml](templates/repo-core.toml) alongside [lychee.toml](templates/lychee.toml) and optional [typos.toml](templates/typos.toml), then layer stack tools and tasks from [go/foundation](../go/references/foundation.md), [python/foundation](../python/references/foundation.md), [infra/opentofu](../infra/references/opentofu.md), or [docs/site](../docs/references/site.md).

## Workflow

### 1. Pin tools and define portable tasks

- **Lock with selector ranges**: Declare `"latest"` or minor selectors (like `"1.27"` or `"3.15"`) in `mise.toml` and lock exact versions plus checksums in committed `mise.lock` (`minimum_release_age = "2d"`, `locked_require_checksum = true`, `locked_verify_provenance = true`, `disable_backends = ["asdf"]`, and uncommenting `[tool_config] locked = true` after `mise lock`). To add a tool in an already-locked repo, edit `mise.toml` and run `mise lock && mise install` (`mise use --pin` fails when `locked = true`).
- **Runtime & host alignment**: Target the latest stable Go and Python releases on greenfield repos, align `.python-version` inside `requires-python` without upper caps, and place workstation-only or client CLIs in `~/.config/mise/config.local.toml` per [workstation isolation](../workstation/references/isolation.md).
- **Standard task vocabulary**: Use `install`, `format`, `check`, `test`, `build`, `clean`, `upgrade`, `vuln`, `secure`, and `all` (`check` + `test` parallel, then `build`) sorted alphabetically with direct commands, `run` arrays, `sources`/`outputs` on static artifact builds (omit them on VCS-stamped binaries whose version embeds Git tags), and `output = "summary"` on noisy green tasks.
- **Keep tasks portable and flat**: Never depend on workstation-only `dot` in project tasks, split `<task>:<x>` only for parallel `depends`, omit 1-2 letter aliases, keep read-only repo checks in tests, and use `.mise/tasks/` before graduating to Go or Python.
- **Config polish**: Sort `[tools]` alphabetically by unquoted name, sort independent check commands alphabetically, keep blank lines minimal, and use short multi-line `# why` comments for non-obvious choices.

### 2. Lock and validate

```bash
mise trust -y
mise lock
mise install
mise tasks validate
mise lock --check
mise run <task>
```

## Gotchas

- **`.env` shadows callers**: Keep overridable defaults like `PORT` in `${PORT:-8000}`, not `[env]` or `_.file = ".env"`.
- **Redacted `.env` in interactive tasks**: Set `raw = true`, because `_.file = { path = ".env", redact = true }` pipes output and nulls `stdin` once `.env` exists.
- **No `conf.d` symlinks**: Never symlink project `mise.toml` into `~/.config/mise/conf.d/` (breaks `mise lock`).
- **Side-effect-free gates**: Keep `check`, `test`, `build`, and `all` read-only and offline, reserving online audits for `secure` / `vuln` (relying on `locked_verify_provenance = true` in `mise.toml` across local and CI installs).
- **Dirty trees & lock mode**: Run `mise run all` in a [worktree](../git-delivery/references/worktree.md) snapshot when unrelated edits exist, and reserve `MISE_LOCKED=0` strictly for explicit lock-refresh tasks (`lock` or `upgrade`), never checks or CI gates.
- **`lychee` offline vs online**: Commit [lychee.toml](templates/lychee.toml) so `include_fragments = "full"` checks `#heading` anchors offline in `check`, staggering weekly online `lychee .` jobs to avoid rate limits.
- **`typos` scoping**: Enable [typos.toml](templates/typos.toml) on human-facing repos (lowercase words in `extend-words`, symbols in `extend-identifiers`), wrapping intentional foreign prose in `<!-- typos:off -->` / `<!-- typos:on -->`.

## Task guides

<!-- guides:start -->

- [dprint](references/dprint.md): Configure and format JSON, Markdown, TOML, and YAML with dprint.
- [fnox](references/fnox.md): Scope project and workstation secrets with fnox: fnox.toml, providers, fnox exec --only, and agent safety.
- [upgrade-tools](references/upgrade-tools.md): Upgrade one repo's mise tools, deps, Actions, and images.

<!-- guides:end -->

## Documentation

- [git-delivery/lefthook](../git-delivery/references/lefthook.md)
- [github/ci-cd](../github/references/ci-cd.md)
