---
name: opentofu
description: "Manage OpenTofu/Terraform modules, providers, plans, cost diffs, and tests (tofu, tflint, terraform-docs, tftest)."
---

# OpenTofu & Terraform Modules

Use OpenTofu (`tofu`), reserving `terraform` for BSL-only features or client mandates. For bootstrap and app-repo `infra/`, see [scaffold](scaffold.md).

GCP baselines live in [data-resilience.tf](../../../gcloud/references/data-resilience/templates/data-resilience.tf), [edge-lb.tf](../../../gcloud/references/networking-edge/templates/edge-lb.tf), and [monitoring.tf](../../../gcloud/references/observability-sre/templates/monitoring.tf).

## Workflow

### 1. Init and gate offline

- Check root module, backend, `tofu workspace show`, project, and auth (`mise run install` on fresh clones using [mise.toml](templates/mise.toml) and [lefthook.yml](templates/lefthook.yml)).
- Run static checks and `command = plan` tests with `mock_provider` per [main.tftest.hcl](templates/main.tftest.hcl).

```bash
mise run check && mise run test
```

### 2. Plan, cost diff, and apply

- Run `mise run plan` (`tmp/plan.tfplan`), never inside Git hooks, and optionally diff cost with project-pinned `infracost`.
- In [tofu.yml](templates/tofu.yml), PR `validate` stays uncredentialed, `main` runs WIF `plan`, and `apply` runs via `workflow_dispatch` with `environment: production`.
- Inspect replacements, destroys, IAM, and cost before approved apply, delete plan artifacts afterward, and verify zero drift.

```bash
mise run plan
tofu show -json tmp/plan.tfplan > tmp/plan.json && infracost breakdown --path tmp/plan.json
tofu show tmp/plan.tfplan
# after explicit approval:
tofu apply tmp/plan.tfplan && rm -f tmp/plan.tfplan tmp/plan.json
tofu plan -input=false -detailed-exitcode
```

## Gotchas

- **State and module guards**: Use `for_each` over `count` (`moved`/`import`/`removed` for refactors), and keep child `modules/` free of providers and backends.
- Guard stateful production resources with `prevent_destroy = true`.
- **Secrets and encrypted state**: Keep versioned GCS state encrypted per [state-encryption](../state-encryption.md), gitignore `*.tfvars`, and use `ephemeral = true` with `secret_data_wo`.
- **CI `tflint` and docs**: Pass `GITHUB_TOKEN` to `tflint --init` ([tflint.hcl](templates/tflint.hcl)) before `mise run all`.
- Update docs via [terraform-docs.yml](templates/terraform-docs.yml) and review provider majors in [versions.tf](templates/versions.tf).
