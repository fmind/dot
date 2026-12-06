---
name: opentofu
description: "Manage OpenTofu/Terraform modules, providers, plans, cost diffs, and tests (tofu, tflint, terraform-docs, tftest)."
---

# OpenTofu & Terraform Modules

Manage infrastructure with OpenTofu (`tofu`). Pin `terraform` in `mise.toml` only when a BSL-only feature or client mandate requires it. For greenfield bootstrap and in-app `infra/` layout, see [scaffold](references/scaffold.md).

## Defaults

- **Pin tools & hooks**: declare `opentofu`, `tflint`, and `terraform-docs` via `mise use --pin` ([mise.toml](templates/mise.toml), [lefthook.yml](templates/lefthook.yml), [mise](../../../mise/SKILL.md), [lefthook](../../../git-delivery/references/lefthook.md)). `mise run build` updates `README.md` via [terraform-docs.yml](templates/terraform-docs.yml).
- **Use keyless auth**: ADC locally and WIF in CI ([cloud-run bootstrap](../../../gcloud/references/cloud-run/references/bootstrap.md)).

## Workflow

1. **Confirm scope & init**: check root module, backend, `tofu workspace show`, project, and auth. Run `mise run install` on fresh clones.
1. **Isolate state**: edit the smallest root module with a unique GCS `prefix` ([in-app layout](references/scaffold.md#opentofu-inside-an-application-repository)).
1. **Gate offline**: run `mise run check` and `mise run test` (`command = plan` + `mock_provider` per [main.tftest.hcl](templates/main.tftest.hcl)).
1. **Plan, estimate cost & CI**: run `mise run plan` (`tmp/plan.tfplan`), never in Git hooks. For cost-sensitive changes, pin `infracost` per repo (`mise use --pin infracost`) and run `tofu show -json tmp/plan.tfplan > tmp/plan.json && infracost breakdown --path tmp/plan.json` (feeding [finops](../../../finops/SKILL.md) and [proposal](../../../proposal/SKILL.md)). In CI ([tofu.yml](templates/tofu.yml)), run uncredentialed `validate` on PRs, WIF `plan` on `main`, and `apply` only via `workflow_dispatch` (`apply=true`) behind `environment: production`.
1. **Apply authorized plans**: inspect replacements, destroys, IAM, and cost in `tofu show tmp/plan.tfplan`, run `tofu apply tmp/plan.tfplan`, delete `tmp/plan.tfplan` (and any `tmp/plan.json`), and confirm `tofu plan -input=false -detailed-exitcode` exits 0.

## HCL Rules

- **Prefer `for_each` over `count`**: keyed maps avoid cascading destroy/recreate on list shifts. Use `lifecycle { enabled = ... }` (OpenTofu 1.11+) for conditional singletons.
- **Refactor declaratively**: use `moved`, `import`, and `removed` blocks instead of manual `tofu state` edits.
- **Keep child `modules/` pure**: zero `local-exec`/`remote-exec` provisioners, no `backend`/`provider` blocks inside child `modules/`, and `lifecycle { prevent_destroy = true }` (or dynamic `var.protect_stateful` on OpenTofu 1.12+ for dev teardown) on stateful prod resources (DBs, KMS keys, state buckets).

## State, Secrets & Gotchas

- **Remote state & encryption**: never commit `.tfstate`. Use versioned GCS (add KMS encryption and SOPS YAML/JSON encryption per [state-encryption](../state-encryption.md) when required).
- **Secret hygiene**: gitignore `*.tfvars` (commit `*.example.tfvars`), inject `TF_VAR_<name>` via scoped launchers, and mark secret vars `ephemeral = true` bound to write-only attributes (`secret_data_wo` + `secret_data_wo_version`).
- **CI `tflint` & providers**: pass `GITHUB_TOKEN` to `tflint --init` ([tflint.hcl](templates/tflint.hcl)) and run `tofu init -backend=false` + `tflint --init` before `mise run all` in [tofu.yml](templates/tofu.yml) (or [ci.yml](../../../github/references/ci-cd/templates/ci.yml) for `infra/` in app repos). Review major bumps (`~> 8.0` in [versions.tf](templates/versions.tf)) via [upgrade-tools](../../../mise/references/upgrade-tools/GUIDE.md).

## Documentation

- [OpenTofu](https://opentofu.org/docs/) · [tflint](https://github.com/terraform-linters/tflint) · [trivy config](https://trivy.dev/docs/latest/scanner/misconfiguration/) · [Infracost](https://www.infracost.io/docs/) · [State encryption](https://opentofu.org/docs/language/state/encryption/) · [releases](https://github.com/opentofu/opentofu/releases)
- Upstream: `hashicorp/agent-skills` ([vendor-skill policy](../../../agent-harnesses/references/vendor-skills.md)). Companions: [state-encryption](../state-encryption.md), [mise](../../../mise/SKILL.md), [github/ci-cd](../../../github/references/ci-cd/GUIDE.md), [code-security](../../../code-security/references/code-review/GUIDE.md), [gcloud](../../../gcloud/SKILL.md), [finops](../../../finops/SKILL.md).
