# Cloud Run Project and Identity Setup

Pass `--project=<project>` with the approved account per [gcloud](../../SKILL.md).

Pin numeric GitHub `repository_owner_id` and `repository_id` in federation conditions so renamed or reclaimed accounts cannot impersonate.

## Workflow

### 1. Choose the management tier

- Use `gcloud run deploy` for single services, [service.yaml](../../templates/cloud-run/service.yaml) (`gcloud run services replace`) once settings grow, and [opentofu](../../../infra/references/opentofu.md) for app `infra/` or fleets.

### 2. Bootstrap APIs, registry, and runtime SA

- Never use the default compute service account, and grant Secret Manager access only to secrets the app reads.
- Attach an Artifact Registry cleanup policy pruning untagged or `candidate-*` images older than `7d` while keeping recent tagged digests.

```bash
gcloud services enable --project=<project> run.googleapis.com artifactregistry.googleapis.com secretmanager.googleapis.com \
  iam.googleapis.com iamcredentials.googleapis.com cloudresourcemanager.googleapis.com sts.googleapis.com
gcloud artifacts repositories create <slug> --project=<project> --repository-format=docker --location=<region>
gcloud iam service-accounts create <slug>-runtime --project=<project>
```

### 3. Configure keyless GitHub Actions WIF

- Never export static service-account keys, and protect `refs/tags/v*` with a GitHub tag ruleset before the first release.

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

| Role or permission              | Purpose                               |
| ------------------------------- | ------------------------------------- |
| `roles/run.developer`           | Deploy and manage Cloud Run revisions |
| `roles/artifactregistry.writer` | Push images to the target repo only   |
| `roles/iam.serviceAccountUser`  | Attach `<slug>-runtime` only          |
| `run.routes.invoke`             | Probe private candidate revisions     |
| `run.services.getIamPolicy`     | Reject broad service IAM bindings     |

- Keep `run.services.setIamPolicy` and org/project public-access audits in authorized bootstrap rather than routine CD.
