---
name: authentication
description: "Reconcile workstation GitHub/GCP Fish logins, Workspace auth, one-off grants, and scoped secrets."
---

# Workstation Authentication

`login-github` and `login-gcp` Fish functions own workstation GitHub and GCP OAuth, per-repo tasks own Workspace auth, [auth-status](auth-status.md) owns probes and expiry, and [isolation](isolation.md) owns account isolation.

## Fish Logins and Bootstrap

- **Idempotent helpers**: Run `login-github` (`hlg`), `login-gcp` (`clog`), or `hl` (both) to skip ready logins and run interactive OAuth only when needed.
- **Read-only checks**: Pass `--check` to exit non-zero without launching a browser when unauthenticated, broken, or holding unexpected scopes.
- **Fail closed on env overrides**: Both helpers refuse ambient `GH_TOKEN`/`GITHUB_TOKEN` or `GOOGLE_APPLICATION_CREDENTIALS`/`CLOUDSDK_AUTH_ACCESS_TOKEN` overrides.
- **Headless SSH**: `login-github` skips `--clipboard` and `login-gcp` auto-adds `--no-launch-browser` on headless SSH sessions. Follow the printed callback URL.
- **Git transport**: GitHub pushes over SSH even for HTTPS clones ([GitHub keys](https://github.com/settings/keys)), while HTTPS fetches reuse `gh`.
- **Plaintext `hosts.yml`**: If `gh` fell back to insecure `hosts.yml`, unlock the keyring and run `gh auth logout && login-github`.
- **Temporary GitHub grants**: Pass `login-github --grant <scope>` once, then revert via `login-github --force` (forbidden enterprise-admin scopes are stripped automatically).

## GCP ADC

- `login-gcp` rejects GCE metadata `.gserviceaccount.com` accounts, validates the local ADC JSON file, and requests canonical Cloud Platform + BigQuery + Logging scopes.
- Unset `GOOGLE_APPLICATION_CREDENTIALS` before updating ADC, and rerun `login-gcp --force` if `gcloud auth login --update-adc` overwrites scopes.

## Google Workspace (`gws`)

- **Per-account ownership**: Keep `gws auth login` inside each repo or brain's own `mise` task (scoped via `GOOGLE_WORKSPACE_CLI_CONFIG_DIR`) rather than a shared workstation login.
- **50-scope hard limit**: Google's consent screen hangs above 50 scopes, so request only the scopes needed by the target project or brain.
- **Workspace bootstrap**: Enable APIs, then run `gws auth setup --project <id>` once before running `gws auth login`.

```bash
gcloud services enable drive.googleapis.com docs.googleapis.com sheets.googleapis.com slides.googleapis.com gmail.googleapis.com calendar-json.googleapis.com chat.googleapis.com people.googleapis.com tasks.googleapis.com --project <id>
```

## Scoped Credentials

Standardize scoped runtime secrets on [fnox](../../mise/references/fnox.md):

- **Isolated injection**: Use `fnox exec --non-interactive --only KEY -- COMMAND` so unrelated secrets never resolve and values pass only to the child process.
- **No raw exports**: Never run `fnox get`, `fnox env`, `fnox export`, or `fnox edit` in agent runs, and keep `~/.config/fnox/` and `fnox.local.toml` human-only.
- **Vault and Bitwarden**: Pass `vault login -` and `bw` secrets via stdin or `fnox exec`, never `argv`.
- **Brain credentials**: Store [bf](../../bf/SKILL.md) credentials in `0600` files under `0700` `~/.config/bf/credentials/`.

## Commit Signing

Each host signs commits and annotated tags with a passphraseless Ed25519 key (`~/.ssh/id_ed25519_signing`).

Dual-account hosts add `~/.ssh/id_ed25519_signing_personal` via `git_personal_signing_key` in `chezmoi.toml`.

```bash
ssh-keygen -t ed25519 -N '' -C "git-signing@example.com" -f ~/.ssh/id_ed25519_signing
login-github --grant write:ssh_signing_key
gh ssh-key add ~/.ssh/id_ed25519_signing.pub --type signing --title "git signing $(date +%F)"
login-github --force
printf '*@example.com namespaces="git" %s\n' "$(cat ~/.ssh/id_ed25519_signing.pub)" >>"$(chezmoi source-path)/dot_config/git/allowed_signers"
chezmoi apply ~/.gitconfig ~/.config/git/allowed_signers ~/.config/git/personal.gitconfig
```

Commit [`allowed_signers`](https://github.com/fmind/dot/blob/main/dot_config/git/allowed_signers), enable [vigilant mode](https://docs.github.com/en/authentication/managing-commit-signature-verification/displaying-verification-statuses-for-all-of-your-commits), and retire hosts with `valid-before="YYYYMMDD"`.
