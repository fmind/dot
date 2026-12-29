# Cloud Run Deployment Commands

Build, scan, sign, deploy, verify, and run batch jobs for private Cloud Run services.

## Workflow

### 1. Pin tools and validate locally

- Pin `cosign` and `trivy` per [upgrade-tools](../../../mise/references/upgrade-tools/GUIDE.md), run `mise run all`, then build and scan locally per [containerize](../../../infra/references/containerize/GUIDE.md).

```bash
mise use --pin cosign trivy && mise lock && mise install --locked cosign trivy
```

### 2. Build, push, scan, and sign (after authorization)

- Authenticate Docker to Artifact Registry (`gcloud auth configure-docker "<region>-docker.pkg.dev" --quiet`).
- Push one immutable `@sha256:` digest (or use `ko build --bare --platform=linux/amd64` for Go), then run Trivy vuln+secret, CycloneDX SBOM, and [cosign](../../../infra/references/cosign.md#release-sequence) per [containerize](../../../infra/references/containerize/GUIDE.md).

### 3. Deploy privately and verify

- Pin [secret versions](https://docs.cloud.google.com/run/docs/configuring/services/secrets) (never `latest`). Cloud Run injects `PORT`.
- Verify IAM and resolve tags with [verify-private.jq](templates/verify-private.jq), then probe `*.run.app` with [probe-candidate.sh](templates/probe-candidate.sh) (`401`/`403` unauth, `200` auth).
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
while IFS='=' read -r key val; do
  case "$key" in
    revision) REVISION="$val" ;;
    url) CANDIDATE_URL="$val" ;;
    service_url) SERVICE_URL="$val" ;;
  esac
done < tmp/candidate.env
bash .github/scripts/probe-candidate.sh --check-unauth --audience "$SERVICE_URL" --impersonate-service-account "$DEPLOY_SA" "$CANDIDATE_URL"
```

### 4. Seed a runtime secret when authorized

```bash
(
  set +x
  set -euo pipefail
  : "${API_KEY:?Supply API_KEY via secret store or scoped launcher}"
  case $API_KEY in *[$'\r\n']*) exit 1 ;; esac
  printf '%s' "$API_KEY" | gcloud secrets versions add api-key --project="<project>" --data-file=-
)
```

### 5. Wire on-demand deploy and CD

- Validate `IMAGE_REF` matches `@sha256:[0-9a-f]{64}$` and keep `deploy` out of hooks.
- Copy [deploy.yml](templates/deploy.yml) into `.github/workflows/cd.yml` plus [verify-private.jq](templates/verify-private.jq) and [probe-candidate.sh](templates/probe-candidate.sh) into `.github/scripts/`.
- Create the service once manually (`--no-traffic` fails on new services).
- Set `GCP_*`, `CLOUDRUN_SERVICE`, and `ENABLE_DEPLOY_CLOUDRUN=true`, align `gcloud_version`, and keep `ci` on `permissions: contents: read` ([github/ci-cd](../../../github/references/ci-cd/GUIDE.md)).

## Canary Promotion & Instant Rollback

```bash
# Optional canary split (verify SLOs and 5xx before shifting to 100):
gcloud run services update-traffic "$SERVICE" --project "$PROJECT" --region "$REGION" --to-revisions "$REVISION=10,<prev>=90" --quiet
# Promote or roll back:
gcloud run services update-traffic "$SERVICE" --project "$PROJECT" --region "$REGION" --to-revisions "$REVISION=100" --remove-tags candidate --quiet
gcloud run services update-traffic "$SERVICE" --project "$PROJECT" --region "$REGION" --to-revisions "<prev>=100" --quiet
```

## Batch Jobs and Worker Pools

Run migrations, ETL, or background agents on the same `@sha256:` digest, runtime SA, and pinned secrets (schedule jobs via Cloud Scheduler OIDC with `roles/run.invoker`).

```bash
gcloud run jobs deploy <job> --project=<project> --region=<region> \
  --image=<registry>/<slug>@sha256:<digest> --service-account=<runtime-sa> \
  --max-retries=1 --task-timeout=15m --command=alembic --args=upgrade,head
gcloud run jobs execute <job> --project=<project> --region=<region> --wait
gcloud run worker-pools deploy <worker> --project=<project> --region=<region> \
  --image=<registry>/<slug>@sha256:<digest> --service-account=<runtime-sa>
```
