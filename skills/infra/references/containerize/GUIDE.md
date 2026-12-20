---
name: containerize
description: "Build, scan, sign, and verify Python container images with Trivy and Cosign."
---

# Containerize

Build reproducible, non-root `uv` Python images locally, verify `@sha256:` digests, and push only within authorized registry scope ([cloud-run](../../../gcloud/references/cloud-run/GUIDE.md) deploys, [trivy](../../../code-security/references/trivy/GUIDE.md) scans, [cosign](../docker/references/cosign.md) signs).

## Workflow

### 1. Check headroom and copy templates

- Check `dot doctor --headroom`, `docker context ls`, `docker system df`, and `docker buildx ls`, staying within the [resource cleanup](../docker/GUIDE.md#3-clean-up-task-artifacts) floor and recording task-owned names and IDs.
- Adopt [Dockerfile](templates/Dockerfile), [.dockerignore](templates/.dockerignore), and [trivy.yaml](../../../code-security/references/trivy/templates/trivy.yaml) (set `TRIVY_CONFIG = "trivy.yaml"` in `mise.toml` `[env]` for `check:image`), set `<slug>`, verify base digests, and add [compose.yaml](templates/compose.yaml) (loopback Postgres/pgvector) for local stateful deps.

### 2. Build local archive and wire `mise.toml`

- Keep local builds and scans free of registry writes.

```toml
[tasks."build:image"]
description = "Build the Python OCI image locally"
run = ["mkdir -p tmp", "docker buildx build --tag <slug>:local --output type=docker,dest=tmp/image.tar ."]

[tasks."check:image"]
description = "Scan the local OCI image"
depends = ["build:image"]
run = "trivy --config trivy.yaml image --skip-dirs '' --scanners vuln,secret --input tmp/image.tar"
```

### 3. Smoke-test under least privilege

- Load `tmp/image.tar` and test `/health` and `/ready` (or CLI exit codes), adding `--read-only` when no filesystem writes occur.

```bash
docker load --input tmp/image.tar
docker run --rm --cap-drop=ALL --security-opt=no-new-privileges \
  -p 127.0.0.1:8080:8080 --env-file <env-file> \
  -e HOST=0.0.0.0 -e PORT=8080 -e ENVIRONMENT=production <slug>:local
```

### 4. Push, sign, attest, and clean up (when authorized)

- Pass explicit `--platform` (`linux/amd64` or `linux/amd64,linux/arm64`), validate `containerimage.digest` (`^sha256:[0-9a-f]{64}$`), and record `$IMAGE_REPOSITORY@$DIGEST`.
- Run the [cosign release sequence](../docker/references/cosign.md#release-sequence) on `$IMAGE_REPOSITORY@$DIGEST` (automated in [cd-container.yml](../../../github/references/ci-cd/templates/cd-container.yml)), scan live deployed digests weekly with a read-only WIF job (`check:image:deployed`, retaining advisory artifacts), and clean task-owned artifacts per [resource cleanup](../docker/GUIDE.md#3-clean-up-task-artifacts).

```bash
# push when authorized:
docker buildx build --platform linux/amd64 --push --tag "$IMAGE_REPOSITORY:$TAG" --metadata-file tmp/image-metadata.json .
```

## Gotchas

### Images and builds

- **Use `uv sync --locked`, not `--frozen`**: `--locked` catches stale `uv.lock`, while `--frozen` ignores `pyproject.toml` drift.
- **Distroless default**: [Dockerfile](templates/Dockerfile) pairs `debian:trixie-slim` and `uv python install` with `gcr.io/distroless/cc-debian13:nonroot` (UID `65532:65532`, zero shell or apt, `cc-debian13` over `base-debian13` for `libgcc_s.so.1`) and strips `/python/*/lib/python*/{site-packages,ensurepip}`, `include`, and `share` to drop vendored `setuptools` CVEs and ~18 MiB.
- **Base image alternatives**: Opt into digest-pinned `cgr.dev/chainguard/glibc-dynamic:latest` for zero-CVE Wolfi (~140 MiB, floating free-tier tag), `python:3.15-alpine` for smallest pure-ASGI images (musl caveats on ML/gRPC wheels), or `python:3.15-slim-trixie` when a shell is required (`ca-certificates` preinstalled).
- **Copy unbundled trees**: `[tool.uv] package = false` ([Django bootstrap](../../../python/references/django/references/bootstrap.md)) or root `templates/`/`static/` must copy root-owned app sources into the runtime stage.

### Scanning and hygiene

- **Scope image scans to `--scanners vuln,secret`**: `trivy.yaml` enables `license` scanning at `HIGH`/`CRITICAL`, which flags base OS GPL/LGPL libraries (`glibc`, `libgcc`) on every Linux image.
- **Scan `/app/.venv` and audit licenses separately**: Keep `--skip-dirs ''` so `/app/.venv` is scanned, and audit installed Python package licenses against the CycloneDX SBOM or a reviewed `.trivyignore.yaml` OS-license allowlist (`uv.lock` has no license metadata and `trivy.yaml` skips `**/.venv`).
- **Exclude secrets**: [.dockerignore](templates/.dockerignore) drops `.venv`, caches, DBs, `.git`, `.env*`, and `gha-creds-*.json`.
- **Lint and update Dockerfiles**: Bump tags and digests together via [upgrade-tools](../../../mise/references/upgrade-tools/GUIDE.md), reuse shared Buildx cache, and optionally pin `hadolint` (`mise use --pin hadolint`) alongside `docker buildx build --check` and Trivy.

### Healthchecks

- **Compose vs platform probes**: Use Compose `healthcheck:` for local deps and Cloud Run or Kubernetes `readinessProbe`/`livenessProbe` in production.
- **Standalone distroless healthcheck**: Use exec-form Python (`HEALTHCHECK CMD ["python", "-c", "import urllib.request; urllib.request.urlopen('http://127.0.0.1:8080/health', timeout=2)"]`).

## Documentation

- [Multi-stage builds](https://docs.docker.com/build/building/multi-stage/)
- [uv Docker](https://docs.astral.sh/uv/guides/integration/docker/)
- [Docker releases](https://docs.docker.com/engine/release-notes/)
- Companion skills: [python/foundation](../../../python/references/foundation/GUIDE.md), [cloud-run](../../../gcloud/references/cloud-run/GUIDE.md), [trivy](../../../code-security/references/trivy/GUIDE.md), [github/ci-cd](../../../github/references/ci-cd/GUIDE.md).
