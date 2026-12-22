---
name: authentication
description: "Reconcile configured provider logins, OAuth scopes, one-off grants, and scoped secrets."
---

# Workstation Authentication

`README.md` lists commands, `dot login --help` owns flags, and [auth-status](auth-status/GUIDE.md) owns cross-provider probes, expiry, and scopes.

Account and workspace isolation live in [isolation](isolation.md).

## Login Order and Bootstrap

### Order and preflight

- **Fixed order**: `dot login` runs `auth.login` (default `[github, gcp, workspace]`) in order GitHub, GCP plus ADC, and Workspace, skipping ready steps and failing closed on unknown state.
- **Preflight probes**: Readiness checks run first in memory (`--check` skips browsers, rejects `--grant`, and fails on forbidden or excess scopes).
- **Interactive OAuth**: Missing logins run OAuth without printing secrets and ignore GCE metadata service accounts.
- **Headless SSH**: Pass `--no-launch-browser` or follow the printed localhost callback hint on remote shells.
- **Git transport**: GitHub pushes over SSH even for HTTPS clones (add keys in [GitHub settings](https://github.com/settings/keys)), while HTTPS fetches reuse `gh` credentials.

### Setup and recovery

- **One-time Workspace project bootstrap**: Enable needed Workspace APIs, then run `gws auth setup --project <id>` once per project before `dot login workspace`.
- **Plaintext `hosts.yml` warning**: If `gh` fell back to insecure `hosts.yml`, unlock Keychain or Secret Service before re-authenticating.

```bash
# one-time Workspace API enablement per GCP project:
gcloud services enable drive.googleapis.com docs.googleapis.com sheets.googleapis.com slides.googleapis.com gmail.googleapis.com calendar-json.googleapis.com chat.googleapis.com people.googleapis.com tasks.googleapis.com --project <id>
# recover from plaintext gh hosts.yml after unlocking the keyring:
gh auth logout && dot login github
```

## Workspace Scopes and One-Off Grants

### Scope limits and policies

- **50-scope hard limit**: Google's consent screen hangs above 50 scopes, so `dot login workspace` bundles the scopes in [`policy.go`](https://github.com/fmind/dot/blob/main/dot/internal/policy/policy.go) and refuses more than 50 total.
- **`auth.workspace.extra_scopes`**: Because `gws` replaces its grant on login, `extra_scopes` appends to the bundled scopes up to 50.
- **Temporary `--grant`**: Pass `--grant <scope>` for one task, then revert with `dot login workspace --force` or `dot login github`.
- **Forbidden scopes**: [`policy.go`](https://github.com/fmind/dot/blob/main/dot/internal/policy/policy.go) blocks enterprise-admin GitHub scopes and overly broad Workspace scopes like `https://mail.google.com/` and `cloud-platform`.

## GCP ADC

### Bundled scopes

- `dot login gcp` requests `GCPADCScopes` from [`policy.go`](https://github.com/fmind/dot/blob/main/dot/internal/policy/policy.go) so BigQuery, Cloud SQL, and logging scopes stay bundled.
- Unset `GOOGLE_APPLICATION_CREDENTIALS` before updating ADC, and rerun `dot login gcp --force` if `gcloud auth login --update-adc` overwrites scopes.

```bash
# probe gcloud and bundled ADC scopes safely:
dot login gcp --check
# re-grant full bundled ADC scope set:
dot login gcp
```

## Scoped Credentials

### `with-secret` contract

- **Isolated injection**: `with-secret NAME [--] COMMAND` reads `NAME` from env first or a non-symlink `0600`/`0400` file under `0700` `~/.config/dot/secrets/` (`<= 64 KiB`), passing it only in child env.
- **Inspection and storage**: See [contracts](contracts.md) for `--check`, `--list`, `--set`, `-j`/`--json`, and exit codes.
- **Vault, Bitwarden, and SonarQube**: Pass `vault login -` and `bw` secrets via stdin or `with-secret`, never `argv` or global env.
- **Retired keys**: Store only keys lacking OAuth, ADC, or Trusted Publishing, noting `with-secret` rejects `UV_PUBLISH_TOKEN`.
- **Optional personal tooling**: Local [Brain Framework](../../bf/SKILL.md) (`bf`) collector credentials live in `0600` files under `0700` `~/.config/bf/credentials/`.

## Commit Signing

### Per-host Ed25519 key

Each machine signs commits and annotated tags with a dedicated passphraseless Ed25519 key (`~/.ssh/id_ed25519_signing`) so agents commit unattended and keys revoke per host. Machines without it commit unsigned (`dot doctor` prints a `WARN` row under `secrets` while exiting `0`).

Provision once (replace `example.com` with your own domain, and `dot login github` drops the temporary signing scope afterward):

```bash
ssh-keygen -t ed25519 -N '' -C "git-signing@example.com" -f ~/.ssh/id_ed25519_signing
dot login github --grant write:ssh_signing_key
gh ssh-key add ~/.ssh/id_ed25519_signing.pub --type signing --title "git signing $(date +%F)"
dot login github
printf '*@example.com namespaces="git" %s\n' "$(cat ~/.ssh/id_ed25519_signing.pub)" >>"$(chezmoi source-path)/dot_config/git/allowed_signers"
chezmoi apply ~/.gitconfig ~/.config/git/allowed_signers ~/.config/git/personal.gitconfig ~/.config/jj/config.toml ~/.config/jj/conf.d/zz-personal.toml
```

Commit [`allowed_signers`](https://github.com/fmind/dot/blob/main/dot_config/git/allowed_signers) for local verification (`git log --show-signature`), then enable [vigilant mode](https://docs.github.com/en/authentication/managing-commit-signature-verification/displaying-verification-statuses-for-all-of-your-commits) in [GitHub keys](https://github.com/settings/keys). To retire a machine while preserving historical verification, append `valid-before="YYYYMMDD"` (`namespaces="git",valid-before="YYYYMMDD"`) and delete its GitHub key.

## Documentation

- [fmind/dot credentials](https://github.com/fmind/dot#credentials)
- [dot policy.go](https://github.com/fmind/dot/blob/main/dot/internal/policy/policy.go)
- [auth-status](auth-status/GUIDE.md)
- [isolation](isolation.md)
- [contracts](contracts.md)
