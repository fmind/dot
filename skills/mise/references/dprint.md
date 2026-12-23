---
name: dprint
description: "Configure and format JSON, Markdown, TOML, and YAML with dprint."
---

# dprint

Format JSON, Markdown, TOML, and YAML with `dprint`. Go uses [golangci-lint fmt](../../go/references/foundation/GUIDE.md) and Python uses [Ruff](../../python/references/foundation/GUIDE.md#ruff).

## Configuration & Commands

Copy [dprint.jsonc](../templates/dprint.jsonc) to the repo root (or `.config/dprint.jsonc`) and never rely on global fallback config in gates.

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
- **Update safely**: Preview via `dprint config update --dry-run` (honoring `--minimum-dependency-age`) and bound remote plugins via `DPRINT_AUTO_INSTALL` and `DPRINT_ALLOWED_HOSTS` per [upgrade-tools](upgrade-tools/GUIDE.md).
- **Markdown wrapping**: Set `markdown.textWrap: "never"` so scannable lines stay intact, and set `"list.indentKind": "pythonMarkdown"` on Zensical sites.
- **Excludes**: Ignore generated locks and `claims/` in `excludes` (`DPRINT_GLOBAL_GITIGNORE=1` handles global ignores), and pass `--allow-no-files` in hooks.

## Documentation

- [dprint](https://dprint.dev)
- [Configuration](https://dprint.dev/config/)
- [mise](../SKILL.md)
