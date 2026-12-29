# Secondary Provider Auth Probes and Env Overrides

Read-only status checks (check both exit code and parsed fields) and env-var override names.

## Secondary connector probes

| Provider     | Probe                                                                                                                                                       | Recovery                                                 |
| ------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------- |
| Firebase     | `firebase projects:list --non-interactive --json \| jq '.status'`                                                                                           | `firebase login` or `dot login gcp` (ADC fallback)       |
| Hugging Face | `hf auth whoami`                                                                                                                                            | `hf auth login`                                          |
| Kaggle       | `kaggle competitions list --page-size 1 >/dev/null`                                                                                                         | `kaggle auth login`                                      |
| AWS SSO      | `aws sts get-caller-identity --profile <profile> --no-cli-pager`                                                                                            | `aws sso login --profile <profile>`                      |
| Azure        | `az account show --query '{name:name, id:id, tenantId:tenantId, state:state}' -o json --only-show-errors`                                                   | `az login --tenant <tenant-id>`                          |
| Databricks   | `databricks auth profiles`                                                                                                                                  | `databricks auth login --host <url> --profile <profile>` |
| Atlassian    | `acli auth status` / `acli jira auth status` / `acli confluence auth status`                                                                                | `acli auth login`                                        |
| Cloudflare   | `cf -q auth whoami`                                                                                                                                         | `cf auth login --use-keyring`                            |
| Datadog      | `pup auth status --site <site>`                                                                                                                             | `pup auth login --read-only --site <site>`               |
| SonarQube    | `sonar auth status`                                                                                                                                         | `sonar auth login`                                       |
| Vault        | `vault status -format=json; vault token lookup -format=json \| jq '{policies: .data.policies, expire_time: .data.expire_time, renewable: .data.renewable}'` | `vault login -no-print`                                  |
| Bitwarden    | `bw --nointeraction status \| jq '{status, userEmail}'` and `bw --nointeraction unlock --check`                                                             | `bw login` / `bw unlock`                                 |

`bw --nointeraction unlock --check` exits `0` only when the session key is unlocked.

## Env override detection (presence only)

Report only variable names, never values (`gws` also reads ancestor `.env` `GOOGLE_WORKSPACE_CLI_*`):

```bash
for var in \
  GH_TOKEN GITHUB_TOKEN \
  GOOGLE_APPLICATION_CREDENTIALS \
  CLOUDSDK_AUTH_ACCESS_TOKEN CLOUDSDK_AUTH_ACCESS_TOKEN_FILE \
  CLOUDSDK_AUTH_CREDENTIAL_FILE_OVERRIDE \
  CLOUDSDK_AUTH_IMPERSONATE_SERVICE_ACCOUNT CLOUDSDK_CONFIG \
  GOOGLE_WORKSPACE_CLI_CONFIG_DIR GOOGLE_WORKSPACE_CLI_TOKEN \
  GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE GOOGLE_WORKSPACE_PROJECT_ID GWS_PROJECT \
  GEMINI_API_KEY GOOGLE_API_KEY \
  FIREBASE_TOKEN HF_TOKEN HF_TOKEN_PATH KAGGLE_API_TOKEN KAGGLE_KEY \
  AWS_PROFILE AWS_ACCESS_KEY_ID AWS_SESSION_TOKEN \
  AZURE_CLIENT_SECRET AZURE_CONFIG_DIR \
  DATABRICKS_HOST DATABRICKS_TOKEN DATABRICKS_CLIENT_SECRET \
  DD_API_KEY DD_APP_KEY \
  CF_API_TOKEN CLOUDFLARE_API_TOKEN CLOUDFLARE_API_KEY \
  SONAR_TOKEN SONARQUBE_CLI_KEYCHAIN_FILE \
  VAULT_TOKEN BW_SESSION
do
  [ -n "${!var-}" ] && printf '%s is set\n' "$var"
done
```
