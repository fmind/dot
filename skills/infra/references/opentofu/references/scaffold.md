# Scaffold an OpenTofu Project

Bootstrap an OpenTofu root module from package templates under [opentofu](../GUIDE.md) rules.

## Workflow

### 1. Collect inputs and copy core configs

- Collect `Slug`, GCP `Project ID`, and default `Region`.
- Compose shared repo files (`AGENTS.md`, `LICENSE`, `security.yml`, `arbitre.yaml`, `dependabot.yml`) per [github/bootstrap](../../../../github/references/bootstrap.md).
- Copy [mise.toml](../templates/mise.toml) (inheriting [repo-core.toml](../../../../mise/templates/repo-core.toml)), optional [lefthook.yml](../templates/lefthook.yml), and [README.md](../templates/README.md) (keeps `terraform-docs` markers).
- Pin every `latest` placeholder via `mise use --pin <tool>` and commit `mise.lock` per [mise](../../../../mise/SKILL.md).

### 2. Wire CI, linters, and ignores

- Copy [tofu.yml](../templates/tofu.yml) to `.github/workflows/tofu.yml` for uncredentialed PR validation, WIF `plan` on `main`, and `workflow_dispatch` `apply`.
- Set repo vars `GCP_PROJECT`, `GCP_REGION`, `GCP_WIF_PROVIDER`, `GCP_PLAN_SA` (read-only), `GCP_APPLY_SA` (write SA behind `production`), and `ENABLE_TOFU_APPLY=true`.
- Copy [dprint.jsonc](../../../../mise/templates/dprint.jsonc), [tflint.hcl](../templates/tflint.hcl) (`.tflint.hcl`), [terraform-docs.yml](../templates/terraform-docs.yml) (`.terraform-docs.yml`), and [trivy.yaml](../../../../code-security/references/trivy/templates/trivy.yaml).
- Copy [betterleaks.toml](../../../../code-security/templates/betterleaks.toml) (`.betterleaks.toml`), [gitignore](../templates/gitignore) (`.gitignore`), and `.ignore` per [update-ignores](../../../../full-review/references/update-ignores.md).

### 3. Create flat root-module files

- Defer `modules/` until reuse exists.
- Copy [versions.tf](../templates/versions.tf), [main.tf](../templates/main.tf), [variables.tf](../templates/variables.tf), [outputs.tf](../templates/outputs.tf), [terraform.example.tfvars](../templates/terraform.example.tfvars), and `tests/main.tftest.hcl` from [main.tftest.hcl](../templates/main.tftest.hcl).
- Replace `example-project` in `terraform.example.tfvars` before planning.

### 4. Validate offline and commit provider lock

- Commented backend plus `mock_provider` require zero cloud access.
- OpenTofu records cross-platform registry hashes in [.terraform.lock.hcl](../templates/.terraform.lock.hcl) on `tofu init`.
- Run `tofu providers lock` only for mirrors or non-OpenTofu registries.

```bash
git init --initial-branch=main && mise run install && mise run all
# mirrors or non-OpenTofu registries only:
tofu providers lock -platform=linux_amd64 -platform=darwin_arm64
```

### 5. Promote GCS backend when authorized

- Create the versioned bucket per [versions.tf](../templates/versions.tf), back up local state, confirm workspace and GCS `prefix`, and uncomment `backend "gcs"`.
- Verify remote state before deleting the backup.

```bash
tofu init -migrate-state
# non-interactive when approved:
tofu init -migrate-state -force-copy -input=false
```

## OpenTofu inside an application repository

### Tasks and hooks

- Keep modules in `infra/` and wire `check:tofu`, `install`, and `test` in the app's `mise.toml`.
- Run `trivy --config trivy.yaml fs --tf-vars infra/terraform.example.tfvars .` inline in weekly `security.yml`.
- Add `**/*.{tf,tofu,tfvars,tftest.hcl,tofutest.hcl}` to `lefthook.yml`.

```bash
tofu -chdir=infra fmt -check -recursive
tofu -chdir=infra validate
tflint --config="$PWD/infra/.tflint.hcl" --chdir=infra --recursive
trivy --quiet --config trivy.yaml config --skip-check-update --tf-vars infra/terraform.example.tfvars infra
```

### Ignores and offline CI isolation

- Add `**/*.tfstate*`, `**/*.tfplan`, `**/*.tfvars*` (negating `!**/*.example.tfvars` and `!**/*.example.tfvars.json`), and `**/.terraform` to `.gitignore` and `.dockerignore` (matching [containerize/.dockerignore](../../containerize/templates/.dockerignore)).
- In `.betterleaks.toml`, add literal `"infra/.terraform/"` to the Expr `startsWithAny` list when using `fs` (no backslash escaping, and `"tmp/"` is already excluded in the template).
- Set `env.TF_DATA_DIR = "../tmp/tofu-check/.terraform"` across local `init`, `validate`, and `test` when isolating offline checks from an active backend so `trivy.yaml` skips it.

```bash
# CI offline init (pass GITHUB_TOKEN for tflint):
tofu -chdir=infra init -backend=false -input=false -lockfile=readonly
tflint --config="$PWD/infra/.tflint.hcl" --chdir=infra --init
```
