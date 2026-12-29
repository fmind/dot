---
name: docker
description: "Run Docker, Compose, and Colima runtimes, and clean up container artifacts."
---

# Docker and Container Runtime Management

Manage local containers and Compose stacks with `docker` and `docker compose`. Owners: [containerize](containerize/GUIDE.md), [cosign](cosign.md), [trivy](../../code-security/references/trivy/GUIDE.md).

## Runtimes & Guardrails

- **Scope explicitly**: Never auto-start a daemon, mutate the default context, or touch unrelated containers or volumes (pass `--context <context>` explicitly).
- **Linux vs macOS**: Use host Docker Engine on Linux and [Colima](https://github.com/abiosoft/colima) via mise on macOS (or opt-in `apple/container` micro-VMs for untrusted OCI images).

## Workflow

### 1. Check headroom and run Compose

- Run `dot doctor --headroom` before large builds, and use a unique `-p <project>` for disposable stacks.
- `up --wait` fails on 0-exit one-shot containers unless a dependent sets `condition: service_completed_successfully`.

```bash
docker info --format 'Server={{.ServerVersion}} Driver={{.Driver}} Containers={{.Containers}}'
docker system df
docker --context <context> compose -p <project> -f <compose-file> up --wait --wait-timeout 120
docker --context <context> compose -p <project> -f <compose-file> logs --since 15m --tail 100 <service>
```

### 2. Run Colima on macOS

- `fmind/dot` installs `colima`, `lima`, `docker-cli`, `docker-compose`, and `docker-buildx` via macOS `mise` and wires `cliPluginsExtraDirs`.
- Pass `--activate=false` so the default Docker context stays untouched, and export `DOCKER_HOST` if a tool misses `~/.colima/default/docker.sock`.
- Containers share the VM RAM cap, so confirm OOM before resizing, and keep build caches inside the VM under QEMU `sshfs` or `9p` ([Colima defaults](https://github.com/abiosoft/colima/blob/main/embedded/defaults/colima.yaml)).

```bash
colima start --cpus 4 --memory 8 --activate=false
docker --context colima info --format '{{.ServerVersion}}'
colima status && colima stop
export DOCKER_HOST="unix://${HOME}/.colima/default/docker.sock"
```

### 3. Clean up task artifacts

- Keep >=20 GiB free during builds and remove only task-created resources by exact name or ID (no `-f`, no `--remove-orphans`, no global prune).
- Add `--volumes` only for disposable test volumes and recheck `docker system df`.

```bash
docker compose -p <task-project> -f <file> down
docker image rm <task-tag>
docker buildx rm <task-builder>
```

## Gotchas

- **Distro Buildx lags upstream**: Check `docker buildx version` before passing `--check` (Debian ships 0.13).
- **Exit 137 is not always OOM**: Inspect `.State.OOMKilled` and VM memory limits first.
