---
name: daily-workflows
description: "Run workstation doctor, repo privacy/status/pull, config sync, folder trust, and completions."
---

# Daily Workflows

Installed `--help` owns exact flags. Examples below are local reads or previews unless marked authorized.

## Health checks

`dot doctor` emits `dot.diagnostics/v1` across local secret file and dir permissions (`0600`/`0700`, including `~/.config/dot/secrets` and `~/.config/gws*`), Docker, disk headroom, core CLI tools, installation freshness (`dot`, `chezmoi-config`), and shared agent discovery (`dot/internal/doctor/doctor.go` owns the exact check list). In `fmind/dot`, `mise run doctor` chains `dot doctor`, `chezmoi doctor`, and `mise doctor`.

- `--fix`: Repair local secret file and directory permissions (`0600`/`0700`).
- `-q`/`--quiet`: Show only `fail` and `warn` items plus a verdict (`--json -q` filters `.checks[]`).
- `--deep`: Probe `auth.login` providers and run `--version` capability probes on core CLI tools.
- `--headroom`: Check disk and memory headroom in one line (cannot combine with `--fix` or `--deep`).
- Periodically preview `agy conversations clean --dry-run --older-than 14d --keep-recent 50` (since `agy 1.5.15+` removed the 500-conversation auto-prune cap).

```bash
dot doctor --json
dot doctor --headroom
```

## Repositories

- **Path targeting**: Explicit paths bypass workspace discovery.
- **`dot status`**: Inspects cached refs unless `--fetch` runs `git fetch --prune` (no Git LFS). Inspection failures set `complete: false` and exit `1`.
- **`dot privacy [PATH...]`**: Scans working files, paths, symlink targets, and commits (or staged index blobs and pending Git identity only with `--staged`) against allowed public domains (`fmind.dev`, `fmind.ai`, `github.com`, RFC 2606) plus dynamic workstation and client tokens loaded by `dot/internal/privacy/tokens.go`. `--json` emits `dot.privacy/v1`, `-q` suppresses clean targets, and other repositories must not depend on `dot`.
- **`dot pull`**: Skips dirty repos and branches without an upstream, fast-forwards only (never merging or rebasing), disables credential prompts, and exits `1` on any fetch failure or diverged branch.
- **`dot sync`**: Syncs declarative JSON/JSONC specs from `configs/`, managed shell blocks from `configs/shell.yaml`, and skill symlinks from `skills/` offline (`--diff` previews diffs, `--check` exits `1` on drift, `--json` emits `dot.sync/v1`). Stamped hooks in `dot/internal/sync/hooks.go` then rebuild the `bat` theme cache, compile and clean global `supagents`, and reload Linux `systemd --user` units on change.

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
- **Allowlisted `all` mode**: Trusts direct Git repos under `pull.directories` whose `github.com` origin matches `trust.github_owners` (default `fmind`). Explicit `dot trust PATH` trusts any folder or repo, `dot trust --check PATH` verifies trust read-only across installed harnesses (exiting `1` if missing or relative), while mise trust stays separate (`mise trust` or unmanaged `~/.config/mise/conf.d/trust.toml`).

```bash
# authorized folder trust:
dot trust
dot trust all ~/.local/share/chezmoi
```

## Fish completions

- `dot completion fish` emits native `urfave/cli/v3` completions for `dot`. `mise run completions` (`go -C dot run ./cmd/dot-tasks completions`) refreshes external Fish completions, replacing regular `*.fish` files in `~/.config/fish/completions` while keeping symlinks ([dot-development](https://github.com/fmind/dot/blob/main/.agents/skills/dot-development/SKILL.md)), and `--check` uses temp dirs.
