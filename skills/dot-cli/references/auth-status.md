---
name: auth-status
description: "Check CLI/ADC logins: expiry, scopes, re-login commands."
---

# Auth Status

Check login state, scopes, and expiry with read-only probes, then give the user exact interactive re-login commands.

[authentication](authentication.md) owns login helpers and scopes, and each connector skill owns account selection.

## Workflow

### 1. Run core workstation probes

- Check GitHub and GCP state via `login-github --check` and `login-gcp --check` (or native CLIs directly) without exposing tokens.

```bash
fish -c 'login-github --check; login-gcp --check'
gh auth status --active
gcloud auth list
gws auth status
```

### 2. Check granted scopes and expiry

- Compare live grants (`gh auth status --active`, `gws auth status`) against expected scopes for the target account or brain.
- Read expiry only where providers expose it (AWS SSO cache `~/.aws/sso/cache/*.json` `.expiresAt` or filtered Vault lookup), reporting `"unknown"` elsewhere.
- Check relevant secondary CLIs (`aws sts get-caller-identity`, `az account show`) read-only.
- Report presence-only env overrides without printing values.

### 3. Hand off remediation commands

- Report account, status, scope gaps, expiry, and interactive `! <command>` per provider.
- Prefer `login-github`, `login-gcp`, or the target repo's `gws` auth task over raw commands so canonical scopes stay intact per [GCP ADC](authentication.md#gcp-adc).

## Gotchas

### Secret redaction

- **Never print CLI tokens or API keys**: Forbid `print-access-token`, `gh auth token`, `gws auth export`, and `az account get-access-token`.
- **Never export credentials**: Also forbid `databricks auth token`, `aws configure export-credentials`, `--show-token`, and `--sensitive`.
- **Never dump secret managers**: Forbid `fnox get`, `fnox env`, `fnox export`, `fnox edit`, `vault print token`, unfiltered `vault token lookup`, `bw get`, and `bw unlock --raw`.
- **Never dump token files**: Forbid reading raw credential files.

### Probe behavior

- **`gh` exit `0` quirk**: Omit `--json` for exit-code gating, or inspect both stdout and stderr because it can exit `0` on auth failure.
- **`vault` exit `2` quirk**: `vault status -format=json` exits `2` when sealed, distinct from unauthenticated or error exit `1`.
- **`bw` TTY prompt quirk**: Pass `bw --nointeraction` so Bitwarden never hangs on a TTY prompt.
- **Strictly read-only**: Logging in, switching accounts, or changing scopes requires user action.
