# Tool Versions

[upgrade-tools](upgrade-tools.md) owns upgrades. This reference owns version pinning for new and existing projects.

## Project Pinning Rules

- **Lock every project**: Keep exact tool pins in `mise.toml` and commit `mise.lock` so clones and CI reproduce the same binaries.
- **Cooldown and checksums**: Keep `minimum_release_age = "2d"` and `locked_require_checksum = true` from [repo-core.toml](../templates/repo-core.toml).
- **Backends and CVEs**: Keep `disable_backends = ["asdf"]`, and relax cooldown briefly only for urgent CVEs.
- **Provenance**: Keep mise's default signature and provenance verification enabled.
- **CI provenance**: Set `MISE_LOCKED_VERIFY_PROVENANCE="1"` on every uncached (`cache: false`) CI/CD install.
- **Latest language runtimes**: Target the latest stable Go and Python releases on greenfield projects.
- **Python version alignment**: Align `.python-version` with `mise.toml` inside `requires-python` without upper caps.
- **Cross-OS lockfiles**: Add `"windows-x64"` to `lockfile_platforms` only when CI runs on Windows, scoping Unix-only linters with `os = ["linux", "macos"]`.
- **Resolve selectors and lock**: Replace `"latest"` scaffold selectors with exact pins or run `mise lock`, then uncomment `[tool_config] locked = true`.

```bash
mise use --path mise.toml --pin <tool>@<exact-version>
mise lock && mise lock --check && mise tasks validate
```

## Host-Local Tools

For workstation-only `[env]` vars or ad-hoc client CLIs outside project configs, see [dot-cli isolation](../../dot-cli/references/isolation.md).
