# Tool Versions

[upgrade-tools](upgrade-tools/GUIDE.md) owns upgrades.

This reference owns version pinning for new and existing projects.

## Workstation and projects

### Scope and lockfiles

- **Workstation vs project scope**: `fmind/dot` tracks `latest` in `dot_config/mise/config.toml` and resolves into `dot_config/mise/mise.lock`.
- **Standalone projects**: Pin fixed versions in each project's own `mise.toml` and `mise.lock` without importing workstation config.
- **Lockfile revision 4 or 5**: Revision 5 requires matching `min_version` in `mise.toml` and CI.
- **Cooldown and locked installs**: Keep `minimum_release_age = "2d"` by default (drop to `"0d"` only briefly for a fresh CVE) and install with `--locked`.

### Provenance and Python pins

- **Checksums**: Keep `locked_require_checksum = true` under `[settings]` so locked installs fail closed when an artifact lacks a recorded digest.
- **Provenance**: `aqua.cosign`, `github_attestations`, and `slsa` default to `true`, while `locked_verify_provenance = true` is opt-in and adds network checks on uncached installs (`verify_installs` is experimental).
- **Global relaxations**: Use `MISE_IGNORED_CONFIG_PATHS` or explicit repo `[settings]` overrides if global config relaxes provenance checks.
- **Python pins vs `requires-python`**: Align `.python-version` with the mise Python pin inside `requires-python`, and avoid upper caps like `<<next-minor>` without proven incompatibility (`uv` treats `>=<minor>,<<next-minor>` as `==<minor>.*`).
- **Template placeholders**: Replace template `latest` placeholders with exact versions before installing or delivering a scaffolded project.

## Select exact versions

### 1. Seed from workstation locks

- Seed overlapping tools from workstation locks (parsed as TOML, never from `latest` or `$PATH`), and resolve project-only tools to latest stable via `mise use --pin`.

### 2. Upgrade independently

- Upgrade existing projects to latest stable on explicit request, and never downgrade a newer project pin to match workstation or sibling versions.

### 3. Match backend identity and audit declarations

- Match tool, backend, install options, and platform, normalizing duplicate aliases deliberately.
- Audit root, nested, env, and task tool pins plus CI/runtime version files, keeping compatibility holds as exact pins with documented failure evidence.

### 4. Pin, lock, and verify

- Review and trust `mise.toml` first if untrusted, then add `[tool_config] locked = true` after generating `mise.lock` so local and CI installs stay locked.

```bash
mise use --path mise.toml --pin <tool>@<exact-version>
mise lock
mise lock --check
mise tasks validate
mise run all
```

## Host-local tools

Keep machine-specific or client CLIs in unmanaged `~/.config/mise/config.local.toml` instead of `~/.config/mise/conf.d/` (`conf.d` shares `~/.config/mise/mise.lock`, which `chezmoi apply` overwrites).

Run `mise lock --global --local` to maintain a separate `~/.config/mise/mise.local.lock`, then install locked:

```toml
# ~/.config/mise/config.local.toml (unmanaged, host-only)
[tools]
# acli = "latest"
# awscli = "latest"
# azure-cli = "latest"
# bitwarden = "latest"
# databricks-cli = "latest"
# "github:DataDog/pup" = "latest"
# "npm:cf" = "latest"
# "pypi:huggingface_hub" = { version = "latest", python = "3.15" }

# [tools."github:databricks/genie-code-cli"]
# version = "latest"
# [tools."github:databricks/genie-code-cli".platforms]
# linux-arm64 = { asset_pattern = "*aarch64-unknown-linux-musl.tar.gz" }
# linux-x64 = { asset_pattern = "*x86_64-unknown-linux-musl.tar.gz" }
# macos-arm64 = { asset_pattern = "*aarch64-apple-darwin.tar.gz" }
```

```bash
mise lock --global --local
mise -C "$HOME" --locked install -y
```

## Documentation

- [Configuration precedence](https://mise.jdx.dev/configuration.html)
- [mise.lock](https://mise.jdx.dev/dev-tools/mise-lock.html)
- [mise use](https://mise.jdx.dev/cli/use.html)
