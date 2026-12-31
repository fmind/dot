---
name: isolation
description: "Isolate customer accounts, Git identity, local Fish overrides, and agent workspace access."
---

# Customer Overrides and Isolation

Keep client identities, tokens, CA certificates, host-local tools, and workspace trust boundaries separate from personal defaults.

[authentication](authentication.md) owns provider logins, signing keys, OAuth scopes, and [fnox](../../mise/references/fnox.md) scoped secrets, and [workstation-hosts](../../agent-harnesses/references/workstation-hosts.md) owns Antigravity `permissions.deny`.

## Host-local override files

- **Strict multi-tenant isolation**: Use a separate OS user, container, or `$HOME` when accounts must never share local caches.
- **Git corporate defaults (`~/.config/git/config.local`)**: Store corporate Git identity and host-local `gpg.ssh.allowedSignersFile` here (`personal.gitconfig` restores personal identity and signing state in `~/.local/share/chezmoi` and `~/fmind/`).
- **Host-local tools (`~/.config/mise/config.local.toml`)**: Add machine-specific or client-only CLIs outside global dotfiles.
- **Dot workspace lists (`~/.config/dot.yaml`)**: Configure host `pull.directories` (globs supported), `trust.github_owners`, and `privacy.deny_tokens`.
- **Fish overrides (`~/.public.fish` / `0600` `~/.private.fish`)**: Put local aliases, CA vars (`SSL_CERT_FILE`, `UV_NATIVE_TLS=true`, `NODE_EXTRA_CA_CERTS`), and proxy vars in `~/.public.fish`, reserving `~/.private.fish` for private interactive aliases (never secrets).
