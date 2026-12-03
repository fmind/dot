---
name: daily-workflows
description: "Run workstation doctor, repo audit/privacy/status/pull, folder trust, and completions."
---

# Daily Workflows

Installed `--help` owns exact flags. Examples below are local reads or previews unless marked authorized.

## Health checks

```bash
dot doctor --json
dot doctor --headroom
```

`dot doctor` emits `dot.diagnostics/v1` across secret file modes (`~/.config/chezmoi/key.txt`, `~/.ssh/id_ed25519_signing`, plus optional `~/.private.fish` and `~/.pi/agent/{auth,mcp-auth}.json`), Docker, disk headroom, core CLI tools, installation freshness, and agent harnesses (persona, skills, reviewers, and multi-tenant `agy` `skills.json`/`plugins.json`/`agents.json`/`rules.json`/`hooks.json` isolation).

- `--fix`: repair local secret-file permissions (`0600`).
- `-q`/`--quiet`: show only `fail`/`warn` items and a verdict (`--json -q` filters `.checks[]`).
- `--deep`: also probe `auth.login` providers.
- `--headroom`: check disk and memory headroom in one line (cannot combine with `--fix` or `--deep`).

In `fmind/dot`, `mise run doctor` chains `dot doctor`, `chezmoi doctor`, and `mise doctor`.

## Repositories

```bash
dot audit ~/fmind --metrics            # audit agent-layer smells, complexity metrics, duplicates, and governance drift
dot audit . --profile generic          # run repo-agnostic profile without fmind/* governance rules
dot status . --needs-attention
dot status --fetch --json              # fetch-only ref refresh before counting
dot privacy .                          # scan files and commits for private emails, SSH comments, or host tokens
dot privacy --staged -q                # scan staged Git index blobs and commits (for pre-commit hooks)
dot pull .                             # authorized: fast-forward clean repo
```

- **Path targeting**: explicit paths bypass workspace discovery (`dot audit` also expands a workspace parent folder into its child Git repos).
- **`dot audit [PATH...]`**: advisory-first repo hygiene and complexity-smell compass configured via `audit:` in `~/.config/dot.yaml` (`--profile fmind|generic` overrides per run; `--metrics` shows hotspots; `--json` emits `dot.audit/v2`).
  - _Hard fails (`--check`)_: broken UTF-8/TOML, duplicate skills/subagents, and `host-dup` (`warn` in `generic`).
  - _Advisory smells (`warn`, tunable via `ignore`/`warn`/`fail`)_: oversized `AGENTS.md` (`> 1,000`t), skill docs (`> 1,500`t), supagents (`> 1,500`t), dense bullets (`> 95`w), owned source files (`> 600` LOC, excluding standalone skill scripts), workflow sprawl (`> 3`), `cliff.toml` emojis, `mise.lock` drift, and `fmind/*` community boilerplate.
- **`dot status`**: inspects cached refs unless `--fetch` runs `git fetch --prune` (no Git LFS); inspection failures set `complete: false` and exit `1`.
- **`dot privacy [PATH...]`**: scans working files (or staged index blobs and pending Git identity with `--staged`), paths/symlink targets, and Git commit identities/messages against allowed public domains (`fmind.dev`, `fmind.ai`, `github.com`, RFC 2606) plus dynamic workstation/client tokens from untracked `~/.config/dot.yaml`, `~/.config/dot.*.yaml`, and `~/.config/git/config.*` (`--json` emits `dot.privacy/v1`; `-q` suppresses clean targets). Keep `dot privacy` workstation-local; other repositories must not depend on `dot`.
- **`dot pull`**: skips dirty repos and branches without an upstream, fast-forwards only (never merging or rebasing), disables credential prompts, and exits `1` on any fetch failure or diverged branch.

## Folder trust

```bash
dot trust                               # authorized: trust current repo
dot trust all ~/.local/share/chezmoi    # authorized: allowlisted workspace repos + dot checkout (run by chezmoi apply)
```

- **Antigravity, Copilot & Pi trust + Remote Control**: `dot trust [PATH...]` additively trusts repo roots (refusing `$HOME` and ancestors) in installed Antigravity (`~/.gemini/antigravity-cli/settings.json`), Copilot (`~/.copilot/config.json`), and Pi (`~/.pi/agent/trust.json`, `0600`) states, and registers trusted Git repositories matching `trust.agy_projects` in Remote Control as `local-<slug>`.
- **Allowlisted `all` mode**: trusts direct Git repos under `pull.directories` whose `github.com` origin matches `trust.github_owners` (default `fmind`; explicit `dot trust PATH` trusts any folder or repo). Mise trust stays separate (`mise trust` or unmanaged `~/.config/mise/conf.d/trust.toml`).

## Fish completions

`mise run completions` (`uv run --locked --directory dot python -m dot_tasks.completions`; `--check` uses temp dirs) refreshes Fish completions, replacing regular `*.fish` files in `~/.config/fish/completions` while keeping symlinks ([dot-development](https://github.com/fmind/dot/blob/main/.agents/skills/dot-development/SKILL.md)).
