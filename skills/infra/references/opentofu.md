---
name: opentofu
description: "Manage minimal app-repo or standalone OpenTofu modules, remote state, plans, and mocked tests."
---

# OpenTofu Modules & App-Repo `infra/`

Use OpenTofu (`tofu`), reserving `terraform` for client mandates.

Prefer a small `infra/` directory inside the app repository over a separate IaC repo until a shared platform fleet earns one.

## Scaffold Starter

Copy templates from `skills/infra/templates/opentofu/` into `infra/` (or repo root for standalone infra repos):

- [versions.tf](../templates/opentofu/versions.tf), [variables.tf](../templates/opentofu/variables.tf), [main.tf](../templates/opentofu/main.tf), [main.tftest.hcl](../templates/opentofu/main.tftest.hcl) (under `tests/`), [terraform.example.tfvars](../templates/opentofu/terraform.example.tfvars).
- For standalone infra repos, also copy [mise.toml](../templates/opentofu/mise.toml) and add the OpenTofu delta in [lefthook](../../git-delivery/references/lefthook.md#stack-formatter-deltas).
- Generate `.terraform.lock.hcl` locally via `tofu init -backend=false` and commit it (never copy another repo's lockfile).
- Add `*.tfstate*`, `*.tfplan`, `*.tfvars` (except `terraform.example.tfvars`), `fnox.local.toml`, `.fnox.local.toml`, and `.terraform/` to `.gitignore`.

## Workflow

### 1. Validate and test offline

- Run formatting, `tofu validate`, `trivy config --tf-vars terraform.example.tfvars`, and mocked plan tests (`mock_provider "google" {}`).
- Pin `tflint` and `terraform-docs` in `mise.toml` for multi-root or shared modules, initializing `.tflint.hcl` plugins in `install` (`tflint --init`).
- Lint modules with `tflint --recursive` or `--chdir=infra`, and gate generated module READMEs in `check` with `terraform-docs --output-check`.
- For app-repo `infra/`, pass `-chdir=infra` to `tofu` commands inside `mise.toml`.

```bash
tofu fmt -check -recursive
tofu init -backend=false -input=false -lockfile=readonly
tofu validate -no-color
tofu test -no-color
tflint --chdir=infra --init && tflint --chdir=infra
terraform-docs --output-check infra
trivy --quiet --config trivy.yaml config --tf-vars terraform.example.tfvars .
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
- GCS encrypts state at rest by default. Add OpenTofu client-side KMS encryption or SOPS/age only for regulated client compliance mandates.
