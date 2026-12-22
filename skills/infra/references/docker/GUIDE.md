---
name: docker
description: "Run Docker, Compose, and Colima runtimes, and sign or clean up container artifacts."
---

# Docker and Container Runtime Management

Manage local containers and Compose stacks with `docker` and `docker compose`.

[containerize](../containerize/GUIDE.md) builds Python and Go images, [cosign](../cosign.md) signs digests, and [trivy](../../../code-security/references/trivy/GUIDE.md) scans them.

## Guardrails

- **Never alter runtime state unasked**: Never auto-start a daemon or VM, mutate the default context, or touch existing containers or volumes without scope.
- **Scope every command**: Inspect `docker context ls`, pass `docker --context <context>` explicitly, and confirm authority before running untrusted images or consequential workloads.

## Runtime Selection

- **Linux**: Use host-installed Docker-compatible engine and Compose outside user-space mise.
- **macOS**: Use Colima instead of Docker Desktop with `colima`, `lima`, `docker-cli`, `docker-compose`, and `docker-buildx` in global macOS mise per [colima](references/colima.md).
- **macOS 26+ micro-VM isolation (opt-in)**: Keep Colima for Compose stacks and socket compatibility, and use Apple's native `apple/container` CLI on Apple Silicon when untrusted OCI images need one micro-VM per container.

## Workflow

### 1. Check daemon and disk headroom

- Run `dot doctor --headroom` before large pulls or builds, then inspect daemon state and disk usage.

```bash
docker info --format 'Server={{.ServerVersion}} Driver={{.Driver}} Containers={{.Containers}} Images={{.Images}}'
docker system df
```

### 2. Operate Compose stacks

- Pick a unique `-p <project>` for disposable stacks.
- Note `up --wait` fails on unhealthy services or 0-exit one-shot containers unless a dependent declares `condition: service_completed_successfully`, whereas `up -d` exits `0` once started.

```bash
docker --context <context> compose -p <project> -f <compose-file> up --wait --wait-timeout 120
docker --context <context> compose -p <project> -f <compose-file> ps
docker --context <context> compose -p <project> -f <compose-file> logs --since 15m --tail 100 <service>
docker --context <context> compose -p <project> -f <compose-file> down
```

### 3. Clean up task artifacts

Remove only resources recorded as created by this task, in the originating Docker context, on both success and failure.

- **Respect disk floors**: Keep at least 20 GiB free during builds (`dot doctor --headroom` warns below 20 GiB and fails below 10 GiB).
- **Propose a builder GC cap**: Suggest a 5 GiB cap for persistent local builders without altering shared daemon policies unasked.
- **Keep Compose teardown narrow**: Add `--volumes` only for disposable test volumes, and never pass `--remove-orphans` or `--rmi all` by default.
- **Delete by exact recorded name or ID**: Keep and report anything with uncertain ownership, and never pass `-f` to `docker image rm`.
- **Never run global prunes in teardown**: Skip `docker system`, `volume`, and `builder prune`, and recheck `docker system df` afterward.

```bash
docker run --rm <existing-image-or-approved-digest> <command>
docker compose -p <task-project> -f <file> down
docker image rm <task-tag>
docker buildx rm <task-builder>
```

## Gotchas

- **Distro Buildx lags upstream**: Debian ships Buildx 0.13, so check `docker buildx version` before passing newer flags like `--check`.
- **Exit 137 is not always OOM**: Inspect `.State.OOMKilled` and container or Colima VM memory limits before assuming OOM.

## References

- [colima](references/colima.md): Run Docker on macOS through Colima: VM start, socket, memory limits, and mounts.
- [cosign](../cosign.md): Sign, verify, and attest image digests with keyless Sigstore.

## Documentation

- [Docker docs](https://docs.docker.com/)
- [Docker Compose](https://docs.docker.com/compose/)
- [Docker Engine releases](https://docs.docker.com/engine/release-notes/)
- [Apple container](https://github.com/apple/container)
- [containerize](../containerize/GUIDE.md)
- [cloud-run](../../../gcloud/references/cloud-run/GUIDE.md)
- [trivy](../../../code-security/references/trivy/GUIDE.md)
- [orchestration-and-competitions](../../../mlops/references/orchestration-and-competitions.md)
