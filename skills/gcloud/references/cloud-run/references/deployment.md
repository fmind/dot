# Cloud Run Deployment Commands

Build, scan, sign, deploy, verify, and run batch jobs for private Cloud Run services.

## Workflow

### 1. Pin and install image tools

- Pin Cosign and Trivy in `mise.toml` per [upgrade-tools](../../../../mise/references/upgrade-tools/GUIDE.md).

```bash
mise use --pin cosign trivy && mise lock && mise install --locked cosign trivy
```

### 2. Validate locally

- Target `--platform linux/amd64` in `build:image`, then run local gates.

```bash
uv sync --locked && mise run all && mise run check:image
```

### 3. Build and push after authorization

- Capture BuildKit's validated `@sha256:` digest before scanning or deploying.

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
```

### 4. Scan, sign, and attest `$IMAGE`

- Scan and emit SBOM, then run [cosign release sequence](../../../../infra/references/cosign.md#release-sequence).

```bash
trivy --config trivy.yaml image --scanners vuln,secret --skip-dirs '' --platform linux/amd64 "$IMAGE"
trivy --config trivy.yaml image --skip-dirs '' --scanners '' --platform linux/amd64 --format cyclonedx --output tmp/sbom.cdx.json "$IMAGE"
```

### 5. Deploy privately and verify

- Pin [secret versions](https://docs.cloud.google.com/run/docs/configuring/services/secrets) (never `latest`), noting Cloud Run injects `PORT`.
- Dump `service.json`, `service-iam.json`, and `project-iam.json` for [verify-private.py](../templates/verify-private.py).
- Run [probe-candidate.py](../templates/probe-candidate.py) with canonical `--audience` (`401`/`403` unauth, `200` auth).

```bash
PROJECT="<project>" REGION="<region>" SERVICE="<slug>"
gcloud run deploy "$SERVICE" --project="$PROJECT" --image="$IMAGE" --region="$REGION" \
  --service-account="${SERVICE}-runtime@${PROJECT}.iam.gserviceaccount.com" \
  --set-env-vars=HOST=0.0.0.0,ENVIRONMENT=production --set-secrets=DATABASE_URL=database-url:<version> \
  --invoker-iam-check --no-allow-unauthenticated
gcloud run services describe "$SERVICE" --project "$PROJECT" --region "$REGION" --format=json > tmp/service.json
gcloud run services get-iam-policy "$SERVICE" --project "$PROJECT" --region "$REGION" --format=json > tmp/service-iam.json
gcloud projects get-iam-policy "$PROJECT" --format=json > tmp/project-iam.json
python3 -I .github/scripts/verify-private.py tmp "$SERVICE"
SERVICE_URL="$(gcloud run services describe "$SERVICE" --project "$PROJECT" --region "$REGION" --format='value(status.url)')"
python3 -I .github/scripts/probe-candidate.py --check-unauth --audience "$SERVICE_URL" --impersonate-service-account "$DEPLOY_SA" "$CANDIDATE_URL"
```

### 6. Seed a runtime secret when authorized

- Validate single-line `API_KEY` in memory before piping to `gcloud`.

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

- Keep `deploy` out of hooks and validate `IMAGE_REF` matches `@sha256:[0-9a-f]{64}$`.
- Copy [deploy.yml](../templates/deploy.yml) to `.github/workflows/cd.yml` (merging with [cd-container.yml](../../../../github/references/ci-cd/templates/cd-container.yml) if shared).
- Copy `verify-private.py` and `probe-candidate.py` to `.github/scripts/`.
- Create the service once manually because `--no-traffic` fails on new services.
- Set `GCP_*`, `CLOUDRUN_SERVICE`, and `ENABLE_DEPLOY_CLOUDRUN=true`, align `gcloud_version`, and keep `ci` uncredentialed with `permissions: contents: read` ([github/ci-cd](../../../../github/references/ci-cd/GUIDE.md)).

## Batch Jobs and Schedules

- Run migrations, batch ETL, and offline ML as Cloud Run Jobs using the same `@sha256:` digest, runtime SA, and Secret Manager pins.
- Trigger recurring runs via Cloud Scheduler OIDC with `roles/run.invoker` on the job.

```bash
gcloud run jobs deploy <job> --project=<project> --region=<region> \
  --image=<registry>/<slug>@sha256:<digest> --service-account=<runtime-sa> \
  --max-retries=1 --task-timeout=15m --command=alembic --args=upgrade,head
gcloud run jobs execute <job> --project=<project> --region=<region> --wait
```
