---
name: dprint
description: "Configure and format JSON, Markdown, TOML, and YAML with dprint."
---

# dprint

Format JSON, Markdown, TOML, and YAML with `dprint`.

Go uses [golangci-lint fmt](../../go/references/foundation.md) and Python uses [Ruff](../../python/references/foundation.md#ruff-and-ty).

## Configuration & commands

Copy [dprint.jsonc.template](../templates/dprint.jsonc.template) to `dprint.jsonc` at the repo root (or `.config/dprint.jsonc`).

Populate checksum-pinned plugins on bootstrap, and never rely on global fallback config in gates.

Task wiring lives in [repo-core.toml](../templates/repo-core.toml), and staged hooks live in [lefthook.yml](../../git-delivery/templates/lefthook.yml).

```bash
dprint config add --checksum --minimum-dependency-age P2D \
  npm:dprint-plugin-yaml npm:@dprint/json npm:@dprint/markdown npm:@dprint/toml
dprint fmt --allow-no-files
dprint check
```

## Gotchas

- **Pin `npm:` plugin checksums**: Always pass `--checksum` so `dprint.jsonc` records `@<version>@<sha256>` instead of unhashed specifiers or `.wasm` URLs.
- **Update safely**: Preview updates via `dprint config update --dry-run` with `--minimum-dependency-age P2D`.
- **Bound remote plugins**: Restrict downloads using `DPRINT_AUTO_INSTALL` and `DPRINT_ALLOWED_HOSTS`.
- **Markdown wrapping**: Keep `markdown.textWrap: "never"` from [dprint.jsonc.template](../templates/dprint.jsonc.template) so diffs stay line-scoped.
- **Excludes and hooks**: Keep generated locks in `excludes` (adding `"**/claims/**"` and `"!**/claims/CONTEXT.md"` so generated reports stay untouched across root or nested modules while hand-written `claims/CONTEXT.md` stays formatted) and pass `--allow-no-files` in hooks.
