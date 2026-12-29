---
name: cosign
description: "Sign, attest, and verify OCI @sha256: digests keylessly via Sigstore OIDC."
---

# Cosign

Sign and verify OCI `@sha256:` digests keylessly via Sigstore OIDC (pin `cosign` per project with `mise use --pin cosign`).

## Release Sequence

1. **Scan and emit CycloneDX SBOM** via [trivy](../../code-security/references/trivy/GUIDE.md) per platform child on multi-arch indexes.
1. **Sign and verify the digest** against expected certificate identity and OIDC issuer.
1. **Attest and verify the SBOM** on the exact digest it describes.
1. **Attest SLSA provenance** via `actions/attest` with `subject-name` and `subject-digest`.
1. **Promote or deploy** only that verified `@sha256:` digest.

## Commands

Public Sigstore logs identity, signature, and digest permanently even for private registries, so confirm authority first.

```bash
cosign sign --yes <registry>/<slug>@<digest>
cosign verify \
  --certificate-identity 'https://github.com/<owner>/<repo>/.github/workflows/cd.yml@refs/tags/<tag>' \
  --certificate-oidc-issuer 'https://token.actions.githubusercontent.com' \
  <registry>/<slug>@<digest>
cosign attest --yes --type cyclonedx --predicate sbom.json <registry>/<slug>@<digest>
cosign verify-attestation --type cyclonedx \
  --certificate-identity 'https://github.com/<owner>/<repo>/.github/workflows/cd.yml@refs/tags/<tag>' \
  --certificate-oidc-issuer 'https://token.actions.githubusercontent.com' \
  <registry>/<slug>@<digest>
```

## Gotchas

- **GitHub Actions permissions**: Grant `id-token: write`, `attestations: write`, `artifact-metadata: write` (plus `packages: write` on GHCR only, not Artifact Registry WIF), with `cache: false` on `jdx/mise-action`.
- **Never sign mutable tags**: Always sign and verify `@sha256:` digests, pinning both identity and issuer.
- **Registry writes**: `sign` and `attest` push artifacts to the registry and require write authority.
- **Multi-arch indexes**: Trivy scans and SBOMs target single platform children, while the index signature covers descriptors.

## Documentation

- [Cosign docs](https://docs.sigstore.dev/cosign/)
- [containerize](containerize/GUIDE.md)
- [ci-cd](../../github/references/ci-cd/GUIDE.md)
