---
name: infra
description: "Distroless Go/Python Docker builds, Compose/Colima runtimes, Trivy scans, and minimal OpenTofu modules."
---

# Infrastructure & Containers

Build minimal distroless Go and Python container images, operate local Docker/Compose/Colima runtimes, and manage lean OpenTofu infrastructure.

## Shared Guardrails

- **Explicit targets**: Pass `--context` on Docker commands and explicit `-chdir` / `--project` on OpenTofu calls.
- **No implicit state**: Never mutate default contexts or auto-start daemons.
- **Inspect before mutating**: Validate offline first (`trivy config`, `tofu validate`) and review plans before applying.
- **Check local headroom**: Check free disk with `df -h` and `docker system df` before heavy builds.
- **Gate high-impact changes**: Require explicit approval before destroys, IAM or KMS edits, registry pushes, or cloud spend.

## Task guides

<!-- guides:start -->

- [containerize](references/containerize.md): Build, scan, and verify distroless Go and Python container images with Docker Buildx and Trivy.
- [docker](references/docker.md): Run local Docker, Compose, and macOS Colima runtimes and clean up container artifacts.
- [opentofu](references/opentofu.md): Manage minimal app-repo or standalone OpenTofu modules, remote state, plans, and mocked tests.

<!-- guides:end -->

## Documentation

- [gcloud](../gcloud/SKILL.md)
- [finops](../estimate/references/finops.md)
- [code-security](../code-security/SKILL.md)
- [github/ci-cd](../github/references/ci-cd/GUIDE.md)
- [mise](../mise/SKILL.md)
