---
name: containerize
description: "Build, scan, and verify distroless Go and Python container images with Docker Buildx and Trivy."
---

# Containerize

Build reproducible, non-root Go and Python images locally, verify `@sha256:` digests, and push only when authorized.

Owners: [docker](docker.md), [trivy](../../code-security/references/trivy.md), [cloud-run](../../gcloud/references/cloud-run.md).

## Workflow

### 1. Copy templates and pin base digests

- Copy [Dockerfile.go](../templates/Dockerfile.go) + [.dockerignore.go](../templates/.dockerignore.go) (Go), or [Dockerfile.python](../templates/Dockerfile.python) + [.dockerignore.python](../templates/.dockerignore.python) (Python), as `Dockerfile` and `.dockerignore`.
- Pair with [trivy.yaml](../../code-security/templates/trivy.yaml) and optional [compose.yaml](../templates/compose.yaml) for local Postgres.
- Pin every `FROM` / `COPY --from` image tag to `@sha256:` in real repos via `docker buildx imagetools inspect <image>:<tag>`.

### 2. Build and scan locally

- Pin `hadolint` in `mise.toml` to lint Dockerfiles offline alongside BuildKit `# check=error=true` and `trivy config`, then scan the output tarball before loading or pushing (`--output type=docker,dest=...` requires a `docker-container` Buildx builder or `type=oci,dest=...`).

```bash
df -h . "$HOME" /var/tmp && docker context ls && docker system df
hadolint Dockerfile
mkdir -p tmp && docker buildx build --tag <slug>:local --output type=docker,dest=tmp/image.tar .
trivy --config trivy.yaml image --skip-dirs '' --ignorefile /dev/null --scanners vuln,secret --input tmp/image.tar
```

### 3. Smoke-test under least privilege

```bash
docker load --input tmp/image.tar
docker run --rm --cap-drop=ALL --security-opt=no-new-privileges \
  -p 127.0.0.1:8080:8080 --env-file <env-file> \
  -e HOST=0.0.0.0 -e PORT=8080 -e ENVIRONMENT=production <slug>:local
```

### 4. Push and attest when authorized

- Pass explicit `--platform` (`linux/amd64` for Cloud Run) and validate `containerimage.digest` matches `^sha256:[0-9a-f]{64}$`.
- Attach provenance via GitHub `actions/attest` on public repos (or private repos on GitHub Enterprise Cloud).
- Reserve public Sigstore `cosign` for public registries only, since public Rekor logs private repo names and workflow paths.

## Gotchas

- **Go static images**: Keep `CGO_ENABLED=0`, `distroless/static-debian13:nonroot`, `--build-arg VERSION=...`, and `GOMEMLIMIT` near ~80-85% of container RAM.
- **Go timezones**: Add `import _ "time/tzdata"` only when calling `time.LoadLocation` on `distroless/static`.
- **Python locked builds**: Keep `.python-version` bind-mounted in [Dockerfile.python](../templates/Dockerfile.python) so drift fails early under `UV_PYTHON_DOWNLOADS=never`.
- **Runtime Trivy flags**: Always pass `--scanners vuln,secret --skip-dirs '' --ignorefile /dev/null` on image scans.
- **`.dockerignore` semantics**: Uses Go `filepath.Match` (last-match-wins, so allowlists must keep `*` before `!` entries) rather than full `.gitignore` negation.
- **No hidden CVEs**: Those flags prevent repo skip-dirs or waivers from hiding `/app/.venv` or runtime CVEs.
