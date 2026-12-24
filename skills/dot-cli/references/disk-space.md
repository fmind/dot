---
name: disk-space
description: "Audit disk headroom, cache growth, and shared tool versions before large builds or downloads."
---

# Disk Space

Run an on-demand live headroom audit without deleting shared state or historical records.

## Workflow

### 1. Check filesystem headroom

- Run `dot doctor --headroom` to inspect workspace, `$HOME`, `/var/tmp`, and explicit `TMPDIR` in one line (warns below 20 GiB free, exits `1` below 10 GiB disk or 1 GiB memory, matching `dot doctor`'s disk limits).
- Defer large optional builds or downloads unless projected peak usage leaves >= 20 GiB available (check available bytes, never summed directory sizes, and ignore full read-only auxiliary mounts).

```bash
dot doctor --headroom --details
```

### 2. Locate growth and inspect native caches

- Run bounded single-filesystem `du -x` checks across cache, data, and workspace roots, recording missing or unreadable paths as unverified (CoW and hardlink sharing mean `du` totals exceed reclaimable bytes).
- Inspect native caches and distinguish uninstalled CLIs, stopped daemons, and missing directories from zero usage.

```bash
docker system df
du -sh "$(go env GOMODCACHE)" "$(go env GOCACHE)" "$(uv cache dir)"
# optional when project-pinned:
hf cache ls
```

### 3. Audit tool drift and preview cleanup read-only

- Compare declarations, locks, backends, and installed versions per [upgrade-tools](../../mise/references/upgrade-tools/GUIDE.md) without editing pins or installing.
- Preview unreferenced installs without deleting anything (`uv cache prune` has no `--dry-run`, and mise candidates can still back unvisited repos or venv symlinks).
- If `bf-watch.service`, `bf watch`, or another `uv run` holds the uv cache lock, stop and restart that process instead of passing `--force`.
- Periodically preview old Antigravity conversation cleanup because Antigravity does not auto-prune old conversations.

```bash
mise ls --prunable
mise prune --dry-run
docker system df -v
# preview old Antigravity conversation logs:
agy conversations clean --dry-run --older-than 14d --keep-recent 50
```

### 4. Report or clean within scope

- Report date, free bytes, top consumers, version drift, unverified paths, and next actions.
- When cleanup is authorized, recheck ownership, remove exact disposable targets via native tools, and remeasure without claiming concurrent changes.

## Prevention

- **Check before heavy jobs**: Audit before large builds, images, models, or datasets, using [scheduled-jobs](scheduled-jobs/GUIDE.md) only on request and preferring a 20 GiB alert over auto-deletion.
- **Share caches, isolate envs**: Reuse mise installs and uv or browser caches, keep project `.venv`s isolated, and follow [docker](../../infra/references/docker/GUIDE.md) for container teardown.

## Documentation

- [mise pruning](https://mise.jdx.dev/cli/prune.html)
- [uv caching](https://docs.astral.sh/uv/concepts/cache/)
- [Docker storage inspection](https://docs.docker.com/reference/cli/docker/system/df/)
