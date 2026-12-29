---
name: isolation
description: "Isolate customer accounts, Git identity, local Fish overrides, and agent workspace access."
---

# Customer Overrides and Isolation

Keep client identities, tokens, CA certificates, and workspace trust boundaries separate from personal defaults.

[authentication](authentication.md) owns provider logins, OAuth scopes, and `dot secret`.

## Identity and Tokens

### Git and Hugging Face

- **Hugging Face**: `HF_TOKEN` overrides the stored token file, and `HF_TOKEN_PATH` selects an alternate file.
- **Strict multi-tenant isolation**: Use a separate OS user, container, or `$HOME` when accounts must never share local caches.
- **Git corporate defaults**: Put corporate defaults and a host-local `gpg.ssh.allowedSignersFile` in unmanaged `~/.config/git/config.local`.
- **Personal repo overrides**: `personal.gitconfig` restores personal identity, `allowed_signers`, and signing state in `~/.local/share/chezmoi` and `~/fmind/`.
- **Dual-account signing keys**: Set `git_personal_signing_key` in `~/.config/chezmoi/chezmoi.toml` because GitHub forbids reusing one key across accounts.

## Workspace and Shell Overrides

### Agent and Fish boundaries

- **Dot workspace lists**: Set host `pull.directories` and `trust.github_owners` in unmanaged `~/.config/dot.yaml`.
- **Antigravity tightening**: Narrowed `allowNonWorkspaceAccess`, `toolPermission`, `model`, and `userSettings.*` values in Antigravity settings survive `apply`.
- **Secret-path denies**: Managed Antigravity `deny` rules keep credential files human-only while leaving commands unobstructed.
- **Non-secret Fish overrides**: Put local aliases, CA vars (`SSL_CERT_FILE`, `UV_NATIVE_TLS=true`, `NODE_EXTRA_CA_CERTS`), and proxy vars in `~/.public.fish`.
- **Private interactive Fish overrides**: Store secrets in `dot secret`, never at startup, and reserve `0600` `~/.private.fish` for private interactive aliases.
