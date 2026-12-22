---
name: infra
description: "OpenTofu/Terraform modules, state/KMS/SOPS, Docker/Compose/Colima, distroless image builds/scans, and Kubernetes/Helm."
---

# Infrastructure, Containers & Kubernetes

Provision cloud infrastructure, encrypt state and secrets, build and sign Python and Go container images, and operate local runtimes and Kubernetes clusters.

## Routing

### Infrastructure and secrets

- **Provisioning and modules**: Use [opentofu](references/opentofu/GUIDE.md) for OpenTofu or Terraform modules, plans, cost diffs, and tests.
- **State and secret encryption**: Use [state-encryption](references/state-encryption.md) for GCP KMS state encryption and value-only SOPS files.

### Containers and clusters

- **Images and signing**: Use [containerize](references/containerize/GUIDE.md) to build and scan Python and Go images, and [cosign](references/cosign.md) to sign and verify digests.
- **Runtimes and clusters**: Use [docker](references/docker/GUIDE.md) for Docker, Compose, or Colima runtimes, and [kubernetes](references/kubernetes/GUIDE.md) for `kubectl`, Helm, kustomize, and diagnostics.

## Task guides

<!-- guides:start -->

- [containerize](references/containerize/GUIDE.md): Build, scan, sign, and verify Python and Go container images with Docker, ko, Trivy, and Cosign.
- [cosign](references/cosign.md): Sign, attest, and verify OCI @sha256: digests keylessly via Sigstore OIDC.
- [docker](references/docker/GUIDE.md): Run Docker, Compose, and Colima runtimes, and sign or clean up container artifacts.
- [kubernetes](references/kubernetes/GUIDE.md): Operate Kubernetes: kubectl, Helm, kustomize, kubeconform, stern.
- [opentofu](references/opentofu/GUIDE.md): Manage OpenTofu/Terraform modules, providers, plans, cost diffs, and tests (tofu, tflint, terraform-docs, tftest).
- [state-encryption](references/state-encryption.md): Configure OpenTofu client-side state/plan encryption with GCP KMS and value-only SOPS YAML/JSON encryption.

<!-- guides:end -->

## Documentation

- [gcloud](../gcloud/SKILL.md)
- [finops](../finops/SKILL.md)
- [code-security](../code-security/SKILL.md)
- [github/ci-cd](../github/references/ci-cd/GUIDE.md)
- [mise](../mise/SKILL.md)
