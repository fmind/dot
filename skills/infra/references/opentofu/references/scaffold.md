# Scaffold an OpenTofu Project

Bootstrap an OpenTofu root module from package templates under the [opentofu](../GUIDE.md) rules.

## Workflow

1. **Collect inputs**: `Slug`, GCP `Project ID`, and default `Region`.
1. **Copy configuration files** (compose shared repo files like `AGENTS.md`, `LICENSE`, `security.yml`, `arbitre.yaml`, and `dependabot.yml` per [github/bootstrap](../../../../github/references/bootstrap.md)):
   - [mise.toml](../templates/mise.toml) (inheriting [repo-core.toml](../../../../mise/templates/repo-core.toml), trimmed to `Lean / Solo` on simple private infra) and optional [lefthook.yml](../templates/lefthook.yml): pin every `latest` placeholder via `mise use --pin <tool>` and commit `mise.lock` ([mise](../../../../mise/SKILL.md)).
   - **Docs**: `README.md` from [README.md](../templates/README.md) (keeps `<!-- BEGIN_TF_DOCS -->` / `<!-- END_TF_DOCS -->` markers for `terraform-docs`).
   - **CI**: `.github/workflows/tofu.yml` from [tofu.yml](../templates/tofu.yml) (uncredentialed PR validation, WIF `plan` on `main`, explicit `workflow_dispatch` `apply`).
     - Set repo vars `GCP_PROJECT`, `GCP_REGION`, `GCP_WIF_PROVIDER`, `GCP_PLAN_SA` (read-only), `GCP_APPLY_SA` (separate write SA behind `production` environment), and `ENABLE_TOFU_APPLY=true`.
   - **Linters, scanners, & ignores**: [dprint.jsonc](../../../../mise/templates/dprint.jsonc) (required by `mise.toml` `check` and `build:docs`), `.tflint.hcl` ([tflint.hcl](../templates/tflint.hcl)), `.terraform-docs.yml` ([terraform-docs.yml](../templates/terraform-docs.yml)), [trivy.yaml](../../../../code-security/references/trivy/templates/trivy.yaml), [betterleaks.toml](../../../../code-security/templates/betterleaks.toml) (`.betterleaks.toml`), `.gitignore` ([gitignore](../templates/gitignore)), and `.ignore` ([update-ignores](../../../../full-review/references/update-ignores/GUIDE.md)).
1. **Create flat GCP root-module files** (defer `modules/` until reuse exists): [versions.tf](../templates/versions.tf), [main.tf](../templates/main.tf), [variables.tf](../templates/variables.tf), [outputs.tf](../templates/outputs.tf), [terraform.example.tfvars](../templates/terraform.example.tfvars) (replace `example-project` before planning), and `tests/main.tftest.hcl` from [main.tftest.hcl](../templates/main.tftest.hcl).
1. **Validate offline**: run `git init --initial-branch=main`, `mise run install`, and `mise run all` (commented backend + `mock_provider` require zero cloud access).
1. **Commit `.terraform.lock.hcl`**: OpenTofu 1.12+ records cross-platform registry hashes on `tofu init`. Run `tofu providers lock -platform=linux_amd64 -platform=darwin_arm64` only for mirrors or non-OpenTofu registries.
1. **Promote GCS backend when authorized**:
   - Create the versioned bucket per [versions.tf](../templates/versions.tf), back up local state, confirm workspace and GCS `prefix`, and uncomment `backend "gcs"`.
   - Run `tofu init -migrate-state` (`-force-copy -input=false` when non-interactive migration is approved), and verify remote state before deleting the backup.

## OpenTofu inside an application repository

- **Keep modules in `infra/`**: extend the app's `mise.toml` with:
  - Offline `check:tofu`: `tofu -chdir=infra fmt -check -recursive`, `tofu -chdir=infra validate`, `tflint --config="{{config_root}}/infra/.tflint.hcl" --chdir=infra --recursive`, and `trivy --config trivy.yaml config --tf-vars infra/terraform.example.tfvars infra`.
  - `install` (`tofu -chdir=infra init` + `tflint ... --init`) and `test` (`tofu -chdir=infra test`), running `trivy --config trivy.yaml fs --tf-vars infra/terraform.example.tfvars .` inline in weekly `security.yml`.
- **Wire hooks & ignores**: add `*.{tf,tofu,tfvars,tftest.hcl,tofutest.hcl}` to `lefthook.yml`, and add `*.tfstate*`, `*.tfplan`, `*.tfvars*` (negating `!*.example.tfvars` and `!*.example.tfvars.json`), and `**/.terraform` to `.gitignore` and `.dockerignore` (add `infra/\.terraform/` and `tmp/tofu-check/\.terraform/` to `.betterleaks.toml` when using `fs`).
- **Isolate offline validation**:
  - In CI, run `tofu -chdir=infra init -backend=false -input=false -lockfile=readonly` and `tflint --config="$PWD/infra/.tflint.hcl" --chdir=infra --init` (with `GITHUB_TOKEN`) before `mise run all`.
  - When isolating local offline runs from an active backend, set `env.TF_DATA_DIR = "../tmp/tofu-check/.terraform"` consistently across `init`, `validate`, and `test` so `trivy.yaml`'s `**/.terraform` skip rule still applies.
