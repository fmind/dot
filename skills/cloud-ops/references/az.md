---
name: az
description: "Operate Azure subscriptions, Entra ID, AKS, Key Vault, and AI Foundry via az."
---

# Microsoft Azure CLI

Operate Azure subscriptions, Entra ID, AKS, Key Vault, and AI Foundry with `az`.

`azure-cli` is not globally installed in `fmind/dot`, so pin it per project with `mise use --pin azure-cli` or verify `command -v az`.

## Workflow

### 1. Verify tenant and subscription identity

- Confirm active tenant, subscription, and user before any read or write.
- Authenticate interactively with MFA (`--use-device-code` headless) or use OIDC Workload Identity in CI instead of static client secrets.

```bash
az login --tenant <tenant-id>
az account show --query "{name:name, id:id, tenantId:tenantId, user:user.name}" -o json --only-show-errors
az account list --query "[].{name:name, id:id, isDefault:isDefault}" -o table --only-show-errors
```

### 2. Scope commands explicitly on bounded reads

- Pass `--subscription <id>` (and `--resource-group <rg>` where supported) on every call so ambient context cannot redirect targets.
- Use JMESPath `--query` with `-o json` or `-o tsv`, and use Azure Resource Graph for bounded cross-group inventory.

```bash
az aks list --subscription <id> --query "[].{name:name, rg:resourceGroup, version:kubernetesVersion}" -o json --only-show-errors
az graph query --subscriptions <id> -q "Resources | project name, type, resourceGroup | limit 25" -o json --only-show-errors
```

### 3. Authorize mutations

- Require explicit approval before RBAC or Entra ID assignments, Key Vault access policies, AKS, network, or firewall changes, and resource deletions.

## Gotchas

- **`--query` filters client-side**: Pair with Resource Graph `limit` or server filters, and flag capped inventory results as partial.
- **Disable telemetry and noise**: Export `AZURE_CORE_COLLECT_TELEMETRY=false` and pass `--only-show-errors` on scripted calls.
- **Never dump credentials**: Forbid `az account get-access-token`, `az keyvault secret show`, `az storage account keys list`, and `az acr credential show` in logs or chat.

```bash
# persist telemetry opt-out on unconfigured hosts:
az config set core.collect_telemetry=no
```

## Documentation

- [Azure CLI docs](https://learn.microsoft.com/en-us/cli/azure/)
- [Azure CLI reference](https://learn.microsoft.com/en-us/cli/azure/reference-index)
- [Azure CLI releases](https://github.com/Azure/azure-cli/releases)
- [infra/opentofu](../../infra/references/opentofu/GUIDE.md)
- [infra/kubernetes](../../infra/references/kubernetes/GUIDE.md)
- [code-security](../../code-security/SKILL.md)
- [auth-status](../../dot-cli/references/auth-status/GUIDE.md)
