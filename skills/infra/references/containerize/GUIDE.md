---
name: containerize
description: "Build, scan, sign, and verify Python and Go container images with Docker, ko, Trivy, and Cosign."
---

# Containerize

Build reproducible, non-root Python and Go images locally, verify `@sha256:` digests, and push only when authorized.

Owners: [docker](../docker/GUIDE.md), [trivy](../../../code-security/references/trivy/GUIDE.md), [cosign](../cosign.md), [cloud-run](../../../gcloud/references/cloud-run/GUIDE.md).

## Workflow

### 1. Copy templates and build locally

- Check headroom, copy [Dockerfile](templates/Dockerfile), [.dockerignore](templates/.dockerignore), and [trivy.yaml](../../../code-security/references/trivy/templates/trivy.yaml), and add [compose.yaml](templates/compose.yaml) for local Postgres.
- Build a local archive and scan without pushing to any registry.

```bash
dot doctor --headroom && docker context ls && docker system df
docker buildx build --tag <slug>:local --output type=docker,dest=tmp/image.tar .
trivy --config trivy.yaml image --skip-dirs '' --scanners vuln,secret --input tmp/image.tar
```

### 2. Smoke-test under least privilege

```bash
docker load --input tmp/image.tar
docker run --rm --cap-drop=ALL --security-opt=no-new-privileges \
  -p 127.0.0.1:8080:8080 --env-file <env-file> \
  -e HOST=0.0.0.0 -e PORT=8080 -e ENVIRONMENT=production <slug>:local
```

### 3. Push and sign when authorized

- Pass explicit `--platform`, validate `containerimage.digest` matches `^sha256:[0-9a-f]{64}$`, and run [cosign release sequence](../cosign.md#release-sequence) per [cd-container.yml](../../../github/references/ci-cd/templates/cd-container.yml).
- Clean task-owned artifacts per [cleanup](../docker/GUIDE.md#2-clean-up-task-artifacts).

```bash
docker buildx build --platform linux/amd64 --push --tag "$IMAGE_REPOSITORY:$TAG" --metadata-file tmp/image-metadata.json .
```

## Gotchas

- **`uv sync --locked`, not `--frozen`**: Keep `.python-version` bind-mounted in [Dockerfile](templates/Dockerfile) so drift fails early under `UV_PYTHON_DOWNLOADS=never`.
- **Unbundled trees**: Copy root-owned sources explicitly for `[tool.uv] package = false` or `templates/` and `static/`.
- **Go static images**: Use `ko` or [Dockerfile.go](templates/Dockerfile.go) (`CGO_ENABLED=0`, `distroless/static`), setting `GOMEMLIMIT` to ~80-85% of the memory limit.
- **Go timezones**: Add `import _ "time/tzdata"` (or `-tags timetzdata`) only when calling `time.LoadLocation` on `distroless/static`.
- **Scan flags**: Keep `--scanners vuln,secret --skip-dirs ''` to inspect `/app/.venv` per [trivy](../../../code-security/references/trivy/GUIDE.md).

## Documentation

- [Multi-stage builds](https://docs.docker.com/build/building/multi-stage/)
- [uv Docker](https://docs.astral.sh/uv/guides/integration/docker/)
- [cosign](../cosign.md)
- [cloud-run](../../../gcloud/references/cloud-run/GUIDE.md)
