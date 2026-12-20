---
name: dprint
description: "Configure and format JSON, Markdown, TOML, and YAML with dprint."
---

# dprint

Format JSON, Markdown, TOML, and YAML with `dprint`. Python formatting and linting belong to [Ruff](../../python/references/foundation/GUIDE.md#ruff).

## Configuration

Commit a version-pinned `dprint.jsonc` (or `.config/dprint.jsonc`, `0.64+`) at the repo root, and never rely on global fallback config in gates (which can prompt before `fmt`).

- **Copy (default)**: Copy [dprint.jsonc](../templates/dprint.jsonc) (or `fmind/dot`'s root `dprint.jsonc`), prune unused excludes, and bump plugins per repo.
- **Extends**: Reference a local path or commit-pinned URL (`"https://raw.githubusercontent.com/fmind/dot/<commit>/dprint.jsonc"`) in `"extends"` and override locally.

## Commands

Add or pin plugins with `dprint add <plugin>` and wire `dprint` into `format`, `check`, and `lefthook.yml`:

```toml
# Inside [tasks.format] run = [..., "dprint fmt --allow-no-files"]
# Inside [tasks.check]  run = [..., "dprint check", ...]
# In lefthook.yml pre-commit: run: dprint fmt --allow-no-files -- {staged_files}
```

## Gotchas

- **Pin `npm:` plugin checksums**: Prefer `npm:@dprint/markdown@<version>@<sha256>` over unhashed specifiers or `.wasm` URLs. Preview updates with `dprint config update --dry-run` (honor release cooldowns via `--minimum-dependency-age` or `.npmrc` `min-release-age`, and bound remote plugins via `DPRINT_AUTO_INSTALL` and `DPRINT_ALLOWED_HOSTS`) and apply via [upgrade-tools](upgrade-tools/GUIDE.md).
- **Set `markdown.textWrap: "never"` with `@dprint/markdown`**: Preserves scannable bullet and paragraph lines and HTML blocks without mid-sentence line splits (fenced JSON, TOML, and YAML blocks format only when those plugins are also configured). On Zensical or Python-Markdown sites using nested lists inside admonitions or tabs, also set `"list.indentKind": "pythonMarkdown"` (and `"hardBreakKind": "doubleSpace"` when preserving trailing-space breaks) so 4-space indentation stays intact.
- **Keep repo excludes explicit**: List committed generated files (`**/*-lock.json`, `claims/` owned by `pytest-claims`) and dynamic template files in `excludes` (global `DPRINT_GLOBAL_GITIGNORE=1` covers `~/.config/git/ignore` scratch folders), and pass `--allow-no-files` for `{staged_files}` hook invocations (`dprint check` verifies the full tree).

## Documentation

- [dprint](https://dprint.dev)
- [Configuration](https://dprint.dev/config/)
- [CLI](https://dprint.dev/cli/)
- [dprint releases](https://github.com/dprint/dprint/releases)
- Companion skills: [mise](../SKILL.md), [lefthook](../../git-delivery/references/lefthook.md).
