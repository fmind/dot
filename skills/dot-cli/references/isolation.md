---
name: isolation
description: "Isolate customer accounts, Git identity, local Fish overrides, and agent workspace access."
---

# Customer Overrides and Isolation

Keep client identities, tokens, CA certificates, host-local tools, and workspace trust boundaries separate from personal defaults.

[authentication](authentication.md) owns provider logins, OAuth scopes, and [fnox](../../mise/references/fnox.md) scoped secrets.

## Identity and Tokens

- **Strict multi-tenant isolation**: Use a separate OS user, container, or `$HOME` when accounts must never share local caches.
- **Git corporate defaults**: Put corporate defaults and a host-local `gpg.ssh.allowedSignersFile` in unmanaged `~/.config/git/config.local`.
- **Personal repo overrides**: `personal.gitconfig` restores personal identity, `allowed_signers`, and signing state in `~/.local/share/chezmoi` and `~/fmind/`.
- **Dual-account signing keys**: Set `git_personal_signing_key` in `~/.config/chezmoi/chezmoi.toml` because GitHub forbids reusing one key across accounts.

## Workspace, Tool & Shell Overrides

- **Host-local tools**: Add machine-specific or client-only CLIs in unmanaged `~/.config/mise/config.local.toml` rather than global dotfiles.
- **Dot workspace lists**: Set host `pull.directories` (globs supported), `trust.github_owners`, and `privacy.deny_tokens` in unmanaged `~/.config/dot.yaml`.
- **Antigravity overrides**: Local overrides under `defaults` in `configs/antigravity-{settings,remote}.json` survive `apply`.
- **Antigravity deny rules**: Managed `deny` rules keep credential files human-only.
- **Non-secret Fish overrides**: Put local aliases, CA vars (`SSL_CERT_FILE`, `UV_NATIVE_TLS=true`, `NODE_EXTRA_CA_CERTS`), and proxy vars in `~/.public.fish`.
- **Private interactive Fish overrides**: Store secrets in [fnox](../../mise/references/fnox.md), never at startup, and reserve `0600` `~/.private.fish` for private interactive aliases.
