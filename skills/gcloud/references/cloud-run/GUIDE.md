---
name: cloud-run
description: "Deploy private Go and Python services to Cloud Run via Artifact Registry and OIDC."
---

# Cloud Run Deployment

Deploy Go and Python services to Cloud Run via immutable `@sha256:` digests, private IAM, keyless OIDC CD, and dedicated runtime service accounts.

[containerize](../../../infra/references/containerize/GUIDE.md) owns images, while [gcloud](../../SKILL.md) owns account, project, and region selection.

## Workflow

### 1. Confirm target and bootstrap once

- Verify gcloud account, project, region, service name, and Artifact Registry repo before deploying.
- Run [bootstrap.md](references/bootstrap.md) once for APIs, registry, separate runtime and deployer SAs, and WIF ([opentofu](../../../infra/references/opentofu/GUIDE.md) owns multi-service fleets).

### 2. Validate locally

- Pin, lock, and install Trivy and Cosign, build a non-root `linux/amd64` image, and pass `mise run all` plus `check:image`.
- Follow [deployment.md](references/deployment.md) and [containerize](../../../infra/references/containerize/GUIDE.md) for commands.

### 3. Publish, sign, and deploy privately

- Once authorized, build and push one `@sha256:` digest and run the [cosign release sequence](../../../infra/references/cosign.md#release-sequence).
- Deploy with `--service-account` plus `--invoker-iam-check --no-allow-unauthenticated` (or [service.yaml](templates/service.yaml), setting `GOMEMLIMIT` to ~80% of memory for Go).
- Go services wire [deploy-go.yml](templates/deploy-go.yml) with shared [verify-private.jq](templates/verify-private.jq) and [probe-candidate](templates/probe-candidate/main.go) under `.github/scripts/`.
- Python services wire [deploy.yml](templates/deploy.yml) with shared [verify-private.jq](templates/verify-private.jq) and [probe-candidate.py](templates/probe-candidate.py) under `.github/scripts/`.
- Use **Cloud Run Worker Pools** for non-HTTP queue-driven background or AI agents instead of idle services.

### 4. Verify and report

- Confirm the private-IAM postcondition plus health and readiness checks.
- Report ready revision, `@sha256:` digest, pinned secret versions, runtime SA, traffic split, and rollback revision.

## Gotchas

### Access and Zero-Trust

- **Default to private access**: Grant `roles/run.invoker` narrowly, front with an authenticating load balancer, or pass `--iap` for browser users via [IAP](https://docs.cloud.google.com/run/docs/securing/identity-aware-proxy-cloud-run).
- **Direct VPC Egress**: Route private DB and API traffic with `--vpc-egress=private-ranges-only` or `all-traffic`.
- **Edge and admission controls**: Add Cloud Armor behind public load balancers, `--binary-authorization=default` for attestation checks, and VPC Service Controls for exfiltration perimeters.

### Revisions and digests

- **Bind every step to one `@sha256:` digest**: Build, scan, sign, attest, deploy, verify, and roll back the exact same digest.
- **Promote named revisions, never `LATEST`**: Deploy `no_traffic` candidates, test the tag URL, then shift 100% traffic and drop the tag.
- **Co-locate service and registry**: Keep Cloud Run and Artifact Registry in the same project and region while WIF pools stay `global`.

### Scaling and spend

- **Cap DB pools against `max_connections`**: Keep `max_instances * (pool_size + max_overflow)` under `max_connections` minus admin headroom, and add a pooler before raising limits.
- **Keep `minScale: 0` by default**: Raise only when cold starts justify idle spend.
- **Set hard billing ceilings**: Propose a Cloud Billing [spend cap](https://docs.cloud.google.com/billing/docs/how-to/budgets-spend-caps) (requires billing authority, lags slightly, and halts Cloud Run when exceeded).

## References

- [bootstrap](references/bootstrap.md): Bootstrap Cloud Run project APIs, Artifact Registry, service accounts, and WIF.
- [deployment](references/deployment.md): Build, scan, sign, deploy private Cloud Run revisions, verify IAM, and run batch jobs.

## Official Skills

- Upstream `google/skills` (`skills/cloud`) installs via [google-developer](../google-developer.md), while [gcloud](../../SKILL.md) covers CLI guardrails.

## Documentation

- [observability-sre](../observability-sre/GUIDE.md)
- [networking-edge](../networking-edge/GUIDE.md)
- [data-resilience](../data-resilience/GUIDE.md)
- [Cloud Run](https://docs.cloud.google.com/run/docs)
- [Artifact Registry](https://docs.cloud.google.com/artifact-registry/docs)
- [Workload Identity Federation](https://docs.cloud.google.com/iam/docs/workload-identity-federation)
- [github/ci-cd](../../../github/references/ci-cd/GUIDE.md)
