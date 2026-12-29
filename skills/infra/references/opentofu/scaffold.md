# Scaffold an OpenTofu Project

Bootstrap an OpenTofu root module from package templates under [opentofu](GUIDE.md) rules.

## Standalone Root Module

1. Collect `Slug`, GCP `Project ID`, and `Region`, and add shared repo files per [github/bootstrap](../../../github/references/bootstrap.md).
2. Copy [mise.toml](templates/mise.toml) (inheriting [repo-core.toml](../../../mise/templates/repo-core.toml)), optional [lefthook.yml](templates/lefthook.yml), and [README.md](templates/README.md).
3. Copy [tofu.yml](templates/tofu.yml) to `.github/workflows/tofu.yml`, setting `GCP_PROJECT`, `GCP_REGION`, `GCP_WIF_PROVIDER`, `GCP_PLAN_SA`, `GCP_APPLY_SA`, and `ENABLE_TOFU_APPLY=true`.
4. Copy [dprint.jsonc](../../../mise/templates/dprint.jsonc), [tflint.hcl](templates/tflint.hcl), [terraform-docs.yml](templates/terraform-docs.yml), [trivy.yaml](../../../code-security/references/trivy/templates/trivy.yaml), [betterleaks.toml](../../../code-security/templates/betterleaks.toml), [gitignore](templates/gitignore), and `.ignore` per [update-ignores](../../../github/references/update-ignores.md).
5. Copy [versions.tf](templates/versions.tf), [main.tf](templates/main.tf), [variables.tf](templates/variables.tf), [outputs.tf](templates/outputs.tf), [terraform.example.tfvars](templates/terraform.example.tfvars), and [main.tftest.hcl](templates/main.tftest.hcl), then replace `example-project`.
6. Pin every `latest` placeholder (`mise use --pin <tool>`), commit `mise.lock` and [.terraform.lock.hcl](templates/.terraform.lock.hcl), and defer `modules/` until reuse exists.

- Run `tofu providers lock` only for mirrors or non-OpenTofu registries.
- Back up local state before uncommenting `backend "gcs"` and migrating.

```bash
git init --initial-branch=main && mise run install && mise run all
# mirrors or non-OpenTofu registries only:
tofu providers lock -platform=linux_amd64 -platform=darwin_arm64
# migrate authorized GCS backend (add -force-copy -input=false for non-interactive):
tofu init -migrate-state
```

## OpenTofu Inside an App Repo

- Place modules in `infra/`, wire `check:tofu`, `install`, and `test` in `mise.toml`, and add `**/*.{tf,tofu,tfvars,tftest.hcl,tofutest.hcl}` to `lefthook.yml`.
- Run `trivy --config trivy.yaml fs --tf-vars infra/terraform.example.tfvars .` inline in weekly `security.yml`.
- Add `**/*.tfstate*`, `**/*.tfplan`, `**/*.tfvars*` (keep `!**/*.example.tfvars*`), and `**/.terraform` to `.gitignore` and `.dockerignore`.
- In `.betterleaks.toml`, add literal `"infra/.terraform/"` and `"tmp/tofu-check/"` to the Expr `startsWithAny` list when using `fs` (no backslash escaping).
- Set `env.TF_DATA_DIR = "../tmp/tofu-check/.terraform"` for offline `init`, `validate`, and `test` so `trivy.yaml` skips temporary check data.

```bash
tofu -chdir=infra init -backend=false -input=false -lockfile=readonly
tofu -chdir=infra fmt -check -recursive
tofu -chdir=infra validate
# pass GITHUB_TOKEN for tflint --init in CI:
tflint --config="$PWD/infra/.tflint.hcl" --chdir=infra --init
tflint --config="$PWD/infra/.tflint.hcl" --chdir=infra --recursive
trivy --quiet --config trivy.yaml config --skip-check-update --severity MEDIUM,HIGH,CRITICAL --tf-vars infra/terraform.example.tfvars infra
```
