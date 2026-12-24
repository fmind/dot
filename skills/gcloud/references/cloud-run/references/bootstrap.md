# Cloud Run Project and Identity Setup

Pass `--project=<project>` with the approved account per [gcloud](../../../SKILL.md).

Pin numeric GitHub `repository_owner_id` and `repository_id` in federation conditions so renamed or reclaimed accounts cannot impersonate.

## Workflow

### 1. Choose the management tier

- Use `gcloud run deploy` for single services.
- Switch to [service.yaml](../templates/service.yaml) (`gcloud run services replace`) once settings grow.
- Adopt [opentofu](../../../../infra/references/opentofu/GUIDE.md) for multi-service fleets.

### 2. Bootstrap APIs, registry, and runtime SA

- Never use the default compute service account.
- Grant Secret Manager access only to secrets the app actually reads.

```bash
gcloud services enable --project=<project> run.googleapis.com artifactregistry.googleapis.com secretmanager.googleapis.com \
  iam.googleapis.com iamcredentials.googleapis.com cloudresourcemanager.googleapis.com sts.googleapis.com
gcloud artifacts repositories create <slug> --project=<project> --repository-format=docker --location=<region>
gcloud artifacts repositories set-cleanup-policies <slug> --project=<project> --location=<region> --policy=<cleanup-policy.json>
gcloud iam service-accounts create <slug>-runtime --project=<project>
```

Keep a cleanup policy JSON pruning untagged or `candidate-*` images older than `7d` and retaining the latest tagged release digests so registry storage stays bounded.

### 3. Configure keyless GitHub Actions WIF

- Never export static service-account keys.
- Protect `refs/tags/v*` with a GitHub [tag ruleset](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/about-rulesets) because [repository](../../../../github/references/repository/GUIDE.md) protects only the default branch.

```bash
gcloud iam workload-identity-pools create github --project=<project> --location=global
gcloud iam workload-identity-pools providers create-oidc github-actions \
  --project=<project> --location=global --workload-identity-pool=github \
  --issuer-uri="https://token.actions.githubusercontent.com" \
  --attribute-mapping="google.subject=assertion.sub,attribute.repository_id=assertion.repository_id,attribute.repository_owner_id=assertion.repository_owner_id,attribute.workflow_ref=assertion.workflow_ref,attribute.environment=assertion.environment,attribute.repo_env=assertion.repository_id + ':' + assertion.environment" \
  --attribute-condition="assertion.repository_owner_id=='<owner_id>' && assertion.repository_id=='<repository_id>' && assertion.environment=='production' && assertion.ref.startsWith('refs/tags/v') && assertion.workflow_ref.startsWith('<owner>/<repo>/.github/workflows/cd.yml@')"
gcloud iam service-accounts create <slug>-deployer --project=<project>
gcloud iam service-accounts add-iam-policy-binding "<slug>-deployer@<project>.iam.gserviceaccount.com" \
  --project=<project> --role=roles/iam.workloadIdentityUser \
  --member="principalSet://iam.googleapis.com/projects/<project_number>/locations/global/workloadIdentityPools/github/attribute.repo_env/<repository_id>:production"
```

### 4. Grant least-privilege deployer IAM

| Role or permission                      | Purpose                               |
| --------------------------------------- | ------------------------------------- |
| `roles/run.developer`                   | Deploy and manage Cloud Run revisions |
| `roles/artifactregistry.writer`         | Push images to the target repo only   |
| `roles/iam.serviceAccountUser`          | Attach `<slug>-runtime` only          |
| `run.routes.invoke`                     | Probe private candidate revisions     |
| `run.services.getIamPolicy`             | Reject broad service IAM bindings     |
| `resourcemanager.projects.getIamPolicy` | Reject broad project IAM bindings     |

- Keep `run.services.setIamPolicy` and org or folder public-access cleanup in authorized bootstrap rather than routine CD.
- Reject any `allUsers` or `allAuthenticatedUsers` binding, including conditional or custom-role bindings.

## Documentation

- [Deployment permissions](https://docs.cloud.google.com/run/docs/deploying#required_roles)
- [Federation mappings and conditions](https://docs.cloud.google.com/iam/docs/workload-identity-federation-with-deployment-pipelines)
- [Cloud Run public-access controls](https://docs.cloud.google.com/run/docs/authenticating/public)
