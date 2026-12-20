---
name: authentication
description: "Reconcile configured provider logins, OAuth scopes, one-off grants, and scoped secrets."
---

# Workstation Authentication

[README](https://github.com/fmind/dot#authentication--logins) lists commands and `dot login --help` owns flags. [auth-status](auth-status/GUIDE.md) owns cross-provider probes, expiry, and scopes.

## Login Order & Bootstrap

- **Fixed order**: `dot login` runs `auth.login` (default `[github, gcp, workspace]`) in order GitHub -> GCP + ADC -> Workspace, skipping ready steps and failing closed on unknown state.
- **Preflight and OAuth**: Readiness probes run first in memory (`--check` skips browsers, rejects `--grant`, and fails on forbidden or excess scopes). Missing logins run interactive OAuth (copying GitHub device codes) without printing secrets. On GCE VMs, probes ignore metadata service accounts (`*.gserviceaccount.com`) and require user ADC, while over headless SSH `gcp` passes `--no-launch-browser` and `workspace` prints a localhost `curl` callback hint.
- **One-time Workspace project bootstrap**: Enable needed Workspace APIs, then run `gws auth setup --project <id>` once per project before `dot login workspace`.
- **Plaintext `hosts.yml` warning**: If `gh` fell back to insecure `hosts.yml`, unlock macOS Keychain or Linux Secret Service (`login` or `default`), then run `gh auth logout && dot login github`.

```bash
# one-time Workspace API enablement per GCP project:
gcloud services enable drive.googleapis.com docs.googleapis.com sheets.googleapis.com slides.googleapis.com gmail.googleapis.com calendar-json.googleapis.com chat.googleapis.com people.googleapis.com tasks.googleapis.com --project <id>
```

## Workspace scopes & one-off grants

- **50-scope hard limit**: Google's consent screen hangs above 50 scopes, so `dot login workspace` bundles the collaboration, Apps Script, and Pub/Sub scopes in [`policy.go`](https://github.com/fmind/dot/blob/main/dot/internal/policy/policy.go) and refuses > 50 total.
- **`auth.workspace.extra_scopes`**: Because `gws` replaces its grant on login, `extra_scopes` appends to the bundled Workspace scopes up to 50.
- **Temporary `--grant`**: Pass `--grant <scope>` for one task, then revert (`dot login workspace --force` or `dot login github`). Safe one-offs include GitHub (`write:ssh_signing_key`, `write:packages`, `write:org`) and Workspace (Admin Directory, Chrome, Vault, Analytics).
- **Forbidden scopes**: [`policy.go`](https://github.com/fmind/dot/blob/main/dot/internal/policy/policy.go) blocks enterprise-admin GitHub scopes and overly broad or incompatible Workspace scopes (such as `https://mail.google.com/` and `cloud-platform`, which `gcloud` IAM owns) across config, `--grant`, and readiness checks.

## GCP ADC

`dot login gcp` requests `GCPADCScopeSuffixes` from [`policy.go`](https://github.com/fmind/dot/blob/main/dot/internal/policy/policy.go) so BigQuery, Cloud SQL, and logging scopes stay bundled. Unset `GOOGLE_APPLICATION_CREDENTIALS` before updating ADC, and rerun `dot login gcp --force` if `gcloud auth login --update-adc` overwrites scopes.

```bash
dot login gcp --check                    # probe gcloud + bundled ADC scopes safely
dot login gcp                            # re-grant full bundled ADC scope set
```

## Customer overrides and isolation

- **Hugging Face**: `HF_TOKEN` overrides the stored token file, and `HF_TOKEN_PATH` selects an alternate file. For strict multi-tenant isolation, use a separate OS user, container, or `$HOME`.
- **Git identity and signing (untracked outside `fmind/dot`)**: Put corporate defaults and a host-local `gpg.ssh.allowedSignersFile` in unmanaged `~/.config/git/config.local`. `personal.gitconfig` restores personal `email`, `name`, `allowed_signers`, and signing state in `~/.local/share/chezmoi` and `~/fmind/` (set optional `git_personal_name` and `git_personal_signing_key` in `chezmoi.toml` if needed).
- **Workspace isolation**: Set host `pull.directories` and `trust.github_owners` in `~/.config/dot.yaml`. Tightened non-workspace keys in `~/.gemini/antigravity-cli/settings.json` (`allowNonWorkspaceAccess: false`) and `~/.gemini/config/config.json` (`userSettings.allowAgentAccessNonWorkspaceFiles: false`, `userSettings.nonWorkspaceFileAccessPolicy`) survive `apply`, while `configs/antigravity-remote.json` keeps managed presets.
- **Local Fish config**: Put non-secret machine-local aliases, functions, corporate CA (`SSL_CERT_FILE`, `UV_NATIVE_TLS=true`, `NODE_EXTRA_CA_CERTS`), and proxy vars in `~/.public.fish`, and keep personal secrets or PATs in `0600` `~/.private.fish` (sourced after `~/.public.fish`).

## Scoped credentials

- **`with-secret NAME [--] COMMAND ...`**: Reads `NAME` from env first, else a non-symlink `0600`/`0400` file (`<= 64 KiB`, `O_NOFOLLOW` in `0700` `~/.config/dot/secrets/`), then runs `execve` with `NAME` only in child env (zero `argv` exposure, no personal fallback). `--check NAME [NAME...]` verifies presence and permissions, `--list` inspects stored names and modes without reading contents (both accept `-j`/`--json` for `dot.secret/v1` and `--no-color`), and `--set NAME` prompts via hidden TTY input (failing closed when non-interactive) and writes `0600` atomically.
- **Vault, Bitwarden, and SonarQube**: Pass `vault login -` and `bw` secrets via stdin or `with-secret`, never `argv` or global env. SonarQube stores tokens in `~/.sonar/sonarqube-cli/tokens.json` (`0600` via `SONARQUBE_CLI_KEYCHAIN_FILE`).
- **Managed vs retired keys**: Store only keys that still lack OAuth, ADC, or Trusted Publishing (such as `INOREADER_APP_KEY`), noting `with-secret` rejects `UV_PUBLISH_TOKEN` because PyPI uses Trusted Publishing.
