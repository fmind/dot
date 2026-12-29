---
name: kubernetes
description: "Operate Kubernetes: kubectl, Helm, kustomize, kubeconform, stern, k3d."
---

# Kubernetes Operations

Inspect clusters, validate manifests, deploy Helm and Kustomize releases, and read bounded logs (pin tools per project via `mise use --pin <tool>`).

Pass `--context` and `--namespace` (`--kube-context` in Helm) on every call, and approve mutations or spend first.

## Workflow

### 1. Validate offline

- Check kubeconfig contexts first and pin `-kubernetes-version` because `kubeconform` defaults to `master`.

```bash
kubectl config get-contexts
kubeconform -strict -summary -kubernetes-version <cluster-version> <file-or-directory>
trivy --config trivy.yaml config --severity MEDIUM,HIGH,CRITICAL <file-or-directory>
kustomize build <kustomization-dir> | kubeconform -strict -summary -kubernetes-version <cluster-version> -
```

### 2. Preview, apply, and read bounded logs

- `kubectl diff` exits `1` on diffs and masks `Secret` data (not `ConfigMap`s).
- Pass `--rollback-on-failure --timeout <duration>` on authorized Helm 4 applies. `--force-replace` errors under default Server-Side Apply.
- `--tail` applies per container, so bound `stern` with `--since`, `--tail`, and `--no-follow`.

```bash
helm upgrade --install <release-name> <chart-path> --kube-context <context> --namespace <namespace> --dry-run=server --hide-secret
kubectl --context <context> --namespace <namespace> diff -k <kustomization-dir>
stern <pod-query> --context <context> -n <namespace> --since 15m --tail 50 --no-follow
kubectl --context <context> get events -n <namespace>
```

### 3. Local disposable `k3d` clusters

- Needs running Docker per [docker](docker.md), pinned `k3d`, and `dot doctor --headroom` headroom.
- Pass `--kubeconfig-switch-context=false` and a pinned k3s tag, and delete only task-created clusters.

```bash
k3d cluster list
k3d cluster create <task-cluster> --agents 1 --kubeconfig-switch-context=false --image rancher/k3s:<k3s-tag> --timeout 5m
k3d cluster stop <task-cluster> && k3d cluster delete <task-cluster>
```

## Gotchas

- **Pod Security `restricted`**: Enforce `runAsNonRoot`, `allowPrivilegeEscalation: false`, and `capabilities.drop: ["ALL"]`.
- Also set `seccompProfile: RuntimeDefault`, `readOnlyRootFilesystem`, and `automountServiceAccountToken: false`.
- **Secrets and RBAC**: Keep `Secret` YAML out of Git ([SOPS](state-encryption.md#sops--age-file-encryption)), use namespace `RoleBinding`, and run `kubectl describe secret` (never `-o yaml`).
