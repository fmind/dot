---
name: opentofu
description: "Manage OpenTofu/Terraform modules, providers, plans, cost diffs, and tests (tofu, tflint, terraform-docs, tftest)."
---

# OpenTofu & Terraform Modules

Manage infrastructure with OpenTofu (`tofu`), pinning `terraform` only when a BSL-only feature or client mandate requires it.

For bootstrap and in-app `infra/`, see [scaffold](references/scaffold.md).

## Defaults

- **Pin tools and hooks**: Declare `opentofu`, `tflint`, and `terraform-docs` via `mise use --pin` ([mise.toml](templates/mise.toml), [lefthook.yml](templates/lefthook.yml)).
- **Generate docs**: Update `README.md` via [terraform-docs.yml](templates/terraform-docs.yml).
- **Keyless auth**: Use ADC locally and WIF in CI per [bootstrap](../../../gcloud/references/cloud-run/references/bootstrap.md).

## Workflow

### 1. Confirm scope, init, and isolate state

- Check root module, backend, `tofu workspace show`, project, and auth (`mise run install` on fresh clones).
- Edit the smallest root module with a unique GCS `prefix` per [in-app layout](references/scaffold.md#opentofu-inside-an-application-repository).

### 2. Gate offline

- Run static checks and `command = plan` tests with `mock_provider` per [main.tftest.hcl](templates/main.tftest.hcl).

```bash
mise run check && mise run test
```

### 3. Plan, estimate cost, and wire CI

- Run `mise run plan` (`tmp/plan.tfplan`), never inside Git hooks.
- Pin `infracost` per repo for cost-sensitive diffs feeding [finops](../../../finops/SKILL.md) and [proposal](../../../proposal/SKILL.md).
- In [tofu.yml](templates/tofu.yml), keep PR `validate` uncredentialed, run WIF `plan` on `main`, and gate `apply` on `workflow_dispatch` (`apply=true`) with `environment: production`.

```bash
mise run plan
# optional cost diff (pin infracost per repo first):
tofu show -json tmp/plan.tfplan > tmp/plan.json && infracost breakdown --path tmp/plan.json
```

### 4. Apply authorized plans and verify clean drift

- Inspect replacements, destroys, IAM, and cost in `tofu show tmp/plan.tfplan` before applying.
- Delete `tmp/plan.tfplan` and `tmp/plan.json` after apply, and verify clean drift.

```bash
tofu show tmp/plan.tfplan
# after explicit approval:
tofu apply tmp/plan.tfplan
rm -f tmp/plan.tfplan tmp/plan.json
tofu plan -input=false -detailed-exitcode
```

## HCL Rules

- **Prefer `for_each` over `count`**: Keyed maps avoid cascading recreates, and `lifecycle { enabled = ... }` handles conditional singletons.
- **Refactor declaratively**: Use `moved`, `import`, and `removed` blocks instead of manual `tofu state` edits.
- **Keep child `modules/` pure**: Forbid provisioners and `backend`/`provider` blocks inside child `modules/`.
- **Protect stateful prod resources**: Set `lifecycle { prevent_destroy = true }` (or `var.protect_stateful`) on DBs, KMS keys, and state buckets.

## State, Secrets & Gotchas

### State and secrets

- **Remote state**: Never commit `.tfstate`, using versioned GCS with KMS and SOPS per [state-encryption](../state-encryption.md).
- **Secrets**: Gitignore `*.tfvars` (commit `*.example.tfvars`), inject `TF_VAR_<name>` via launchers, and use `ephemeral = true` with `secret_data_wo` and `secret_data_wo_version`.

### CI, providers, and monitoring

- **CI `tflint`**: Pass `GITHUB_TOKEN` to `tflint --init` ([tflint.hcl](templates/tflint.hcl)) before `mise run all` in [tofu.yml](templates/tofu.yml) or [ci.yml](../../../github/references/ci-cd/templates/ci.yml).
- **Major bumps**: Review provider majors (`~> 8.0` in [versions.tf](templates/versions.tf)) via [upgrade-tools](../../../mise/references/upgrade-tools/GUIDE.md).
- **SLOs in IaC**: Alert via `google_monitoring_slo` and `select_slo_burn_rate("<slo_name>", "3600s")` rather than CPU spikes per [runbook-postmortem](../../../docs/references/runbook-postmortem.md).

```bash
# CI offline init:
tofu init -backend=false && tflint --init
```

## Documentation

- [OpenTofu](https://opentofu.org/docs/)
- [OpenTofu releases](https://github.com/opentofu/opentofu/releases)
- [State encryption](https://opentofu.org/docs/language/state/encryption/)
- [tflint](https://github.com/terraform-linters/tflint)
- [Trivy config](https://trivy.dev/docs/latest/scanner/misconfiguration/)
- [Infracost](https://www.infracost.io/docs/)
- [hashicorp/agent-skills](../../../agent-harnesses/references/vendor-skills.md)
- [state-encryption](../state-encryption.md)
- [mise](../../../mise/SKILL.md)
- [github/ci-cd](../../../github/references/ci-cd/GUIDE.md)
- [code-security](../../../code-security/references/code-review/GUIDE.md)
- [gcloud](../../../gcloud/SKILL.md)
- [finops](../../../finops/SKILL.md)
