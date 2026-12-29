---
name: kubernetes
description: "Operate Kubernetes: kubectl, Helm, kustomize, kubeconform, stern, k3d."
---

# Kubernetes Cluster and Workload Operations

Inspect clusters, validate manifests, deploy Helm and Kustomize releases, and read bounded logs (pin tools per project via `mise use --pin <tool>`).

Pass `--context` and `--namespace` (`--kube-context` in Helm) on every call, and confirm authority before mutating clusters or incurring spend.

## Workflow

### 1. Confirm context and validate offline

- Check kubeconfig contexts before running commands, validate target-version schemas (`kubeconform` defaults to `master`), and prefer offline checks over local `k3d`.

```bash
kubectl config get-contexts
kubeconform -strict -summary -kubernetes-version <cluster-version> <file-or-directory>
trivy --config trivy.yaml config --severity MEDIUM,HIGH,CRITICAL <file-or-directory>
kustomize build <kustomization-dir> | kubeconform -strict -summary -kubernetes-version <cluster-version> -
```

### 2. Preview, apply, and read bounded logs

- `kubectl diff` exits `1` on diffs and masks `Secret` data (not `ConfigMap`s).
- Pass `--rollback-on-failure --timeout <duration>` on authorized Helm 4 applies, noting `--force-replace` errors under default Server-Side Apply.
- `--tail` applies per container, so bound `stern` with `--since`, `--tail`, and `--no-follow`.

```bash
helm upgrade --install <release-name> <chart-path> --kube-context <context> --namespace <namespace> --dry-run=server --hide-secret
kubectl --context <context> --namespace <namespace> diff -k <kustomization-dir>
stern <pod-query> --context <context> -n <namespace> --since 15m --tail 50 --no-follow
kubectl --context <context> get events -n <namespace>
```

### 3. Local disposable `k3d` clusters

- Requires a running Docker engine per [docker](docker.md), project-pinned `k3d`, and `dot doctor --headroom` headroom.
- Pass `--kubeconfig-switch-context=false` and a pinned k3s tag, then delete only task-created clusters (never pre-existing clusters sharing the name).

```bash
k3d cluster list
k3d cluster create <task-cluster> --agents 1 --kubeconfig-switch-context=false --image rancher/k3s:<k3s-tag> --timeout 5m
k3d cluster stop <task-cluster>
k3d cluster delete <task-cluster>
```

## Manifest Defaults & Gotchas

- **Pod Security `restricted`**: Set `runAsNonRoot: true`, `allowPrivilegeEscalation: false`, and `capabilities.drop: ["ALL"]`.
- **Container hardening**: Also set `seccompProfile.type: RuntimeDefault`, `readOnlyRootFilesystem: true`, and `automountServiceAccountToken: false`.
- **Secrets and RBAC**: Keep plaintext `Secret` YAML out of Git ([SOPS](state-encryption.md#sops-for-yamljson-secrets-iac--kubernetes)), use namespace `RoleBinding`, and inspect metadata via `kubectl describe secret` (never `-o yaml`).
- **Probes and resources**: Separate readiness, liveness, and startup probes with `preStop` drain delays, setting CPU/memory requests plus memory/ephemeral-storage limits.

## Documentation

- [Kubernetes](https://kubernetes.io/docs/)
- [Helm](https://helm.sh/docs/)
- [kubeconform](https://github.com/yannh/kubeconform)
- [k3d](https://k3d.io/)
- [opentofu](opentofu/GUIDE.md)
