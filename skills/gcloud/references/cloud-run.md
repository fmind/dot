---
name: cloud-run
description: "Deploy private Go and Python services, jobs, and workers to Cloud Run via Artifact Registry and WIF."
---

# Cloud Run Deployment & Bootstrap

Deploy Go and Python services via one `@sha256:` digest, private IAM, keyless WIF CD, and dedicated runtime SAs.

[containerize](../../infra/references/containerize.md) owns images, [gcloud](../SKILL.md) owns identity (`--project=<project>`), and [production-hardening](production-hardening.md) owns IAP, Cloud Armor, DB pools, and budgets.

## Bootstrap APIs, registry, runtime SA & WIF

Prefer [opentofu](../../infra/references/opentofu.md) (`infra/` or a dedicated infra repo) to own the Cloud Run service, IAM, and runtime SA.

Configure `startup_probe` on `/health`, `GOMEMLIMIT` ~80% for Go, and pinned numeric secret versions (never `latest`, noting Cloud Run injects `PORT`).

Add `lifecycle { ignore_changes = [template[0].containers[0].image, client, client_version] }` on `google_cloud_run_v2_service` so CD only swaps image digests.

- Never use the default compute service account, grant Secret Manager access only to secrets the app reads, and attach an Artifact Registry cleanup policy pruning untagged images older than `7d`.
- Pin numeric GitHub `repository_owner_id` and `repository_id` in federation conditions (never export static SA keys), and protect `refs/tags/v*` with a GitHub tag ruleset before the first release.

```bash
gcloud services enable --project=<project> run.googleapis.com artifactregistry.googleapis.com secretmanager.googleapis.com \
  iam.googleapis.com iamcredentials.googleapis.com cloudresourcemanager.googleapis.com sts.googleapis.com
gcloud artifacts repositories create <slug> --project=<project> --repository-format=docker --location=<region>
gcloud iam service-accounts create <slug>-runtime --project=<project>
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

| Deployer role                   | Purpose                               |
| ------------------------------- | ------------------------------------- |
| `roles/run.developer`           | Deploy and manage Cloud Run revisions |
| `roles/artifactregistry.writer` | Push images to the target repo only   |
| `roles/iam.serviceAccountUser`  | Attach `<slug>-runtime` only          |

Keep `run.services.setIamPolicy` and service IAM bindings in authorized OpenTofu/Terraform applies rather than routine CD.

## Build, deploy, canary & rollback

### 1. Push, scan, and update digest

- Pin `trivy` in `mise.toml`, pass `mise run all`, build/scan locally per [containerize](../../infra/references/containerize.md), auth Docker (`gcloud auth configure-docker "<region>-docker.pkg.dev" --quiet`), and push one `@sha256:` digest.
- Roll out via `gcloud run services update <service> --project=<project> --region=<region> --image=<image> --quiet` so OpenTofu settings (`invoker_iam_disabled = false`) stay intact and `startup_probe` gates traffic (`--deploy-health-check` is on by default).
- When manually probing `/health`, pass the identity token on stdin (`curl -K -`), noting LB-only services (`internal-and-cloud-load-balancing`) return `404` on direct `*.run.app` URLs.

### 2. Seed a runtime secret when authorized

```bash
(
  set +x
  set -euo pipefail
  : "${API_KEY:?Supply API_KEY via secret store or scoped launcher}"
  case $API_KEY in *[$'\r\n']*) exit 1 ;; esac
  printf '%s' "$API_KEY" | gcloud secrets versions add api-key --project="<project>" --data-file=-
)
```

### 3. Wire CD, canary, and roll back

- Copy [cloud-run-deploy.yml](../templates/cloud-run-deploy.yml) into `.github/workflows/cd.yml`, run `arbitre update --apply`, and configure the `vars.*` declared in the workflow.
- Report ready revision, `@sha256:` digest, pinned secret versions, runtime SA, traffic split, and rollback revision.

```bash
# Canary, roll back, or restore automatic LATEST routing after a manual pin:
gcloud run services update-traffic "$SERVICE" --project "$PROJECT" --region "$REGION" --to-revisions "$REVISION=10,<prev>=90" --quiet
gcloud run services update-traffic "$SERVICE" --project "$PROJECT" --region "$REGION" --to-revisions "<prev>=100" --quiet
gcloud run services update-traffic "$SERVICE" --project "$PROJECT" --region "$REGION" --to-latest --quiet
```

## Batch jobs and worker pools

Run Go or Python migration jobs, batch jobs, or workers on the same `@sha256:` digest, runtime SA, and pinned secrets, scheduled via Cloud Scheduler OIDC with `roles/run.invoker`.

On Python images using Alembic, copy `alembic.ini` and `alembic/` into the runtime stage or bundle migrations behind `<slug> migrate`:

```bash
# Go or bundled Python migration/worker job (or --command=alembic --args=upgrade,head when alembic.ini + alembic/ are copied into runner):
gcloud run jobs deploy <job> --project=<project> --region=<region> \
  --image=<registry>/<slug>@sha256:<digest> --service-account=<runtime-sa> \
  --max-retries=1 --task-timeout=15m --args=migrate
gcloud run jobs execute <job> --project=<project> --region=<region> --wait
gcloud run worker-pools deploy <worker> --project=<project> --region=<region> \
  --image=<registry>/<slug>@sha256:<digest> --service-account=<runtime-sa>
```

## Gotchas

- **Co-location**: Keep Cloud Run and Artifact Registry in the same project and region (WIF stays `global`).
- **Idle spend**: Keep `minScale: 0` unless cold starts justify spend, pairing alerts and hard caps per [production-hardening](production-hardening.md).
