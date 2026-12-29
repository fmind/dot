---
name: authentication
description: "Reconcile configured provider logins, OAuth scopes, one-off grants, and scoped secrets."
---

# Workstation Authentication

`README.md` lists commands, `dot login --help` owns flags, [auth-status](auth-status/GUIDE.md) owns probes and expiry, and [isolation](isolation.md) owns account isolation.

## Login Order and Bootstrap

- **Fixed order**: `dot login` runs `auth.login` (default `[github, gcp, workspace]`), skipping ready steps and failing closed on unknown state.
- **Preflight probes**: Readiness checks run in memory (`--check` skips browsers, rejects `--grant`, and fails on forbidden or excess scopes).
- **Interactive OAuth**: Missing logins run OAuth without printing secrets and ignore GCE metadata service accounts.
- **Headless SSH**: `dot login gcp` auto-adds `--no-launch-browser` on headless SSH (`dot login` has no such flag). Follow the printed callback URL.
- **Git transport**: GitHub pushes over SSH even for HTTPS clones ([GitHub keys](https://github.com/settings/keys)), while HTTPS fetches reuse `gh`.
- **Workspace bootstrap**: Enable APIs, then run `gws auth setup --project <id>` once before `dot login workspace`.
- **Plaintext `hosts.yml`**: If `gh` fell back to insecure `hosts.yml`, unlock the keyring and run `gh auth logout && dot login github`.

```bash
gcloud services enable drive.googleapis.com docs.googleapis.com sheets.googleapis.com slides.googleapis.com gmail.googleapis.com calendar-json.googleapis.com chat.googleapis.com people.googleapis.com tasks.googleapis.com --project <id>
```

## Workspace Scopes and One-Off Grants

- **50-scope hard limit**: Google's consent screen hangs above 50 scopes, so `dot login workspace` bundles [`policy.go`](https://github.com/fmind/dot/blob/main/dot/internal/policy/policy.go) scopes and rejects >50 total.
- **Extra and temporary scopes**: Set `auth.workspace.extra_scopes` for persistent additions, or pass `--grant <scope>` once and revert via `dot login workspace --force` or `dot login github`.
- **Forbidden scopes**: [`policy.go`](https://github.com/fmind/dot/blob/main/dot/internal/policy/policy.go) blocks enterprise-admin GitHub scopes, `https://mail.google.com/`, `cloud-platform`, and `gmail.settings.sharing`.

## GCP ADC

- `dot login gcp` requests `GCPADCScopes` from [`policy.go`](https://github.com/fmind/dot/blob/main/dot/internal/policy/policy.go) to keep BigQuery, Cloud SQL, and logging scopes bundled.
- Unset `GOOGLE_APPLICATION_CREDENTIALS` before updating ADC, and rerun `dot login gcp --force` if `gcloud auth login --update-adc` overwrites scopes.

## Scoped Credentials

Use `dot secret` for scoped runtime secrets:

- **Isolated injection**: `dot secret exec NAME [NAME...] -- COMMAND` (or single `NAME COMMAND`) reads each secret from env first or a non-symlink `0600`/`0400` file under `0700` `~/.config/dot/secrets/` (`<= 64 KiB`).
- **Child-only scope**: Secret values are passed only to the child process.
- **Subcommands and codes**: See [contracts](contracts.md) for `check`, `delete`, `exec`, `list`, `set`, `-j`/`--json`, and exit codes (`dot secret` rejects `UV_PUBLISH_TOKEN`).
- **Vault, Bitwarden, and `bf`**: Pass `vault login -` and `bw` secrets via stdin or `dot secret`, never `argv`. [bf](../../bf/SKILL.md) credentials live in `0600` files under `0700` `~/.config/bf/credentials/`.

## Commit Signing

Each host signs commits and annotated tags with a passphraseless Ed25519 key (`~/.ssh/id_ed25519_signing`). Dual-account hosts add `~/.ssh/id_ed25519_signing_personal` via `git_personal_signing_key` in `chezmoi.toml`.

```bash
ssh-keygen -t ed25519 -N '' -C "git-signing@example.com" -f ~/.ssh/id_ed25519_signing
dot login github --grant write:ssh_signing_key
gh ssh-key add ~/.ssh/id_ed25519_signing.pub --type signing --title "git signing $(date +%F)"
dot login github
printf '*@example.com namespaces="git" %s\n' "$(cat ~/.ssh/id_ed25519_signing.pub)" >>"$(chezmoi source-path)/dot_config/git/allowed_signers"
chezmoi apply ~/.gitconfig ~/.config/git/allowed_signers ~/.config/git/personal.gitconfig
```

Commit [`allowed_signers`](https://github.com/fmind/dot/blob/main/dot_config/git/allowed_signers), enable [vigilant mode](https://docs.github.com/en/authentication/managing-commit-signature-verification/displaying-verification-statuses-for-all-of-your-commits), and retire hosts with `valid-before="YYYYMMDD"`.

## Documentation

- [fmind/dot credentials](https://github.com/fmind/dot#credentials)
- [dot policy.go](https://github.com/fmind/dot/blob/main/dot/internal/policy/policy.go)
- [auth-status](auth-status/GUIDE.md)
- [contracts](contracts.md)
