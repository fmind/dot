---
name: state-encryption
description: "Configure OpenTofu client-side state/plan encryption with GCP KMS, SOPS YAML/JSON, and age file encryption."
---

# OpenTofu State, SOPS & age Encryption

Encrypt OpenTofu state and `.tfplan` files client-side with GCP KMS per [versions.tf](opentofu/templates/versions.tf), SOPS for YAML/JSON secrets, and `age` for standalone files.

## OpenTofu State Encryption

### 1. Back up state and provision KMS

- Back up state first because lost KMS access makes encrypted state permanently unreadable.
- Create a dedicated keyring and key outside the encrypted state, and grant operators plus `<plan-sa>` and `<apply-sa>` `roles/cloudkms.cryptoKeyEncrypterDecrypter`.

```bash
gcloud kms keyrings create tofu --location="<region>" --project="<project-id>"
gcloud kms keys create state --keyring=tofu --location="<region>" --purpose=encryption \
  --rotation-period=90d --next-rotation-time="<YYYY-MM-DDT00:00:00Z>" --project="<project-id>"
gcloud kms keys add-iam-policy-binding state --keyring=tofu --location="<region>" \
  --member="serviceAccount:<apply-sa>" --role="roles/cloudkms.cryptoKeyEncrypterDecrypter" --project="<project-id>"
gcloud kms keys add-iam-policy-binding state --keyring=tofu --location="<region>" \
  --member="serviceAccount:<plan-sa>" --role="roles/cloudkms.cryptoKeyEncrypterDecrypter" --project="<project-id>"
```

### 2. Enable fresh or migrate plaintext state

- **Fresh state**: Uncomment `encryption` with `enforced = true` on `state` and `plan`, then run `tofu init` and a reviewed `plan`.
- **Migrate step 1**: Add `method "unencrypted" "migrate" {}` and swap `state` `enforced` for a temporary `fallback` block.
- **Migrate step 2**: Run one authorized `tofu apply -refresh-only` to rewrite ciphertext without mutating cloud resources.
- **Migrate step 3**: Remove both `fallback` and `migrate`, then restore `enforced = true`.
- Verify the stored GCS object is ciphertext and both operators and CI can run `tofu plan`.

```hcl
method "unencrypted" "migrate" {}

state {
  method = method.aes_gcm.state

  fallback {
    method = method.unencrypted.migrate
  }
}
```

## SOPS & age File Encryption

- Pin `sops` and `age` per project (`mise use --pin sops age`), keep private keys at mode `0600`, and never print, log, or commit plaintext or keys.
- Bind `.sops.yaml` creation rules to GCP KMS plus `age` recipients so YAML/JSON keys stay readable in diffs while values stay ciphertext.

```bash
# SOPS value-only YAML/JSON encryption:
sops encrypt --in-place <file>
sops updatekeys <file>
# standalone age file encryption (use -R <recipients-file> for multiple recipients):
age-keygen -o <key>
age -r <recipient> -o <file>.age <file>
age -d -i <key> <file>.age
```

## Gotchas

- **Never rename `key_provider` or `method` labels**: Renaming after encrypting breaks decryption key lookup.
- **Uncredentialed PRs**: Supply `encryption {}` via `TF_ENCRYPTION` in authenticated `plan`/`apply` jobs so offline `validate` and `tofu test` stay KMS-free.
- **OpenTofu-only**: HashiCorp `terraform` cannot parse `encryption` blocks or encrypted state.
