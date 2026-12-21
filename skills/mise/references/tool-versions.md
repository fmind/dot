# Tool Versions

[upgrade-tools](upgrade-tools/GUIDE.md) owns upgrades. This reference owns version pinning for new and existing projects.

## Workstation and projects

- **Workstation vs project scope**: `fmind/dot` tracks `latest` in `dot_config/mise/config.toml` and resolves into `dot_config/mise/mise.lock`. Standalone projects pin fixed versions in their own `mise.toml` + `mise.lock` without importing workstation config.
- **Lockfile revision 4 or 5**: revision 5 (`mise lock --upgrade` or new locks on `mise 2026.12.5+`) requires `min_version` and CI `mise >= 2026.12.5`. Keep `minimum_release_age = "2d"` by default (drop to `"0d"` only briefly for a fresh CVE) and install with `--locked`.
- **Provenance and checksum checks**: Keep `locked_require_checksum = true` under `[settings]` so locked installs fail closed when an artifact lacks a recorded digest. `aqua.cosign`, `github_attestations`, and `slsa` default to `true` in mise, while `locked_verify_provenance = true` is opt-in (adds network verification on uncached installs; `verify_installs` is experimental). Enable `locked_verify_provenance = true` when every repo tool carries upstream provenance, and use `MISE_IGNORED_CONFIG_PATHS` or explicit repo `[settings]` overrides if global config relaxes them.
- **Keep Python pin separate from `requires-python`**: align `.python-version` with the mise Python pin inside `requires-python`, and avoid upper caps like `<3.15` without proven incompatibility. `uv` treats project `>=3.14,<3.15` as `==3.14.*`, while PEP 723 scripts may cap ranges to pick a compatible interpreter.
- **Replace template `latest` placeholders** with exact versions before installing or delivering a scaffolded project.

## Select exact versions

1. **Seed new projects from workstation locks** where tools overlap (parsed as TOML, never inferred from `latest` or `$PATH`), and resolve project-only tools to latest stable via `mise use --pin`.
1. **Upgrade existing projects independently** to latest stable on explicit request; never downgrade a newer project pin to match workstation or sibling versions.
1. **Match full backend identity**: tool, backend, install options, and platform (normalize duplicate aliases deliberately).
1. **Audit every declaration**: root, nested, env, and task tool pins plus CI/runtime version files, keeping compatibility holds as exact pins with documented failure evidence.

Record pins via mise (review and run `mise trust -y mise.toml` first if untrusted), then add `[tool_config]` with `locked = true` in `mise.toml` after generating `mise.lock` so local and CI installs stay locked:

```bash
mise use --path mise.toml --pin <tool>@<exact-version>
mise lock
mise lock --check
mise tasks validate
mise run all
```

## References

- [Configuration precedence](https://mise.jdx.dev/configuration.html) · [mise.lock](https://mise.jdx.dev/dev-tools/mise-lock.html) · [mise use](https://mise.jdx.dev/cli/use.html)
