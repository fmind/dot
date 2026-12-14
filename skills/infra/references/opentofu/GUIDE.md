---
name: opentofu
description: "Manage OpenTofu/Terraform modules, providers, plans, cost diffs, and tests (tofu, tflint, terraform-docs, tftest)."
---

# OpenTofu & Terraform Modules

Manage infrastructure with OpenTofu (`tofu`), pinning `terraform` in `mise.toml` only when a BSL-only feature or client mandate requires it.

For greenfield bootstrap and in-app `infra/` layout, see [scaffold](references/scaffold.md).

## Defaults

- **Pin tools and hooks**: Declare `opentofu`, `tflint`, and `terraform-docs` via `mise use --pin` ([mise.toml](templates/mise.toml), [lefthook.yml](templates/lefthook.yml), [mise](../../../mise/SKILL.md), [lefthook](../../../git-delivery/references/lefthook.md)).
- **Generate module docs**: Run `mise run build` to update `README.md` via [terraform-docs.yml](templates/terraform-docs.yml).
- **Use keyless auth**: Use ADC locally and WIF in CI ([cloud-run bootstrap](../../../gcloud/references/cloud-run/references/bootstrap.md)).

## Workflow

### 1. Confirm scope, init, and isolate state

- Check the root module, backend, `tofu workspace show`, project, and auth, running `mise run install` on fresh clones.
- Edit the smallest root module with a unique GCS `prefix` ([in-app layout](references/scaffold.md#opentofu-inside-an-application-repository)).

### 2. Gate offline

- Run static checks and unit plan tests (`command = plan` plus `mock_provider` per [main.tftest.hcl](templates/main.tftest.hcl)).

```bash
mise run check && mise run test
```

### 3. Plan, estimate cost, and wire CI

- Run `mise run plan` (`tmp/plan.tfplan`), never inside Git hooks.
- For cost-sensitive changes, pin `infracost` per repo (`mise use --pin infracost`) and run a plan breakdown feeding [finops](../../../finops/SKILL.md) and [proposal](../../../proposal/SKILL.md).
- In CI ([tofu.yml](templates/tofu.yml)), run uncredentialed `validate` on PRs, WIF `plan` on `main`, and `apply` only via `workflow_dispatch` (`apply=true`) behind `environment: production`.

```bash
mise run plan
# optional cost diff (pin infracost per repo first):
tofu show -json tmp/plan.tfplan > tmp/plan.json && infracost breakdown --path tmp/plan.json
```

### 4. Apply authorized plans and verify clean drift

- Inspect replacements, destroys, IAM, and cost in `tofu show tmp/plan.tfplan` before applying.
- Delete `tmp/plan.tfplan` (and any `tmp/plan.json`) after applying, and confirm a follow-up plan exits `0`.

```bash
tofu show tmp/plan.tfplan
# after explicit approval:
tofu apply tmp/plan.tfplan
rm -f tmp/plan.tfplan tmp/plan.json
tofu plan -input=false -detailed-exitcode
```

## HCL Rules

- **Prefer `for_each` over `count`**: Keyed maps avoid cascading destroy and recreate on list shifts, and `lifecycle { enabled = ... }` (OpenTofu 1.11+) handles conditional singletons.
- **Refactor declaratively**: Use `moved`, `import`, and `removed` blocks instead of manual `tofu state` edits.
- **Keep child `modules/` pure**: Forbid `local-exec`/`remote-exec` provisioners and `backend`/`provider` blocks inside child `modules/`, and set `lifecycle { prevent_destroy = true }` (or dynamic `var.protect_stateful` on OpenTofu 1.12+ for dev teardown) on stateful prod resources (DBs, KMS keys, state buckets).

## State, Secrets & Gotchas

### State and secrets

- **Remote state and encryption**: Never commit `.tfstate`, and use versioned GCS with KMS encryption and SOPS YAML/JSON encryption per [state-encryption](../state-encryption.md) when required.
- **Secret hygiene**: Gitignore `*.tfvars` (commit `*.example.tfvars`), inject `TF_VAR_<name>` via scoped launchers, and mark secret vars `ephemeral = true` bound to write-only attributes (`secret_data_wo` plus `secret_data_wo_version`).

### CI, providers, and monitoring

- **CI `tflint` initialization**: Pass `GITHUB_TOKEN` to `tflint --init` ([tflint.hcl](templates/tflint.hcl)) and run `tofu init -backend=false` plus `tflint --init` before `mise run all` in [tofu.yml](templates/tofu.yml) (or [ci.yml](../../../github/references/ci-cd/templates/ci.yml) for `infra/` in app repos).
- **Provider major upgrades**: Review major bumps (`~> 8.0` in [versions.tf](templates/versions.tf)) via [upgrade-tools](../../../mise/references/upgrade-tools/GUIDE.md).
- **Cloud Monitoring SLOs in IaC**: Define service SLOs via `google_monitoring_slo` and alert on error-budget burn via `google_monitoring_alert_policy` using `select_slo_burn_rate("<slo_name>", "3600s")` rather than raw CPU spikes ([runbook-postmortem](../../../docs/references/runbook-postmortem.md)).

## Documentation

- [OpenTofu](https://opentofu.org/docs/) ([releases](https://github.com/opentofu/opentofu/releases))
- [State encryption](https://opentofu.org/docs/language/state/encryption/)
- [tflint](https://github.com/terraform-linters/tflint)
- [Trivy config](https://trivy.dev/docs/latest/scanner/misconfiguration/)
- [Infracost](https://www.infracost.io/docs/)
- Upstream skill: `hashicorp/agent-skills` ([vendor-skill policy](../../../agent-harnesses/references/vendor-skills.md))
- Companion skills: [state-encryption](../state-encryption.md), [mise](../../../mise/SKILL.md), [github/ci-cd](../../../github/references/ci-cd/GUIDE.md), [code-security](../../../code-security/references/code-review/GUIDE.md), [gcloud](../../../gcloud/SKILL.md), [finops](../../../finops/SKILL.md).
