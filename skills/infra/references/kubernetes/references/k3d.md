# Local k3d Clusters

Local `k3d` clusters require a running Docker engine per [docker](../../docker/GUIDE.md) and project-pinned `k3d` via `mise use --pin k3d`.

Check `dot doctor --headroom` first and prefer offline manifest checks whenever possible.

## Workflow

### 1. Create a disposable cluster

- Use a unique cluster name and pinned k3s tag.
- Pass `--kubeconfig-switch-context=false` to preserve the default kubeconfig and `--timeout` to roll back failed starts.
- Pass `--context k3d-<task-cluster>` on all subsequent commands.

```bash
k3d cluster list
k3d cluster create <task-cluster> --agents 1 --kubeconfig-switch-context=false --image rancher/k3s:<k3s-tag> --timeout 5m
```

### 2. Tear down only task-created clusters

- Never delete a pre-existing cluster sharing the same name after a failed create.

```bash
k3d cluster stop <task-cluster>
k3d cluster delete <task-cluster>
```

## Documentation

- [k3d](https://k3d.io/)
- [k3d releases](https://github.com/k3d-io/k3d/releases)
