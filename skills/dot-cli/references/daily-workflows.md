---
name: daily-workflows
description: "Run workstation doctor, skill checks, repo privacy/status/pull, config sync, folder trust, and completions."
---

# Daily Workflows

Installed `--help` owns exact flags, and examples below are local reads or previews unless marked authorized.

## Health checks

### `dot doctor` flags

`dot doctor` checks secret permissions (`0600`/`0700`), Docker, disk headroom, core CLI tools, install freshness, and shared agent discovery (`dot/internal/doctor/doctor.go` owns the exact list).

- `--fix`: Repair local secret file and directory permissions (`0600`/`0700`).
- `-q`/`--quiet`: Show only `fail` and `warn` items plus a verdict (`--json -q` filters `.checks[]`).
- `--deep`: Probe `auth.login` providers and run `--version` capability probes on core CLI tools.
- `--headroom`: Check disk and memory headroom in one line (cannot combine with `--fix` or `--deep`).
- **Workspace wrapper**: In `fmind/dot`, `mise run doctor` chains `dot doctor`, `chezmoi doctor`, and `mise doctor`.

```bash
dot doctor --json
dot doctor --headroom
```

## Repositories

### Inspection and privacy

- **Path targeting**: Explicit paths bypass workspace discovery.
- **`dot check skill <dir>`**: Statically audits an untrusted skill directory without executing code, flagging symlinks, `.git`, binaries, orphan `.pyc`, unsafe Unicode, hooks, and risky patterns per [skill-security-review](../../code-security/references/skill-security-review.md).
- **`dot status`**: Inspects cached refs unless `--fetch` runs `git fetch --prune` (no Git LFS), setting `complete: false` and exiting `1` on failure.
- **`dot privacy [PATH...]`**: Scans working files, paths, symlink targets, and commits (or staged index blobs and identity with `--staged`) against public domains and local workstation tokens.
- **`dot privacy` contract**: See [contracts](contracts.md) for config loading and exit codes, and keep other repositories free of `dot` dependencies.

### Pulling and syncing

- **`dot pull`**: Skips dirty repos and branches without an upstream, fast-forwards only, disables credential prompts, and exits `1` on fetch failure or diverged branches.
- **`dot sync`**: Syncs declarative specs from `configs/`, shell blocks from `configs/shell.yaml`, and skill symlinks from `skills/` offline (`--diff` previews, `--check` exits `1` on drift).
- **Sync hooks**: Chezmoi `run_onchange_after_*` scripts rebuild the `bat` theme cache, compile global `supagents`, and reload Linux `systemd --user` units on change.

```bash
dot check skill <dir> --json           # static audit of an untrusted skill directory
dot status . --needs-attention
dot status --fetch --json              # fetch-only ref refresh before counting
dot privacy .                          # scan files and commits for private tokens
dot privacy --staged -q                # scan staged index blobs and identity (pre-commit)
# authorized fast-forward of a clean repo:
dot pull .
```

## Folder trust

### Harness registration

- **Antigravity, Copilot, and Pi**: `dot trust [PATH...]` additively trusts repo roots (refusing `$HOME` and ancestors) in installed `~/.gemini/antigravity-cli/settings.json`, `~/.copilot/config.json`, and `0600` `~/.pi/agent/trust.json`.
- **Remote Control**: Repos matching `trust.agy_projects` are also registered as `local-<slug>`.

### Scoping and checks

- **`all` allowlist**: Trusts direct Git repos under `pull.directories` whose `github.com` origin matches `trust.github_owners` (default `fmind`).
- **Explicit paths**: `dot trust PATH` trusts any folder or repo path.
- **Read-only check**: `dot trust --check PATH` resolves relative CLI paths, ignores relative entries stored in harness files, verifies trust across installed harnesses, and exits `1` if missing.
- **Mise trust**: Keep mise trust separate via `mise trust` or unmanaged `~/.config/mise/conf.d/trust.toml`.

```bash
# authorized folder trust:
dot trust
dot trust all ~/.local/share/chezmoi
```

## Fish completions

### Native and external completions

- **`dot completion fish`**: Emits declarative `complete -c dot` rules directly from the Go command tree (`dot/cmd/dot/completion_fish.go`), overriding the default `urfave/cli/v3` Fish generator.
- **`mise run completions`**: Refreshes external Fish completions, replacing regular `*.fish` files in `~/.config/fish/completions` while keeping symlinks, and uses temp dirs with `--check`.

```bash
mise run completions
```

## Documentation

- [contracts](contracts.md)
- [disk-space](disk-space.md)
- [dot-development](https://github.com/fmind/dot/blob/main/.agents/skills/dot-development/SKILL.md)
