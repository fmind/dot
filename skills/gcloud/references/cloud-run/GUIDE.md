---
name: cloud-run
description: "Deploy private Go and Python services to Cloud Run via Artifact Registry and OIDC."
---

# Cloud Run Deployment

Deploy Go and Python services via one `@sha256:` digest, private IAM, keyless OIDC CD, and dedicated runtime SAs.

[containerize](../../../infra/references/containerize/GUIDE.md) owns images, [bootstrap](bootstrap.md) owns APIs/AR/SAs/WIF, and [gcloud](../../SKILL.md) owns identity.

## Workflow

### 1. Bootstrap, pin tools, and validate locally

- Run [bootstrap.md](bootstrap.md) once, using [service.yaml](templates/service.yaml) (`GOMEMLIMIT` ~80% for Go) or [opentofu](../../../infra/references/opentofu/GUIDE.md).
- Pin `cosign` and `trivy` (`mise use --pin cosign trivy && mise lock`), pass `mise run all`, and build/scan locally per [containerize](../../../infra/references/containerize/GUIDE.md).

### 2. Push, scan, sign, and deploy privately

- Auth Docker (`gcloud auth configure-docker "<region>-docker.pkg.dev" --quiet`) and push one `@sha256:` digest (or `ko build --bare --platform=linux/amd64` for Go).
- Run Trivy vuln+secret, CycloneDX SBOM, and [cosign](../../../infra/references/cosign.md#release-sequence) on that digest.
- Pin numeric secret versions (never `latest`). Cloud Run injects `PORT`.
- Verify IAM with [verify-private.jq](templates/verify-private.jq), then probe with [probe-candidate.sh](templates/probe-candidate.sh).
- LB-only services (`internal-and-cloud-load-balancing`) return `404` on direct `*.run.app` URLs, so probe via the LB or internal runner instead.

```bash
PROJECT="<project>" REGION="<region>" SERVICE="<slug>"
DEPLOY_SA="${SERVICE}-deployer@${PROJECT}.iam.gserviceaccount.com"
gcloud run deploy "$SERVICE" --project="$PROJECT" --image="$IMAGE" --region="$REGION" \
  --service-account="${SERVICE}-runtime@${PROJECT}.iam.gserviceaccount.com" \
  --set-env-vars=HOST=0.0.0.0,ENVIRONMENT=production \
  --no-traffic --tag=candidate --invoker-iam-check --no-allow-unauthenticated
gcloud run services describe "$SERVICE" --project "$PROJECT" --region "$REGION" --format=json > tmp/service.json
gcloud run services get-iam-policy "$SERVICE" --project "$PROJECT" --region "$REGION" --format=json > tmp/service-iam.json
gcloud projects get-iam-policy "$PROJECT" --format=json > tmp/project-iam.json
jq -ern -f .github/scripts/verify-private.jq \
  --arg mode verify --arg service "$SERVICE" \
  --slurpfile svc tmp/service.json --slurpfile svc_iam tmp/service-iam.json --slurpfile proj_iam tmp/project-iam.json
jq -ern -f .github/scripts/verify-private.jq \
  --arg mode resolve --arg tag candidate --slurpfile svc tmp/service.json > tmp/candidate.env
bash .github/scripts/probe-candidate.sh --check-unauth --audience "$SERVICE_URL" --impersonate-service-account "$DEPLOY_SA" "$CANDIDATE_URL"
```

### 3. Seed a runtime secret when authorized

```bash
(
  set +x
  set -euo pipefail
  : "${API_KEY:?Supply API_KEY via secret store or scoped launcher}"
  case $API_KEY in *[$'\r\n']*) exit 1 ;; esac
  printf '%s' "$API_KEY" | gcloud secrets versions add api-key --project="<project>" --data-file=-
)
```

### 4. Wire CD, promote, and roll back

- Validate `IMAGE_REF` matches `@sha256:[0-9a-f]{64}$` and keep `deploy` out of hooks.
- Copy [deploy.yml](templates/deploy.yml) into `.github/workflows/cd.yml` plus [verify-private.jq](templates/verify-private.jq) and [probe-candidate.sh](templates/probe-candidate.sh) into `.github/scripts/`.
- Create the service once manually (`--no-traffic` fails on new services).
- Set `GCP_*`, `CLOUDRUN_SERVICE`, and `ENABLE_DEPLOY_CLOUDRUN=true`, align `gcloud_version`, and keep `ci` on `permissions: contents: read` ([ci-cd](../../../github/references/ci-cd/GUIDE.md)).
- Report ready revision, `@sha256:` digest, pinned secret versions, runtime SA, traffic split, and rollback revision.

```bash
# Canary, promote (never LATEST), or roll back:
gcloud run services update-traffic "$SERVICE" --project "$PROJECT" --region "$REGION" --to-revisions "$REVISION=10,<prev>=90" --quiet
gcloud run services update-traffic "$SERVICE" --project "$PROJECT" --region "$REGION" --to-revisions "$REVISION=100" --remove-tags candidate --quiet
gcloud run services update-traffic "$SERVICE" --project "$PROJECT" --region "$REGION" --to-revisions "<prev>=100" --quiet
```

## Batch Jobs and Worker Pools

Run jobs or background AI agents on the same `@sha256:` digest, runtime SA, and pinned secrets. Schedule jobs via Cloud Scheduler OIDC with `roles/run.invoker`.

```bash
gcloud run jobs deploy <job> --project=<project> --region=<region> \
  --image=<registry>/<slug>@sha256:<digest> --service-account=<runtime-sa> \
  --max-retries=1 --task-timeout=15m --command=alembic --args=upgrade,head
gcloud run jobs execute <job> --project=<project> --region=<region> --wait
gcloud run worker-pools deploy <worker> --project=<project> --region=<region> \
  --image=<registry>/<slug>@sha256:<digest> --service-account=<runtime-sa>
```

## Gotchas

- **Zero-Trust controls**: Scope `roles/run.invoker` narrowly, use `--iap` for browsers, Direct VPC Egress, `--binary-authorization=default`, and VPC Service Controls.
- Front public load balancers with Cloud Armor per [networking-edge](../networking-edge/GUIDE.md).
- **Co-location and pools**: Keep Cloud Run and Artifact Registry in the same project and region (WIF stays `global`).
- Keep `max_instances * (pool_size + max_overflow)` under `max_connections` minus admin headroom.
- **Scaling and spend caps**: Keep `minScale: 0` unless cold starts justify spend, and propose a Cloud Billing [spend cap](https://docs.cloud.google.com/billing/docs/how-to/budgets-spend-caps) (lags slightly, halts Cloud Run).
