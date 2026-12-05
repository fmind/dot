---
name: infra
description: "Manage OpenTofu/Terraform modules, state/KMS/SOPS, cost diffs; run Docker/Compose/Colima; build/scan/sign Python images; operate Kubernetes."
license: MIT
metadata:
  kind: collection
  author: Médéric HURIER (Fmind)
  source: github.com/fmind/dot/tree/main/skills/infra
  created: "2026-12-04"
  updated: "2026-12-04"
---

# Infrastructure, Containers & Kubernetes

Provision cloud infrastructure with OpenTofu (`tofu`), encrypt state and YAML secrets with GCP KMS or SOPS, build/scan/sign non-root Python container images, and operate Docker, Compose, Colima, and Kubernetes clusters.

## Task guides

<!-- guides:start -->

- [containerize](references/containerize/GUIDE.md): Build, scan, sign, and verify Python container images with Trivy and Cosign.
- [docker](references/docker/GUIDE.md): Run Docker, Compose, and Colima runtimes; sign and clean up container artifacts.
- [kubernetes](references/kubernetes/GUIDE.md): Operate Kubernetes: kubectl, Helm, kustomize, kubeconform, stern.
- [opentofu](references/opentofu/GUIDE.md): Manage OpenTofu/Terraform modules, providers, plans, cost diffs, and tests (tofu, tflint, terraform-docs, tftest).
- [state-encryption](references/state-encryption.md): Configure OpenTofu client-side state/plan encryption with GCP KMS and value-only SOPS YAML/JSON encryption.

<!-- guides:end -->

## Documentation

- Companions: [gcloud](../gcloud/SKILL.md), [finops](../finops/SKILL.md), [code-security](../code-security/SKILL.md), [github/ci-cd](../github/references/ci-cd/GUIDE.md), [mise](../mise/SKILL.md).
