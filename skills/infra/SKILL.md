---
name: infra
description: "OpenTofu/Terraform modules, state/KMS/SOPS, Docker/Compose/Colima, distroless image builds/scans, and Kubernetes/Helm."
---

# Infrastructure, Containers & Kubernetes

Provision cloud infrastructure, encrypt state and secrets, build and sign container images, and operate local runtimes and Kubernetes clusters.

## Shared Guardrails

- **Explicit targets**: Pass `--context` and `--namespace` (`--kube-context` for Helm, `--context` for Docker) on every call.
- Never auto-start daemons or mutate default contexts.
- **Inspect before mutating**: Validate offline first, check `dot doctor --headroom` before builds, and inspect plans or diffs before applying.
- **Gate high-impact changes**: Require approval before destroys, IAM or KMS edits, registry pushes, cluster mutations, or spend.
- **GCP baselines live in `gcloud`**: Pair OpenTofu modules with [data-resilience.tf](../gcloud/references/data-resilience/templates/data-resilience.tf), [edge-lb.tf](../gcloud/references/networking-edge/templates/edge-lb.tf), and [monitoring.tf](../gcloud/references/observability-sre/templates/monitoring.tf).

## Task guides

<!-- guides:start -->

- [containerize](references/containerize/GUIDE.md): Build, scan, sign, and verify Python and Go container images with Docker, ko, Trivy, and Cosign.
- [cosign](references/cosign.md): Sign, attest, and verify OCI @sha256: digests keylessly via Sigstore OIDC.
- [docker](references/docker.md): Run Docker, Compose, and Colima runtimes, and clean up container artifacts.
- [kubernetes](references/kubernetes.md): Operate Kubernetes: kubectl, Helm, kustomize, kubeconform, stern, k3d.
- [opentofu](references/opentofu/GUIDE.md): Manage OpenTofu/Terraform modules, providers, plans, cost diffs, and tests (tofu, tflint, terraform-docs, tftest).
- [state-encryption](references/state-encryption.md): Configure OpenTofu client-side state/plan encryption with GCP KMS, SOPS YAML/JSON, and age file encryption.

<!-- guides:end -->

## Documentation

- [gcloud](../gcloud/SKILL.md)
- [finops](../estimate/references/finops.md)
- [code-security](../code-security/SKILL.md)
- [github/ci-cd](../github/references/ci-cd/GUIDE.md)
- [mise](../mise/SKILL.md)
