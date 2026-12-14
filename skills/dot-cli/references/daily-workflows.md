---
name: daily-workflows
description: "Run workstation doctor, repo privacy/status/pull, config sync, folder trust, and completions."
---

# Daily Workflows

Installed `--help` owns exact flags. Examples below are local reads or previews unless marked authorized.

## Health checks

`dot doctor` emits `dot.diagnostics/v1` across local secret file and dir permissions (`0600`/`0700`, including `~/.config/dot/secrets` and `~/.config/gws*`), Docker, disk headroom, core CLI tools, installation freshness (`dot`, `chezmoi-config`), and shared agent discovery (`dot/src/fmind_dot/system.py` owns the exact check list). In `fmind/dot`, `mise run doctor` chains `dot doctor`, `chezmoi doctor`, and `mise doctor`.

- `--fix`: Repair local secret file and directory permissions (`0600`/`0700`).
- `-q`/`--quiet`: Show only `fail` and `warn` items plus a verdict (`--json -q` filters `.checks[]`).
- `--deep`: Probe `auth.login` providers and run `--version` capability probes on core CLI tools.
- `--headroom`: Check disk and memory headroom in one line (cannot combine with `--fix` or `--deep`).

```bash
dot doctor --json
dot doctor --headroom
```

## Repositories

- **Path targeting**: Explicit paths bypass workspace discovery.
- **`dot status`**: Inspects cached refs unless `--fetch` runs `git fetch --prune` (no Git LFS). Inspection failures set `complete: false` and exit `1`.
- **`dot privacy [PATH...]`**: Scans working files, paths, symlink targets, and commits (or staged index blobs and pending Git identity only with `--staged`) against allowed public domains (`fmind.dev`, `fmind.ai`, `github.com`, RFC 2606) plus dynamic workstation and client tokens loaded by `privacy_tokens.py`. `--json` emits `dot.privacy/v1`, `-q` suppresses clean targets, and other repositories must not depend on `dot`.
- **`dot pull`**: Skips dirty repos and branches without an upstream, fast-forwards only (never merging or rebasing), disables credential prompts, and exits `1` on any fetch failure or diverged branch.
- **`dot sync`**: Syncs declarative JSON/JSONC specs from `configs/`, managed shell blocks from `configs/shell.yaml`, and skill symlinks from `skills/` offline (`--diff` previews diffs, `--check` exits `1` on drift, `--json` emits `dot.sync/v1`).

```bash
dot status . --needs-attention
dot status --fetch --json              # fetch-only ref refresh before counting
dot privacy .                          # scan files and commits for private tokens
dot privacy --staged -q                # scan staged index blobs and identity (pre-commit)
# authorized fast-forward of a clean repo:
dot pull .
```

## Folder trust

- **Antigravity, Copilot, and Pi trust**: `dot trust [PATH...]` additively trusts repo roots (refusing `$HOME` and ancestors) in installed Antigravity (`~/.gemini/antigravity-cli/settings.json`), Copilot (`~/.copilot/config.json`), and Pi (`~/.pi/agent/trust.json`, `0600`).
- **Remote Control registration**: Repos matching `trust.agy_projects` are also registered in Remote Control as `local-<slug>`.
- **Allowlisted `all` mode**: Trusts direct Git repos under `pull.directories` whose `github.com` origin matches `trust.github_owners` (default `fmind`). Explicit `dot trust PATH` trusts any folder or repo, while mise trust stays separate (`mise trust` or unmanaged `~/.config/mise/conf.d/trust.toml`).

```bash
# authorized folder trust:
dot trust
dot trust all ~/.local/share/chezmoi
```

## Fish completions

- `mise run completions` (`uv run --locked --directory dot python -m dot_tasks.completions`) refreshes Fish completions, replacing regular `*.fish` files in `~/.config/fish/completions` while keeping symlinks ([dot-development](https://github.com/fmind/dot/blob/main/.agents/skills/dot-development/SKILL.md)), and `--check` uses temp dirs.
