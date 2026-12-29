---
name: daily-workflows
description: "Run workstation doctor, skill checks, repo privacy/status/pull/review, config sync, folder trust, and completions."
---

# Daily Workflows

Installed `--help` owns exact flags. Examples are local reads or previews unless marked authorized.

## Health checks

`dot doctor` checks config sync, context budgets, trust, secrets, signing, `systemd --user` units, Docker, disk, core tools, and freshness (`dot/internal/doctor/doctor.go`).

- `--fix`: Repair secret permissions (`0600`/`0700`).
- `--only`: Filter groups (`auth`, `secrets`, `sync`, `systemd`, `docker`, `resources`, `tools`, `install`, `agents`).
- `-q`/`--quiet`: Show only `fail`/`warn` items (`--json -q` filters `.checks[]`).
- `--deep`: Probe `auth.login` providers and tool `--version` outputs.
- `--timeout`: Override probe timeout (also on `login`, `status`, `pull`).
- `--headroom`: Disk and memory headroom only (no `--fix` or `--deep`).
- `--details`: Add cache sizes, prunable `mise` installs, and `agy` sessions (requires `--headroom`, no `--quiet`).
- **Workspace wrapper**: `mise run doctor` chains `dot`, `chezmoi`, and `mise` doctor.
- **Processes**: Use `witr --json` for stuck ports or containers (`1` means warnings).

```bash
dot doctor --json
dot doctor --headroom --details
```

## Repositories

- **Explicit paths**: Bypass workspace discovery.
- **`dot check diff`**: Scans diffs (`--staged` for index) and untracked tests for skips, suppressions, and weakened gates.
- **`dot check mise`**: Audits `mise.lock` files (`--dir`, `--global`), warning on unfixed advisories and failing on fixable ones.
- **`dot check repo`**: Audits `fmind/dot` pins, baseline configs, and local context budgets (use `dot context [PATH]` for global + local).
- **`dot check skill <dir>`**: Static skill audit per [skill-security-review](../../code-security/references/skill-security-review.md).
- **`dot config`**: Shows settings (`show` alias, `--check` validates `dot.yaml` and `dot.*.yaml`, `init` writes `0600` starter YAML).
- **`dot review`**: Headless `agy` review per [headless-review](../../agent-harnesses/references/headless-review.md) (text default, `-j`, `--fail-on`, `--dry-run`, `-q`).
- **`dot status`**: Cached refs unless `--fetch` runs `git fetch --prune` (no Git LFS).
- **`dot privacy`**: Scans files, symlinks, and commits (or `--staged`) for private tokens.
- **`dot pull`**: Fast-forwards clean repos only (`-n`/`--dry-run` previews from cached refs).
- **`dot sync`**: Syncs `configs/`, shell blocks, and skill links offline (`--dry-run`, `--diff`, `--check`).
- **Hooks**: `chezmoi apply` (not `dot sync`) runs `run_onchange_after_*` scripts.

```bash
dot check repo -q
dot check diff --staged -q
dot check diff --base origin/main -q
dot check mise --global
dot config show
dot config --check -q
dot config init --dry-run
dot review --dry-run
dot review --base origin/main --agent code --agent security --fail-on block --json
dot status --fetch --json
dot privacy --staged -q
dot pull --dry-run -q
dot sync --dry-run --json
# authorized fast-forward:
dot pull .
```

## Folder trust

- **Harnesses**: `dot trust [PATH...]` updates Antigravity, Copilot, and Pi configs (refusing `$HOME` and ancestors).
- **Remote Control**: Registers `trust.agy_projects` matches as `local-<slug>`.
- **Scoping**: `all` trusts `trust.github_owners` repos under `pull.directories`. Explicit paths trust any folder.
- **Audit and checks**: `dot trust check [PATH...]` verifies trust, `dot trust list` (`ls`) flags stale/temp entries, and `dot trust prune` removes them (`--dry-run` previews).
- **Mise trust**: Separate via `mise trust` or `~/.config/mise/conf.d/trust.toml`.

```bash
dot trust list
dot trust prune --dry-run
# authorized folder trust:
dot trust all ~/.local/share/chezmoi
```

## Skill helpers and completions

- **`dot tool <domain> <action>`**: Helpers for `github` (`baseline`), `go` (`covcheck`), `gws` (`chat-body`, `docs-text`, `drive-upload`, `mail-draft`), and `mise` (`upgrade`).
- **`dot completion fish`**: Emits declarative `complete -c dot` rules per [dot-development](https://github.com/fmind/dot/blob/main/.agents/skills/dot-development/SKILL.md).

## Documentation

- [contracts](contracts.md)
- [disk-space](disk-space.md)
- [headless-review](../../agent-harnesses/references/headless-review.md)
