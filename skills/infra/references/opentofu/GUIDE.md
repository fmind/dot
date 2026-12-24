---
name: opentofu
description: "Manage OpenTofu/Terraform modules, providers, plans, cost diffs, and tests (tofu, tflint, terraform-docs, tftest)."
---

# OpenTofu & Terraform Modules

Manage infrastructure with OpenTofu (`tofu`), using `terraform` only when a BSL-only feature or client mandate requires it.

For bootstrap and in-app `infra/`, see [scaffold](references/scaffold.md).

## Workflow

### 1. Init and gate offline

- Check root module, backend, `tofu workspace show`, project, and auth (`mise run install` on fresh clones, using [mise.toml](templates/mise.toml) and [lefthook.yml](templates/lefthook.yml)).
- Run static checks and `command = plan` tests with `mock_provider` per [main.tftest.hcl](templates/main.tftest.hcl).

```bash
mise run check && mise run test
```

### 2. Plan and estimate cost

- Run `mise run plan` (`tmp/plan.tfplan`), never inside Git hooks, and optionally diff cost with project-pinned `infracost`.
- In [tofu.yml](templates/tofu.yml), PR `validate` stays uncredentialed, `main` runs WIF `plan`, and `apply` runs via `workflow_dispatch` with `environment: production`.

```bash
mise run plan
tofu show -json tmp/plan.tfplan > tmp/plan.json && infracost breakdown --path tmp/plan.json
```

### 3. Apply authorized plans and check drift

- Inspect replacements, destroys, IAM, and cost in `tofu show tmp/plan.tfplan`, delete plan artifacts after apply, and verify zero drift.

```bash
tofu show tmp/plan.tfplan
# after explicit approval:
tofu apply tmp/plan.tfplan && rm -f tmp/plan.tfplan tmp/plan.json
tofu plan -input=false -detailed-exitcode
```

## HCL, State & Gotchas

- **Use `for_each` over `count`**: Avoid cascading recreates and refactor with `moved`/`import`/`removed`.
- **Module and state guards**: Keep child `modules/` free of providers and backends, and guard stateful prod resources with `prevent_destroy = true`.
- **State and secrets**: Keep versioned GCS state encrypted per [state-encryption](../state-encryption.md), gitignore `*.tfvars`, and use `ephemeral = true` with `secret_data_wo`.
- **CI `tflint`**: Pass `GITHUB_TOKEN` to `tflint --init` ([tflint.hcl](templates/tflint.hcl)) before `mise run all`.
- **Docs and SLOs**: Update `README.md` via [terraform-docs.yml](templates/terraform-docs.yml), review provider majors in [versions.tf](templates/versions.tf), alert on `select_slo_burn_rate`, and configure **Artifact Registry** cleanup policies.

## Documentation

- [OpenTofu docs](https://opentofu.org/docs/)
- [tflint](https://github.com/terraform-linters/tflint)
- [Trivy config](https://trivy.dev/docs/latest/scanner/misconfiguration/)
- [state-encryption](../state-encryption.md)
- [monitoring.tf](../../../gcloud/references/observability-sre/templates/monitoring.tf)
- [data-resilience.tf](../../../gcloud/references/data-resilience/templates/data-resilience.tf)
- [edge-lb.tf](../../../gcloud/references/networking-edge/templates/edge-lb.tf)
- [github/ci-cd](../../../github/references/ci-cd/GUIDE.md)
