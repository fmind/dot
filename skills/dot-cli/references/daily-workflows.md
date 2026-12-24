---
name: daily-workflows
description: "Run workstation doctor, skill checks, repo privacy/status/pull/review, config sync, folder trust, and completions."
---

# Daily Workflows

Installed `--help` owns exact flags, and examples below are local reads or previews unless marked authorized.

## Health checks

### `dot doctor` flags

`dot doctor` checks secret permissions (`0600`/`0700`), failed `systemd --user` units (Linux), Docker, disk headroom, core CLI tools, install freshness, and shared agent discovery.

`dot/internal/doctor/doctor.go` owns the exact list.

- `--fix`: Repair local secret file and directory permissions (`0600`/`0700`).
- `-q`/`--quiet`: Show only `fail` and `warn` items plus a verdict (`--json -q` filters `.checks[]`).
- `--deep`: Probe `auth.login` providers and run `--version` capability probes on core CLI tools.
- `--headroom`: Check disk and memory headroom in one line (cannot combine with `--fix` or `--deep`).
- `--details`: Add Go, `uv`, `mise`, `agy`, and Docker cache sizes to `--headroom` (cannot combine with `--quiet`).
- **Workspace wrapper**: In `fmind/dot`, `mise run doctor` chains `dot doctor`, `chezmoi doctor`, and `mise doctor`.

```bash
dot doctor --json
dot doctor --headroom --details
```

## Repositories

### Inspection and privacy

- **Path targeting**: Explicit paths bypass workspace discovery.
- **`dot check diff [PATH]`**: Read-only scan of diffs and untracked tests for Go/Python skips, suppressions, assertion drops, and weakened lint/security configs.
- **`dot check repo [PATH...]`**: Parallel alignment audit against canonical `fmind/dot` pins, baseline configs, and local context budgets.
- **`dot check skill <dir>`**: Statically audits an untrusted skill directory without executing code per [skill-security-review](../../code-security/references/skill-security-review.md).
- **`dot review`**: Runs preflighted headless `agy` reviews (`code` or `factcheck`) per [headless-review](../../agent-harnesses/references/headless-review/GUIDE.md).
- **`dot status`**: Inspects cached refs unless `--fetch` runs `git fetch --prune` (no Git LFS), exiting `1` on failure.
- **`dot privacy [PATH...]`**: Scans files, symlink targets, and commits (or staged blobs with `--staged`) for private tokens.
- **Contracts**: See [contracts](contracts.md) for JSON selectors, config loading, and exit codes.

### Pulling and syncing

- **`dot pull`**: Skips dirty repos and branches without an upstream, fast-forwards only, and exits `1` on divergence or fetch failure (`-n`/`--dry-run` previews using cached refs without fetching or merging).
- **`dot sync`**: Syncs declarative specs from `configs/`, shell blocks, and skill symlinks offline (`--diff` previews, `--check` exits `1` on drift).
- **Chezmoi apply hooks**: `chezmoi apply` (not `dot sync`) runs `run_onchange_after_*` scripts for `bat`, `supagents`, and `systemd`.

```bash
dot check repo -q                      # repositories drifting from dot baseline
dot check diff --base origin/main -q   # test skips, suppressions, and gate weakenings
dot check skill <dir> --json           # static audit of an untrusted skill directory
dot review --base origin/main --agent code --agent security
dot status . -q                        # only repositories needing attention
dot status --fetch --json              # fetch-only ref refresh before counting
dot privacy .                          # scan files and commits for private tokens
dot privacy --staged -q                # scan staged index blobs and identity
dot pull --dry-run -q                  # preview pending fast-forwards from cached refs
# authorized fast-forward of a clean repo:
dot pull .
```

## Folder trust

### Harness registration

- **Supported harnesses**: `dot trust [PATH...]` additively trusts repo roots (refusing `$HOME` and ancestors) across installed Antigravity, Copilot, and Pi configs.
- **Remote Control**: Repos matching `trust.agy_projects` are also registered as `local-<slug>`.

### Scoping and checks

- **`all` allowlist**: Trusts direct Git repos under `pull.directories` matching `trust.github_owners` (default `fmind`).
- **Explicit paths**: `dot trust PATH` trusts any folder or repo path.
- **Read-only check**: `dot trust --check PATH` verifies trust across installed harnesses per [contracts](contracts.md).
- **Mise trust**: Keep mise trust separate via `mise trust` or unmanaged `~/.config/mise/conf.d/trust.toml`.

```bash
# authorized folder trust:
dot trust
dot trust all ~/.local/share/chezmoi
```

## Skill helpers

- **`dot tool <domain> <action>`**: Runs compiled first-party skill helpers across `diagrams`, `finops`, `github` (`baseline`, `verify-release`), `gws`, `html`, `mail`, `mise` (`audit`, `upgrade`), and `proposal`.
- **Tool schemas**: Check `--help` per action for schemas.

## Fish completions

- **`dot completion fish`**: Emits declarative `complete -c dot` rules directly from the Go command tree.
- **Repo maintenance**: See [dot-development](https://github.com/fmind/dot/blob/main/.agents/skills/dot-development/SKILL.md) for `mise run completions` and completion-generator internals.

## Documentation

- [contracts](contracts.md)
- [disk-space](disk-space.md)
- [headless-review](../../agent-harnesses/references/headless-review/GUIDE.md)
- [dot-development](https://github.com/fmind/dot/blob/main/.agents/skills/dot-development/SKILL.md)
