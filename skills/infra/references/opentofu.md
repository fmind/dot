---
name: opentofu
description: "Manage minimal app-repo or standalone OpenTofu modules, remote state, plans, and mocked tests."
---

# OpenTofu Modules & App-Repo `infra/`

Use OpenTofu (`tofu`), reserving `terraform` for client mandates.

Prefer a small `infra/` directory inside the app repository over a separate IaC repo until a shared platform fleet earns one.

## Scaffold starter

Copy [versions.tf](../templates/versions.tf) into `infra/` (or repo root for standalone infra repos) and add `variables.tf`, `main.tf`, `tests/main.tftest.hcl`, and `terraform.example.tfvars`:

- For standalone infra repos, layer `TF_IN_AUTOMATION = "1"`, `opentofu`, `trivy`, and `tofu` format/validate/test/plan tasks onto [repo-core.toml](../../mise/templates/repo-core.toml) with the OpenTofu delta in [lefthook](../../git-delivery/references/lefthook.md#stack-formatter-deltas).
- Generate `.terraform.lock.hcl` locally via `tofu init -backend=false` and commit it (never copy another repo's lockfile).
- Add `*.tfstate*`, `*.tfplan`, `*.tfvars` (except `terraform.example.tfvars`), `fnox.local.toml`, and `.terraform/` to `.gitignore`.

## Workflow

### 1. Initialize plugins, then validate and test offline

- Run `tofu init -backend=false -input=false -lockfile=readonly` and `tflint --init` in bootstrap/`install` (they download providers/plugins), keeping `mise run check` strictly offline.
- Run formatting, `tofu validate`, `trivy config --tf-vars`, and mocked plan tests (`mock_provider "google" {}`).
- Pin `tflint` and `terraform-docs` in `mise.toml` for multi-root or shared modules, linting with `tflint --recursive` or `--chdir=infra` and gating generated module READMEs with `terraform-docs markdown --output-file README.md --output-check`.
- For app-repo `infra/`, pass `-chdir=infra` consistently (omit `-chdir=infra` and use `.` on standalone infra repos).

```bash
# bootstrap / install (network on cold caches):
tofu -chdir=infra init -backend=false -input=false -lockfile=readonly
tflint --chdir=infra --init

# offline check and test:
tofu fmt -check -recursive infra
tofu -chdir=infra validate -no-color
tofu -chdir=infra test -no-color
tflint --chdir=infra
terraform-docs markdown --output-file README.md --output-check infra
trivy --quiet --config trivy.yaml config --tf-vars infra/terraform.example.tfvars infra
```

### 2. Plan and apply when authorized

- Write plans to `tmp/plan.tfplan` (never inside Git hooks) and inspect every replace/destroy/IAM diff.
- Apply only after approval, delete `tmp/plan.tfplan`, and verify zero drift.

```bash
mkdir -p tmp && tofu plan -input=false -out=tmp/plan.tfplan
tofu show tmp/plan.tfplan
# after explicit approval:
tofu apply tmp/plan.tfplan && rm -f tmp/plan.tfplan
tofu plan -input=false -detailed-exitcode
```

## Gotchas

- **State & refactors**: Use `for_each` over `count` and use `moved`/`import`/`removed` blocks for refactors.
- **Module & destroy guards**: Keep child `modules/` free of providers/backends and guard stateful production resources with `prevent_destroy = true`.
- **Secrets & encryption**: Use `ephemeral = true` with write-only attributes (`secret_data_wo`) so secrets stay out of state.
- **State encryption**: Rely on default GCS at-rest encryption, adding OpenTofu client-side KMS encryption or SOPS/age only for regulated client compliance mandates.
