---
name: cloud-run
description: "Deploy private Go and Python services, jobs, and workers to Cloud Run via Artifact Registry and WIF."
---

# Cloud Run Deployment

Deploy Go and Python services via one `@sha256:` digest, private IAM, keyless WIF CD, and dedicated runtime SAs.

[containerize](../../../infra/references/containerize.md) owns images, [bootstrap](bootstrap.md) owns APIs/AR/SAs/WIF, and [gcloud](../../SKILL.md) owns identity.

## Workflow

### 1. Bootstrap, pin tools, and validate locally

- Run [bootstrap](bootstrap.md) once, using `gcloud run deploy` (`GOMEMLIMIT` ~80% for Go), a checked-in Knative `service.yaml` (`gcloud run services replace`), or [opentofu](../../../infra/references/opentofu.md).
- Pin `trivy` in `mise.toml`, pass `mise run all`, and build/scan locally per [containerize](../../../infra/references/containerize.md).

### 2. Push, scan, and deploy privately

- Auth Docker (`gcloud auth configure-docker "<region>-docker.pkg.dev" --quiet`), push one `@sha256:` digest, and scan with Trivy.
- Deploy privately with `--no-traffic --tag=candidate --invoker-iam-check --no-allow-unauthenticated`.
- Pin numeric secret versions (never `latest`), noting Cloud Run injects `PORT`.
- Verify service IAM rejects `allUsers`/`allAuthenticatedUsers`.
- Probe `/health` unauthenticated (`401`/`403`), then authenticated (`200`) with an identity token passed on stdin (`curl -K -`).
- Note that LB-only services (`internal-and-cloud-load-balancing`) return `404` on direct `*.run.app` URLs.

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

- Copy [deploy.yml](../../templates/cloud-run/deploy.yml) into `.github/workflows/cd.yml` and run `arbitre update --apply`.
- Create the service once manually (`--no-traffic` fails on brand-new services) and configure the repository `vars.*` declared in `deploy.yml`.
- Report ready revision, `@sha256:` digest, pinned secret versions, runtime SA, traffic split, and rollback revision.

```bash
# Canary, promote (never LATEST), or roll back:
gcloud run services update-traffic "$SERVICE" --project "$PROJECT" --region "$REGION" --to-revisions "$REVISION=10,<prev>=90" --quiet
gcloud run services update-traffic "$SERVICE" --project "$PROJECT" --region "$REGION" --to-revisions "$REVISION=100" --remove-tags candidate --quiet
gcloud run services update-traffic "$SERVICE" --project "$PROJECT" --region "$REGION" --to-revisions "<prev>=100" --quiet
```

## Batch Jobs and Worker Pools

Run Go or Python migration jobs, batch jobs, or workers on the same `@sha256:` digest, runtime SA, and pinned secrets.

Schedule jobs via Cloud Scheduler OIDC with `roles/run.invoker`.

```bash
# Go migration or one-shot worker job (use --command=alembic --args=upgrade,head on Python):
gcloud run jobs deploy <job> --project=<project> --region=<region> \
  --image=<registry>/<slug>@sha256:<digest> --service-account=<runtime-sa> \
  --max-retries=1 --task-timeout=15m --args=migrate
gcloud run jobs execute <job> --project=<project> --region=<region> --wait
gcloud run worker-pools deploy <worker> --project=<project> --region=<region> \
  --image=<registry>/<slug>@sha256:<digest> --service-account=<runtime-sa>
```

## Gotchas

- **Zero-Trust controls**: Scope `roles/run.invoker` narrowly and use native `--iap` for internal browser apps (zero LB spend).
- **Public edge**: Front public domains with Cloud Armor per [production-hardening](../production-hardening.md).
- **Co-location**: Keep Cloud Run and Artifact Registry in the same project and region (WIF stays `global`).
- **Connection pools**: Keep `max_instances * (pool_size + max_overflow)` under DB `max_connections`.
- **Scaling and spend caps**: Keep `minScale: 0` unless cold starts justify spend, and pair Cloud Billing budgets with spend caps ([docs](https://docs.cloud.google.com/billing/docs/how-to/budgets-spend-caps)).
