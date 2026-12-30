---
name: disk-space
description: "Audit disk headroom, cache growth, and shared tool versions before large builds or downloads."
---

# Disk Space

Run an on-demand live headroom audit without deleting shared state or historical records.

## Workflow

### 1. Check filesystem headroom

- Inspect workspace, `$HOME`, `/var/tmp`, and memory directly before heavy builds or downloads.
- Treat `< 20 GiB` free disk as a warning and `< 10 GiB` free disk or `< 1 GiB` available memory as a hard stop.

```bash
df -h . "$HOME" /var/tmp
free -h 2>/dev/null || vm_stat
```

### 2. Locate growth and inspect native caches

- Run bounded single-filesystem `du -x` across cache, data, and workspace roots, marking unreadable paths unverified.
- Remember CoW/hardlinks mean `du` can exceed reclaimable bytes.
- Distinguish uninstalled CLIs, stopped daemons, and missing directories from zero usage.

```bash
docker system df
du -sh "$(go env GOMODCACHE)" "$(go env GOCACHE)" "$(uv cache dir)"
```

### 3. Audit tool drift and preview cleanup read-only

- Compare declarations, locks, backends, and installed versions per [upgrade-tools](../../mise/references/upgrade-tools.md) without editing pins or installing.
- Preview unreferenced installs without deleting anything (`uv cache prune` has no `--dry-run`, and mise candidates can still back unvisited repos).
- If a background service or another `uv run` process holds the uv cache lock, stop and restart it instead of passing `--force`.
- Periodically preview old Antigravity conversation cleanup because Antigravity does not auto-prune old threads.

```bash
mise ls --prunable
mise prune --dry-run
docker system df -v
agy conversations clean --dry-run --older-than 14d --keep-recent 50
```

### 4. Report or clean within scope

- Report date, free bytes, top consumers, version drift, unverified paths, and next actions.
- When cleanup is authorized, recheck ownership, remove exact disposable targets via native tools, and remeasure without claiming concurrent changes.

## Prevention

- **Check before heavy jobs**: Audit before large builds, images, or models, using [scheduled-jobs](scheduled-jobs.md) only on request.
- **Share caches, isolate envs**: Reuse mise installs and uv or browser caches, keep project `.venv`s isolated, and follow [docker](../../infra/references/docker.md) for container teardown.
