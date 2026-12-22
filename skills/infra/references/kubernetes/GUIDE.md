---
name: kubernetes
description: "Operate Kubernetes: kubectl, Helm, kustomize, kubeconform, stern."
---

# Kubernetes Cluster and Workload Operations

Inspect clusters, validate manifests, deploy Helm and Kustomize releases, and read bounded logs with `kubectl`, `helm`, `kustomize`, `kubeconform`, and `stern`.

[docker](../docker/GUIDE.md) owns container runtimes, and [opentofu](../opentofu/GUIDE.md) owns cloud cluster provisioning.

## Prerequisites

- **Project-pinned tools**: None of these tools or `k3d` are installed globally, so pin needed ones via `mise use --pin <tool>` per [mise](../../../mise/SKILL.md).
- **Explicit scope and authority**: Pass `--context` and `--namespace` (`--kube-context` in Helm) on every call, and confirm authority before mutating clusters or incurring spend.

## Workflow

### 1. Confirm context and cluster

- Never assume the default kubeconfig points to dev.

```bash
kubectl config get-contexts
kubectl --context <context> cluster-info
```

### 2. Validate manifests offline

- Validate target-version schemas (`kubeconform` defaults to `master`) and scan with [trivy](../../../code-security/references/trivy/GUIDE.md) before applying.
- Prefer offline checks over [k3d](references/k3d.md) when sufficient.

```bash
kubeconform -strict -summary -kubernetes-version <cluster-version> <file-or-directory>
trivy --config trivy.yaml config --severity MEDIUM,HIGH,CRITICAL <file-or-directory>
kustomize build <kustomization-dir> | kubeconform -strict -summary -kubernetes-version <cluster-version> -
```

### 3. Preview and deploy declaratively

- Remember `kubectl diff` exits `1` on diffs and `>1` on errors, masking `Secret` data (without `--show-secrets`) but not `ConfigMap`s or rendered values.
- On authorized Helm 4 applies, pass `--rollback-on-failure --timeout <duration>` (replaces deprecated `--atomic`).
- Note `--force-replace` (replacing `--force`) errors under Helm 4's default Server-Side Apply unless SSA is disabled.

```bash
helm upgrade --install <release-name> <chart-path> --kube-context <context> --namespace <namespace> --dry-run=server --hide-secret
kubectl --context <context> --namespace <namespace> diff -k <kustomization-dir>
```

### 4. Read bounded logs and events

- Remember `--tail` applies per container, reserve streaming `stern` for interactive sessions, and inspect cluster events separately.

```bash
stern <pod-query> --context <context> -n <namespace> --since 15m --tail 50 --no-follow
kubectl --context <context> get events -n <namespace>
```

## Manifest Defaults

### Security and access

- **Pod Security `restricted`**: Set `runAsNonRoot: true`, `allowPrivilegeEscalation: false`, `capabilities.drop: ["ALL"]`, `seccompProfile.type: RuntimeDefault`, `readOnlyRootFilesystem: true`, and `automountServiceAccountToken: false` (mount `emptyDir` for writable scratch).
- **Secrets and RBAC**: Keep plaintext `Secret` YAML out of Git (use External Secrets, [SOPS](../state-encryption.md#sops-for-yamljson-secrets-iac--kubernetes), or KMS) and scope permissions with namespace `RoleBinding` instead of `ClusterRoleBinding`.

### Probes and resources

- **Probes and graceful drain**: Separate `readinessProbe`, `livenessProbe`, and `startupProbe`, and add a `lifecycle.preStop` drain delay with `terminationGracePeriodSeconds` exceeding drain plus in-flight request timeouts.
- **Resources**: Declare CPU and memory `requests` plus memory and `ephemeral-storage` `limits` (omit CPU limits unless strict throttling is required).

## Gotchas

- **Never mutate persistent kubeconfig context**: Pass `--context` per command unless explicitly asked.
- **Never dump raw Secret values**: Inspect keys and sizes via `kubectl describe secret <name>` instead of `kubectl get secret -o yaml`.

## References

- [k3d](references/k3d.md): Create, budget, and tear down disposable local k3d clusters for runtime tests.

## Documentation

- [Kubernetes](https://kubernetes.io/docs/)
- [Kubernetes releases](https://github.com/kubernetes/kubernetes/releases)
- [Helm](https://helm.sh/docs/)
- [Helm releases](https://github.com/helm/helm/releases)
- [Stern](https://github.com/stern/stern)
- [kubeconform](https://github.com/yannh/kubeconform)
- [docker](../docker/GUIDE.md)
- [opentofu](../opentofu/GUIDE.md)
- [state-encryption](../state-encryption.md)
