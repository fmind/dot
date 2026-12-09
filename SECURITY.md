# Security Policy

## Supported versions

Only the [latest release](https://github.com/fmind/dot/releases/latest) is supported. Fixes land on main and ship in the next release. Older tags receive no backports.

## Reporting a vulnerability

Report privately through [GitHub private vulnerability reporting](https://github.com/fmind/dot/security/advisories/new) or to [contact@fmind.dev](mailto:contact@fmind.dev), the contact address published on [fmind.dev](https://www.fmind.dev/). Include the affected version, impact, and a minimal reproduction with sensitive data removed. Do not open a public issue for an undisclosed vulnerability, and never include secrets or tokens in a report.

This is a personal project maintained on a best-effort basis, with no response-time commitment.

## Scope

In scope: [`install.sh`](install.sh), the chezmoi source tree, `configs/*.json`, the `dot` CLI, GitHub workflows, SHA-256 external pins, and shipped agent configurations and skills (see [installation](README.md#installation) and [mise settings](dot_config/mise/config.toml)).

Accepted workstation trade-offs (known behavior, not vulnerabilities):

- **Workstation vs repository verification:** [`mise.toml`](mise.toml) keeps full signature and provenance checks enabled for CI. Global workstation tools ([`dot_config/mise/config.toml`](dot_config/mise/config.toml)) disable optional cosign/minisign/SLSA/GitHub attestation checks while keeping npm provenance, packslip signatures, and SHA-256 digests active, with 24h `mise` self-updates.
- **Autonomous single-user agents:** shipped Antigravity, Copilot, and Pi settings grant autonomous permissions on trusted workspaces, paired with the shared `fmind-dot-guard` hook (`guard.py` + `~/.agents/guard-policy.json`). Regex shell guards act as a seatbelt against accidental or naive exfiltration rather than an OS sandbox; isolate untrusted repositories in containers or VMs.
- **File-backed CLI credential stores:** on macOS, [`dot_config/mise/conf.d/macos.toml`](dot_config/mise/conf.d/macos.toml) sets `GOOGLE_WORKSPACE_CLI_KEYRING_BACKEND = "file"` to avoid repeated per-binary Keychain partition prompts, and [`dot_config/mise/config.toml`](dot_config/mise/config.toml) sets `SONARQUBE_CLI_KEYCHAIN_FILE` for the same reason. Both stores rely on user-private filesystem permissions (`0700`/`0600`, audited by `dot doctor`) and agent read blocks in `guard-policy.json` instead of macOS Keychain ACLs.

Out of scope: third-party bootstrap installers (`mise.run`, Antigravity vendor installer) and upstream vulnerabilities in external tools, harnesses, or pinned repositories (pin or checksum bypasses in this repository remain in scope).
