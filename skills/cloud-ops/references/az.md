---
name: az
description: "Operate Azure subscriptions, Entra ID, AKS, Key Vault, and AI Foundry via az."
---

# Azure CLI Guardrails

Pin `azure-cli` per project via `mise use --pin azure-cli` (not installed globally in `fmind/dot`).

## Auth and Scoping

- **Confirm tenant and subscription**: Authenticate with MFA (`--use-device-code` headless) or CI OIDC Workload Identity, verify `az account show`, and pass `--subscription <id>` on every call.
- **Gate mutations**: Require explicit approval before RBAC or Entra ID assignments, Key Vault policy edits, AKS, network, or firewall changes, and deletions.

## Gotchas

- **`--query` filters client-side**: Pair with Azure Resource Graph `limit` or server filters, and flag capped inventory results as partial.
- **Disable telemetry and noise**: Export `AZURE_CORE_COLLECT_TELEMETRY=false` (or `az config set core.collect_telemetry=no`) and pass `--only-show-errors`.
- **Never dump credentials**: Forbid `az account get-access-token`, `az keyvault secret show`, `az storage account keys list`, and `az acr credential show`.

## Documentation

- [Azure CLI docs](https://learn.microsoft.com/en-us/cli/azure/)
- [Azure CLI reference](https://learn.microsoft.com/en-us/cli/azure/reference-index)
- [infra/opentofu](../../infra/references/opentofu/GUIDE.md)
- [auth-status](../../dot-cli/references/auth-status/GUIDE.md)
