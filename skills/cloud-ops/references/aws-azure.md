---
name: aws-azure
description: "Operate AWS (aws) and Azure (az) accounts, IAM/Entra, SSO/OIDC, storage, and compute safely."
---

# AWS and Azure CLI Guardrails

Follow shared install, scoping, and mutation rules in [cloud-ops](../SKILL.md).

## AWS (`awscli`)

- **Auth and identity**: Use `aws sso login` or `aws login` (`--remote` headless) instead of static keys, verify `aws sts get-caller-identity`, and pass `--profile` and `--region` on every call.
- **Client-side `--query`**: Pair with `--max-items`, keep `NextToken`, pass `--no-cli-pager --cli-error-format json`, and report `AccessDeniedException` without escalating IAM.
- **Disable toolkit hints**: `fmind/dot` exports `AWS_CLI_AGENT_TOOLKIT_HINT_DISABLED=true`, so set it on unconfigured hosts and never run `aws configure agent-toolkit --yes`.
- **Official skills**: Inspect [AWS Agent Toolkit](https://docs.aws.amazon.com/agent-toolkit/latest/userguide/) via `aws agent-toolkit list-available-skills` and vet per [vendor-skills](../../agent-harnesses/references/vendor-skills.md).

## Azure (`azure-cli`)

- **Auth and identity**: Authenticate with MFA (`--use-device-code` headless) or CI OIDC Workload Identity, verify `az account show`, and pass `--subscription <id>` on every call.
- **Client-side `--query`**: Pair with Azure Resource Graph `limit` or server filters, and flag capped inventory results as partial.
- **Telemetry and credential safety**: `fmind/dot` exports `AZURE_CORE_COLLECT_TELEMETRY=false` (pass `--only-show-errors`).
- Never run `az account get-access-token`, `az keyvault secret show`, `az storage account keys list`, or `az acr credential show`.

## Documentation

- [AWS CLI User Guide](https://docs.aws.amazon.com/cli/latest/userguide/)
- [Azure CLI docs](https://learn.microsoft.com/en-us/cli/azure/)
- [infra/opentofu](../../infra/references/opentofu/GUIDE.md)
- [auth-status](../../dot-cli/references/auth-status/GUIDE.md)
