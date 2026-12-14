---
name: cloud-run
description: "Deploy private Python services to Cloud Run via Artifact Registry and OIDC."
---

# Cloud Run Deployment

Deploy Python services to Cloud Run via immutable `@sha256:` digests, private IAM, keyless OIDC CD, and dedicated runtime service accounts.

[containerize](../../../infra/references/containerize/GUIDE.md) owns images, while [gcloud](../../SKILL.md) owns account, project, and region selection.

## Workflow

### 1. Confirm target and bootstrap once

- Verify gcloud account, project, region, service name, and Artifact Registry repo before deploying.
- Run [bootstrap.md](references/bootstrap.md) once for APIs, registry, separate runtime and deployer SAs, and WIF ([opentofu](../../../infra/references/opentofu/GUIDE.md) owns multi-service fleets).

### 2. Validate locally

- Pin, lock, and install Trivy and Cosign, build a non-root `linux/amd64` image, and pass `mise run all` plus `check:image` ([deployment.md](references/deployment.md), [containerize](../../../infra/references/containerize/GUIDE.md)).

### 3. Publish, sign, and deploy privately

- Once authorized, build and push one `@sha256:` digest and run [cosign release sequence](../../../infra/references/docker/references/cosign.md#release-sequence).
- Deploy with `--service-account` plus `--invoker-iam-check --no-allow-unauthenticated` (or [service.yaml](templates/service.yaml)), and optionally wire [deploy.yml](templates/deploy.yml) plus [verify-private.py](templates/verify-private.py).

### 4. Verify and report

- Confirm the private-IAM postcondition plus health and readiness checks.
- Report ready revision, `@sha256:` digest, pinned secret versions, runtime SA, traffic split, and rollback revision.

## Batch Jobs & Schedules

Use Cloud Run Jobs for Alembic migrations, batch ETL, and offline ML runs with the same `@sha256:` digest, runtime SA, and Secret Manager pins as the web service, and trigger recurring runs via Cloud Scheduler OIDC (`roles/run.invoker` on the job).

```bash
gcloud run jobs deploy <job> --project=<project> --region=<region> \
  --image=<registry>/<slug>@sha256:<digest> --service-account=<runtime-sa> \
  --max-retries=1 --task-timeout=15m --command=alembic --args=upgrade,head
gcloud run jobs execute <job> --project=<project> --region=<region> --wait
```

## Gotchas

### Access and Zero-Trust

- **Default to private access**: Grant `roles/run.invoker` narrowly, front with an authenticating load balancer, or pass `gcloud run deploy --iap` for browser users via [IAP](https://docs.cloud.google.com/run/docs/securing/identity-aware-proxy-cloud-run).
- **Layer GCP Zero-Trust on regulated workloads**: Use `--vpc-egress=private-ranges-only` (or `all-traffic`) with Direct VPC Egress for private DB/API access, Cloud Armor for WAF and rate limits behind public load balancers, `--binary-authorization=default` for admission-time attestation checks, and VPC Service Controls for data exfiltration perimeters.

### Revisions and digests

- **Bind every step to one `@sha256:` digest**: Build, scan, sign, attest, deploy, verify, and roll back the exact same digest.
- **Promote named revisions, never `LATEST`**: Deploy `no_traffic` candidates, test the tag URL, then shift 100% traffic to the verified revision and drop the tag.
- **Co-locate service and registry**: Keep Cloud Run and Artifact Registry in the same project and region while WIF pools stay `global`.

### Scaling and spend

- **Cap DB pools against `max_connections`**: Keep `max_instances * (pool_size + max_overflow)` (SQLAlchemy defaults: `5 + 10` per worker) under `max_connections` minus admin headroom, and add a pooler before raising limits.
- **Keep `minScale: 0` unless cold starts justify idle spend**: For hard ceilings, propose a Cloud Billing [spend cap](https://docs.cloud.google.com/billing/docs/how-to/budgets-spend-caps) (requires billing authority, lags slightly, and halts Cloud Run when exceeded).

## References

- [bootstrap](references/bootstrap.md): Bootstrap Cloud Run project APIs, Artifact Registry, service accounts, and WIF.
- [deployment](references/deployment.md): Build, scan, sign, deploy private Cloud Run revisions, and verify IAM.

## Official Skills

- Upstream `google/skills` (`skills/cloud`) installs via [google-developer](../google-developer.md), while [gcloud](../../SKILL.md) covers CLI guardrails.

## Documentation

- [Cloud Run](https://docs.cloud.google.com/run/docs) ([release notes](https://docs.cloud.google.com/run/docs/release-notes))
- [Artifact Registry](https://docs.cloud.google.com/artifact-registry/docs) ([release notes](https://docs.cloud.google.com/artifact-registry/docs/release-notes))
- [Workload Identity Federation](https://docs.cloud.google.com/iam/docs/workload-identity-federation)
- Companion skills: [containerize](../../../infra/references/containerize/GUIDE.md), [github/ci-cd](../../../github/references/ci-cd/GUIDE.md), [gcloud](../../SKILL.md), [opentofu](../../../infra/references/opentofu/GUIDE.md), [code-security](../../../code-security/references/code-review/GUIDE.md).
