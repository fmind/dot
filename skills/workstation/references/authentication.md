---
name: authentication
description: "Check CLI/ADC auth status and scopes, run Fish logins, repo-local Workspace auth, one-off grants, and scoped secrets."
---

# Workstation Authentication & Auth Probes

Simple Fish aliases (`login-github`, `login-gcp`) cover basic workstation OAuth, per-repo or brain tasks own scope-managed and Workspace logins, and [isolation](isolation.md) owns account isolation.

## Read-only status probes & redaction

- **Compare live grants**: Inspect active scopes (`gh auth status --active`, `gcloud auth list`, `gws auth status`), report presence-only env overrides without values, and hand off interactive `! <command>` steps without mutating auth silently.
- **Check expiry selectively**: Read expiry only where providers expose it (AWS SSO cache `~/.aws/sso/cache/*.json` `.expiresAt` or filtered Vault lookup), reporting `"unknown"` elsewhere.
- **Never dump CLI tokens**: Forbid `print-access-token`, `gh auth token`, `gws auth export`, `az account get-access-token`, `databricks auth token`, `aws configure export-credentials`, `--show-token`, and `--sensitive`.
- **Never dump vault or file secrets**: Forbid `vault print token`, unfiltered `vault token lookup`, `bw get`, `bw unlock --raw`, reading raw token files, and `fnox` export commands per [fnox](../../mise/references/fnox.md).
- **Probe quirks**: Omit `--json` on `gh auth status` for exit-code gating (it can exit `0` on failure), note `vault status -format=json` exits `2` when sealed (distinct from error `1`), and pass `bw --nointeraction` to avoid TTY hangs.

## Fish logins and bootstrap

- **Simple Fish aliases**: Run `login-github` (`ga`, `gh auth login --hostname github.com --web`), `login-gcp` (`ca`, `gcloud auth login --update-adc`), or `hl` (both) for quick interactive sign-in.
- **Scope-managed logins**: Keep custom scope lists, idempotent checks, and multi-provider policies inside the owning repository or brain `mise` tasks rather than global shell config.
- **Avoid env overrides**: Unset ambient `GH_TOKEN`/`GITHUB_TOKEN` or `GOOGLE_APPLICATION_CREDENTIALS`/`CLOUDSDK_AUTH_ACCESS_TOKEN` before interactive OAuth logins.
- **Headless SSH**: Pass `--no-launch-browser` to `gcloud auth` on headless SSH sessions and follow the printed callback URL.
- **Git transport**: GitHub pushes over SSH even for HTTPS clones ([GitHub keys](https://github.com/settings/keys)), while HTTPS fetches reuse `gh`.
- **Plaintext `hosts.yml`**: If `gh` fell back to insecure `hosts.yml`, unlock the keyring and run `gh auth logout && login-github`.
- **Temporary GitHub grants**: Add a one-off scope with `gh auth refresh --hostname github.com --scopes <scope>`, then drop it with `--remove-scopes <scope>` or rerun the owning repo's auth task.

## GCP ADC & Google Workspace (`gws`)

- **ADC user binding**: Keep ADC bound to an interactive user account rather than a GCE metadata `.gserviceaccount.com` account, and unset `GOOGLE_APPLICATION_CREDENTIALS` before updates.
- **ADC scope recovery**: Rerun `gcloud auth application-default login` if `gcloud auth login --update-adc` overwrites ADC scopes.
- **Per-account `gws` ownership**: Keep `gws auth login` inside each repo or brain's own `mise` task (scoped via `GOOGLE_WORKSPACE_CLI_CONFIG_DIR`) rather than a shared workstation login.
- **macOS keyring trade-off**: Global macOS config sets `GOOGLE_WORKSPACE_CLI_KEYRING_BACKEND=file` to avoid Keychain partition prompts after mise upgrades, so keep `GOOGLE_WORKSPACE_CLI_CONFIG_DIR` out of synced or backed-up folders with `0700`/`0600` permissions.
- **50-scope hard limit**: Google's consent screen hangs above 50 scopes, so request only needed scopes, enabling APIs and running `gws auth setup --project <id>` once before `gws auth login`.

```bash
gcloud services enable drive.googleapis.com docs.googleapis.com sheets.googleapis.com slides.googleapis.com gmail.googleapis.com calendar-json.googleapis.com chat.googleapis.com people.googleapis.com tasks.googleapis.com --project <id>
```

## Scoped credentials

- **Isolated injection**: Standardize runtime secrets on [fnox](../../mise/references/fnox.md) (`fnox exec --non-interactive --only KEY -- COMMAND`), keeping `~/.config/fnox/age.txt` and `fnox.local.toml` human-only.
- **Fine-grained GitHub PATs**: For cross-repo release dispatches (such as `WORKFLOW_DISPATCH_TOKEN`), create one fine-grained PAT scoped strictly to the receiving tap repos with Actions read/write only, stored in GitHub release environment secrets rather than workstation env.
- **Vault, Bitwarden, and Brain**: Pass `vault login -` and `bw` secrets via stdin or `fnox exec` (never `argv`), and store [bf](../../bf/SKILL.md) credentials in `0600` files under `0700` `~/.config/bf/credentials/`.

## Commit signing

Each host signs commits and annotated tags with a passphraseless Ed25519 key (`~/.ssh/id_ed25519_signing`). Dual-account hosts add `~/.ssh/id_ed25519_signing_personal` via `git_personal_signing_key` in `chezmoi.toml`.

```bash
ssh-keygen -t ed25519 -N '' -C "git-signing@example.com" -f ~/.ssh/id_ed25519_signing
gh auth refresh --hostname github.com --scopes write:ssh_signing_key
gh ssh-key add ~/.ssh/id_ed25519_signing.pub --type signing --title "git signing $(date +%F)"
gh auth refresh --hostname github.com --remove-scopes write:ssh_signing_key
printf '*@example.com namespaces="git" %s\n' "$(cat ~/.ssh/id_ed25519_signing.pub)" >>"$(chezmoi source-path)/dot_config/git/allowed_signers"
chezmoi apply ~/.gitconfig ~/.config/git/allowed_signers ~/.config/git/personal.gitconfig
```

Commit [`allowed_signers`](https://github.com/fmind/dot/blob/main/dot_config/git/allowed_signers), enable [vigilant mode](https://docs.github.com/en/authentication/managing-commit-signature-verification/displaying-verification-statuses-for-all-of-your-commits), and retire hosts with `valid-before="YYYYMMDD"`.
