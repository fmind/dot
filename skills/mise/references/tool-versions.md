# Tool Versions

[upgrade-tools](upgrade-tools/GUIDE.md) owns upgrades. This reference owns version pinning for new and existing projects.

## Workstation and projects

- **Workstation vs project**: `fmind/dot` tracks `latest` in `dot_config/mise/config.toml` and locks into `mise.lock`, while standalone projects pin fixed versions in their own `mise.toml` and `mise.lock`.
- **Cooldown and checksums**: Keep `minimum_release_age = "2d"` (briefly `"0d"` only for urgent CVEs), `locked_require_checksum = true`, and `--locked` installs.
- **Provenance**: `aqua.cosign`, `github_attestations`, and `slsa` default to `true`. Set `MISE_LOCKED_VERIFY_PROVENANCE="1"` on every uncached (`cache: false`) CI/CD install.
- **Python pins**: Align `.python-version` with the mise Python pin inside `requires-python`, avoiding upper caps unless incompatibility is proven.
- **Exact pins**: Seed overlapping tools from workstation locks (TOML-parsed, never `latest` or `$PATH`), replace template placeholders before delivery, and add `[tool_config] locked = true` after `mise lock`.

```bash
mise use --path mise.toml --pin <tool>@<exact-version>
mise lock && mise lock --check && mise tasks validate
```

## Host-local tools

Keep machine-specific or client CLIs in unmanaged `~/.config/mise/config.local.toml` (not `conf.d/`, which shares the lockfile overwritten by `chezmoi apply`).

```toml
# ~/.config/mise/config.local.toml (unmanaged, host-only)
[tools]
# acli = "latest"
# awscli = "latest"
# azure-cli = "latest"
# databricks-cli = "latest"
# "github:DataDog/pup" = "latest"
# "npm:cf" = "latest"
# "pypi:huggingface_hub" = { version = "latest", python = "<py-minor>" }
```

```bash
mise lock --global --local && mise -C "$HOME" --locked install -y
```

## Documentation

- [Configuration precedence](https://mise.jdx.dev/configuration.html)
- [mise.lock](https://mise.jdx.dev/dev-tools/mise-lock.html)
