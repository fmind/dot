---
name: authentication
description: "Reconcile configured provider logins, OAuth scopes, one-off grants, and scoped secrets."
---

# Workstation Authentication

`README.md` lists commands, `dot login --help` owns flags, [auth-status](auth-status.md) owns probes and expiry, and [isolation](isolation.md) owns account isolation.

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
- **Extra scopes**: Set `auth.workspace.extra_scopes` for persistent additions.
- **Temporary grants**: Pass `--grant <scope>` once, then revert via `dot login workspace --force` or `dot login github`.
- **Forbidden scopes**: [`policy.go`](https://github.com/fmind/dot/blob/main/dot/internal/policy/policy.go) blocks high-risk enterprise-admin GitHub and over-broad Workspace scopes.

## GCP ADC

- `dot login gcp` requests the bundled ADC scopes from [`policy.go`](https://github.com/fmind/dot/blob/main/dot/internal/policy/policy.go).
- Unset `GOOGLE_APPLICATION_CREDENTIALS` before updating ADC, and rerun `dot login gcp --force` if `gcloud auth login --update-adc` overwrites scopes.

## Scoped Credentials

Standardize scoped runtime secrets on [fnox](../../mise/references/fnox.md):

- **Isolated injection**: Use `fnox exec --non-interactive --only KEY -- COMMAND` so unrelated secrets never resolve and values pass only to the child process.
- **No raw exports**: Never run `fnox get`, `fnox env`, `fnox export`, or `fnox edit` in agent runs, and keep `~/.config/fnox/` and `fnox.local.toml` human-only.
- **Legacy `dot secret` (retiring)**: Keep `dot secret exec NAME -- COMMAND` (`~/.config/dot/secrets/`, `0600`/`0400` in `0700`, `<= 64 KiB`) only for unmigrated keys until retirement.
- **Vault and Bitwarden**: Pass `vault login -` and `bw` secrets via stdin or `fnox exec`, never `argv`.
- **Brain credentials**: Store [bf](../../bf/SKILL.md) credentials in `0600` files under `0700` `~/.config/bf/credentials/`.

## Commit Signing

Each host signs commits and annotated tags with a passphraseless Ed25519 key (`~/.ssh/id_ed25519_signing`).

Dual-account hosts add `~/.ssh/id_ed25519_signing_personal` via `git_personal_signing_key` in `chezmoi.toml`.

```bash
ssh-keygen -t ed25519 -N '' -C "git-signing@example.com" -f ~/.ssh/id_ed25519_signing
dot login github --grant write:ssh_signing_key
gh ssh-key add ~/.ssh/id_ed25519_signing.pub --type signing --title "git signing $(date +%F)"
dot login github
printf '*@example.com namespaces="git" %s\n' "$(cat ~/.ssh/id_ed25519_signing.pub)" >>"$(chezmoi source-path)/dot_config/git/allowed_signers"
chezmoi apply ~/.gitconfig ~/.config/git/allowed_signers ~/.config/git/personal.gitconfig
```

Commit [`allowed_signers`](https://github.com/fmind/dot/blob/main/dot_config/git/allowed_signers), enable [vigilant mode](https://docs.github.com/en/authentication/managing-commit-signature-verification/displaying-verification-statuses-for-all-of-your-commits), and retire hosts with `valid-before="YYYYMMDD"`.
