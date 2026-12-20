---
name: infra
description: "OpenTofu/Terraform modules, state/KMS/SOPS, Docker/Compose/Colima, distroless image builds/scans, and Kubernetes/Helm."
---

# Infrastructure, Containers & Kubernetes

Provision cloud infrastructure with OpenTofu (`tofu`), encrypt state and YAML secrets with GCP KMS or SOPS, build, scan, and sign non-root Python container images, and operate Docker, Compose, Colima, and Kubernetes clusters.

## Routing

### Infrastructure and secrets

- **Provisioning and modules**: Use [opentofu](references/opentofu/GUIDE.md) for OpenTofu or Terraform modules, plans, cost diffs, and tests.
- **State and secret encryption**: Use [state-encryption](references/state-encryption.md) for GCP KMS state encryption and value-only SOPS files.

### Containers and clusters

- **Images and runtimes**: Use [containerize](references/containerize/GUIDE.md) to build, scan, and sign Python images, and [docker](references/docker/GUIDE.md) for Docker, Compose, or Colima runtimes.
- **Clusters**: Use [kubernetes](references/kubernetes/GUIDE.md) for `kubectl`, Helm, kustomize, and cluster diagnostics.

## Task guides

<!-- guides:start -->

- [containerize](references/containerize/GUIDE.md): Build, scan, sign, and verify Python and Go container images with Docker, ko, Trivy, and Cosign.
- [docker](references/docker/GUIDE.md): Run Docker, Compose, and Colima runtimes, and sign or clean up container artifacts.
- [kubernetes](references/kubernetes/GUIDE.md): Operate Kubernetes: kubectl, Helm, kustomize, kubeconform, stern.
- [opentofu](references/opentofu/GUIDE.md): Manage OpenTofu/Terraform modules, providers, plans, cost diffs, and tests (tofu, tflint, terraform-docs, tftest).
- [state-encryption](references/state-encryption.md): Configure OpenTofu client-side state/plan encryption with GCP KMS and value-only SOPS YAML/JSON encryption.

<!-- guides:end -->

## Documentation

- Companion skills: [gcloud](../gcloud/SKILL.md), [finops](../finops/SKILL.md), [code-security](../code-security/SKILL.md), [github/ci-cd](../github/references/ci-cd/GUIDE.md), [mise](../mise/SKILL.md).
