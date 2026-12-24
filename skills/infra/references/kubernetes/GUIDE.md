---
name: kubernetes
description: "Operate Kubernetes: kubectl, Helm, kustomize, kubeconform, stern."
---

# Kubernetes Cluster and Workload Operations

Inspect clusters, validate manifests, deploy Helm and Kustomize releases, and read bounded logs (pin tools per project via `mise use --pin <tool>`).

Pass `--context` and `--namespace` (`--kube-context` in Helm) on every call, and confirm authority before mutating clusters or incurring spend.

## Workflow

### 1. Confirm context and validate offline

- Check kubeconfig contexts before running commands, validate target-version schemas (`kubeconform` defaults to `master`), and prefer offline checks over [k3d](references/k3d.md).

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

## Manifest Defaults & Gotchas

- **Pod Security `restricted`**: Set `runAsNonRoot: true`, `allowPrivilegeEscalation: false`, and `capabilities.drop: ["ALL"]`.
- **Container hardening**: Also set `seccompProfile.type: RuntimeDefault`, `readOnlyRootFilesystem: true`, and `automountServiceAccountToken: false`.
- **Secrets and RBAC**: Keep plaintext `Secret` YAML out of Git ([SOPS](../state-encryption.md#sops-for-yamljson-secrets-iac--kubernetes)), use namespace `RoleBinding`, and inspect metadata via `kubectl describe secret` (never `-o yaml`).
- **Probes and resources**: Separate readiness, liveness, and startup probes with `preStop` drain delays, setting CPU/memory requests plus memory/ephemeral-storage limits.

## References

- [k3d](references/k3d.md): Create, budget, and tear down disposable local k3d clusters for runtime tests.

## Documentation

- [Kubernetes](https://kubernetes.io/docs/)
- [Helm](https://helm.sh/docs/)
- [kubeconform](https://github.com/yannh/kubeconform)
- [opentofu](../opentofu/GUIDE.md)
