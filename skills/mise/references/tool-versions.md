# Tool Versions

[upgrade-tools](upgrade-tools.md) owns upgrades. This reference owns version pinning for new and existing projects.

## Workstation and projects

- **Workstation vs project**: `fmind/dot` tracks `latest` in `dot_config/mise/config.toml` and locks `mise.lock`.
- **Standalone projects**: Pin fixed tool versions in each project's own `mise.toml` and `mise.lock`.
- **Cooldown and checksums**: Keep `minimum_release_age = "2d"` (briefly `"0d"` only for urgent CVEs), `locked_require_checksum = true`, and `--locked` installs.
- **Provenance**: `aqua.cosign`, `github_attestations`, and `slsa` default to `true`.
- **Uncached CI provenance**: Set `MISE_LOCKED_VERIFY_PROVENANCE="1"` on every uncached (`cache: false`) CI/CD install.
- **Python pins**: Align `.python-version` with the mise Python pin inside `requires-python`, avoiding upper caps unless incompatibility is proven.
- **Exact pins**: Seed shared tools from workstation locks (TOML-parsed, never `latest` or `$PATH`), and replace placeholders before delivery.
- **Lock mode**: Add `[tool_config] locked = true` after generating `mise.lock`.

```bash
mise use --path mise.toml --pin <tool>@<exact-version>
mise lock && mise lock --check && mise tasks validate
```

## Host-local tools

Keep host-local `[env]` vars and client CLIs in unmanaged `~/.config/mise/config.local.toml`.

Avoid `conf.d/` for local tools because it shares the lockfile overwritten by `chezmoi apply`.

```toml
# ~/.config/mise/config.local.toml (unmanaged, host-only)
[env]
# BF_BRAIN = "{{env.HOME}}/brain/example"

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
