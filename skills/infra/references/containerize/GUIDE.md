---
name: containerize
description: "Build, scan, sign, and verify Python and Go container images with Docker, ko, Trivy, and Cosign."
---

# Containerize

Build reproducible, non-root Python and Go images locally, verify `@sha256:` digests, and push only when authorized.

Owners: [docker](../docker/GUIDE.md), [trivy](../../../code-security/references/trivy/GUIDE.md), [cosign](../cosign.md), [cloud-run](../../../gcloud/references/cloud-run/GUIDE.md).

## Workflow

### 1. Check headroom and copy templates

- Check headroom and context, recording task-owned IDs per [cleanup](../docker/GUIDE.md#3-clean-up-task-artifacts).
- Copy [Dockerfile](templates/Dockerfile), [.dockerignore](templates/.dockerignore), and [trivy.yaml](../../../code-security/references/trivy/templates/trivy.yaml) with `TRIVY_NO_PROGRESS = "true"` in `mise.toml` `[env]` (pass `--config trivy.yaml` explicitly).
- Set `<slug>`, verify base digests, and add [compose.yaml](templates/compose.yaml) for local Postgres/pgvector deps.

```bash
dot doctor --headroom && docker context ls && docker system df && docker buildx ls
```

### 2. Build local archive and wire `mise.toml`

- Keep local builds and scans free of registry writes.

```toml
[tasks."build:image"]
run = ["mkdir -p tmp", "docker buildx build --tag <slug>:local --output type=docker,dest=tmp/image.tar ."]

[tasks."check:image"]
depends = ["build:image"]
run = "trivy --config trivy.yaml image --skip-dirs '' --scanners vuln,secret --input tmp/image.tar"
```

### 3. Smoke-test under least privilege

- Load `tmp/image.tar` and test `/health` and `/ready` (add `--read-only` if stateless).

```bash
docker load --input tmp/image.tar
docker run --rm --cap-drop=ALL --security-opt=no-new-privileges \
  -p 127.0.0.1:8080:8080 --env-file <env-file> \
  -e HOST=0.0.0.0 -e PORT=8080 -e ENVIRONMENT=production <slug>:local
```

### 4. Push, sign, and schedule drift scans when authorized

- Pass explicit `--platform` (`linux/amd64` or multi-arch) and validate `containerimage.digest` matches `^sha256:[0-9a-f]{64}$`.
- Run [cosign release sequence](../cosign.md#release-sequence) on `$IMAGE_REPOSITORY@$DIGEST` ([cd-container.yml](../../../github/references/ci-cd/templates/cd-container.yml)).
- Scan deployed digests weekly via read-only WIF `check:image:deployed` (advisory artifacts).
- Remove task-owned artifacts per [cleanup](../docker/GUIDE.md#3-clean-up-task-artifacts).

```bash
# push when authorized:
docker buildx build --platform linux/amd64 --push --tag "$IMAGE_REPOSITORY:$TAG" --metadata-file tmp/image-metadata.json .
```

## Gotchas

### Images and builds

- **`uv sync --locked`, not `--frozen`**: `--locked` catches stale `uv.lock` and `pyproject.toml` drift.
- **Keep `.python-version` in context**: `uv sync` checks drift under `UV_PYTHON_DOWNLOADS=never` (and unpinned `uv python install` reads it).
- **Distroless Python default**: [Dockerfile](templates/Dockerfile) pairs `debian:trixie-slim` with `gcr.io/distroless/cc-debian13:nonroot` (UID `65532:65532`, `libgcc_s.so.1`, zero shell) and strips ~18 MiB.
- **Unbundled trees**: Copy root-owned sources explicitly for `[tool.uv] package = false` ([Django](../../../python/references/django/references/bootstrap.md)) or `templates/` and `static/`.
- **Go static images**: Use `ko` or [Dockerfile.go](templates/Dockerfile.go) (`CGO_ENABLED=0`, `distroless/static-debian13:nonroot`). Set `GOMEMLIMIT` to ~80-85% of the container memory limit to avoid OOM kills, and add `import _ "time/tzdata"` (or `-tags timetzdata`) when calling `time.LoadLocation` on `distroless/static` (omit for UTC-only services to save ~450 KB).

```bash
ko build ./cmd/<slug> --bare --push=false --tarball tmp/image.tar
```

### Scanning and healthchecks

- **Scan flags**: Keep `--scanners vuln,secret --skip-dirs ''` to scan `/app/.venv` without OS-license noise, auditing Python licenses per [trivy](../../../code-security/references/trivy/GUIDE.md).
- **Secrets**: [.dockerignore](templates/.dockerignore) drops `.venv`, caches, DBs, `.git`, `.env*`, and `gha-creds-*.json`.
- **Linting**: Bump tags and digests together via [upgrade-tools](../../../mise/references/upgrade-tools/GUIDE.md), pairing `docker buildx build --check` with optional `hadolint`.
- **Probes**: Use Compose `healthcheck:` locally, platform probes in prod, or exec-form Python for standalone distroless.

```dockerfile
HEALTHCHECK CMD ["python", "-c", "import urllib.request; urllib.request.urlopen('http://127.0.0.1:8080/health', timeout=2)"]
```

## Documentation

- [Multi-stage builds](https://docs.docker.com/build/building/multi-stage/)
- [uv Docker](https://docs.astral.sh/uv/guides/integration/docker/)
- [Docker releases](https://docs.docker.com/engine/release-notes/)
- [python/foundation](../../../python/references/foundation/GUIDE.md)
- [cloud-run](../../../gcloud/references/cloud-run/GUIDE.md)
- [trivy](../../../code-security/references/trivy/GUIDE.md)
- [github/ci-cd](../../../github/references/ci-cd/GUIDE.md)
