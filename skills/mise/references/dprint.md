---
name: dprint
description: "Configure and format JSON, Markdown, TOML, and YAML with dprint."
---

# dprint

Format JSON, Markdown, TOML, and YAML with `dprint`.

Go formatting belongs to [golangci-lint fmt](../../go/references/foundation/GUIDE.md), and Python formatting and linting belong to [Ruff](../../python/references/foundation/GUIDE.md#ruff).

## Configuration

Commit a version-pinned `dprint.jsonc` (or `.config/dprint.jsonc` on `0.64+`) at the repo root, and never rely on global fallback config in gates.

- **Copy (default)**: Copy [dprint.jsonc](../templates/dprint.jsonc) or `fmind/dot`'s root `dprint.jsonc`, prune unused excludes, and bump plugins per repo.
- **Extends**: Reference a local path or commit-pinned raw GitHub URL in `"extends"` and override locally.

## Commands

Add or pin plugins with `dprint add <plugin>`, and wire `dprint` into `mise.toml` and `lefthook.yml`:

```toml
[tasks.format]
run = ["dprint fmt --allow-no-files"]

[tasks.check]
run = ["dprint check"]
```

```yaml
# lefthook.yml pre-commit job (with glob_matcher: doublestar)
- name: format docs and configs
  glob: "**/*.{json,jsonc,md,toml,yaml,yml}"
  run: dprint fmt --allow-no-files -- {staged_files}
  stage_fixed: true
```

## Gotchas

- **Pin `npm:` plugin checksums**: Prefer `npm:@dprint/markdown@<version>@<sha256>` over unhashed specifiers or `.wasm` URLs.
- **Update plugins safely**: Preview with `dprint config update --dry-run` (honor `--minimum-dependency-age` or `.npmrc` `min-release-age`) and bound remote plugins via `DPRINT_AUTO_INSTALL` and `DPRINT_ALLOWED_HOSTS` per [upgrade-tools](upgrade-tools/GUIDE.md).
- **Set `markdown.textWrap: "never"`**: Preserves scannable lines and HTML blocks without mid-sentence splits, while fenced blocks format only when matching plugins are configured.
- **Preserve Zensical nested lists**: On Zensical or Python-Markdown sites, set `"list.indentKind": "pythonMarkdown"` and `"hardBreakKind": "doubleSpace"` when preserving trailing-space breaks.
- **Keep repo excludes explicit**: List generated files (`**/*-lock.json`, `claims/`) in `excludes` (global `DPRINT_GLOBAL_GITIGNORE=1` handles `~/.config/git/ignore`), and pass `--allow-no-files` in staged hooks.

## Documentation

- [dprint](https://dprint.dev)
- [Configuration](https://dprint.dev/config/)
- [CLI](https://dprint.dev/cli/)
- [dprint releases](https://github.com/dprint/dprint/releases)
- [mise](../SKILL.md)
- [lefthook](../../git-delivery/references/lefthook.md)
