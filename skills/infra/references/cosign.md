---
name: cosign
description: "Sign, attest, and verify OCI @sha256: digests keylessly via Sigstore OIDC."
---

# Cosign

Sign and verify OCI `@sha256:` digests keylessly via Sigstore OIDC.

Pin `cosign` per project with `mise use --pin cosign`, as it is not globally installed in `fmind/dot`.

[containerize](containerize/GUIDE.md) builds images and [ci-cd](../../github/references/ci-cd/GUIDE.md) wires CD.

## Release Sequence

### 1. Run in order on one immutable `@sha256:` digest

1. **Scan and emit CycloneDX SBOM** via [trivy](../../code-security/references/trivy/GUIDE.md) per platform child on multi-arch indexes.
1. **Sign the digest**, then verify against expected certificate identity and OIDC issuer.
1. **Attest the SBOM** to the digest it describes, then verify the attestation.
1. **Attest SLSA build provenance** on CI releases via `actions/attest` with `subject-name` and `subject-digest`.
1. **Promote or deploy** only that verified `@sha256:` digest.

## Commands

### Sign, verify, and attest

- Public Sigstore logs identity, certificate, signature, and digest permanently even for private registries, so confirm publication authority or configure private signing first.
- Passing `--yes` skips interactive prompts without granting authority.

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

## GitHub Actions

### Workflow permissions and pinning

- Pin Cosign per project via `mise use --pin cosign` plus `mise lock`, upgraded via [upgrade-tools](../../mise/references/upgrade-tools/GUIDE.md).
- Grant the signing job `id-token: write` and `packages: write`, set `cache: false` on `jdx/mise-action`, and sign the build output's `@sha256:` digest.

## Gotchas

### Signing and verification traps

- **Never sign mutable tags**: Always sign `@sha256:` digests.
- **Pin identity and issuer**: Pass `--certificate-identity` and `--certificate-oidc-issuer` on every verification.
- **Signing mutates the registry**: `sign` and `attest` push artifacts and require registry-write authority.
- **Scan every platform child**: An index signature covers child descriptors, while Trivy scans and SBOMs target single platforms.
- **Cosign v3 bundle defaults**: v3 enables Sigstore bundles, OCI 1.1 referrers, and signing config by default while keeping `cosign sign --yes` and `cosign attest --yes --type cyclonedx` unchanged.

## Documentation

- [Cosign docs](https://docs.sigstore.dev/cosign/)
- [Keyless overview](https://docs.sigstore.dev/cosign/signing/overview/)
- [Cosign releases](https://github.com/sigstore/cosign/releases)
- [Cosign changelog](https://github.com/sigstore/cosign/blob/main/CHANGELOG.md)
- [containerize](containerize/GUIDE.md)
- [ci-cd](../../github/references/ci-cd/GUIDE.md)
- [code-security](../../code-security/references/code-review/GUIDE.md)
