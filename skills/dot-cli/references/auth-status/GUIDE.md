---
name: auth-status
description: "Check CLI/ADC logins: expiry, scopes, re-login commands."
---

# Auth Status

Check login state, scopes, and expiry with read-only probes, then give the user exact interactive re-login commands. `dot doctor --deep` probes core workstation auth. [dot-cli authentication](../authentication.md) owns policy and scopes, and each connector skill owns account selection.

## Workflow

1. **Run core probes** (`condition` separates `unauthenticated`, `broken`, and plaintext `hosts.yml` `insecure` without exposing tokens):

   ```bash
   dot doctor --deep --json | jq -c '.checks[] | select(.group == "auth") | {name, status, condition, details}'
   ```

1. **Check granted scopes** ([`policy.yaml`](https://github.com/fmind/dot/blob/main/dot/src/fmind_dot/policy.yaml) `{github.scopes,workspace.scope_suffixes,gcp.adc_scope_suffixes}` plus `~/.config/dot.yaml` `auth.workspace.extra_scopes`): run `gh auth status --active --hostname github.com` and `gws auth status | jq '{user, token_valid, has_refresh_token, scopes}'`. Report missing or excess grants via `dot login github`, `gh auth refresh -h github.com --remove-scopes <scopes>`, or `dot login workspace --force`.
1. **Probe secondary connectors & env overrides**: run only relevant non-interactive read probes and check presence-only env overrides listed in [providers](providers.md).
1. **Report only provider-exposed expiry**: read `jq -r 'select(has("accessToken")) | .expiresAt' ~/.aws/sso/cache/*.json` for AWS SSO and `.data.expire_time` for Vault. Otherwise, report `"unknown"`.
1. **Hand off**: list account, status, scope gaps, expiry, and interactive `! <command>` per provider, preferring `dot login` (`github|workspace|gcp`) over raw native commands so bundled BigQuery/logging ADC scopes stay intact ([GCP ADC](../authentication.md#gcp-adc)). Re-probe only failed items.

## Gotchas

- **Never print secrets**: forbid `print-access-token`, `gh auth token`, `gws auth export`, `databricks auth token`, `hf auth token`, `kaggle auth print-access-token`, `kaggle config view`, `aws configure export-credentials`, `vault print token`, unfiltered `vault token lookup` (exposes `.data.id`), `bw get`, `bw unlock --raw`, reading `~/.sonar/sonarqube-cli/tokens.json`, `~/.config/configstore/firebase-tools.json`, or `~/.config/pup/`, dumping Cloudflare config tokens, and `--show-token`.
- **Exit 0 or 2 nuances**: `gh auth status --json` can exit 0 on auth failure (inspect JSON/stderr). `vault status -format=json` exits `2` when sealed (not unauthenticated). Pass `bw --nointeraction` so Bitwarden never hangs on a TTY prompt.
- **Strictly read-only**: logging in, switching accounts, changing scopes, or editing `dot` config requires user action.

## Documentation

- [Provider probes & env overrides](providers.md) · [gh auth status](https://cli.github.com/manual/gh_auth_status) · [gcloud auth](https://docs.cloud.google.com/sdk/gcloud/reference/auth) · [AWS SSO](https://docs.aws.amazon.com/cli/latest/userguide/cli-configure-sso.html)
- Companion skills: [dot-cli](../../SKILL.md), [gcloud](../../../gcloud/SKILL.md), [github](../../../github/SKILL.md), [gws](../../../gws/SKILL.md), [pup](../../../cloud-ops/references/pup.md), [cf](../../../cloud-ops/references/cf.md).
