---
name: state-encryption
description: "Configure OpenTofu client-side state/plan encryption with GCP KMS and value-only SOPS YAML/JSON encryption."
---

# OpenTofu State & SOPS Encryption

Encrypt OpenTofu state and `.tfplan` files client-side with GCP KMS as sketched in [versions.tf](opentofu/templates/versions.tf), and use project-pinned `sops` for value-only YAML and JSON secrets in IaC and Kubernetes repos. Provision the KMS key and verify IAM access for every operator and CI principal before enforcing encryption.

## Workflow (OpenTofu State)

### 1. Back up state and provision the KMS key

- Back up state first because lost KMS access makes encrypted state permanently unreadable.
- Provision a dedicated keyring and key (matching `opentofu/templates/versions.tf`) outside the encrypted state itself and grant operators and CI (`<plan-sa>` and `<apply-sa>`) `roles/cloudkms.cryptoKeyEncrypterDecrypter`.

```bash
gcloud kms keyrings create tofu --location="<region>" --project="<project-id>"
gcloud kms keys create state --keyring=tofu --location="<region>" --purpose=encryption --rotation-period=90d --next-rotation-time="<YYYY-MM-DDT00:00:00Z>" --project="<project-id>"
gcloud kms keys add-iam-policy-binding state --keyring=tofu --location="<region>" --member="serviceAccount:<apply-sa>" --role="roles/cloudkms.cryptoKeyEncrypterDecrypter" --project="<project-id>"
gcloud kms keys add-iam-policy-binding state --keyring=tofu --location="<region>" --member="serviceAccount:<plan-sa>" --role="roles/cloudkms.cryptoKeyEncrypterDecrypter" --project="<project-id>"
```

### 2. Enable on fresh state or migrate plaintext state

- **Fresh state**: Uncomment `encryption` with `enforced = true` on `state` and `plan`, then run `tofu init` and a reviewed `plan`.
- **Existing plaintext state**: Add `method "unencrypted" "migrate" {}`, temporarily swap `state` `enforced` for `fallback { method = method.unencrypted.migrate }`, run one authorized `tofu apply -refresh-only` (rewrites state ciphertext without mutating cloud resources), then remove both fallback and `migrate` and restore `enforced = true`.

### 3. Verify ciphertext and operator access

- Confirm the stored GCS object is ciphertext and `tofu plan` succeeds for both operators and CI.

## SOPS for YAML/JSON Secrets (IaC & Kubernetes)

- When client repos commit encrypted `*.sops.yaml` or `*.sops.json` manifests (Helm values, Kustomize overlays, or `tfvars`), pin `sops` (and `age` if managing `age` keys) per project (`mise use --pin sops age`) and bind creation rules in `.sops.yaml` to GCP KMS plus `age` recipients so diffs stay readable on keys while values stay ciphertext (`sops encrypt --in-place <file>`, `sops updatekeys <file>`).
- Never print decrypted output to logs or commit unencrypted intermediates.

## Gotchas

- **Never rename `key_provider` or `method` labels**: Renaming after encrypting prevents OpenTofu from locating the decryption key.
- **OpenTofu-only**: HashiCorp `terraform` cannot parse `encryption` blocks or encrypted state.

## Documentation

- [OpenTofu state encryption](https://opentofu.org/docs/language/state/encryption/)
- [SOPS docs](https://getsops.io/docs/)
