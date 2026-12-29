---
name: docker
description: "Run Docker, Compose, and Colima runtimes, and clean up container artifacts."
---

# Docker and Container Runtime Management

Manage local containers and Compose stacks with `docker` and `docker compose` (image builds live in [containerize](containerize/GUIDE.md), signing in [cosign](cosign.md), scanning in [trivy](../../code-security/references/trivy/GUIDE.md)).

## Guardrails & Runtimes

- **Scope explicitly**: Never auto-start a daemon, mutate the default context, or touch unrelated containers or volumes (pass `--context <context>` explicitly).
- **Linux vs macOS**: Use host Docker Engine on Linux and [Colima](https://github.com/abiosoft/colima) via mise on macOS (or opt-in `apple/container` micro-VMs for untrusted OCI images on macOS 26+).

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

- `fmind/dot` installs `colima`, `lima`, `docker-cli`, `docker-compose`, and `docker-buildx` via macOS `mise` and wires shims into `~/.docker/config.json` `cliPluginsExtraDirs`.
- Pass `--activate=false` so the default Docker context stays untouched, and export `DOCKER_HOST` explicitly if a tool misses `~/.colima/default/docker.sock`.
- Containers share the VM RAM cap, so confirm OOM before resizing, and keep write-heavy build caches inside the VM when using QEMU `sshfs` or `9p` ([Colima defaults](https://github.com/abiosoft/colima/blob/main/embedded/defaults/colima.yaml)).

```bash
colima start --cpus 4 --memory 8 --activate=false
docker --context colima info --format '{{.ServerVersion}}'
colima status
colima stop
# socket fallback or resize after confirming OOM:
export DOCKER_HOST="unix://${HOME}/.colima/default/docker.sock"
colima start --memory <gb>
```

### 3. Clean up task artifacts

- Keep >=20 GiB free during builds and remove only task-created resources by exact name or ID (no `-f`, no `--remove-orphans`, no global `system`/`volume`/`builder prune`).
- Add `--volumes` only for disposable test volumes and recheck `docker system df`.

```bash
docker compose -p <task-project> -f <file> down
docker image rm <task-tag>
docker buildx rm <task-builder>
```

## Gotchas

- **Distro Buildx lags upstream**: Check `docker buildx version` before passing `--check` (Debian ships 0.13).
- **Exit 137 is not always OOM**: Inspect `.State.OOMKilled` and VM memory limits first.

## Documentation

- [Docker docs](https://docs.docker.com/)
- [Docker Compose](https://docs.docker.com/compose/)
- [Colima](https://github.com/abiosoft/colima)
- [containerize](containerize/GUIDE.md)
- [cosign](cosign.md)
