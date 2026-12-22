# Colima on macOS

Use [Colima](https://github.com/abiosoft/colima) (Lima-backed Linux VM) instead of Docker Desktop on macOS.

`fmind/dot` installs `colima`, `lima`, `docker-cli`, `docker-compose`, and `docker-buildx` via macOS `mise` and wires shims into `~/.docker/config.json` `cliPluginsExtraDirs`.

Pass `--activate=false` so the default Docker context stays untouched.

```bash
colima start --cpus 4 --memory 8 --activate=false
docker --context colima info --format '{{.ServerVersion}}'
colima status
colima stop
```

## Gotchas

- **Explicit socket fallback**: Export `DOCKER_HOST` explicitly if a tool misses `~/.colima/default/docker.sock`.
- **Verify OOM before resizing**: Containers share the VM RAM cap, so resize only after confirming OOM.
- **Check VM mount driver**: `vz` uses `virtiofs` while QEMU profiles may use `sshfs` or `9p`, so keep write-heavy build caches inside the VM per [Colima defaults](https://github.com/abiosoft/colima/blob/main/embedded/defaults/colima.yaml).

```bash
# socket fallback:
export DOCKER_HOST="unix://${HOME}/.colima/default/docker.sock"
# resize after confirming OOM:
colima start --memory <gb>
```

## Documentation

- [Colima](https://github.com/abiosoft/colima)
- [Colima releases](https://github.com/abiosoft/colima/releases)
