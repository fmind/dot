# Cloud Run Deployment Commands

Build, scan, sign, deploy, verify, and run batch jobs for private Cloud Run services.

## Workflow

### 1. Pin tools ([upgrade-tools](../../../../mise/references/upgrade-tools/GUIDE.md))

```bash
mise use --pin cosign trivy && mise lock && mise install --locked cosign trivy
```

### 2. Validate locally (`linux/amd64`)

```bash
# Go services:
go mod download && mise run all && mise run check:image
# Python services:
uv sync --locked && mise run all && mise run check:image
```

### 3. Build and push digest (after authorization)

```bash
set -euo pipefail
IMAGE_REPOSITORY="<region>-docker.pkg.dev/<project>/<repository>/<slug>"
TAG="<tag>"
[[ "$IMAGE_REPOSITORY" =~ ^[^[:space:]@]+$ && "$TAG" =~ ^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$ ]]
gcloud auth configure-docker "<region>-docker.pkg.dev" --quiet
mkdir -p tmp
docker buildx build --platform linux/amd64 --push --tag "$IMAGE_REPOSITORY:$TAG" --metadata-file tmp/image-metadata.json .
DIGEST="$(jq -er '."containerimage.digest" | select(test("^sha256:[0-9a-f]{64}$"))' tmp/image-metadata.json)"
IMAGE="$IMAGE_REPOSITORY@$DIGEST"
# Optional Dockerfile-free Go static build (set KO_DOCKER_REPO="$IMAGE_REPOSITORY"):
# ko build --bare --platform=linux/amd64 --tags="$TAG" ./cmd/<slug>
```

### 4. Scan, emit SBOM, and sign ([cosign](../../../../infra/references/cosign.md#release-sequence))

```bash
trivy --config trivy.yaml image --scanners vuln,secret --skip-dirs '' --platform linux/amd64 "$IMAGE"
trivy --config trivy.yaml image --skip-dirs '' --scanners '' --platform linux/amd64 --format cyclonedx --output tmp/sbom.cdx.json "$IMAGE"
```

### 5. Deploy privately and verify

- Pin [secret versions](https://docs.cloud.google.com/run/docs/configuring/services/secrets) (never `latest`). Cloud Run injects `PORT`.
- Verify IAM and resolve tags with shared [verify-private.jq](../templates/verify-private.jq), and probe with [probe-candidate](../templates/probe-candidate/main.go) (Go) or [probe-candidate.py](../templates/probe-candidate.py) (Python) for `401`/`403` unauth and `200` auth.

```bash
PROJECT="<project>" REGION="<region>" SERVICE="<slug>"
DEPLOY_SA="${SERVICE}-deployer@${PROJECT}.iam.gserviceaccount.com"
gcloud run deploy "$SERVICE" --project="$PROJECT" --image="$IMAGE" --region="$REGION" \
  --service-account="${SERVICE}-runtime@${PROJECT}.iam.gserviceaccount.com" \
  --set-env-vars=HOST=0.0.0.0,ENVIRONMENT=production --set-secrets=DATABASE_URL=database-url:<version> \
  --no-traffic --tag=candidate --invoker-iam-check --no-allow-unauthenticated
gcloud run services describe "$SERVICE" --project "$PROJECT" --region "$REGION" --format=json > tmp/service.json
gcloud run services get-iam-policy "$SERVICE" --project "$PROJECT" --region "$REGION" --format=json > tmp/service-iam.json
gcloud projects get-iam-policy "$PROJECT" --format=json > tmp/project-iam.json
jq -ern -f .github/scripts/verify-private.jq \
  --arg mode verify --arg service "$SERVICE" \
  --slurpfile svc tmp/service.json \
  --slurpfile svc_iam tmp/service-iam.json \
  --slurpfile proj_iam tmp/project-iam.json
jq -ern -f .github/scripts/verify-private.jq \
  --arg mode resolve --arg tag candidate \
  --slurpfile svc tmp/service.json > tmp/candidate.env
# Python: replace `go run ./.github/scripts/probe-candidate` with `python3 -I .github/scripts/probe-candidate.py`.
while IFS='=' read -r key val; do
  case "$key" in
    url) CANDIDATE_URL="$val" ;;
    service_url) SERVICE_URL="$val" ;;
  esac
done < tmp/candidate.env
go run ./.github/scripts/probe-candidate --check-unauth --audience "$SERVICE_URL" --impersonate-service-account "$DEPLOY_SA" "$CANDIDATE_URL"
```

### 6. Seed a runtime secret when authorized

```bash
(
  set +x
  set -euo pipefail
  : "${API_KEY:?Supply API_KEY via secret store or scoped launcher}"
  case $API_KEY in *[$'\r\n']*) exit 1 ;; esac
  printf '%s' "$API_KEY" | gcloud secrets versions add api-key --project="<project>" --data-file=-
)
```

### 7. Wire on-demand deploy and CD

- Validate `IMAGE_REF` matches `@sha256:[0-9a-f]{64}$` and keep `deploy` out of hooks.
- Copy [deploy-go.yml](../templates/deploy-go.yml) (plus `verify-private.jq` and `probe-candidate/main.go`) on Go repos into `.github/workflows/cd.yml` and `.github/scripts/`.
- On Python repos, copy [deploy.yml](../templates/deploy.yml) (plus `verify-private.jq` and `probe-candidate.py`) instead.
- Create the service once manually (`--no-traffic` fails on new services).
- Set `GCP_*`, `CLOUDRUN_SERVICE`, and `ENABLE_DEPLOY_CLOUDRUN=true`, align `gcloud_version`, and keep `ci` on `permissions: contents: read` ([github/ci-cd](../../../../github/references/ci-cd/GUIDE.md)).

## Canary Promotion & Instant Rollback

```bash
# Optional canary split (verify SLOs and 5xx before shifting to 100):
gcloud run services update-traffic "$SERVICE" --project "$PROJECT" --region "$REGION" --to-revisions "$REVISION=10,<prev>=90" --quiet
# Promote or roll back:
gcloud run services update-traffic "$SERVICE" --project "$PROJECT" --region "$REGION" --to-revisions "$REVISION=100" --remove-tags candidate --quiet
gcloud run services update-traffic "$SERVICE" --project "$PROJECT" --region "$REGION" --to-revisions "<prev>=100" --quiet
```

## Batch Jobs and Schedules

Run migrations, ETL, or offline ML on the same `@sha256:` digest, runtime SA, and pinned secrets (schedule via Cloud Scheduler OIDC with `roles/run.invoker`).

```bash
gcloud run jobs deploy <job> --project=<project> --region=<region> \
  --image=<registry>/<slug>@sha256:<digest> --service-account=<runtime-sa> \
  --max-retries=1 --task-timeout=15m --command=alembic --args=upgrade,head
gcloud run jobs execute <job> --project=<project> --region=<region> --wait
```

## Worker Pools

Use **Worker Pools** for continuous non-HTTP queue consumers or background Go/AI agents.

```bash
gcloud run worker-pools deploy <worker> --project=<project> --region=<region> \
  --image=<registry>/<slug>@sha256:<digest> --service-account=<runtime-sa>
```
