---
name: auth-status
description: "Check CLI/ADC logins: expiry, scopes, re-login commands."
---

# Auth Status

Check login state, scopes, and expiry with read-only probes, then give the user exact interactive re-login commands.

`dot doctor --deep` probes core workstation auth, [dot-cli authentication](../authentication.md) owns policy and scopes, and each connector skill owns account selection.

## Workflow

### 1. Run core workstation probes

- Inspect `condition`, which separates `unauthenticated`, `broken`, and plaintext `hosts.yml` `insecure` states without exposing tokens.

```bash
dot doctor --deep --json | jq -c '.checks[] | select(.group == "auth") | {name, status, condition, details}'
```

### 2. Check granted scopes against policy

- Compare live grants against [`policy.go`](https://github.com/fmind/dot/blob/main/dot/internal/policy/policy.go) (`GitHubScopes`, `WorkspaceScopes`, `GCPADCScopes`) and `~/.config/dot.yaml` (`auth.workspace.extra_scopes`).
- Report missing or excess grants with exact remediation commands (`dot login github`, `gh auth refresh -h github.com --remove-scopes <scopes>`, or `dot login workspace --force`).

```bash
gh auth status --active --hostname github.com
gws auth status | jq '{user, token_valid, has_refresh_token, scopes}'
```

### 3. Probe secondary connectors and env overrides

- Run only relevant non-interactive read probes and check presence-only env overrides listed in [providers](providers.md).

### 4. Report only provider-exposed expiry

- Read expiry timestamps where providers expose them (AWS SSO cache and Vault lookup), and report `"unknown"` for all other providers.

```bash
# AWS SSO expiry:
jq -r 'select(has("accessToken")) | .expiresAt' ~/.aws/sso/cache/*.json
# Vault expiry: read .data.expire_time from filtered lookup output
```

### 5. Hand off remediation commands

- Report account, status, scope gaps, expiry, and interactive `! <command>` per provider.
- Prefer `dot login` for `github`, `workspace`, or `gcp` over raw native commands so bundled BigQuery and logging ADC scopes stay intact per [GCP ADC](../authentication.md#gcp-adc).
- Re-probe only failed items after remediation.

## Gotchas

### Secret redaction

- **Never print secrets**: Forbid `print-access-token`, `gh auth token`, `gws auth export`, `databricks auth token`, `databricks auth describe --sensitive`, `hf auth token`, `kaggle auth print-access-token`, `kaggle config view`, `aws configure export-credentials`, `pup auth token`, `pup api-keys`, `pup app-keys`, and `--show-token`.
- **Never dump secret managers or token files**: Forbid `vault print token`, unfiltered `vault token lookup` (exposes `.data.id`), `bw get`, `bw unlock --raw`, and reading `~/.sonar/sonarqube-cli/tokens.json`, `~/.config/configstore/firebase-tools.json`, `~/.config/pup/`, or Cloudflare config tokens.

### Probe behavior

- **`gh` exit `0` quirk**: `gh auth status --json` can exit `0` on auth failure, so inspect both JSON output and stderr.
- **`vault` exit `2` quirk**: `vault status -format=json` exits `2` when sealed, which differs from unauthenticated or error exit `1`.
- **`bw` TTY prompt quirk**: Pass `bw --nointeraction` so Bitwarden never hangs on a TTY prompt.
- **Strictly read-only**: Logging in, switching accounts, changing scopes, or editing `dot` config requires user action.

## Documentation

- [Provider probes and env overrides](providers.md)
- [gh auth status](https://cli.github.com/manual/gh_auth_status)
- [gcloud auth](https://docs.cloud.google.com/sdk/gcloud/reference/auth)
- [AWS SSO](https://docs.aws.amazon.com/cli/latest/userguide/cli-configure-sso.html)
- [dot-cli](../../SKILL.md)
- [gcloud](../../../gcloud/SKILL.md)
- [github](../../../github/SKILL.md)
- [gws](../../../gws/SKILL.md)
- [pup](../../../cloud-ops/references/pup.md)
- [cf](../../../cloud-ops/references/cf.md)
